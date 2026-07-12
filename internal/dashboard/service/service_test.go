package service

import (
	"context"
	"testing"
	"time"

	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type stubSalesRepo struct{ docs []salesmodel.SalesDocument }

func (s stubSalesRepo) Create(context.Context, *salesmodel.SalesDocument) error { return nil }
func (s stubSalesRepo) FindByID(context.Context, primitive.ObjectID) (*salesmodel.SalesDocument, error) {
	return nil, nil
}
func (s stubSalesRepo) List(context.Context, query.Params) ([]salesmodel.SalesDocument, int64, error) {
	return s.docs, int64(len(s.docs)), nil
}
func (s stubSalesRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubSalesRepo) SoftDelete(context.Context, primitive.ObjectID) error { return nil }
func (s stubSalesRepo) FindByNumber(context.Context, string) (*salesmodel.SalesDocument, error) {
	return nil, nil
}

type stubPurchaseRepo struct{ docs []purchasesmodel.PurchaseDocument }

func (s stubPurchaseRepo) Create(context.Context, *purchasesmodel.PurchaseDocument) error { return nil }
func (s stubPurchaseRepo) FindByID(context.Context, primitive.ObjectID) (*purchasesmodel.PurchaseDocument, error) {
	return nil, nil
}
func (s stubPurchaseRepo) List(context.Context, query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return s.docs, int64(len(s.docs)), nil
}
func (s stubPurchaseRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubPurchaseRepo) SoftDelete(context.Context, primitive.ObjectID) error { return nil }

type stubInventoryRepo struct{ items []inventorymodel.InventoryItem }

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
func (s stubInventoryRepo) SoftDelete(context.Context, primitive.ObjectID) error { return nil }

func TestStatsAggregatesSalesPurchasesAndInventory(t *testing.T) {
	now := time.Now().UTC()
	svc := New(stubSalesRepo{docs: []salesmodel.SalesDocument{{
		TotalAmount:   100,
		IssueDate:     now,
		PaymentStatus: string(salesmodel.PaymentPending),
		Status:        string(salesmodel.StatusInvoiced),
	}}}, stubPurchaseRepo{docs: []purchasesmodel.PurchaseDocument{{
		TotalAmount: 40,
		IssueDate:   now,
		Status:      string(purchasesmodel.StatusApproved),
	}}}, stubInventoryRepo{items: []inventorymodel.InventoryItem{{
		QuantityOnHand: 2,
		ReorderLevel:   5,
	}}})

	stats, err := svc.Stats(context.Background(), map[string]string{})
	if err != nil {
		t.Fatalf("Stats returned error: %v", err)
	}
	if stats.TodaySales != 100 {
		t.Fatalf("expected today sales 100, got %v", stats.TodaySales)
	}
	if stats.MonthlySales != 140 {
		t.Fatalf("expected monthly sales 140, got %v", stats.MonthlySales)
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
	if stats.PendingPayments != 1 {
		t.Fatalf("expected pending payments 1, got %v", stats.PendingPayments)
	}
}
