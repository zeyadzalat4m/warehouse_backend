package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	productsrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	"github.com/manufacturing-erp/backend/internal/purchases/dto"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	"github.com/manufacturing-erp/backend/internal/purchases/repository"
	suppliersrepo "github.com/manufacturing-erp/backend/internal/suppliers/repository"
	warehousesrepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuditContext struct {
	ActorID       primitive.ObjectID
	IP, UserAgent string
}

type Service struct {
	repo          repository.Repository
	inventoryRepo inventoryrepo.Repository
	audit         *auditsvc.Service
	accountsRepo  accountsrepo.Repository
	productRepo   productsrepo.Repository
	supplierRepo  suppliersrepo.Repository
	warehouseRepo warehousesrepo.Repository
	client        *mongo.Client
}

func New(repo repository.Repository, inventoryRepo inventoryrepo.Repository, audit *auditsvc.Service, accountsRepo accountsrepo.Repository, optionalDeps ...interface{}) *Service {
	svc := &Service{repo: repo, inventoryRepo: inventoryRepo, audit: audit, accountsRepo: accountsRepo}
	for _, dep := range optionalDeps {
		switch v := dep.(type) {
		case productsrepo.Repository:
			svc.productRepo = v
		case suppliersrepo.Repository:
			svc.supplierRepo = v
		case warehousesrepo.Repository:
			svc.warehouseRepo = v
		case *mongo.Client:
			svc.client = v
		}
	}
	return svc
}

