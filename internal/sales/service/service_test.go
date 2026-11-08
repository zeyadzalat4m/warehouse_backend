package service

import (
	"context"
	stderrors "errors"
	"strings"
	"testing"

	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	"github.com/manufacturing-erp/backend/internal/sales/dto"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type inventoryRepositoryStub struct {
	inventoryrepo.Repository
	item *inventorymodel.InventoryItem
	err  error
}

func (r inventoryRepositoryStub) FindByProductAndWarehouse(context.Context, primitive.ObjectID, primitive.ObjectID) (*inventorymodel.InventoryItem, error) {
	return r.item, r.err
}

func TestCreateReportsInsufficientInventory(t *testing.T) {
	productID := primitive.NewObjectID()
	warehouseID := primitive.NewObjectID()
	service := New(nil, inventoryRepositoryStub{
		item: &inventorymodel.InventoryItem{QuantityOnHand: 2, AvailableQuantity: 2},
	}, nil, nil)

	_, err := service.Create(context.Background(), dto.CreateSalesDocumentRequest{
		DocType: "invoice",
		Items: []dto.SalesItemRequest{{
			ProductID: productID, WarehouseID: warehouseID, Quantity: 4, UnitPrice: 10,
		}},
	}, AuditContext{})

	if !stderrors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("expected invalid request, got %v", err)
	}
	for _, expected := range []string{"insufficient inventory", productID.Hex(), warehouseID.Hex(), "requested 4, available 2"} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("expected error %q to contain %q", err, expected)
		}
	}
}

func TestCreateReportsMissingInventory(t *testing.T) {
	productID := primitive.NewObjectID()
	warehouseID := primitive.NewObjectID()
	service := New(nil, inventoryRepositoryStub{err: mongo.ErrNoDocuments}, nil, nil)

	_, err := service.Create(context.Background(), dto.CreateSalesDocumentRequest{
		DocType: "invoice",
		Items: []dto.SalesItemRequest{{
			ProductID: productID, WarehouseID: warehouseID, Quantity: 1, UnitPrice: 10,
		}},
	}, AuditContext{})

	if !stderrors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("expected invalid request, got %v", err)
	}
	for _, expected := range []string{"no inventory found", productID.Hex(), warehouseID.Hex()} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("expected error %q to contain %q", err, expected)
		}
	}
}

func TestValidateApprovalInventoryReportsInsufficientStock(t *testing.T) {
	productID := primitive.NewObjectID()
	warehouseID := primitive.NewObjectID()
	service := New(nil, inventoryRepositoryStub{
		item: &inventorymodel.InventoryItem{QuantityOnHand: 3, AvailableQuantity: 3},
	}, nil, nil)

	err := service.ValidateApprovalInventory(context.Background(), &salesmodel.SalesDocument{
		DocType: "invoice",
		Items: []salesmodel.SalesItem{{
			ProductID: productID, WarehouseID: warehouseID, Quantity: 10,
		}},
	})

	if !stderrors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("expected invalid request, got %v", err)
	}
	for _, expected := range []string{"insufficient inventory", productID.Hex(), warehouseID.Hex(), "requested 10, available 3"} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("expected error %q to contain %q", err, expected)
		}
	}
}

var _ inventoryrepo.Repository = inventoryRepositoryStub{}
