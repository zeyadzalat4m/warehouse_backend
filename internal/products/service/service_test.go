package service

import (
	"context"
	"testing"
	"time"

	"github.com/manufacturing-erp/backend/internal/products/dto"
	"github.com/manufacturing-erp/backend/internal/products/model"
	productvalidator "github.com/manufacturing-erp/backend/internal/products/validator"
	"github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type fakeProductRepository struct {
	products  map[primitive.ObjectID]model.Product
	createErr error
	updateErr error
}

func (f *fakeProductRepository) EnsureIndexes(context.Context) error { return nil }
func (f *fakeProductRepository) Create(_ context.Context, product *model.Product) error {
	if f.createErr != nil {
		return f.createErr
	}
	if f.products == nil {
		f.products = map[primitive.ObjectID]model.Product{}
	}
	product.ID = primitive.NewObjectID()
	f.products[product.ID] = *product
	return nil
}
func (f *fakeProductRepository) FindByID(_ context.Context, id primitive.ObjectID) (*model.Product, error) {
	product, ok := f.products[id]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	return &product, nil
}
func (f *fakeProductRepository) List(_ context.Context, _ query.Params) ([]model.Product, int64, error) {
	products := make([]model.Product, 0, len(f.products))
	for _, product := range f.products {
		products = append(products, product)
	}
	return products, int64(len(products)), nil
}
func (f *fakeProductRepository) Update(_ context.Context, id primitive.ObjectID, patch bson.M) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	product, ok := f.products[id]
	if !ok {
		return mongo.ErrNoDocuments
	}
	for key, value := range patch {
		if key == "updatedAt" {
			continue
		}
		switch key {
		case "code":
			product.Code = value.(string)
		case "name":
			product.Name = value.(string)
		case "status":
			product.Status = value.(string)
		case "costPrice":
			product.CostPrice = value.(float64)
		case "sellingPrice":
			product.SellingPrice = value.(float64)
		case "trackInventory":
			product.TrackInventory = value.(bool)
		}
		f.products[id] = product
	}
	return nil
}
func (f *fakeProductRepository) AdjustCurrentStock(_ context.Context, id primitive.ObjectID, delta int64) error {
	product, ok := f.products[id]
	if !ok {
		return mongo.ErrNoDocuments
	}
	product.CurrentStock += delta
	f.products[id] = product
	return nil
}
func (f *fakeProductRepository) SoftDelete(_ context.Context, id primitive.ObjectID) error {
	product, ok := f.products[id]
	if !ok {
		return mongo.ErrNoDocuments
	}
	product.DeletedAt = &[]time.Time{time.Now().UTC()}[0]
	f.products[id] = product
	return nil
}

func TestCreateAssignsDefaultStatusAndNormalizedFields(t *testing.T) {
	repo := &fakeProductRepository{}
	svc := New(repo, nil)

	product, err := svc.Create(context.Background(), dto.CreateProductRequest{
		Code:           " sku ",
		Name:           " Widget ",
		Category:       "Tools",
		Unit:           "pcs",
		CostPrice:      10,
		SellingPrice:   15,
		ReorderLevel:   2,
		TrackInventory: true,
	}, AuditContext{})
	if err != nil {
		t.Fatalf("create returned error: %v", err)
	}
	if product.Status != productvalidator.StatusActive {
		t.Fatalf("expected default status %q, got %q", productvalidator.StatusActive, product.Status)
	}
	if product.Code != "SKU" {
		t.Fatalf("expected normalized code, got %q", product.Code)
	}
	if product.Name != "Widget" {
		t.Fatalf("expected trimmed name, got %q", product.Name)
	}
	if product.TrackInventory != true {
		t.Fatalf("expected track inventory to be enabled")
	}
}

func TestUpdateRejectsEmptyPatch(t *testing.T) {
	repo := &fakeProductRepository{}
	svc := New(repo, nil)
	created, err := svc.Create(context.Background(), dto.CreateProductRequest{Code: "P1", Name: "Widget", CostPrice: 1, SellingPrice: 2}, AuditContext{})
	if err != nil {
		t.Fatalf("setup create failed: %v", err)
	}
	err = svc.Update(context.Background(), created.ID, dto.UpdateProductRequest{}, AuditContext{})
	if err != errors.ErrInvalidRequest {
		t.Fatalf("expected invalid request error, got %v", err)
	}
}

func TestCreateRejectsInvalidNumericValuesAndStatus(t *testing.T) {
	tests := []struct {
		name string
		req  dto.CreateProductRequest
	}{
		{name: "negative cost", req: dto.CreateProductRequest{Code: "P1", Name: "Widget", CostPrice: -1, SellingPrice: 2}},
		{name: "negative selling price", req: dto.CreateProductRequest{Code: "P1", Name: "Widget", CostPrice: 1, SellingPrice: -2}},
		{name: "negative reorder level", req: dto.CreateProductRequest{Code: "P1", Name: "Widget", CostPrice: 1, SellingPrice: 2, ReorderLevel: -1}},
		{name: "invalid status", req: dto.CreateProductRequest{Code: "P1", Name: "Widget", CostPrice: 1, SellingPrice: 2, Status: "archived"}},
		{name: "blank name", req: dto.CreateProductRequest{Code: "P1", Name: "  ", CostPrice: 1, SellingPrice: 2}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := New(&fakeProductRepository{}, nil).Create(context.Background(), test.req, AuditContext{})
			if err != errors.ErrInvalidRequest {
				t.Fatalf("expected invalid request, got %v", err)
			}
		})
	}
}

func TestUpdateRejectsInvalidNumericValuesAndStatus(t *testing.T) {
	repo := &fakeProductRepository{}
	svc := New(repo, nil)
	created, err := svc.Create(context.Background(), dto.CreateProductRequest{Code: "P1", Name: "Widget", CostPrice: 1, SellingPrice: 2}, AuditContext{})
	if err != nil {
		t.Fatalf("setup create failed: %v", err)
	}

	tests := []struct {
		name string
		req  dto.UpdateProductRequest
	}{
		{name: "negative cost", req: dto.UpdateProductRequest{CostPrice: float64Pointer(-1)}},
		{name: "negative selling price", req: dto.UpdateProductRequest{SellingPrice: float64Pointer(-1)}},
		{name: "negative reorder level", req: dto.UpdateProductRequest{ReorderLevel: int64Pointer(-1)}},
		{name: "invalid status", req: dto.UpdateProductRequest{Status: "archived"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := svc.Update(context.Background(), created.ID, test.req, AuditContext{})
			if err != errors.ErrInvalidRequest {
				t.Fatalf("expected invalid request, got %v", err)
			}
		})
	}
}

func float64Pointer(value float64) *float64 { return &value }

func int64Pointer(value int64) *int64 { return &value }
