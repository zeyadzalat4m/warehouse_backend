package service

import (
	"context"
	"errors"
	"testing"

	"github.com/manufacturing-erp/backend/internal/customers/dto"
	"github.com/manufacturing-erp/backend/internal/customers/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestCreateSetsDefaultsAndOpeningBalance(t *testing.T) {
	repo := &fakeCustomerRepository{}
	service := New(repo, nil)

	customer, err := service.Create(context.Background(), dto.CreateCustomerRequest{
		Code:           " c-001 ",
		Name:           "Acme Manufacturing",
		OpeningBalance: 125.75,
	}, AuditContext{})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	if customer.Code != "C-001" {
		t.Fatalf("expected normalized code, got %q", customer.Code)
	}
	if customer.Status != "active" {
		t.Fatalf("expected active status, got %q", customer.Status)
	}
	if customer.Currency != "USD" {
		t.Fatalf("expected USD currency, got %q", customer.Currency)
	}
	if customer.CurrentBalance != customer.OpeningBalance {
		t.Fatalf("expected current balance to equal opening balance")
	}
}

func TestCreateMapsDuplicateCodeToConflict(t *testing.T) {
	service := New(&fakeCustomerRepository{createErr: mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000}}}}, nil)

	_, err := service.Create(context.Background(), dto.CreateCustomerRequest{Code: "C-001", Name: "Acme"}, AuditContext{})

	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}

func TestAddNoteSetsActorMetadata(t *testing.T) {
	id := primitive.NewObjectID()
	actorID := primitive.NewObjectID()
	repo := &fakeCustomerRepository{customers: map[primitive.ObjectID]model.Customer{
		id: {ID: id, Code: "C-001", Name: "Acme"},
	}}
	service := New(repo, nil)

	note, err := service.AddNote(context.Background(), id, dto.AddNoteRequest{Body: "Priority customer"}, AuditContext{ActorID: actorID})
	if err != nil {
		t.Fatalf("AddNote returned error: %v", err)
	}

	if note.ID.IsZero() {
		t.Fatalf("expected note id to be set")
	}
	if note.CreatedBy != actorID {
		t.Fatalf("expected actor id %s, got %s", actorID.Hex(), note.CreatedBy.Hex())
	}
	if len(repo.customers[id].Notes) != 1 {
		t.Fatalf("expected repository note to be stored")
	}
}

type fakeCustomerRepository struct {
	customers map[primitive.ObjectID]model.Customer
	createErr error
}

func (r *fakeCustomerRepository) Create(_ context.Context, customer *model.Customer) error {
	if r.createErr != nil {
		return r.createErr
	}
	if r.customers == nil {
		r.customers = map[primitive.ObjectID]model.Customer{}
	}
	customer.ID = primitive.NewObjectID()
	r.customers[customer.ID] = *customer
	return nil
}

func (r *fakeCustomerRepository) FindByID(_ context.Context, id primitive.ObjectID) (*model.Customer, error) {
	customer, ok := r.customers[id]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	return &customer, nil
}

func (r *fakeCustomerRepository) List(context.Context, query.Params) ([]model.Customer, int64, error) {
	customers := make([]model.Customer, 0, len(r.customers))
	for _, customer := range r.customers {
		customers = append(customers, customer)
	}
	return customers, int64(len(customers)), nil
}

func (r *fakeCustomerRepository) Update(_ context.Context, id primitive.ObjectID, patch bson.M) error {
	customer := r.customers[id]
	if name, ok := patch["name"].(string); ok {
		customer.Name = name
	}
	if status, ok := patch["status"].(string); ok {
		customer.Status = status
	}
	r.customers[id] = customer
	return nil
}

func (r *fakeCustomerRepository) SoftDelete(_ context.Context, id primitive.ObjectID) error {
	delete(r.customers, id)
	return nil
}

func (r *fakeCustomerRepository) AddNote(_ context.Context, id primitive.ObjectID, note model.Note) error {
	customer := r.customers[id]
	customer.Notes = append(customer.Notes, note)
	r.customers[id] = customer
	return nil
}

func (r *fakeCustomerRepository) AddAttachment(_ context.Context, id primitive.ObjectID, attachment model.Attachment) error {
	customer := r.customers[id]
	customer.Attachments = append(customer.Attachments, attachment)
	r.customers[id] = customer
	return nil
}
