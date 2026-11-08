package service

import (
	"context"
	"errors"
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
	result, err := svc.SalesReport(context.Background(), dto.ReportFilters{From: "2026-06-10", To: "2026-06-10"})
	if err != nil {
		t.Fatalf("sales report returned error: %v", err)
	}
	rows, ok := result["rows"].([]salesmodel.SalesDocument)
	if !ok {
		t.Fatalf("expected rows to be []salesmodel.SalesDocument, got %T", result["rows"])
	}
	if len(rows) != 1 || rows[0].DocumentNumber != "INV-002" {
		t.Fatalf("expected only the matching sales document, got %#v", rows)
	}
}

func TestSalesReportIncludesLastMillisecondOfToDate(t *testing.T) {
	endOfDay := time.Date(2026, 6, 10, 23, 59, 59, 999999000, time.UTC)
	nextDay := time.Date(2026, 6, 11, 0, 0, 0, 0, time.UTC)
	svc := New(stubSalesRepo{docs: []salesmodel.SalesDocument{
		{DocumentNumber: "LAST-MILLISECOND", IssueDate: endOfDay},
		{DocumentNumber: "NEXT-DAY", IssueDate: nextDay},
	}}, stubPurchaseRepo{}, stubInventoryRepo{})

	result, err := svc.SalesReport(context.Background(), dto.ReportFilters{From: "2026-06-10", To: "2026-06-10"})
	if err != nil {
		t.Fatalf("sales report returned error: %v", err)
	}
	rows := result["rows"].([]salesmodel.SalesDocument)
	if len(rows) != 1 || rows[0].DocumentNumber != "LAST-MILLISECOND" {
		t.Fatalf("sales report date boundary rows = %#v, want only the last millisecond of the requested day", rows)
	}
}

func TestSalesReportPropagatesRepositoryErrors(t *testing.T) {
	expected := errors.New("sales store unavailable")
	svc := New(stubSalesRepo{err: expected}, stubPurchaseRepo{}, stubInventoryRepo{})

	_, err := svc.SalesReport(context.Background(), dto.ReportFilters{})
	if !errors.Is(err, expected) {
		t.Fatalf("expected repository error to propagate, got %v", err)
	}
}

func TestProfitReportPropagatesPurchaseRepositoryErrors(t *testing.T) {
	expected := errors.New("purchase store unavailable")
	svc := New(stubSalesRepo{}, stubPurchaseRepo{err: expected}, stubInventoryRepo{})

	_, err := svc.ProfitReport(context.Background(), dto.ReportFilters{})
	if !errors.Is(err, expected) {
		t.Fatalf("expected repository error to propagate, got %v", err)
	}
}

type stubSalesRepo struct {
	docs []salesmodel.SalesDocument
	err  error
}

func (s stubSalesRepo) Create(context.Context, *salesmodel.SalesDocument) error { return nil }
func (s stubSalesRepo) FindByID(context.Context, primitive.ObjectID) (*salesmodel.SalesDocument, error) {
	return nil, mongo.ErrNoDocuments
}
func (s stubSalesRepo) List(context.Context, query.Params) ([]salesmodel.SalesDocument, int64, error) {
	return s.docs, int64(len(s.docs)), s.err
}
func (s stubSalesRepo) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (s stubSalesRepo) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }
func (s stubSalesRepo) FindByNumber(context.Context, string) (*salesmodel.SalesDocument, error) {
	return nil, mongo.ErrNoDocuments
}

var _ salesrepo.Repository = stubSalesRepo{}

type stubPurchaseRepo struct {
	docs []purchasesmodel.PurchaseDocument
	err  error
}

func (s stubPurchaseRepo) Create(context.Context, *purchasesmodel.PurchaseDocument) error { return nil }
func (s stubPurchaseRepo) FindByID(context.Context, primitive.ObjectID) (*purchasesmodel.PurchaseDocument, error) {
	return nil, mongo.ErrNoDocuments
}
func (s stubPurchaseRepo) List(context.Context, query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return s.docs, int64(len(s.docs)), s.err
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
