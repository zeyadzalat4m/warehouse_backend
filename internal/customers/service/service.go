package service

import (
	"context"
	"strings"
	"time"

	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	"github.com/manufacturing-erp/backend/internal/customers/dto"
	"github.com/manufacturing-erp/backend/internal/customers/model"
	"github.com/manufacturing-erp/backend/internal/customers/repository"
	customervalidator "github.com/manufacturing-erp/backend/internal/customers/validator"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuditContext struct {
	ActorID   primitive.ObjectID
	IP        string
	UserAgent string
}

type Service struct {
	repo  repository.Repository
	audit *auditsvc.Service
}

func New(repo repository.Repository, audit *auditsvc.Service) *Service {
	return &Service{repo: repo, audit: audit}
}

func (s *Service) Create(ctx context.Context, req dto.CreateCustomerRequest, auditCtx AuditContext) (*model.Customer, error) {
	status := req.Status
	if status == "" {
		status = customervalidator.StatusActive
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "USD"
	}
	customer := &model.Customer{
		Code:            strings.ToUpper(strings.TrimSpace(req.Code)),
		Name:            strings.TrimSpace(req.Name),
		Category:        strings.TrimSpace(req.Category),
		TaxNumber:       strings.TrimSpace(req.TaxNumber),
		Email:           strings.ToLower(strings.TrimSpace(req.Email)),
		Phone:           strings.TrimSpace(req.Phone),
		Website:         strings.TrimSpace(req.Website),
		BillingAddress:  req.BillingAddress,
		ShippingAddress: req.ShippingAddress,
		Contacts:        req.Contacts,
		CreditLimit:     req.CreditLimit,
		OpeningBalance:  req.OpeningBalance,
		CurrentBalance:  req.OpeningBalance,
		Currency:        currency,
		PaymentTerms:    strings.TrimSpace(req.PaymentTerms),
		Status:          status,
		Notes:           []model.Note{},
		Attachments:     []model.Attachment{},
	}
	if err := s.repo.Create(ctx, customer); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Customer.Create", customer.ID.Hex(), nil, bson.M{"code": customer.Code, "name": customer.Name})
	return customer, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Customer, error) {
	customer, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return customer, err
}

func (s *Service) ListTransactions(ctx context.Context, id primitive.ObjectID) ([]model.Transaction, error) {
	if _, err := s.FindByID(ctx, id); err != nil {
		return nil, err
	}
	reader, ok := s.repo.(interface {
		ListTransactions(context.Context, primitive.ObjectID) ([]model.Transaction, error)
	})
	if !ok {
		return nil, apperrors.ErrInvalidRequest
	}
	return reader.ListTransactions(ctx, id)
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]model.Customer, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateCustomerRequest, auditCtx AuditContext) error {
	oldCustomer, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.Name != "" {
		patch["name"] = strings.TrimSpace(req.Name)
	}
	if req.Category != "" {
		patch["category"] = strings.TrimSpace(req.Category)
	}
	if req.TaxNumber != "" {
		patch["taxNumber"] = strings.TrimSpace(req.TaxNumber)
	}
	if req.Email != "" {
		patch["email"] = strings.ToLower(strings.TrimSpace(req.Email))
	}
	if req.Phone != "" {
		patch["phone"] = strings.TrimSpace(req.Phone)
	}
	if req.Website != "" {
		patch["website"] = strings.TrimSpace(req.Website)
	}
	if req.BillingAddress != nil {
		patch["billingAddress"] = *req.BillingAddress
	}
	if req.ShippingAddress != nil {
		patch["shippingAddress"] = *req.ShippingAddress
	}
	if req.Contacts != nil {
		patch["contacts"] = req.Contacts
	}
	if req.CreditLimit != nil {
		patch["creditLimit"] = *req.CreditLimit
	}
	if req.Currency != "" {
		patch["currency"] = strings.ToUpper(strings.TrimSpace(req.Currency))
	}
	if req.PaymentTerms != "" {
		patch["paymentTerms"] = strings.TrimSpace(req.PaymentTerms)
	}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if err := s.repo.Update(ctx, id, patch); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return apperrors.ErrConflict
		}
		return err
	}
	s.record(ctx, auditCtx, "Customer.Edit", id.Hex(), bson.M{"code": oldCustomer.Code, "name": oldCustomer.Name, "status": oldCustomer.Status}, patch)
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldCustomer, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Customer.Delete", id.Hex(), bson.M{"code": oldCustomer.Code, "name": oldCustomer.Name}, nil)
	return nil
}

func (s *Service) AddNote(ctx context.Context, id primitive.ObjectID, req dto.AddNoteRequest, auditCtx AuditContext) (*model.Note, error) {
	if _, err := s.FindByID(ctx, id); err != nil {
		return nil, err
	}
	note := model.Note{
		ID:        primitive.NewObjectID(),
		Body:      strings.TrimSpace(req.Body),
		CreatedBy: auditCtx.ActorID,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.repo.AddNote(ctx, id, note); err != nil {
		return nil, err
	}
	s.record(ctx, auditCtx, "Customer.Note.Create", id.Hex(), nil, bson.M{"noteId": note.ID.Hex()})
	return &note, nil
}

func (s *Service) AddAttachment(ctx context.Context, id primitive.ObjectID, req dto.AddAttachmentRequest, auditCtx AuditContext) (*model.Attachment, error) {
	if _, err := s.FindByID(ctx, id); err != nil {
		return nil, err
	}
	attachment := model.Attachment{
		ID:          primitive.NewObjectID(),
		FileName:    strings.TrimSpace(req.FileName),
		ContentType: strings.TrimSpace(req.ContentType),
		SizeBytes:   req.SizeBytes,
		URL:         strings.TrimSpace(req.URL),
		UploadedBy:  auditCtx.ActorID,
		UploadedAt:  time.Now().UTC(),
	}
	if err := s.repo.AddAttachment(ctx, id, attachment); err != nil {
		return nil, err
	}
	s.record(ctx, auditCtx, "Customer.Attachment.Create", id.Hex(), nil, bson.M{"attachmentId": attachment.ID.Hex(), "fileName": attachment.FileName})
	return &attachment, nil
}

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "Customer", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
