package service

import (
	"context"
	"errors"
	"testing"

	"github.com/manufacturing-erp/backend/internal/suppliers/dto"
	"github.com/manufacturing-erp/backend/internal/suppliers/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestCreateSetsDefaultsAndOutstandingBalance(t *testing.T) {
	repo := &fakeSupplierRepository{}
	service := New(repo, nil)

	supplier, err := service.Create(context.Background(), dto.CreateSupplierRequest{
		Code:           " s-001 ",
		Name:           "Steel Source",
		OpeningBalance: 800,
	}, AuditContext{})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if supplier.Code != "S-001" {
		t.Fatalf("expected normalized code, got %q", supplier.Code)
	}
	if supplier.Status != "active" {
		t.Fatalf("expected active status, got %q", supplier.Status)
	}
	if supplier.Currency != "USD" {
		t.Fatalf("expected USD currency, got %q", supplier.Currency)
	}
	if supplier.OutstandingBalance != supplier.OpeningBalance {
		t.Fatalf("expected outstanding balance to equal opening balance")
	}
}

func TestCreateMapsDuplicateCodeToConflict(t *testing.T) {
	service := New(&fakeSupplierRepository{createErr: mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000}}}}, nil)

	_, err := service.Create(context.Background(), dto.CreateSupplierRequest{Code: "S-001", Name: "Steel Source"}, AuditContext{})

	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestUpdateChangesOpeningBalanceIncludingZero(t *testing.T) {
	id := primitive.NewObjectID()
	repo := &fakeSupplierRepository{suppliers: map[primitive.ObjectID]model.Supplier{
		id: {ID: id, Code: "S-001", Name: "Steel Source", OpeningBalance: 800},
	}}
	service := New(repo, nil)
	openingBalance := 0.0

	if err := service.Update(context.Background(), id, dto.UpdateSupplierRequest{
		OpeningBalance: &openingBalance,
	}, AuditContext{}); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	if got := repo.suppliers[id].OpeningBalance; got != 0 {
		t.Fatalf("expected opening balance to be updated to zero, got %v", got)
	}
}

func TestAddNoteSetsActorMetadata(t *testing.T) {
	id := primitive.NewObjectID()
	actorID := primitive.NewObjectID()
	repo := &fakeSupplierRepository{suppliers: map[primitive.ObjectID]model.Supplier{
		id: {ID: id, Code: "S-001", Name: "Steel Source"},
	}}
	service := New(repo, nil)

	note, err := service.AddNote(context.Background(), id, dto.AddNoteRequest{Body: "Preferred raw material supplier"}, AuditContext{ActorID: actorID})
	if err != nil {
		t.Fatalf("AddNote returned error: %v", err)
	}

	if note.ID.IsZero() {
		t.Fatalf("expected note id to be set")
	}
	if note.CreatedBy != actorID {
		t.Fatalf("expected actor id %s, got %s", actorID.Hex(), note.CreatedBy.Hex())
	}
	if len(repo.suppliers[id].Notes) != 1 {
		t.Fatalf("expected repository note to be stored")
	}
}

type fakeSupplierRepository struct {
	suppliers map[primitive.ObjectID]model.Supplier
	createErr error
}

func (r *fakeSupplierRepository) Create(_ context.Context, supplier *model.Supplier) error {
	if r.createErr != nil {
		return r.createErr
	}
	if r.suppliers == nil {
		r.suppliers = map[primitive.ObjectID]model.Supplier{}
	}
	supplier.ID = primitive.NewObjectID()
	r.suppliers[supplier.ID] = *supplier
	return nil
}

func (r *fakeSupplierRepository) FindByID(_ context.Context, id primitive.ObjectID) (*model.Supplier, error) {
	supplier, ok := r.suppliers[id]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	return &supplier, nil
}

func (r *fakeSupplierRepository) List(context.Context, query.Params) ([]model.Supplier, int64, error) {
	suppliers := make([]model.Supplier, 0, len(r.suppliers))
	for _, supplier := range r.suppliers {
		suppliers = append(suppliers, supplier)
	}
	return suppliers, int64(len(suppliers)), nil
}

func (r *fakeSupplierRepository) Update(_ context.Context, id primitive.ObjectID, patch bson.M) error {
	supplier := r.suppliers[id]
	if name, ok := patch["name"].(string); ok {
		supplier.Name = name
	}
	if status, ok := patch["status"].(string); ok {
		supplier.Status = status
	}
	if openingBalance, ok := patch["openingBalance"].(float64); ok {
		supplier.OpeningBalance = openingBalance
	}
	r.suppliers[id] = supplier
	return nil
}

func (r *fakeSupplierRepository) SoftDelete(_ context.Context, id primitive.ObjectID) error {
	delete(r.suppliers, id)
	return nil
}

func (r *fakeSupplierRepository) AddNote(_ context.Context, id primitive.ObjectID, note model.Note) error {
	supplier := r.suppliers[id]
	supplier.Notes = append(supplier.Notes, note)
	r.suppliers[id] = supplier
	return nil
}

func (r *fakeSupplierRepository) AddAttachment(_ context.Context, id primitive.ObjectID, attachment model.Attachment) error {
	supplier := r.suppliers[id]
	supplier.Attachments = append(supplier.Attachments, attachment)
	r.suppliers[id] = supplier
	return nil
}
