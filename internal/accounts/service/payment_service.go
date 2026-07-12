package service

import (
	"context"
	"fmt"
	"time"

	"github.com/manufacturing-erp/backend/internal/accounts/dto"
	"github.com/manufacturing-erp/backend/internal/accounts/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (s *Service) CreatePayment(ctx context.Context, req dto.CreatePaymentRequest, auditCtx AuditContext) (*model.Payment, error) {
	payment := &model.Payment{
		ID:              primitive.NewObjectID(),
		Direction:       model.PaymentDirection(req.Direction),
		Type:            model.PaymentType(req.Type),
		Reference:       req.Reference,
		CustomerID:      req.CustomerID,
		SupplierID:      req.SupplierID,
		Amount:          req.Amount,
		AppliedAmount:   0,
		UnappliedAmount: req.Amount,
		Currency:        req.Currency,
		Status:          model.PaymentStatusPosted,
		Notes:           req.Notes,
		PostedAt:        time.Now().UTC(),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	if payment.Currency == "" {
		payment.Currency = "USD"
	}
	if payment.Direction == "" {
		payment.Direction = model.PaymentDirectionIncoming
	}
	if payment.Type == "" {
		payment.Type = model.PaymentTypeCash
	}
	if err := s.repo.CreatePayment(ctx, payment); err != nil {
		return nil, err
	}
	if err := s.createPaymentJournalEntry(ctx, payment); err != nil {
		return nil, err
	}
	s.record(ctx, auditCtx, "Payment.Create", payment.ID.Hex(), nil, bson.M{"reference": payment.Reference, "amount": payment.Amount})
	return payment, nil
}

func (s *Service) AllocatePayment(ctx context.Context, req dto.AllocatePaymentRequest, auditCtx AuditContext) (*model.PaymentAllocation, error) {
	payment, err := s.repo.FindPaymentByID(ctx, req.PaymentID)
	if err != nil {
		return nil, err
	}
	if payment.UnappliedAmount < req.Amount {
		return nil, fmt.Errorf("amount exceeds unapplied balance")
	}
	allocation := &model.PaymentAllocation{ID: primitive.NewObjectID(), PaymentID: payment.ID, DocumentType: req.DocumentType, DocumentID: req.DocumentID, Amount: req.Amount, CreatedAt: time.Now().UTC()}
	if err := s.repo.CreatePaymentAllocation(ctx, allocation); err != nil {
		return nil, err
	}
	newApplied := payment.AppliedAmount + req.Amount
	newUnapplied := payment.Amount - newApplied
	if err := s.repo.UpdatePayment(ctx, payment.ID, bson.M{"appliedAmount": newApplied, "unappliedAmount": newUnapplied}); err != nil {
		return nil, err
	}
	if err := s.createAllocationJournalEntry(ctx, payment, allocation); err != nil {
		return nil, err
	}
	s.record(ctx, auditCtx, "Payment.Allocate", payment.ID.Hex(), nil, bson.M{"documentType": req.DocumentType, "amount": req.Amount})
	return allocation, nil
}

func (s *Service) CreateFiscalPeriod(ctx context.Context, req dto.FiscalPeriodRequest) (*model.FiscalPeriod, error) {
	start, err := time.Parse(time.DateOnly, req.StartDate)
	if err != nil {
		return nil, err
	}
	end, err := time.Parse(time.DateOnly, req.EndDate)
	if err != nil {
		return nil, err
	}
	period := &model.FiscalPeriod{ID: req.ID, Name: req.Name, StartDate: start, EndDate: end, Status: "open", Closed: false, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	return period, s.repo.CreateFiscalPeriod(ctx, period)
}

func (s *Service) createPaymentJournalEntry(ctx context.Context, payment *model.Payment) error {
	cashAccount, err := s.ensureAccount(ctx, "CASH", "Cash", "asset")
	if err != nil {
		return err
	}
	arAccount, err := s.ensureAccount(ctx, "AR", "Accounts Receivable", "asset")
	if err != nil {
		return err
	}
	apAccount, err := s.ensureAccount(ctx, "AP", "Accounts Payable", "liability")
	if err != nil {
		return err
	}
	entry := &model.JournalEntry{EntryDate: time.Now().UTC(), Reference: payment.Reference, Notes: "Payment posting", Status: "posted", Lines: []model.JournalEntryLine{}}
	if payment.Direction == model.PaymentDirectionIncoming {
		entry.Lines = []model.JournalEntryLine{{AccountID: cashAccount, Debit: payment.Amount, Narration: "Cash received"}, {AccountID: arAccount, Credit: payment.Amount, Narration: "Customer payment"}}
	} else {
		entry.Lines = []model.JournalEntryLine{{AccountID: apAccount, Debit: payment.Amount, Narration: "Supplier payment"}, {AccountID: cashAccount, Credit: payment.Amount, Narration: "Cash disbursed"}}
	}
	return s.repo.CreateJournalEntry(ctx, entry)
}

func (s *Service) createAllocationJournalEntry(ctx context.Context, payment *model.Payment, allocation *model.PaymentAllocation) error {
	cashAccount, err := s.ensureAccount(ctx, "CASH", "Cash", "asset")
	if err != nil {
		return err
	}
	arAccount, err := s.ensureAccount(ctx, "AR", "Accounts Receivable", "asset")
	if err != nil {
		return err
	}
	apAccount, err := s.ensureAccount(ctx, "AP", "Accounts Payable", "liability")
	if err != nil {
		return err
	}
	entry := &model.JournalEntry{EntryDate: time.Now().UTC(), Reference: payment.Reference, Notes: "Payment allocation", Status: "posted", Lines: []model.JournalEntryLine{}}
	if payment.Direction == model.PaymentDirectionIncoming {
		entry.Lines = []model.JournalEntryLine{{AccountID: arAccount, Debit: allocation.Amount, Narration: "Reduce receivable"}, {AccountID: cashAccount, Credit: allocation.Amount, Narration: "Apply cash"}}
	} else {
		entry.Lines = []model.JournalEntryLine{{AccountID: cashAccount, Debit: allocation.Amount, Narration: "Apply cash"}, {AccountID: apAccount, Credit: allocation.Amount, Narration: "Reduce payable"}}
	}
	return s.repo.CreateJournalEntry(ctx, entry)
}

func (s *Service) ensureAccount(ctx context.Context, code, name, accountType string) (primitive.ObjectID, error) {
	accounts, _, err := s.repo.ListAccounts(ctx, query.Params{Search: code})
	if err != nil {
		return primitive.NilObjectID, err
	}
	for _, account := range accounts {
		if account.Code == code {
			return account.ID, nil
		}
	}
	created := &model.Account{ID: primitive.NewObjectID(), Code: code, Name: name, AccountType: accountType, Currency: "USD", OpeningBal: 0, Balance: 0, Status: "active"}
	if err := s.repo.CreateAccount(ctx, created); err != nil {
		return primitive.NilObjectID, err
	}
	return created.ID, nil
}
