package service

import (
	"context"
	"errors"
	"testing"

	inventorydto "github.com/manufacturing-erp/backend/internal/inventory/dto"
	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	productsmodel "github.com/manufacturing-erp/backend/internal/products/model"
	productsrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	warehousesmodel "github.com/manufacturing-erp/backend/internal/warehouses/model"
	warehousesrepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type inventoryServiceRepository struct {
	inventoryrepo.Repository
	created int
}

func (r *inventoryServiceRepository) Create(_ context.Context, _ *inventorymodel.InventoryItem) error {
	r.created++
	return nil
}

type productReferenceRepository struct {
	productsrepo.Repository
	product *productsmodel.Product
	err     error
}

func (r productReferenceRepository) FindByID(context.Context, primitive.ObjectID) (*productsmodel.Product, error) {
	return r.product, r.err
}

type warehouseReferenceRepository struct {
	warehousesrepo.Repository
	warehouse *warehousesmodel.Warehouse
	err       error
}

func (r warehouseReferenceRepository) FindByID(context.Context, primitive.ObjectID) (*warehousesmodel.Warehouse, error) {
	return r.warehouse, r.err
}

func TestCreateRequiresActiveProductAndWarehouse(t *testing.T) {
	productID, warehouseID := primitive.NewObjectID(), primitive.NewObjectID()
	tests := []struct {
		name          string
		product       *productsmodel.Product
		productErr    error
		warehouse     *warehousesmodel.Warehouse
		warehouseErr  error
		expectedError error
	}{
		{
			name:          "missing product",
			productErr:    mongo.ErrNoDocuments,
			warehouse:     &warehousesmodel.Warehouse{Status: "active"},
			expectedError: apperrors.ErrNotFound,
		},
		{
			name:          "inactive product",
			product:       &productsmodel.Product{Status: "inactive"},
			warehouse:     &warehousesmodel.Warehouse{Status: "active"},
			expectedError: apperrors.ErrInvalidRequest,
		},
		{
			name:          "missing warehouse",
			product:       &productsmodel.Product{Status: "active"},
			warehouseErr:  mongo.ErrNoDocuments,
			expectedError: apperrors.ErrNotFound,
		},
		{
			name:          "inactive warehouse",
			product:       &productsmodel.Product{Status: "active"},
			warehouse:     &warehousesmodel.Warehouse{Status: "inactive"},
			expectedError: apperrors.ErrInvalidRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &inventoryServiceRepository{}
			svc := New(
				repo,
				nil,
				productReferenceRepository{product: test.product, err: test.productErr},
				warehouseReferenceRepository{warehouse: test.warehouse, err: test.warehouseErr},
			)

			err := svc.validateActiveReferences(context.Background(), productID, warehouseID)
			if !errors.Is(err, test.expectedError) {
				t.Fatalf("expected %v, got %v", test.expectedError, err)
			}
			if repo.created != 0 {
				t.Fatalf("invalid reference created %d inventory records", repo.created)
			}
		})
	}
}

func TestCreateRejectsInvalidQuantitiesAndStatus(t *testing.T) {
	productID, warehouseID := primitive.NewObjectID(), primitive.NewObjectID()
	tests := []struct {
		name string
		req  inventorydto.CreateInventoryRequest
	}{
		{name: "missing product", req: inventorydto.CreateInventoryRequest{WarehouseID: warehouseID, QuantityOnHand: 1}},
		{name: "missing warehouse", req: inventorydto.CreateInventoryRequest{ProductID: productID, QuantityOnHand: 1}},
		{name: "negative quantity", req: inventorydto.CreateInventoryRequest{ProductID: productID, WarehouseID: warehouseID, QuantityOnHand: -1}},
		{name: "negative reorder level", req: inventorydto.CreateInventoryRequest{ProductID: productID, WarehouseID: warehouseID, QuantityOnHand: 1, ReorderLevel: -1}},
		{name: "invalid status", req: inventorydto.CreateInventoryRequest{ProductID: productID, WarehouseID: warehouseID, QuantityOnHand: 1, Status: "archived"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &inventoryServiceRepository{}
			svc := New(
				repo,
				nil,
				productReferenceRepository{product: &productsmodel.Product{Status: "active"}},
				warehouseReferenceRepository{warehouse: &warehousesmodel.Warehouse{Status: "active"}},
			)

			_, err := svc.Create(context.Background(), test.req, AuditContext{})
			if !errors.Is(err, apperrors.ErrInvalidRequest) {
				t.Fatalf("expected invalid request, got %v", err)
			}
			if repo.created != 0 {
				t.Fatalf("invalid request created %d inventory records", repo.created)
			}
		})
	}
}
