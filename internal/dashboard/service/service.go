package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	customermodel "github.com/manufacturing-erp/backend/internal/customers/model"
	"github.com/manufacturing-erp/backend/internal/dashboard/dto"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	productmodel "github.com/manufacturing-erp/backend/internal/products/model"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type CustomerNameRepository interface {
	FindByID(context.Context, primitive.ObjectID) (*customermodel.Customer, error)
}

type ProductNameRepository interface {
	FindByID(context.Context, primitive.ObjectID) (*productmodel.Product, error)
}

type FinancialRepository interface {
	ListAccounts(context.Context, query.Params) ([]accountsmodel.Account, int64, error)
	ListJournalEntries(context.Context, query.Params) ([]accountsmodel.JournalEntry, int64, error)
	AllocatedAmountsByDirection(context.Context, accountsmodel.PaymentDirection) (map[primitive.ObjectID]float64, error)
}

type Service struct {
	salesRepo     salesrepo.Repository
	purchaseRepo  purchasesrepo.Repository
	inventoryRepo inventoryrepo.Repository
	financialRepo FinancialRepository
	customerRepo  CustomerNameRepository
	productRepo   ProductNameRepository
}

func New(salesRepo salesrepo.Repository, purchaseRepo purchasesrepo.Repository, inventoryRepo inventoryrepo.Repository, financialRepo FinancialRepository, customerRepo CustomerNameRepository, productRepo ProductNameRepository) *Service {
	return &Service{salesRepo: salesRepo, purchaseRepo: purchaseRepo, inventoryRepo: inventoryRepo, financialRepo: financialRepo, customerRepo: customerRepo, productRepo: productRepo}
}

func (s *Service) Stats(ctx context.Context, filters map[string]string) (*dto.DashboardStats, error) {
	now := time.Now().UTC()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	from, to := parseRange(filters)

	params := query.Params{Filters: filters, SortBy: "createdAt", SortOrder: -1}
	sales, _, err := s.salesRepo.List(ctx, params)
	if err != nil {
		return nil, err
	}
	purchases, _, err := s.purchaseRepo.List(ctx, params)
	if err != nil {
		return nil, err
	}
	inventoryItems, _, err := s.inventoryRepo.List(ctx, params)
	if err != nil {
		return nil, err
	}
	accounts, _, err := s.financialRepo.ListAccounts(ctx, query.Params{SortBy: "createdAt", SortOrder: -1})
	if err != nil {
		return nil, err
	}
	journalEntries, _, err := s.financialRepo.ListJournalEntries(ctx, query.Params{SortBy: "entryDate", SortOrder: -1})
	if err != nil {
		return nil, err
	}
	receivableApplications, err := s.financialRepo.AllocatedAmountsByDirection(ctx, accountsmodel.PaymentDirectionIncoming)
	if err != nil {
		return nil, err
	}
	payableApplications, err := s.financialRepo.AllocatedAmountsByDirection(ctx, accountsmodel.PaymentDirectionOutgoing)
	if err != nil {
		return nil, err
	}

	var todaySales, monthlySales, revenue, expenses float64
	pendingPayments := int64(0)
	outstandingReceivables := float64(0)
	outstandingPayables := float64(0)
	lowStock := int64(0)
	inventoryValue := float64(0)
	customerCounts := map[primitive.ObjectID]int{}
	productCounts := map[primitive.ObjectID]int{}
	accountTypes := make(map[primitive.ObjectID]string, len(accounts))
	for _, account := range accounts {
		accountTypes[account.ID] = account.AccountType
	}
	for _, entry := range journalEntries {
		if entry.Status != "posted" || !withinRange(entry.EntryDate, from, to) {
			continue
		}
		for _, line := range entry.Lines {
			accountType, ok := accountTypes[line.AccountID]
			if !ok {
				return nil, fmt.Errorf("journal entry %s references missing account %s", entry.ID.Hex(), line.AccountID.Hex())
			}
			if math.IsNaN(line.Debit) || math.IsInf(line.Debit, 0) ||
				math.IsNaN(line.Credit) || math.IsInf(line.Credit, 0) {
				return nil, fmt.Errorf("journal entry %s contains an invalid amount", entry.ID.Hex())
			}
			switch accountType {
			case "income":
				revenue += line.Credit - line.Debit
			case "expense":
				expenses += line.Debit - line.Credit
			}
		}
	}
	if math.IsNaN(revenue) || math.IsInf(revenue, 0) ||
		math.IsNaN(expenses) || math.IsInf(expenses, 0) {
		return nil, fmt.Errorf("posted financial balances overflow")
	}
	for _, doc := range sales {
		if !withinRange(doc.IssueDate, from, to) ||
			(doc.Status != string(salesmodel.StatusApproved) && doc.Status != string(salesmodel.StatusInvoiced)) ||
			doc.DocType == string(salesmodel.DocumentTypeReturn) {
			continue
		}
		if doc.IssueDate.After(startOfDay) || doc.IssueDate.Equal(startOfDay) {
			todaySales += doc.TotalAmount
		}
		if doc.IssueDate.After(startOfMonth) || doc.IssueDate.Equal(startOfMonth) {
			monthlySales += doc.TotalAmount
		}
		customerCounts[doc.CustomerID]++
		for _, item := range doc.Items {
			productCounts[item.ProductID] += int(item.Quantity)
		}
		applied := receivableApplications[doc.ID]
		if applied > doc.TotalAmount+1e-8 {
			return nil, fmt.Errorf("sales document %s has allocations exceeding its total", doc.ID.Hex())
		}
		outstanding := math.Max(0, doc.TotalAmount-applied)
		if outstanding > 1e-8 {
			pendingPayments++
			outstandingReceivables += outstanding
		}
	}
	for _, doc := range purchases {
		if !withinRange(doc.IssueDate, from, to) || doc.Status != string(purchasesmodel.StatusReceived) ||
			doc.DocType == string(purchasesmodel.DocumentTypeReturn) {
			continue
		}
		applied := payableApplications[doc.ID]
		if applied > doc.TotalAmount+1e-8 {
			return nil, fmt.Errorf("purchase document %s has allocations exceeding its total", doc.ID.Hex())
		}
		outstandingPayables += math.Max(0, doc.TotalAmount-applied)
	}
	for _, item := range inventoryItems {
		if item.AverageCost < 0 || math.IsNaN(item.AverageCost) || math.IsInf(item.AverageCost, 0) {
			return nil, fmt.Errorf("inventory item %s has invalid average cost", item.ID.Hex())
		}
		inventoryValue += float64(item.QuantityOnHand) * item.AverageCost
		if math.IsNaN(inventoryValue) || math.IsInf(inventoryValue, 0) {
			return nil, fmt.Errorf("inventory valuation overflow at item %s", item.ID.Hex())
		}
		if item.QuantityOnHand <= item.ReorderLevel {
			lowStock++
		}
	}
	topCustomers, err := topEntities(ctx, customerCounts, func(ctx context.Context, id primitive.ObjectID) (string, error) {
		customer, err := s.customerRepo.FindByID(ctx, id)
		if err == mongo.ErrNoDocuments {
			return id.Hex(), nil
		}
		if err != nil {
			return "", fmt.Errorf("find top customer %s: %w", id.Hex(), err)
		}
		if customer.Name == "" {
			return id.Hex(), nil
		}
		return customer.Name, nil
	})
	if err != nil {
		return nil, err
	}
	topProducts, err := topEntities(ctx, productCounts, func(ctx context.Context, id primitive.ObjectID) (string, error) {
		product, err := s.productRepo.FindByID(ctx, id)
		if err == mongo.ErrNoDocuments {
			return id.Hex(), nil
		}
		if err != nil {
			return "", fmt.Errorf("find top product %s: %w", id.Hex(), err)
		}
		if product.Name == "" {
			return id.Hex(), nil
		}
		return product.Name, nil
	})
	if err != nil {
		return nil, err
	}
	return &dto.DashboardStats{TodaySales: todaySales, MonthlySales: monthlySales, Revenue: revenue, Expenses: expenses, Profit: revenue - expenses, TopCustomers: topCustomers, TopProducts: topProducts, InventoryValue: inventoryValue, LowStock: lowStock, PendingPayments: pendingPayments, OutstandingReceivables: outstandingReceivables, OutstandingPayables: outstandingPayables}, nil
}

