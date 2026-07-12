package service

import (
	"context"
	"fmt"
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
	if len(req.Items) == 0 {
		return nil, apperrors.ErrInvalidRequest
	}
	for _, item := range req.Items {
		if item.Quantity <= 0 || item.UnitCost < 0 {
			return nil, apperrors.ErrInvalidRequest
		}
	}
	docType := strings.ToLower(strings.TrimSpace(req.DocType))
	if docType == "" {
		return nil, apperrors.ErrInvalidRequest
	}
	doc := &purchasesmodel.PurchaseDocument{DocType: docType, DocumentNumber: s.nextDocumentNumber(docType), SupplierID: req.SupplierID, WarehouseID: req.WarehouseID, IssueDate: time.Now().UTC(), Currency: strings.ToUpper(strings.TrimSpace(req.Currency)), Status: string(purchasesmodel.StatusDraft), PaymentStatus: string(purchasesmodel.PaymentPending), Notes: req.Notes}
	if req.IssueDate != nil {
		doc.IssueDate = *req.IssueDate
	}
	if req.DueDate != nil {
		doc.DueDate = *req.DueDate
	}
	if doc.Currency == "" {
		doc.Currency = "USD"
	}
	items := make([]purchasesmodel.PurchaseItem, 0, len(req.Items))
	for _, item := range req.Items {
		lineTotal := float64(item.Quantity) * item.UnitCost
		items = append(items, purchasesmodel.PurchaseItem{ID: primitive.NewObjectID(), ProductID: item.ProductID, WarehouseID: item.WarehouseID, Quantity: item.Quantity, UnitCost: item.UnitCost, Description: item.Description, LineTotal: lineTotal})
	}
	doc.Items = items
	doc.Subtotal = s.subtotal(items)
	doc.TotalAmount = doc.Subtotal
	if err := s.repo.Create(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Purchase.Document.Create", doc.ID.Hex(), nil, bson.M{"number": doc.DocumentNumber})
	return doc, nil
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
		patch["paymentStatus"] = req.PaymentStatus
	}
	if req.Notes != "" {
		patch["notes"] = req.Notes
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if req.Status != "" && req.Status != oldDoc.Status {
		if err := s.handleStatusTransition(ctx, oldDoc, req.Status, patch); err != nil {
			return err
		}
		s.record(ctx, auditCtx, "Purchase.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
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
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Purchase.Document.Delete", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, nil)
	return nil
}

func (s *Service) handleStatusTransition(ctx context.Context, doc *purchasesmodel.PurchaseDocument, newStatus string, patch bson.M) error {
	switch newStatus {
	case string(purchasesmodel.StatusReceived):
		return s.withTransaction(ctx, func(tx context.Context) error {
			if err := s.validateWorkflow(tx, doc); err != nil {
				return err
			}
			if err := s.applyReceipt(tx, doc); err != nil {
				return err
			}
			if err := s.createAccountingEntry(tx, doc); err != nil {
				return err
			}
			return s.repo.Update(tx, doc.ID, patch)
		})
	case string(purchasesmodel.StatusCancelled):
		return s.withTransaction(ctx, func(tx context.Context) error {
			if doc.Status == string(purchasesmodel.StatusReceived) {
				if err := s.reverseReceipt(tx, doc); err != nil {
					return err
				}
			}
			return s.repo.Update(tx, doc.ID, patch)
		})
	default:
		return s.repo.Update(ctx, doc.ID, patch)
	}
}

func (s *Service) validateWorkflow(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	if s.supplierRepo != nil {
		supplier, err := s.supplierRepo.FindByID(ctx, doc.SupplierID)
		if err != nil {
			return err
		}
		if supplier.Status != "active" {
			return apperrors.ErrInvalidRequest
		}
	}
	for _, item := range doc.Items {
		if item.Quantity <= 0 || item.UnitCost < 0 {
			return apperrors.ErrInvalidRequest
		}
		if s.productRepo != nil {
			product, err := s.productRepo.FindByID(ctx, item.ProductID)
			if err != nil {
				return err
			}
			if product.Status != "active" {
				return apperrors.ErrInvalidRequest
			}
		}
		if s.warehouseRepo != nil {
			warehouse, err := s.warehouseRepo.FindByID(ctx, item.WarehouseID)
			if err != nil {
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
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				stock = &inventorymodel.InventoryItem{ProductID: item.ProductID, WarehouseID: item.WarehouseID, QuantityOnHand: 0, AvailableQuantity: 0, Status: "active"}
				if err := s.inventoryRepo.Create(ctx, stock); err != nil {
					return err
				}
			} else {
				return err
			}
		}
		newQty := stock.QuantityOnHand + item.Quantity
		newAvailable := stock.AvailableQuantity + item.Quantity
		avgCost := stock.AverageCost
		if stock.QuantityOnHand == 0 {
			avgCost = item.UnitCost
		} else {
			avgCost = ((avgCost * float64(stock.QuantityOnHand)) + (item.UnitCost * float64(item.Quantity))) / float64(stock.QuantityOnHand+item.Quantity)
		}
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "receipt", Reference: doc.DocumentNumber, Quantity: item.Quantity, UnitCost: item.UnitCost, Notes: "Purchase receipt", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "averageCost": avgCost, "transactions": transactions}); err != nil {
			return err
		}
		if s.productRepo != nil {
			product, err := s.productRepo.FindByID(ctx, item.ProductID)
			if err != nil {
				return err
			}
			if err := s.productRepo.Update(ctx, item.ProductID, bson.M{"costPrice": avgCost, "lastPurchaseCost": item.UnitCost, "currentStock": product.CurrentStock + item.Quantity}); err != nil {
				return err
			}
		}
	}
	if s.supplierRepo != nil {
		supplier, err := s.supplierRepo.FindByID(ctx, doc.SupplierID)
		if err != nil {
			return err
		}
		if err := s.supplierRepo.Update(ctx, doc.SupplierID, bson.M{"outstandingBalance": supplier.OutstandingBalance + doc.TotalAmount}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reverseReceipt(ctx context.Context, doc *purchasesmodel.PurchaseDocument) error {
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			return err
		}
		newQty := stock.QuantityOnHand - item.Quantity
		newAvailable := stock.AvailableQuantity - item.Quantity
		if newQty < 0 {
			newQty = 0
		}
		if newAvailable < 0 {
			newAvailable = 0
		}
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable}); err != nil {
			return err
		}
		if s.productRepo != nil {
			product, err := s.productRepo.FindByID(ctx, item.ProductID)
			if err != nil {
				return err
			}
			if err := s.productRepo.Update(ctx, item.ProductID, bson.M{"currentStock": product.CurrentStock - item.Quantity}); err != nil {
				return err
			}
		}
	}
	if s.supplierRepo != nil {
		supplier, err := s.supplierRepo.FindByID(ctx, doc.SupplierID)
		if err != nil {
			return err
		}
		if err := s.supplierRepo.Update(ctx, doc.SupplierID, bson.M{"outstandingBalance": supplier.OutstandingBalance - doc.TotalAmount}); err != nil {
			return err
		}
	}
	return s.createReversalAccountingEntry(ctx, doc)
}