func (s *Service) Create(ctx context.Context, req dto.CreatePurchaseDocumentRequest, auditCtx AuditContext) (*purchasesmodel.PurchaseDocument, error) {
	if len(req.Items) == 0 || req.SupplierID.IsZero() || req.WarehouseID.IsZero() {
		return nil, apperrors.ErrInvalidRequest
	}
	for _, item := range req.Items {
		if item.ProductID.IsZero() || item.WarehouseID.IsZero() || item.Quantity <= 0 ||
			item.UnitCost == nil || *item.UnitCost < 0 || math.IsNaN(*item.UnitCost) || math.IsInf(*item.UnitCost, 0) {
			return nil, apperrors.ErrInvalidRequest
		}
	}
	docType := strings.ToLower(strings.TrimSpace(req.DocType))
	if !validPurchaseDocumentType(docType) {
		return nil, apperrors.ErrInvalidRequest
	}
	doc := &purchasesmodel.PurchaseDocument{SupplierID: req.SupplierID, WarehouseID: req.WarehouseID, IssueDate: time.Now().UTC(), Currency: strings.ToUpper(strings.TrimSpace(req.Currency)), Status: string(purchasesmodel.StatusDraft), PaymentStatus: string(purchasesmodel.PaymentPending), Notes: req.Notes}
	if req.IssueDate != nil {
		doc.IssueDate = *req.IssueDate
	}
	if req.DueDate != nil {
		doc.DueDate = *req.DueDate
	}
	if !doc.DueDate.IsZero() && doc.DueDate.Before(doc.IssueDate) {
		return nil, apperrors.ErrInvalidRequest
	}
	if doc.Currency == "" {
		doc.Currency = "USD"
	}
	items := make([]purchasesmodel.PurchaseItem, 0, len(req.Items))
	for _, item := range req.Items {
		lineTotal := float64(item.Quantity) * *item.UnitCost
		if math.IsNaN(lineTotal) || math.IsInf(lineTotal, 0) {
			return nil, apperrors.ErrInvalidRequest
		}
		items = append(items, purchasesmodel.PurchaseItem{ID: primitive.NewObjectID(), ProductID: item.ProductID, WarehouseID: item.WarehouseID, Quantity: item.Quantity, UnitCost: *item.UnitCost, Description: item.Description, LineTotal: lineTotal})
	}
	doc.Items = items
	doc.Subtotal = s.subtotal(items)
	doc.TotalAmount = doc.Subtotal
	if math.IsNaN(doc.TotalAmount) || math.IsInf(doc.TotalAmount, 0) {
		return nil, apperrors.ErrInvalidRequest
	}
	if err := s.validateWorkflow(ctx, doc); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 10; attempt++ {
		doc.DocType = docType
		doc.DocumentNumber = s.nextDocumentNumber(docType)
		if err := s.repo.Create(ctx, doc); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				continue
			}
			return nil, err
		}
		s.record(ctx, auditCtx, "Purchase.Document.Create", doc.ID.Hex(), nil, bson.M{"number": doc.DocumentNumber})
		return doc, nil
	}
	return nil, apperrors.ErrConflict
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*purchasesmodel.PurchaseDocument, error) {
	doc, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return doc, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]purchasesmodel.PurchaseDocument, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdatePurchaseDocumentRequest, auditCtx AuditContext) error {
	oldDoc, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if req.PaymentStatus != "" {
		return apperrors.ErrInvalidRequest
	}
	if req.Notes != nil {
		patch["notes"] = *req.Notes
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if req.Status != "" {
		var transitionErr error
		if req.Status == oldDoc.Status {
			if len(patch) == 1 {
				return nil
			}
			transitionErr = s.repo.Update(ctx, id, patch)
		} else {
			transitionErr = s.withTransaction(ctx, func(tx context.Context) error {
				current, err := s.repo.FindByID(tx, id)
				if err != nil {
					return err
				}
				oldStatus := current.Status
				if err := s.handleStatusTransition(tx, current, req.Status, patch); err != nil {
					return err
				}
				return s.recordRequired(tx, auditCtx, "Purchase.Document.StatusChanged", id.Hex(), bson.M{"status": oldStatus}, bson.M{"status": req.Status})
			})
		}
		if transitionErr != nil {
			return transitionErr
		}
		return nil
	}
	if err := s.repo.Update(ctx, id, patch); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Purchase.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldDoc, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if oldDoc.Status == string(purchasesmodel.StatusReceived) {
		return apperrors.ErrInvalidRequest
	}
	if err := s.softDeleteIfStatus(ctx, id, oldDoc.Status); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Purchase.Document.Delete", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, nil)
	return nil
}

func (s *Service) handleStatusTransition(ctx context.Context, doc *purchasesmodel.PurchaseDocument, newStatus string, patch bson.M) error {
	switch newStatus {
	case string(purchasesmodel.StatusApproved):
		if doc.Status != string(purchasesmodel.StatusDraft) {
			return apperrors.ErrInvalidRequest
		}
		return s.updateStatus(ctx, doc.ID, doc.Status, patch)
	case string(purchasesmodel.StatusReceived):
		if doc.Status != string(purchasesmodel.StatusApproved) {
			return apperrors.ErrInvalidRequest
		}
		if err := s.validateWorkflow(ctx, doc); err != nil {
			return err
		}
		if err := s.applyReceipt(ctx, doc); err != nil {
			return err
		}
		if err := s.createAccountingEntry(ctx, doc); err != nil {
			return err
		}
		return s.updateStatus(ctx, doc.ID, doc.Status, patch)
	case string(purchasesmodel.StatusCancelled):
		if doc.Status == string(purchasesmodel.StatusReceived) {
			if s.accountsRepo != nil {
				allocated, err := s.accountsRepo.AllocationTotalForDocument(ctx, doc.DocType, doc.ID)
				if err != nil {
					return err
				}
				if allocated > 1e-8 {
					return apperrors.ErrConflict
				}
			}
			if err := s.reverseReceipt(ctx, doc); err != nil {
				return err
			}
		} else if doc.Status != string(purchasesmodel.StatusDraft) && doc.Status != string(purchasesmodel.StatusApproved) {
			return apperrors.ErrInvalidRequest
		}
		return s.updateStatus(ctx, doc.ID, doc.Status, patch)
	default:
		return apperrors.ErrInvalidRequest
	}
}

func (s *Service) validateWorkflow(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	if s.supplierRepo != nil {
		supplier, err := s.supplierRepo.FindByID(ctx, doc.SupplierID)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return apperrors.ErrInvalidRequest
			}
			return err
		}
		if supplier.Status != "active" {
			return apperrors.ErrInvalidRequest
		}
	}
	if s.warehouseRepo != nil {
		warehouse, err := s.warehouseRepo.FindByID(ctx, doc.WarehouseID)
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return apperrors.ErrInvalidRequest
			}
			return err
		}
		if warehouse.Status != "active" {
			return apperrors.ErrInvalidRequest
		}
	}
	for _, item := range doc.Items {
		if item.Quantity <= 0 || item.UnitCost < 0 || math.IsNaN(item.UnitCost) || math.IsInf(item.UnitCost, 0) {
			return apperrors.ErrInvalidRequest
		}
		if s.productRepo != nil {
			product, err := s.productRepo.FindByID(ctx, item.ProductID)
			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					return apperrors.ErrInvalidRequest
				}
				return err
			}
			if product.Status != "active" {
				return apperrors.ErrInvalidRequest
			}
		}
		if s.warehouseRepo != nil {
			warehouse, err := s.warehouseRepo.FindByID(ctx, item.WarehouseID)
			if err != nil {
				if errors.Is(err, mongo.ErrNoDocuments) {
					return apperrors.ErrInvalidRequest
				}
				return err
			}
			if warehouse.Status != "active" {
				return apperrors.ErrInvalidRequest
			}
		}
	}
	return nil
}

