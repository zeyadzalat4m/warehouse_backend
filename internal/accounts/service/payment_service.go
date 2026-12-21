package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/manufacturing-erp/backend/internal/accounts/dto"
	"github.com/manufacturing-erp/backend/internal/accounts/model"
	customersmodel "github.com/manufacturing-erp/backend/internal/customers/model"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func (s *Service) CreatePayment(ctx context.Context, req dto.CreatePaymentRequest, auditCtx AuditContext) (*model.Payment, error) {
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	req.Direction = strings.ToLower(strings.TrimSpace(req.Direction))
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.IdempotencyKey == "" || len(req.IdempotencyKey) > 200 ||
		req.Amount <= 0 || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) {
		return nil, apperrors.ErrInvalidRequest
	}
	if req.Direction != string(model.PaymentDirectionIncoming) && req.Direction != string(model.PaymentDirectionOutgoing) {
		return nil, apperrors.ErrInvalidRequest
	}
	if req.Type == "" {
		req.Type = string(model.PaymentTypeCash)
	}
	if req.Type != string(model.PaymentTypeCash) && req.Type != string(model.PaymentTypeBank) {
		return nil, apperrors.ErrInvalidRequest
	}
	if req.Direction == string(model.PaymentDirectionIncoming) && (req.CustomerID == nil || req.SupplierID != nil) {
		return nil, apperrors.ErrInvalidRequest
	}
	if req.Direction == string(model.PaymentDirectionOutgoing) && (req.SupplierID == nil || req.CustomerID != nil) {
		return nil, apperrors.ErrInvalidRequest
	}
	if req.Currency == "" {
		req.Currency = "USD"
	}
	requestHash := paymentRequestHash(req)
	existing, err := s.repo.FindPaymentByIdempotencyKey(ctx, req.IdempotencyKey)
	if err == nil {
		if existing.RequestHash != requestHash {
			return nil, apperrors.ErrConflict
		}
		return existing, nil
	}
	if err != mongo.ErrNoDocuments {
		return nil, err
	}
	payment := &model.Payment{
		ID:              primitive.NewObjectID(),
		IdempotencyKey:  req.IdempotencyKey,
		RequestHash:     requestHash,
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
	err = s.withTransaction(ctx, func(tx context.Context) error {
		if err := s.repo.CreatePayment(tx, payment); err != nil {
			return err
		}
		return s.createPaymentJournalEntry(tx, payment)
	})
	if mongo.IsDuplicateKeyError(err) {
		existing, lookupErr := s.repo.FindPaymentByIdempotencyKey(ctx, req.IdempotencyKey)
		if lookupErr == nil && existing.RequestHash == requestHash {
			return existing, nil
		}
		if lookupErr == nil {
			return nil, apperrors.ErrConflict
		}
	}
	if err != nil {
		return nil, err
	}
	s.record(ctx, auditCtx, "Payment.Create", payment.ID.Hex(), nil, bson.M{"reference": payment.Reference, "amount": payment.Amount})
	return payment, nil
}