func parseRange(filters map[string]string) (time.Time, time.Time) {
	from := time.Time{}
	to := time.Now().UTC()
	if filters != nil {
		if value := filters["from"]; value != "" {
			if parsed, err := time.Parse(time.DateOnly, value); err == nil {
				from = parsed
			}
		}
		if value := filters["to"]; value != "" {
			if parsed, err := time.Parse(time.DateOnly, value); err == nil {
				to = parsed.AddDate(0, 0, 1)
			}
		}
	}
	return from, to
}

func withinRange(value time.Time, from, to time.Time) bool {
	if !from.IsZero() && value.Before(from) {
		return false
	}
	if !to.IsZero() && !value.Before(to) {
		return false
	}
	return true
}

func topEntities(ctx context.Context, values map[primitive.ObjectID]int, findName func(context.Context, primitive.ObjectID) (string, error)) ([]string, error) {
	if len(values) == 0 {
		return []string{}, nil
	}
	pairs := make([]struct {
		id    primitive.ObjectID
		count int
	}, 0, len(values))
	for id, count := range values {
		pairs = append(pairs, struct {
			id    primitive.ObjectID
			count int
		}{id: id, count: count})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].count != pairs[j].count {
			return pairs[i].count > pairs[j].count
		}
		return pairs[i].id.Hex() < pairs[j].id.Hex()
	})
	result := make([]string, 0, len(pairs))
	for i := 0; i < len(pairs) && i < 5; i++ {
		name, err := findName(ctx, pairs[i].id)
		if err != nil {
			return nil, err
		}
		result = append(result, fmt.Sprintf("%s:%d", name, pairs[i].count))
	}
	return result, nil
}