func (s *Service) applyReceipt(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	expected := aggregatePurchaseQuantities(doc.Items)
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				stock = &inventorymodel.InventoryItem{ProductID: key.productID, WarehouseID: key.warehouseID, QuantityOnHand: 0, AvailableQuantity: 0, Status: "active"}
				if err := s.inventoryRepo.Create(ctx, stock); err != nil {
					return err
				}
			} else {
				return err
			}
		}
		newQty := stock.QuantityOnHand + qty
		newAvailable := stock.AvailableQuantity + qty
		avgCost := stock.AverageCost
		if stock.QuantityOnHand == 0 {
			avgCost = averageUnitCost(stock, qty, doc.Items, key)
		} else {
			avgCost = ((avgCost * float64(stock.QuantityOnHand)) + (averageUnitCost(stock, qty, doc.Items, key) * float64(qty))) / float64(stock.QuantityOnHand+qty)
		}
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "receipt", Reference: doc.DocumentNumber, Quantity: qty, UnitCost: averageUnitCost(stock, qty, doc.Items, key), Notes: "Purchase receipt", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "averageCost": avgCost, "transactions": transactions}); err != nil {
			return err
		}
		if s.productRepo != nil {
			if err := s.productRepo.Update(ctx, key.productID, bson.M{"costPrice": avgCost, "lastPurchaseCost": averageUnitCost(stock, qty, doc.Items, key)}); err != nil {
				return err
			}
			if err := s.adjustProductStock(ctx, key.productID, qty); err != nil {
				return err
			}
		}
	}
	if s.supplierRepo != nil {
		if err := s.adjustSupplierBalance(ctx, doc.SupplierID, doc.TotalAmount); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reverseReceipt(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	expected := aggregatePurchaseQuantities(doc.Items)
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			return err
		}
		var received int64
		for _, movement := range stock.Transactions {
			if movement.Type == "receipt" && movement.Reference == doc.DocumentNumber {
				received += movement.Quantity
			}
		}
		if received != qty {
			return apperrors.ErrConflict
		}
	}
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			return err
		}
		newQty := stock.QuantityOnHand - qty
		newAvailable := stock.AvailableQuantity - qty
		if newQty < 0 || newAvailable < 0 {
			return apperrors.ErrConflict
		}
		receiptCost := 0.0
		for _, movement := range stock.Transactions {
			if movement.Type == "receipt" && movement.Reference == doc.DocumentNumber {
				receiptCost += float64(movement.Quantity) * movement.UnitCost
			}
		}
		remainingValue := float64(stock.QuantityOnHand)*stock.AverageCost - receiptCost
		if remainingValue < -1e-8 {
			return apperrors.ErrConflict
		}
		if math.Abs(remainingValue) < 1e-8 {
			remainingValue = 0
		}
		newAverageCost := 0.0
		if newQty > 0 {
			newAverageCost = remainingValue / float64(newQty)
		}
		reversal := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "receipt_reversal", Reference: doc.DocumentNumber, Quantity: qty, UnitCost: stock.AverageCost, Notes: "Purchase receipt reversal", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, reversal)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "averageCost": newAverageCost, "transactions": transactions}); err != nil {
			return err
		}
		if s.productRepo != nil {
			if err := s.productRepo.Update(ctx, key.productID, bson.M{"costPrice": newAverageCost}); err != nil {
				return err
			}
			if err := s.adjustProductStock(ctx, key.productID, -qty); err != nil {
				return err
			}
		}
	}
	if s.supplierRepo != nil {
		if err := s.adjustSupplierBalance(ctx, doc.SupplierID, -doc.TotalAmount); err != nil {
			return err
		}
	}
	return s.createReversalAccountingEntry(ctx, doc)
}