func (s *Service) CreateCustomerPayment(ctx context.Context, customerID primitive.ObjectID, req dto.CustomerPaymentRequest, idempotencyKey string, auditCtx AuditContext) (*model.Payment, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	req.Notes = strings.TrimSpace(req.Notes)
	if customerID.IsZero() || idempotencyKey == "" || len(idempotencyKey) > 200 ||
		(req.Type != string(model.PaymentTypeCash) && req.Type != string(model.PaymentTypeBank)) ||
		req.Amount <= 0 || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) || auditCtx.ActorID.IsZero() {
		return nil, apperrors.ErrInvalidRequest
	}
	paymentDate, err := time.Parse(time.DateOnly, strings.TrimSpace(req.Date))
	if err != nil {
		return nil, apperrors.ErrInvalidRequest
	}
	req.Date = paymentDate.Format(time.DateOnly)
	if s.customerRepo == nil {
		return nil, fmt.Errorf("customer repository is required to record a customer payment")
	}
	updater, canUpdate := s.customerRepo.(interface {
		UpdateBalances(context.Context, primitive.ObjectID, float64, float64, float64, float64) error
		CreateTransaction(context.Context, *customersmodel.Transaction) error
	})
	if !canUpdate {
		return nil, fmt.Errorf("customer repository does not support transactional balance updates")
	}
	requestHash := customerPaymentRequestHash(customerID, req)
	existing, err := s.repo.FindPaymentByIdempotencyKey(ctx, idempotencyKey)
	if err == nil {
		if existing.RequestHash != requestHash {
			return nil, apperrors.ErrConflict
		}
		return existing, nil
	}
	if err != mongo.ErrNoDocuments {
		return nil, err
	}

	date := paymentDate.UTC()
	paymentID := primitive.NewObjectID()
	now := time.Now().UTC()
	payment := &model.Payment{
		ID: paymentID, IdempotencyKey: idempotencyKey, RequestHash: requestHash,
		Direction: model.PaymentDirectionIncoming, Type: model.PaymentType(req.Type),
		Reference: "CUSTOMER-" + paymentID.Hex(), CustomerID: &customerID,
		Amount: req.Amount, AppliedAmount: req.Amount, UnappliedAmount: 0,
		Currency: "USD", Status: model.PaymentStatusPosted, Notes: req.Notes,
		CreatedBy: auditCtx.ActorID, PostedAt: date, CreatedAt: now, UpdatedAt: now,
	}

	var balanceAfter, creditAfter, debtPaid float64
	created := false
	err = s.withTransaction(ctx, func(tx context.Context) error {
		existing, findErr := s.repo.FindPaymentByIdempotencyKey(tx, idempotencyKey)
		if findErr == nil {
			if existing.RequestHash != requestHash {
				return apperrors.ErrConflict
			}
			payment = existing
			return nil
		}
		if findErr != mongo.ErrNoDocuments {
			return findErr
		}
		customer, findErr := s.customerRepo.FindByID(tx, customerID)
		if findErr == mongo.ErrNoDocuments {
			return apperrors.ErrNotFound
		}
		if findErr != nil {
			return findErr
		}
		if customer.Status != "active" {
			return apperrors.ErrInvalidRequest
		}

		balanceAfter, creditAfter, debtPaid = calculateCustomerPaymentBalances(
			customer.CurrentBalance, customer.CreditBalance, req.Amount,
		)
		if math.IsNaN(balanceAfter) || math.IsInf(balanceAfter, 0) ||
			math.IsNaN(creditAfter) || math.IsInf(creditAfter, 0) {
			return apperrors.ErrInvalidRequest
		}
		creditAdded := req.Amount - debtPaid
		payment.Currency = strings.ToUpper(strings.TrimSpace(customer.Currency))
		if payment.Currency == "" {
			payment.Currency = "USD"
		}
		if err := s.repo.CreatePayment(tx, payment); err != nil {
			return err
		}
		if err := updater.UpdateBalances(tx, customerID, customer.CurrentBalance, customer.CreditBalance, balanceAfter, creditAfter); err != nil {
			return err
		}
		paymentIDCopy := payment.ID
		transaction := &customersmodel.Transaction{
			ID: primitive.NewObjectID(), CustomerID: customerID, PaymentID: &paymentIDCopy,
			IdempotencyKey: idempotencyKey, Type: "payment", Amount: req.Amount,
			Method: req.Type, Date: date, Reference: payment.Reference, Notes: req.Notes,
			RecordedBy: auditCtx.ActorID, RecordedByEmail: auditCtx.ActorEmail,
			BalanceAfter: balanceAfter, CreditAfter: creditAfter, CreatedAt: now,
		}
		if err := updater.CreateTransaction(tx, transaction); err != nil {
			return err
		}
		if err := s.createCustomerPaymentJournalEntry(tx, payment, debtPaid, creditAdded); err != nil {
			return err
		}
		created = true
		return nil
	})
	if mongo.IsDuplicateKeyError(err) {
		existing, lookupErr := s.repo.FindPaymentByIdempotencyKey(ctx, idempotencyKey)
		if lookupErr == nil && existing.RequestHash == requestHash {
			return existing, nil
		}
		if lookupErr == nil {
			return nil, apperrors.ErrConflict
		}
	}
	if err != nil {
		return nil, err
	}
	if created {
		s.record(ctx, auditCtx, "Payment.CustomerReceipt", payment.ID.Hex(), nil, bson.M{
			"customerId": customerID.Hex(), "amount": payment.Amount, "balance": balanceAfter, "credit": creditAfter,
		})
	}
	return payment, nil
}

