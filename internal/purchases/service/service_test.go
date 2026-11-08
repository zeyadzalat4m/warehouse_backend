package service

import (
	"context"
	"testing"

	"github.com/manufacturing-erp/backend/internal/purchases/dto"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type purchaseTestRepository struct {
	created int
}

func (r *purchaseTestRepository) Create(_ context.Context, _ *purchasesmodel.PurchaseDocument) error {
	r.created++
	return nil
}

func (*purchaseTestRepository) FindByID(context.Context, primitive.ObjectID) (*purchasesmodel.PurchaseDocument, error) {
	return nil, mongo.ErrNoDocuments
}

func (*purchaseTestRepository) List(context.Context, query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return nil, 0, nil
}

func (*purchaseTestRepository) Update(context.Context, primitive.ObjectID, bson.M) error { return nil }
func (*purchaseTestRepository) SoftDelete(context.Context, primitive.ObjectID) error     { return nil }

func TestCreateAcceptsZeroUnitCostAndRejectsMissingCost(t *testing.T) {
	repo := &purchaseTestRepository{}
	svc := New(repo, nil, nil, nil)
	supplierID := primitive.NewObjectID()
	warehouseID := primitive.NewObjectID()
	productID := primitive.NewObjectID()
	zero := 0.0
	request := dto.CreatePurchaseDocumentRequest{
		DocType:     string(purchasesmodel.DocumentTypeOrder),
		SupplierID:  supplierID,
		WarehouseID: warehouseID,
		Items: []dto.PurchaseItemRequest{{
			ProductID: productID, WarehouseID: warehouseID, Quantity: 1, UnitCost: &zero,
		}},
	}

	document, err := svc.Create(context.Background(), request, AuditContext{})
	if err != nil {
		t.Fatalf("create purchase with zero unit cost: %v", err)
	}
	if document.TotalAmount != 0 || repo.created != 1 {
		t.Fatalf("created document total = %v and create calls = %d, want 0 and 1", document.TotalAmount, repo.created)
	}

	request.Items[0].UnitCost = nil
	if _, err := svc.Create(context.Background(), request, AuditContext{}); err == nil {
		t.Fatal("expected missing unit cost to be rejected")
	}
	if repo.created != 1 {
		t.Fatalf("missing unit cost was persisted; create calls = %d", repo.created)
	}
}

func TestValidPurchaseDocumentType(t *testing.T) {
	for _, docType := range []string{"request", "order", "receipt", "invoice", "return"} {
		if !validPurchaseDocumentType(docType) {
			t.Errorf("validPurchaseDocumentType(%q) = false", docType)
		}
	}
	for _, docType := range []string{"", "quotation", "invalid"} {
		if validPurchaseDocumentType(docType) {
			t.Errorf("validPurchaseDocumentType(%q) = true", docType)
		}
	}
}