func averageUnitCost(stock *inventorymodel.InventoryItem, qty int64, items []purchasesmodel.PurchaseItem, key productWarehouseKey) float64 {
	var totalQty int64
	var totalCost float64
	for _, item := range items {
		if item.ProductID == key.productID && item.WarehouseID == key.warehouseID {
			totalQty += item.Quantity
			totalCost += float64(item.Quantity) * item.UnitCost
		}
	}
	if totalQty > 0 {
		return totalCost / float64(totalQty)
	}
	if stock != nil {
		return stock.AverageCost
	}
	return 0
}

type productWarehouseKey struct {
	productID   primitive.ObjectID
	warehouseID primitive.ObjectID
}

func aggregatePurchaseQuantities(items []purchasesmodel.PurchaseItem) map[productWarehouseKey]int64 {
	result := make(map[productWarehouseKey]int64)
	for _, item := range items {
		key := productWarehouseKey{productID: item.ProductID, warehouseID: item.WarehouseID}
		result[key] += item.Quantity
	}
	return result
}

func validPurchaseDocumentType(docType string) bool {
	switch docType {
	case string(purchasesmodel.DocumentTypeRequest),
		string(purchasesmodel.DocumentTypeOrder),
		string(purchasesmodel.DocumentTypeReceipt),
		string(purchasesmodel.DocumentTypeInvoice),
		string(purchasesmodel.DocumentTypeReturn):
		return true
	default:
		return false
	}
}

func (s *Service) nextDocumentNumber(docType string) string {
	prefix := "PO"
	if docType != "" {
		prefix = strings.ToUpper(docType)
	}
	return fmt.Sprintf("%s-%s-%03d", prefix, time.Now().UTC().Format("20060102"), time.Now().UTC().UnixNano()%1000)
}

func (s *Service) subtotal(items []purchasesmodel.PurchaseItem) float64 {
	total := 0.0
	for _, item := range items {
		total += float64(item.Quantity) * item.UnitCost
	}
	return total
}