func (s *Service) AllocatePayment(ctx context.Context, req dto.AllocatePaymentRequest, auditCtx AuditContext) (*model.PaymentAllocation, error) {
	req.IdempotencyKey = strings.TrimSpace(req.IdempotencyKey)
	req.DocumentType = strings.ToLower(strings.TrimSpace(req.DocumentType))
	if req.IdempotencyKey == "" || len(req.IdempotencyKey) > 200 ||
		req.Amount <= 0 || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) ||
		req.DocumentID.IsZero() || req.PaymentID.IsZero() || req.DocumentType == "" {
		return nil, apperrors.ErrInvalidRequest
	}
	requestHash := allocationRequestHash(req)
	existing, err := s.repo.FindPaymentAllocationByIdempotencyKey(ctx, req.IdempotencyKey)
	if err == nil {
		if existing.RequestHash != requestHash {
			return nil, apperrors.ErrConflict
		}
		return existing, nil
	}
	if err != mongo.ErrNoDocuments {
		return nil, err
	}
	var allocation *model.PaymentAllocation
	var paymentID primitive.ObjectID
	err = s.withTransaction(ctx, func(tx context.Context) error {
		existing, err := s.repo.FindPaymentAllocationByIdempotencyKey(tx, req.IdempotencyKey)
		if err == nil {
			if existing.RequestHash != requestHash {
				return apperrors.ErrConflict
			}
			allocation = existing
			paymentID = existing.PaymentID
			return nil
		}
		if err != mongo.ErrNoDocuments {
			return err
		}
		payment, err := s.repo.FindPaymentByID(tx, req.PaymentID)
		if err != nil {
			return err
		}
		if payment.Status != model.PaymentStatusPosted || payment.DeletedAt != nil {
			return apperrors.ErrInvalidRequest
		}
		salesDoc, purchaseDoc, err := s.validateAllocationTarget(tx, payment, req)
		if err != nil {
			return err
		}
		if payment.UnappliedAmount+1e-8 < req.Amount {
			return apperrors.ErrInvalidRequest
		}
		paymentID = payment.ID
		allocation = &model.PaymentAllocation{ID: primitive.NewObjectID(), IdempotencyKey: req.IdempotencyKey, RequestHash: requestHash, PaymentID: payment.ID, DocumentType: req.DocumentType, DocumentID: req.DocumentID, Amount: req.Amount, CreatedAt: time.Now().UTC()}
		if err := s.repo.CreatePaymentAllocation(tx, allocation); err != nil {
			return err
		}
		existingAllocated, err := s.repo.AllocationTotalForDocument(tx, req.DocumentType, req.DocumentID)
		if err != nil {
			return err
		}
		if err := s.repo.ApplyPaymentAmount(tx, payment.ID, req.Amount); err != nil {
			return err
		}
		if salesDoc != nil {
			if err := s.updateSalesPaymentState(tx, salesDoc, existingAllocated, req.Amount); err != nil {
				return err
			}
		} else if purchaseDoc != nil {
			if err := s.updatePurchasePaymentStatus(tx, purchaseDoc, existingAllocated, req.Amount); err != nil {
				return err
			}
		}
		if err := s.createAllocationJournalEntry(tx, payment, allocation); err != nil {
			return err
		}
		return nil
	})
	if mongo.IsDuplicateKeyError(err) {
		existing, lookupErr := s.repo.FindPaymentAllocationByIdempotencyKey(ctx, req.IdempotencyKey)
		if lookupErr == nil && existing.RequestHash == requestHash {
			return existing, nil
		}
		if lookupErr == nil {
			return nil, apperrors.ErrConflict
		}
	}
	if err != nil {
		return nil, err
	}
	s.record(ctx, auditCtx, "Payment.Allocate", paymentID.Hex(), nil, bson.M{"documentType": req.DocumentType, "amount": req.Amount})
	return allocation, nil
}

