package service

import (
	"context"
	"time"

	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	"github.com/manufacturing-erp/backend/internal/accounts/dto"
	"github.com/manufacturing-erp/backend/internal/accounts/model"
	"github.com/manufacturing-erp/backend/internal/accounts/repository"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuditContext struct { ActorID primitive.ObjectID; IP, UserAgent string }
type Service struct { repo repository.Repository; audit *auditsvc.Service }
func New(repo repository.Repository, audit *auditsvc.Service) *Service { return &Service{repo: repo, audit: audit} }
func (s *Service) CreateAccount(ctx context.Context, req dto.CreateAccountRequest, auditCtx AuditContext) (*model.Account, error) { account := &model.Account{Code: req.Code, Name: req.Name, AccountType: req.AccountType, ParentID: req.ParentID, Currency: req.Currency, OpeningBal: req.OpeningBal, Balance: req.OpeningBal, Status: req.Status}; if account.Status == "" { account.Status = "active" }; if account.Currency == "" { account.Currency = "USD" }; if err := s.repo.CreateAccount(ctx, account); err != nil { if mongo.IsDuplicateKeyError(err) { return nil, apperrors.ErrConflict }; return nil, err }; s.record(ctx, auditCtx, "Account.Create", account.ID.Hex(), nil, bson.M{"code": account.Code}); return account, nil }
func (s *Service) FindAccount(ctx context.Context, id primitive.ObjectID) (*model.Account, error) { account, err := s.repo.FindAccountByID(ctx, id); if err == mongo.ErrNoDocuments { return nil, apperrors.ErrNotFound }; return account, err }
func (s *Service) ListAccounts(ctx context.Context, qp query.Params) ([]model.Account, int64, error) { return s.repo.ListAccounts(ctx, qp) }
func (s *Service) UpdateAccount(ctx context.Context, id primitive.ObjectID, req dto.UpdateAccountRequest, auditCtx AuditContext) error { oldAccount, err := s.FindAccount(ctx, id); if err != nil { return err }; patch := bson.M{}; if req.Name != "" { patch["name"] = req.Name }; if req.AccountType != "" { patch["accountType"] = req.AccountType }; if req.ParentID != nil { patch["parentId"] = req.ParentID }; if req.Currency != "" { patch["currency"] = req.Currency }; if req.OpeningBal != nil { patch["openingBal"] = *req.OpeningBal; patch["balance"] = *req.OpeningBal }; if req.Status != "" { patch["status"] = req.Status }; if len(patch) == 0 { return apperrors.ErrInvalidRequest }; if err := s.repo.UpdateAccount(ctx, id, patch); err != nil { return err }; s.record(ctx, auditCtx, "Account.Edit", id.Hex(), bson.M{"code": oldAccount.Code, "name": oldAccount.Name}, patch); return nil }
func (s *Service) CreateJournalEntry(ctx context.Context, req dto.CreateJournalEntryRequest, auditCtx AuditContext) (*model.JournalEntry, error) { entry := &model.JournalEntry{EntryDate: time.Now().UTC(), Reference: req.Reference, Notes: req.Notes, Lines: make([]model.JournalEntryLine, 0, len(req.Lines)), Status: "posted"}; if parsed, err := time.Parse(time.DateOnly, req.EntryDate); err == nil { entry.EntryDate = parsed }; var totalDebit, totalCredit float64; for _, line := range req.Lines { entry.Lines = append(entry.Lines, model.JournalEntryLine{AccountID: line.AccountID, Debit: line.Debit, Credit: line.Credit, Narration: line.Narration}); totalDebit += line.Debit; totalCredit += line.Credit }; if totalDebit != totalCredit { return nil, apperrors.ErrInvalidRequest }; if err := s.repo.CreateJournalEntry(ctx, entry); err != nil { return nil, err }; for _, line := range entry.Lines { account, err := s.FindAccount(ctx, line.AccountID); if err != nil { continue }; balance := account.Balance; if line.Debit > 0 { balance += line.Debit } else if line.Credit > 0 { balance -= line.Credit }; if err := s.repo.UpdateAccount(ctx, account.ID, bson.M{"balance": balance}); err != nil { return nil, err } }; s.record(ctx, auditCtx, "JournalEntry.Create", entry.ID.Hex(), nil, bson.M{"reference": entry.Reference}); return entry, nil }
func (s *Service) ListJournalEntries(ctx context.Context, qp query.Params) ([]model.JournalEntry, int64, error) { return s.repo.ListJournalEntries(ctx, qp) }
func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) { if s.audit == nil || auditCtx.ActorID.IsZero() { return }; actorID := auditCtx.ActorID; s.audit.Record(ctx, &actorID, action, "Account", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue) }