func (s *Service) createAccountingEntry(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	if s.accountsRepo == nil {
		return nil
	}
	inventoryAccount, err := s.ensureAccount(ctx, "INV", "Inventory", "asset")
	if err != nil {
		return err
	}
	payableAccount, err := s.ensureAccount(ctx, "AP", "Accounts Payable", "liability")
	if err != nil {
		return err
	}
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID, EntryType: "purchase_receipt", Notes: "Purchase receipt posting", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: inventoryAccount, Debit: doc.TotalAmount, Narration: "Inventory receipt"}, {AccountID: payableAccount, Credit: doc.TotalAmount, Narration: "Supplier liability"}}}
	if err := s.accountsRepo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		if err := s.accountsRepo.AdjustAccountBalance(ctx, line.AccountID, line.Debit-line.Credit); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) createReversalAccountingEntry(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	if s.accountsRepo == nil {
		return nil
	}
	inventoryAccount, err := s.ensureAccount(ctx, "INV", "Inventory", "asset")
	if err != nil {
		return err
	}
	payableAccount, err := s.ensureAccount(ctx, "AP", "Accounts Payable", "liability")
	if err != nil {
		return err
	}
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID, EntryType: "purchase_reversal", Notes: "Purchase receipt reversal", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: inventoryAccount, Credit: doc.TotalAmount, Narration: "Reverse inventory receipt"}, {AccountID: payableAccount, Debit: doc.TotalAmount, Narration: "Reverse supplier liability"}}}
	if err := s.accountsRepo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		if err := s.accountsRepo.AdjustAccountBalance(ctx, line.AccountID, line.Debit-line.Credit); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ensureAccount(ctx context.Context, code, name, accountType string) (primitive.ObjectID, error) {
	accounts, _, err := s.accountsRepo.ListAccounts(ctx, query.Params{Search: code, SortBy: "createdAt", SortOrder: -1, Limit: 100})
	if err != nil {
		return primitive.NilObjectID, err
	}
	for _, account := range accounts {
		if account.Code == code {
			return account.ID, nil
		}
	}
	created := &accountsmodel.Account{Code: code, Name: name, AccountType: accountType, Currency: "USD", OpeningBal: 0, Balance: 0, Status: "active"}
	if err := s.accountsRepo.CreateAccount(ctx, created); err != nil {
		return primitive.NilObjectID, err
	}
	return created.ID, nil
}

func (s *Service) adjustProductStock(ctx context.Context, productID primitive.ObjectID, delta int64) error {
	adjuster, ok := s.productRepo.(interface {
		AdjustCurrentStock(context.Context, primitive.ObjectID, int64) error
	})
	if !ok {
		return fmt.Errorf("product repository does not support atomic stock adjustments")
	}
	return adjuster.AdjustCurrentStock(ctx, productID, delta)
}

func (s *Service) adjustSupplierBalance(ctx context.Context, supplierID primitive.ObjectID, delta float64) error {
	adjuster, ok := s.supplierRepo.(interface {
		AdjustOutstandingBalance(context.Context, primitive.ObjectID, float64) error
	})
	if !ok {
		return fmt.Errorf("supplier repository does not support atomic balance adjustments")
	}
	return adjuster.AdjustOutstandingBalance(ctx, supplierID, delta)
}

func (s *Service) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.client == nil {
		return fmt.Errorf("MongoDB client is required for purchase transactions")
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

func (s *Service) updateStatus(ctx context.Context, id primitive.ObjectID, expected string, patch bson.M) error {
	updater, ok := s.repo.(interface {
		UpdateStatus(context.Context, primitive.ObjectID, string, bson.M) error
	})
	if !ok {
		return fmt.Errorf("purchase repository does not support conditional status transitions")
	}
	return updater.UpdateStatus(ctx, id, expected, patch)
}

func (s *Service) softDeleteIfStatus(ctx context.Context, id primitive.ObjectID, expected string) error {
	deleter, ok := s.repo.(interface {
		SoftDeleteIfStatus(context.Context, primitive.ObjectID, string) error
	})
	if !ok {
		return fmt.Errorf("purchase repository does not support conditional deletion")
	}
	return deleter.SoftDeleteIfStatus(ctx, id, expected)
}

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "PurchaseDocument", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}

func (s *Service) recordRequired(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) error {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return nil
	}
	actorID := auditCtx.ActorID
	return s.audit.Record(ctx, &actorID, action, "PurchaseDocument", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