func (s *Service) ListPaymentAllocationsForDocument(ctx context.Context, documentType string, documentID primitive.ObjectID) ([]model.PaymentAllocationHistory, error) {
	documentType = strings.ToLower(strings.TrimSpace(documentType))
	validType := false
	switch documentType {
	case string(salesmodel.DocumentTypeQuotation), string(salesmodel.DocumentTypeOrder),
		string(salesmodel.DocumentTypeDelivery), string(salesmodel.DocumentTypeInvoice),
		string(salesmodel.DocumentTypeReturn), string(purchasesmodel.DocumentTypeRequest),
		string(purchasesmodel.DocumentTypeReceipt):
		validType = true
	}
	if documentID.IsZero() || !validType {
		return nil, apperrors.ErrInvalidRequest
	}
	return s.repo.ListPaymentAllocationsForDocument(ctx, documentType, documentID)
}

func (s *Service) validateAllocationTarget(ctx context.Context, payment *model.Payment, req dto.AllocatePaymentRequest) (*salesmodel.SalesDocument, *purchasesmodel.PurchaseDocument, error) {
	if payment == nil {
		return nil, nil, apperrors.ErrInvalidRequest
	}
	if payment.Currency == "" {
		payment.Currency = "USD"
	}
	if payment.CustomerID != nil {
		if payment.SupplierID != nil || payment.Direction != model.PaymentDirectionIncoming || s.salesRepo == nil {
			return nil, nil, apperrors.ErrInvalidRequest
		}
		doc, err := s.salesRepo.FindByID(ctx, req.DocumentID)
		if err != nil {
			return nil, nil, err
		}
		if doc.CustomerID != *payment.CustomerID || doc.DocType != req.DocumentType ||
			(doc.Status != string(salesmodel.StatusApproved) && doc.Status != string(salesmodel.StatusInvoiced)) ||
			doc.DocType == string(salesmodel.DocumentTypeReturn) || doc.DocType == string(salesmodel.DocumentTypeQuotation) {
			return nil, nil, apperrors.ErrInvalidRequest
		}
		if doc.Currency != "" && payment.Currency != doc.Currency {
			return nil, nil, apperrors.ErrInvalidRequest
		}
		allocated, err := s.repo.AllocationTotalForDocument(ctx, req.DocumentType, req.DocumentID)
		if err != nil {
			return nil, nil, err
		}
		if allocated+req.Amount+doc.CustomerCreditApplied > doc.TotalAmount+1e-8 {
			return nil, nil, apperrors.ErrInvalidRequest
		}
		return doc, nil, nil
	}
	if payment.SupplierID == nil || payment.Direction != model.PaymentDirectionOutgoing || s.purchaseRepo == nil {
		return nil, nil, apperrors.ErrInvalidRequest
	}
	doc, err := s.purchaseRepo.FindByID(ctx, req.DocumentID)
	if err != nil {
		return nil, nil, err
	}
	if doc.SupplierID != *payment.SupplierID || doc.DocType != req.DocumentType ||
		doc.DocType == string(purchasesmodel.DocumentTypeReturn) ||
		doc.Status != string(purchasesmodel.StatusReceived) {
		return nil, nil, apperrors.ErrInvalidRequest
	}
	if doc.Currency != "" && payment.Currency != doc.Currency {
		return nil, nil, apperrors.ErrInvalidRequest
	}
	allocated, err := s.repo.AllocationTotalForDocument(ctx, req.DocumentType, req.DocumentID)
	if err != nil {
		return nil, nil, err
	}
	if allocated+req.Amount > doc.TotalAmount+1e-8 {
		return nil, nil, apperrors.ErrInvalidRequest
	}
	return nil, doc, nil
}