func (s *Service) nextDocumentNumber(docType string) string {
	prefix := "PO"
	if docType != "" {
		prefix = strings.ToUpper(docType)
	}
	return fmt.Sprintf("%s-%s-%03d", prefix, time.Now().UTC().Format("20060102"), time.Now().UTC().Nanosecond()%1000)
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
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, Notes: "Purchase receipt posting", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: inventoryAccount, Debit: doc.TotalAmount, Narration: "Inventory receipt"}, {AccountID: payableAccount, Credit: doc.TotalAmount, Narration: "Supplier liability"}}}
	if err := s.accountsRepo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		account, err := s.accountsRepo.FindAccountByID(ctx, line.AccountID)
		if err != nil {
			continue
		}
		balance := account.Balance
		if line.Debit > 0 {
			balance += line.Debit
		} else if line.Credit > 0 {
			balance -= line.Credit
		}
		if err := s.accountsRepo.UpdateAccount(ctx, account.ID, bson.M{"balance": balance}); err != nil {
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
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, Notes: "Purchase receipt reversal", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: inventoryAccount, Credit: doc.TotalAmount, Narration: "Reverse inventory receipt"}, {AccountID: payableAccount, Debit: doc.TotalAmount, Narration: "Reverse supplier liability"}}}
	if err := s.accountsRepo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		account, err := s.accountsRepo.FindAccountByID(ctx, line.AccountID)
		if err != nil || account == nil {
			continue
		}
		balance := account.Balance
		if line.Debit > 0 {
			balance += line.Debit
		} else if line.Credit > 0 {
			balance -= line.Credit
		}
		if err := s.accountsRepo.UpdateAccount(ctx, account.ID, bson.M{"balance": balance}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ensureAccount(ctx context.Context, code, name, accountType string) (primitive.ObjectID, error) {
	accounts, _, err := s.accountsRepo.ListAccounts(ctx, query.Params{Search: code})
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

func (s *Service) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.client == nil {
		return fn(ctx)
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

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "PurchaseDocument", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
