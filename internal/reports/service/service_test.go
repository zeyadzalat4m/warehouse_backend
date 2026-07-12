package service

import (
	"context"
	"testing"
	"time"

	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	"github.com/manufacturing-erp/backend/internal/reports/dto"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestSalesReportAppliesDateRangeFilters(t *testing.T) {
	base := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	salesRepo := stubSalesRepo{docs: []salesmodel.SalesDocument{{DocumentNumber: "INV-001", TotalAmount: 100, IssueDate: base.AddDate(0, 0, -1)}, {DocumentNumber: "INV-002", TotalAmount: 200, IssueDate: base}}}
	purchaseRepo := stubPurchaseRepo{}
	inventoryRepo := stubInventoryRepo{}

	svc := New(salesRepo, purchaseRepo, inventoryRepo)
	result := svc.SalesReport(context.Background(), dto.ReportFilters{From: "2026-06-10", To: "2026-06-10"})
	rows, ok := result["rows"].([]salesmodel.SalesDocument)
	if !ok {
		t.Fatalf("expected rows to be []salesmodel.SalesDocument, got %T", result["rows"])
	}
	if len(rows) != 1 || rows[0].DocumentNumber != "INV-002" {
		t.Fatalf("expected only the matching sales document, got %#v", rows)
	}
}

type stubSalesRepo struct{ docs []salesmodel.SalesDocument }

func (s stubSalesRepo) Create(context.Context, *salesmodel.SalesDocument) error { return nil }
func (s stubSalesRepo) FindByID(context.Context, primitive.ObjectID) (*salesmodel.SalesDocument, error) {
	return nil, mongo.ErrNoDocuments
}
func (s stubSalesRepo) List(context.Context, query.Params) ([]salesmodel.SalesDocument, int64, error) {
	return s.docs, int64(len(s.docs)), nil
}
func (s stubSalesRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubSalesRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }
func (s stubSalesRepo) FindByNumber(context.Context, string) (*salesmodel.SalesDocument, error) {
	return nil, mongo.ErrNoDocuments
}

var _ salesrepo.Repository = stubSalesRepo{}

type stubPurchaseRepo struct {
	docs []purchasesmodel.PurchaseDocument
}

func (s stubPurchaseRepo) Create(context.Context, *purchasesmodel.PurchaseDocument) error { return nil }
func (s stubPurchaseRepo) FindByID(context.Context, primitive.ObjectID) (*purchasesmodel.PurchaseDocument, error) {
	return nil, mongo.ErrNoDocuments
}
func (s stubPurchaseRepo) List(context.Context, query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return s.docs, int64(len(s.docs)), nil
}
func (s stubPurchaseRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubPurchaseRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }

var _ purchasesrepo.Repository = stubPurchaseRepo{}

type stubInventoryRepo struct {
	items []inventorymodel.InventoryItem
}

func (s stubInventoryRepo) Create(context.Context, *inventorymodel.InventoryItem) error { return nil }
func (s stubInventoryRepo) FindByID(context.Context, primitive.ObjectID) (*inventorymodel.InventoryItem, error) {
	return nil, mongo.ErrNoDocuments
}
func (s stubInventoryRepo) FindByProductAndWarehouse(context.Context, primitive.ObjectID, primitive.ObjectID) (*inventorymodel.InventoryItem, error) {
	return nil, mongo.ErrNoDocuments
}
func (s stubInventoryRepo) List(context.Context, query.Params) ([]inventorymodel.InventoryItem, int64, error) {
	return s.items, int64(len(s.items)), nil
}
func (s stubInventoryRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubInventoryRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }

var _ inventoryrepo.Repository = stubInventoryRepo{}
