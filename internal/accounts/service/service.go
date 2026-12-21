package service

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"

	"github.com/manufacturing-erp/backend/internal/accounts/dto"
	"github.com/manufacturing-erp/backend/internal/accounts/model"
	"github.com/manufacturing-erp/backend/internal/accounts/repository"
	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	customersrepo "github.com/manufacturing-erp/backend/internal/customers/repository"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	suppliersrepo "github.com/manufacturing-erp/backend/internal/suppliers/repository"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuditContext struct {
	ActorID       primitive.ObjectID
	ActorEmail    string
	IP, UserAgent string
}
type Service struct {
	repo         repository.Repository
	audit        *auditsvc.Service
	client       *mongo.Client
	salesRepo    salesrepo.Repository
	purchaseRepo purchasesrepo.Repository
	customerRepo customersrepo.Repository
	supplierRepo suppliersrepo.Repository
}

func New(repo repository.Repository, audit *auditsvc.Service, deps ...interface{}) *Service {
	svc := &Service{repo: repo, audit: audit}
	for _, dep := range deps {
		switch v := dep.(type) {
		case *mongo.Client:
			svc.client = v
		case salesrepo.Repository:
			svc.salesRepo = v
		case purchasesrepo.Repository:
			svc.purchaseRepo = v
		case customersrepo.Repository:
			svc.customerRepo = v
		case suppliersrepo.Repository:
			svc.supplierRepo = v
		}
	}
	return svc
}
func (s *Service) CreateAccount(ctx context.Context, req dto.CreateAccountRequest, auditCtx AuditContext) (*model.Account, error) {
	account := &model.Account{Code: req.Code, Name: req.Name, AccountType: req.AccountType, ParentID: req.ParentID, Currency: req.Currency, OpeningBal: req.OpeningBal, Balance: req.OpeningBal, Status: req.Status}
	if account.Status == "" {
		account.Status = "active"
	}
	if account.Currency == "" {
		account.Currency = "USD"
	}
	if err := s.repo.CreateAccount(ctx, account); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Account.Create", account.ID.Hex(), nil, bson.M{"code": account.Code})
	return account, nil
}
func (s *Service) FindAccount(ctx context.Context, id primitive.ObjectID) (*model.Account, error) {
	account, err := s.repo.FindAccountByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return account, err
}
func (s *Service) ListAccounts(ctx context.Context, qp query.Params) ([]model.Account, int64, error) {
	return s.repo.ListAccounts(ctx, qp)
}
func (s *Service) UpdateAccount(ctx context.Context, id primitive.ObjectID, req dto.UpdateAccountRequest, auditCtx AuditContext) error {
	oldAccount, err := s.FindAccount(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.Name != "" {
		patch["name"] = req.Name
	}
	if req.AccountType != "" {
		patch["accountType"] = req.AccountType
	}
	if req.ParentID != nil {
		patch["parentId"] = req.ParentID
	}
	if req.Currency != "" {
		patch["currency"] = req.Currency
	}
	if req.OpeningBal != nil {
		patch["openingBal"] = *req.OpeningBal
		patch["balance"] = *req.OpeningBal
	}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if err := s.repo.UpdateAccount(ctx, id, patch); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Account.Edit", id.Hex(), bson.M{"code": oldAccount.Code, "name": oldAccount.Name}, patch)
	return nil
}
func (s *Service) CreateJournalEntry(ctx context.Context, req dto.CreateJournalEntryRequest, auditCtx AuditContext) (*model.JournalEntry, error) {
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" || len(key) > 200 {
		return nil, apperrors.ErrInvalidRequest
	}
	entry := &model.JournalEntry{EntryDate: time.Now().UTC(), Reference: req.Reference, Notes: req.Notes, IdempotencyKey: key, Lines: make([]model.JournalEntryLine, 0, len(req.Lines)), Status: "posted"}
	if req.EntryDate != "" {
		parsed, err := time.Parse(time.DateOnly, req.EntryDate)
		if err != nil {
			return nil, apperrors.ErrInvalidRequest
		}
		entry.EntryDate = parsed
	}
	for _, line := range req.Lines {
		entry.Lines = append(entry.Lines, model.JournalEntryLine{AccountID: line.AccountID, Debit: line.Debit, Credit: line.Credit, Narration: line.Narration})
		entry.TotalDebit += line.Debit
		entry.TotalCredit += line.Credit
	}
	if err := validateJournalEntry(entry); err != nil {
		return nil, err
	}
	existing, err := s.repo.FindJournalEntryByIdempotencyKey(ctx, key)
	if err == nil {
		if sameJournalEntryRequest(existing, entry) {
			return existing, nil
		}
		return nil, apperrors.ErrConflict
	}
	if err != mongo.ErrNoDocuments {
		return nil, err
	}
	if err := s.withTransaction(ctx, func(tx context.Context) error { return s.postJournalEntry(tx, entry) }); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			existing, lookupErr := s.repo.FindJournalEntryByIdempotencyKey(ctx, key)
			if lookupErr == nil && sameJournalEntryRequest(existing, entry) {
				return existing, nil
			}
			if lookupErr == nil {
				return nil, apperrors.ErrConflict
			}
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "JournalEntry.Create", entry.ID.Hex(), nil, bson.M{"reference": entry.Reference})
	return entry, nil
}

func sameJournalEntryRequest(existing, requested *model.JournalEntry) bool {
	return existing.EntryDate.Equal(requested.EntryDate) &&
		existing.Reference == requested.Reference &&
		existing.Notes == requested.Notes &&
		reflect.DeepEqual(existing.Lines, requested.Lines)
}

func validateJournalEntry(entry *model.JournalEntry) error {
	if len(entry.Lines) < 2 || entry.TotalDebit <= 0 ||
		math.IsNaN(entry.TotalDebit) || math.IsNaN(entry.TotalCredit) ||
		math.IsInf(entry.TotalDebit, 0) || math.IsInf(entry.TotalCredit, 0) ||
		math.Abs(entry.TotalDebit-entry.TotalCredit) > 1e-8 {
		return apperrors.ErrInvalidRequest
	}
	for _, line := range entry.Lines {
		if line.AccountID.IsZero() || line.Debit < 0 || line.Credit < 0 ||
			math.IsNaN(line.Debit) || math.IsNaN(line.Credit) ||
			math.IsInf(line.Debit, 0) || math.IsInf(line.Credit, 0) ||
			(line.Debit == 0) == (line.Credit == 0) {
			return apperrors.ErrInvalidRequest
		}
	}
	return nil
}

func (s *Service) postJournalEntry(ctx context.Context, entry *model.JournalEntry) error {
	for _, line := range entry.Lines {
		account, err := s.repo.FindAccountByID(ctx, line.AccountID)
		if err != nil {
			return err
		}
		if account.Status != "active" {
			return apperrors.ErrInvalidRequest
		}
	}
	if err := s.repo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		if err := s.repo.AdjustAccountBalance(ctx, line.AccountID, line.Debit-line.Credit); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.client == nil {
		return fmt.Errorf("MongoDB client is required for journal transactions")
	}
	session, err := s.client.StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		return nil, fn(sc)
	})
	return err
}
func (s *Service) ListJournalEntries(ctx context.Context, qp query.Params) ([]model.JournalEntry, int64, error) {
	return s.repo.ListJournalEntries(ctx, qp)
}
func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "Account", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
