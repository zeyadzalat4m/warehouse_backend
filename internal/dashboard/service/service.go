package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/manufacturing-erp/backend/internal/dashboard/dto"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
)

type Service struct {
	salesRepo     salesrepo.Repository
	purchaseRepo  purchasesrepo.Repository
	inventoryRepo inventoryrepo.Repository
}

func New(salesRepo salesrepo.Repository, purchaseRepo purchasesrepo.Repository, inventoryRepo inventoryrepo.Repository) *Service {
	return &Service{salesRepo: salesRepo, purchaseRepo: purchaseRepo, inventoryRepo: inventoryRepo}
}

func (s *Service) Stats(ctx context.Context, filters map[string]string) (*dto.DashboardStats, error) {
	now := time.Now().UTC()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	from, to := parseRange(filters)

	sales, _, err := s.salesRepo.List(ctx, query.Params{Filters: filters})
	if err != nil {
		return nil, err
	}
	purchases, _, err := s.purchaseRepo.List(ctx, query.Params{Filters: filters})
	if err != nil {
		return nil, err
	}
	inventoryItems, _, err := s.inventoryRepo.List(ctx, query.Params{Filters: filters})
	if err != nil {
		return nil, err
	}

	var todaySales, monthlySales, revenue, expenses float64
	pendingPayments := int64(0)
	outstandingReceivables := float64(0)
	outstandingPayables := float64(0)
	lowStock := int64(0)
	inventoryValue := float64(0)
	customerCounts := map[string]int{}
	productCounts := map[string]int{}
	for _, doc := range sales {
		if !withinRange(doc.IssueDate, from, to) {
			continue
		}
		if doc.IssueDate.After(startOfDay) || doc.IssueDate.Equal(startOfDay) {
			todaySales += doc.TotalAmount
		}
		if doc.IssueDate.After(startOfMonth) || doc.IssueDate.Equal(startOfMonth) {
			monthlySales += doc.TotalAmount
		}
		revenue += doc.TotalAmount
		customerCounts[doc.CustomerID.Hex()]++
		for _, item := range doc.Items {
			productCounts[item.ProductID.Hex()] += int(item.Quantity)
		}
		if doc.PaymentStatus == "pending" || doc.PaymentStatus == "partial" || doc.PaymentStatus == "overdue" {
			pendingPayments++
			outstandingReceivables += doc.TotalAmount
		}
	}
	for _, doc := range purchases {
		if !withinRange(doc.IssueDate, from, to) {
			continue
		}
		monthlySales += doc.TotalAmount
		expenses += doc.TotalAmount
		if doc.PaymentStatus == "pending" || doc.PaymentStatus == "partial" {
			outstandingPayables += doc.TotalAmount
		}
	}
	for _, item := range inventoryItems {
		cost := item.AverageCost
		if cost <= 0 {
			cost = 1
		}
		inventoryValue += float64(item.QuantityOnHand) * cost
		if item.QuantityOnHand <= item.ReorderLevel {
			lowStock++
		}
	}
	return &dto.DashboardStats{TodaySales: todaySales, MonthlySales: monthlySales, Revenue: revenue, Expenses: expenses, Profit: revenue - expenses, TopCustomers: topKeys(customerCounts), TopProducts: topKeys(productCounts), InventoryValue: inventoryValue, LowStock: lowStock, PendingPayments: pendingPayments, OutstandingReceivables: outstandingReceivables, OutstandingPayables: outstandingPayables}, nil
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
				to = parsed.Add(24*time.Hour - time.Second)
			}
		}
	}
	return from, to
}

func withinRange(value time.Time, from, to time.Time) bool {
	if !from.IsZero() && value.Before(from) {
		return false
	}
	if !to.IsZero() && value.After(to) {
		return false
	}
	return true
}

func topKeys(values map[string]int) []string {
	if len(values) == 0 {
		return []string{}
	}
	pairs := make([]struct {
		key   string
		count int
	}, 0, len(values))
	for key, count := range values {
		pairs = append(pairs, struct {
			key   string
			count int
		}{key: key, count: count})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].count > pairs[j].count })
	result := make([]string, 0, len(pairs))
	for i := 0; i < len(pairs) && i < 5; i++ {
		result = append(result, fmt.Sprintf("%s:%d", pairs[i].key, pairs[i].count))
	}
	return result
}