func (s *Service) updateSalesPaymentState(ctx context.Context, doc *salesmodel.SalesDocument, allocatedAmount, amount float64) error {
	if s.customerRepo == nil {
		return fmt.Errorf("customer repository is required to allocate a sales payment")
	}
	status := salesPaymentStatus(doc, allocatedAmount)
	updater, ok := s.salesRepo.(interface {
		UpdatePaymentAllocationState(context.Context, primitive.ObjectID, int64, string) error
	})
	if !ok {
		return fmt.Errorf("sales repository does not support conditional payment allocations")
	}
	if err := updater.UpdatePaymentAllocationState(ctx, doc.ID, doc.PaymentAllocationVersion, status); err != nil {
		return err
	}
	adjuster, ok := s.customerRepo.(interface {
		AdjustBalance(context.Context, primitive.ObjectID, float64) error
	})
	if !ok {
		return fmt.Errorf("customer repository does not support atomic balance adjustments")
	}
	return adjuster.AdjustBalance(ctx, doc.CustomerID, -amount)
}

func salesPaymentStatus(doc *salesmodel.SalesDocument, allocated float64) string {
	remaining := math.Max(0, doc.TotalAmount-allocated-doc.CustomerCreditApplied)
	if remaining <= 1e-8 {
		return string(salesmodel.PaymentPaid)
	}
	if allocated > 1e-8 {
		return string(salesmodel.PaymentPartial)
	}
	if !doc.DueDate.IsZero() && doc.DueDate.Before(time.Now().UTC()) {
		return string(salesmodel.PaymentOverdue)
	}
	return string(salesmodel.PaymentPending)
}

func (s *Service) updatePurchasePaymentStatus(ctx context.Context, doc *purchasesmodel.PurchaseDocument, allocated, amount float64) error {
	remaining := math.Max(0, doc.TotalAmount-allocated)
	status := string(purchasesmodel.PaymentPending)
	if remaining <= 1e-8 {
		status = string(purchasesmodel.PaymentPaid)
	} else if allocated > 1e-8 {
		status = string(purchasesmodel.PaymentPartial)
	}
	if err := s.purchaseRepo.Update(ctx, doc.ID, bson.M{"paymentStatus": status}); err != nil {
		return err
	}
	if s.supplierRepo == nil {
		return fmt.Errorf("supplier repository is required to allocate a purchase payment")
	}
	adjuster, ok := s.supplierRepo.(interface {
		AdjustOutstandingBalance(context.Context, primitive.ObjectID, float64) error
	})
	if !ok {
		return fmt.Errorf("supplier repository does not support atomic balance adjustments")
	}
	return adjuster.AdjustOutstandingBalance(ctx, doc.SupplierID, -amount)
}

