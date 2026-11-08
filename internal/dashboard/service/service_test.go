package service

import (
	"context"
	"testing"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	customermodel "github.com/manufacturing-erp/backend/internal/customers/model"
	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	productmodel "github.com/manufacturing-erp/backend/internal/products/model"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type stubCustomerRepo struct {
	customers map[primitive.ObjectID]*customermodel.Customer
}

func (s stubCustomerRepo) FindByID(_ context.Context, id primitive.ObjectID) (*customermodel.Customer, error) {
	if customer := s.customers[id]; customer != nil {
		return customer, nil
	}
	return nil, mongo.ErrNoDocuments
}

type stubProductRepo struct {
	products map[primitive.ObjectID]*productmodel.Product
}

func (s stubProductRepo) FindByID(_ context.Context, id primitive.ObjectID) (*productmodel.Product, error) {
	if product := s.products[id]; product != nil {
		return product, nil
	}
	return nil, mongo.ErrNoDocuments
}

type stubSalesRepo struct{ docs []salesmodel.SalesDocument }

func (s stubSalesRepo) Create(context.Context, *salesmodel.SalesDocument) error { return nil }
func (s stubSalesRepo) FindByID(context.Context, primitive.ObjectID) (*salesmodel.SalesDocument, error) {
	return nil, nil
}
func (s stubSalesRepo) List(context.Context, query.Params) ([]salesmodel.SalesDocument, int64, error) {
	return s.docs, int64(len(s.docs)), nil
}
func (s stubSalesRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubSalesRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }
func (s stubSalesRepo) FindByNumber(context.Context, string) (*salesmodel.SalesDocument, error) {
	return nil, nil
}

type stubPurchaseRepo struct {
	docs []purchasesmodel.PurchaseDocument
}

func (s stubPurchaseRepo) Create(context.Context, *purchasesmodel.PurchaseDocument) error { return nil }
func (s stubPurchaseRepo) FindByID(context.Context, primitive.ObjectID) (*purchasesmodel.PurchaseDocument, error) {
	return nil, nil
}
func (s stubPurchaseRepo) List(context.Context, query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return s.docs, int64(len(s.docs)), nil
}
func (s stubPurchaseRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubPurchaseRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }

type stubInventoryRepo struct {
	items []inventorymodel.InventoryItem
}

func (s stubInventoryRepo) Create(context.Context, *inventorymodel.InventoryItem) error { return nil }
func (s stubInventoryRepo) FindByID(context.Context, primitive.ObjectID) (*inventorymodel.InventoryItem, error) {
	return nil, nil
}
func (s stubInventoryRepo) FindByProductAndWarehouse(context.Context, primitive.ObjectID, primitive.ObjectID) (*inventorymodel.InventoryItem, error) {
	return nil, nil
}
func (s stubInventoryRepo) List(context.Context, query.Params) ([]inventorymodel.InventoryItem, int64, error) {
	return s.items, int64(len(s.items)), nil
}
func (s stubInventoryRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubInventoryRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }

type stubFinancialRepo struct {
	accounts     []accountsmodel.Account
	entries      []accountsmodel.JournalEntry
	applications map[accountsmodel.PaymentDirection]map[primitive.ObjectID]float64
}

func (s stubFinancialRepo) ListAccounts(context.Context, query.Params) ([]accountsmodel.Account, int64, error) {
	return s.accounts, int64(len(s.accounts)), nil
}
func (s stubFinancialRepo) ListJournalEntries(context.Context, query.Params) ([]accountsmodel.JournalEntry, int64, error) {
	return s.entries, int64(len(s.entries)), nil
}
func (s stubFinancialRepo) AllocatedAmountsByDirection(_ context.Context, direction accountsmodel.PaymentDirection) (map[primitive.ObjectID]float64, error) {
	return s.applications[direction], nil
}

func TestStatsAggregatesSalesPurchasesAndInventory(t *testing.T) {
	now := time.Now().UTC().Add(-time.Second)
	revenueID, expenseID := primitive.NewObjectID(), primitive.NewObjectID()
	svc := New(stubSalesRepo{docs: []salesmodel.SalesDocument{{
		TotalAmount:   100,
		IssueDate:     now,
		PaymentStatus: string(salesmodel.PaymentPending),
		Status:        string(salesmodel.StatusInvoiced),
	}}}, stubPurchaseRepo{docs: []purchasesmodel.PurchaseDocument{{
		TotalAmount: 40,
		IssueDate:   now,
		Status:      string(purchasesmodel.StatusReceived),
	}}}, stubInventoryRepo{items: []inventorymodel.InventoryItem{{
		QuantityOnHand: 2,
		ReorderLevel:   5,
	}}}, stubFinancialRepo{
		accounts: []accountsmodel.Account{
			{ID: revenueID, AccountType: "income"},
			{ID: expenseID, AccountType: "expense"},
		},
		entries: []accountsmodel.JournalEntry{{Status: "posted", EntryDate: now, Lines: []accountsmodel.JournalEntryLine{
			{AccountID: revenueID, Credit: 100},
			{AccountID: expenseID, Debit: 40},
		}}},
	}, stubCustomerRepo{}, stubProductRepo{})

	stats, err := svc.Stats(context.Background(), map[string]string{})
	if err != nil {
		t.Fatalf("Stats returned error: %v", err)
	}
	if stats.TodaySales != 100 {
		t.Fatalf("expected today sales 100, got %v", stats.TodaySales)
	}
	if stats.MonthlySales != 100 {
		t.Fatalf("expected monthly sales to exclude purchase totals, got %v", stats.MonthlySales)
	}
	if stats.Revenue != 100 {
		t.Fatalf("expected revenue 100, got %v", stats.Revenue)
	}
	if stats.Expenses != 40 {
		t.Fatalf("expected expenses 40, got %v", stats.Expenses)
	}
	if stats.Profit != 60 {
		t.Fatalf("expected profit 60, got %v", stats.Profit)
	}
	if stats.LowStock != 1 {
		t.Fatalf("expected low stock 1, got %v", stats.LowStock)
	}
	if stats.InventoryValue != 0 {
		t.Fatalf("zero average cost must contribute zero inventory value, got %v", stats.InventoryValue)
	}
	if stats.PendingPayments != 1 {
		t.Fatalf("expected pending payments 1, got %v", stats.PendingPayments)
	}
}

func TestStatsRejectsNegativeInventoryAverageCost(t *testing.T) {
	svc := New(stubSalesRepo{}, stubPurchaseRepo{}, stubInventoryRepo{items: []inventorymodel.InventoryItem{{
		ID: primitive.NewObjectID(), QuantityOnHand: 2, AverageCost: -1,
	}}}, stubFinancialRepo{}, stubCustomerRepo{}, stubProductRepo{})

	if _, err := svc.Stats(context.Background(), nil); err == nil {
		t.Fatal("negative average cost must fail dashboard valuation")
	}
}

func TestStatsExcludesPaidSalesDocumentsFromReceivablesAndPendingPayments(t *testing.T) {
	saleID := primitive.NewObjectID()
	svc := New(stubSalesRepo{docs: []salesmodel.SalesDocument{{
		ID:            saleID,
		TotalAmount:   100,
		IssueDate:     time.Now().UTC().Add(-time.Second),
		Status:        string(salesmodel.StatusInvoiced),
		PaymentStatus: string(salesmodel.PaymentPaid),
	}}}, stubPurchaseRepo{}, stubInventoryRepo{}, stubFinancialRepo{
		applications: map[accountsmodel.PaymentDirection]map[primitive.ObjectID]float64{
			accountsmodel.PaymentDirectionIncoming: {saleID: 100},
		},
	}, stubCustomerRepo{}, stubProductRepo{})

	stats, err := svc.Stats(context.Background(), nil)
	if err != nil {
		t.Fatalf("Stats returned error: %v", err)
	}
	if stats.PendingPayments != 0 {
		t.Fatalf("paid sales document must not count as a pending payment, got %d", stats.PendingPayments)
	}
	if stats.OutstandingReceivables != 0 {
		t.Fatalf("paid sales document must not contribute to receivables, got %v", stats.OutstandingReceivables)
	}
}

func TestStatsReturnsTopCustomerAndProductNames(t *testing.T) {
	customerID, productID := primitive.NewObjectID(), primitive.NewObjectID()
	svc := New(stubSalesRepo{docs: []salesmodel.SalesDocument{
		{
			CustomerID: customerID,
			IssueDate:  time.Now().UTC().Add(-time.Second),
			Status:     string(salesmodel.StatusInvoiced),
			Items:      []salesmodel.SalesItem{{ProductID: productID, Quantity: 3}},
		},
		{
			CustomerID: customerID,
			IssueDate:  time.Now().UTC().Add(-time.Second),
			Status:     string(salesmodel.StatusInvoiced),
			Items:      []salesmodel.SalesItem{{ProductID: productID, Quantity: 2}},
		},
	}}, stubPurchaseRepo{}, stubInventoryRepo{}, stubFinancialRepo{},
		stubCustomerRepo{customers: map[primitive.ObjectID]*customermodel.Customer{
			customerID: {Name: "Acme Corporation"},
		}},
		stubProductRepo{products: map[primitive.ObjectID]*productmodel.Product{
			productID: {Name: "Industrial Pump"},
		}})

	stats, err := svc.Stats(context.Background(), nil)
	if err != nil {
		t.Fatalf("Stats returned error: %v", err)
	}
	if len(stats.TopCustomers) != 1 || stats.TopCustomers[0] != "Acme Corporation:2" {
		t.Fatalf("top customers = %v, want [Acme Corporation:2]", stats.TopCustomers)
	}
	if len(stats.TopProducts) != 1 || stats.TopProducts[0] != "Industrial Pump:5" {
		t.Fatalf("top products = %v, want [Industrial Pump:5]", stats.TopProducts)
	}
}