func customerPaymentRequestHash(customerID primitive.ObjectID, req dto.CustomerPaymentRequest) string {
	payload := strings.Join([]string{
		customerID.Hex(), strings.ToLower(strings.TrimSpace(req.Type)),
		strconv.FormatFloat(req.Amount, 'g', -1, 64), strings.TrimSpace(req.Date), strings.TrimSpace(req.Notes),
	}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func calculateCustomerPaymentBalances(currentBalance, currentCredit, amount float64) (balanceAfter, creditAfter, debtPaid float64) {
	currentDebt := math.Max(currentBalance, 0)
	availableCredit := math.Max(currentCredit, 0) + math.Max(-currentBalance, 0)
	debtPaid = math.Min(currentDebt, amount)
	return currentDebt - debtPaid, availableCredit + amount - debtPaid, debtPaid
}

func (s *Service) createCustomerPaymentJournalEntry(ctx context.Context, payment *model.Payment, debtPaid, creditAdded float64) error {
	cashCode, cashName := "CASH", "Cash"
	if payment.Type == model.PaymentTypeBank {
		cashCode, cashName = "BANK", "Bank"
	}
	cashAccount, err := s.ensureAccount(ctx, cashCode, cashName, "asset")
	if err != nil {
		return err
	}
	entry := &model.JournalEntry{
		EntryDate: payment.PostedAt, Reference: payment.Reference, SourceDocumentID: &payment.ID,
		EntryType: "customer_payment", Notes: payment.Notes, Status: "posted",
		Lines: []model.JournalEntryLine{{AccountID: cashAccount, Debit: payment.Amount, Narration: "Customer receipt"}},
	}
	if debtPaid > 0 {
		arAccount, err := s.ensureAccount(ctx, "AR", "Accounts Receivable", "asset")
		if err != nil {
			return err
		}
		entry.Lines = append(entry.Lines, model.JournalEntryLine{AccountID: arAccount, Credit: debtPaid, Narration: "Settle customer balance"})
	}
	if creditAdded > 0 {
		creditAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		entry.Lines = append(entry.Lines, model.JournalEntryLine{AccountID: creditAccount, Credit: creditAdded, Narration: "Customer credit"})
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

func paymentRequestHash(req dto.CreatePaymentRequest) string {
	customerID, supplierID := "", ""
	if req.CustomerID != nil {
		customerID = req.CustomerID.Hex()
	}
	if req.SupplierID != nil {
		supplierID = req.SupplierID.Hex()
	}
	payload := strings.Join([]string{req.Direction, req.Type, req.Reference, customerID, supplierID,
		strconv.FormatFloat(req.Amount, 'g', -1, 64), req.Currency, req.Notes}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func allocationRequestHash(req dto.AllocatePaymentRequest) string {
	payload := strings.Join([]string{req.PaymentID.Hex(), req.DocumentType, req.DocumentID.Hex(),
		strconv.FormatFloat(req.Amount, 'g', -1, 64)}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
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
	cashCode, cashName := "CASH", "Cash"
	if payment.Type == model.PaymentTypeBank {
		cashCode, cashName = "BANK", "Bank"
	}
	cashAccount, err := s.ensureAccount(ctx, cashCode, cashName, "asset")
	if err != nil {
		return err
	}
	entry := &model.JournalEntry{EntryDate: time.Now().UTC(), Reference: payment.Reference, SourceDocumentID: &payment.ID, EntryType: "payment_posting", Notes: "Payment posting", Status: "posted", Lines: []model.JournalEntryLine{}}
	if payment.Direction == model.PaymentDirectionIncoming {
		unappliedAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		entry.Lines = []model.JournalEntryLine{{AccountID: cashAccount, Debit: payment.Amount, Narration: "Customer receipt"}, {AccountID: unappliedAccount, Credit: payment.Amount, Narration: "Unapplied customer receipt"}}
	} else {
		unappliedAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AP", "Unapplied Supplier Payments", "asset")
		if err != nil {
			return err
		}
		entry.Lines = []model.JournalEntryLine{{AccountID: unappliedAccount, Debit: payment.Amount, Narration: "Unapplied supplier payment"}, {AccountID: cashAccount, Credit: payment.Amount, Narration: "Supplier disbursement"}}
	}
	return s.postJournalEntry(ctx, entry)
}

func (s *Service) createAllocationJournalEntry(ctx context.Context, payment *model.Payment, allocation *model.PaymentAllocation) error {
	entry := &model.JournalEntry{EntryDate: time.Now().UTC(), Reference: payment.Reference, SourceDocumentID: &allocation.ID, EntryType: "payment_allocation", Notes: "Payment allocation", Status: "posted", Lines: []model.JournalEntryLine{}}
	if payment.Direction == model.PaymentDirectionIncoming {
		unappliedAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		arAccount, err := s.ensureAccount(ctx, "AR", "Accounts Receivable", "asset")
		if err != nil {
			return err
		}
		entry.Lines = []model.JournalEntryLine{{AccountID: unappliedAccount, Debit: allocation.Amount, Narration: "Apply customer receipt"}, {AccountID: arAccount, Credit: allocation.Amount, Narration: "Reduce receivable"}}
	} else {
		apAccount, err := s.ensureAccount(ctx, "AP", "Accounts Payable", "liability")
		if err != nil {
			return err
		}
		unappliedAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AP", "Unapplied Supplier Payments", "asset")
		if err != nil {
			return err
		}
		entry.Lines = []model.JournalEntryLine{{AccountID: apAccount, Debit: allocation.Amount, Narration: "Reduce payable"}, {AccountID: unappliedAccount, Credit: allocation.Amount, Narration: "Apply supplier payment"}}
	}
	return s.postJournalEntry(ctx, entry)
}

func (s *Service) ensureAccount(ctx context.Context, code, name, accountType string) (primitive.ObjectID, error) {
	accounts, _, err := s.repo.ListAccounts(ctx, query.Params{Search: code, SortBy: "createdAt", SortOrder: -1, Limit: 100})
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
