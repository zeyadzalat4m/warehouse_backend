package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	customersrepo "github.com/manufacturing-erp/backend/internal/customers/repository"
	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	productsrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	"github.com/manufacturing-erp/backend/internal/sales/dto"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	"github.com/manufacturing-erp/backend/internal/sales/repository"
	warehousesrepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	"github.com/manufacturing-erp/backend/pkg/errors"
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
	customerRepo  customersrepo.Repository
	warehouseRepo warehousesrepo.Repository
	client        *mongo.Client
}

func New(repo repository.Repository, inventoryRepo inventoryrepo.Repository, audit *auditsvc.Service, accountsRepo accountsrepo.Repository, optionalDeps ...interface{}) *Service {
	svc := &Service{repo: repo, inventoryRepo: inventoryRepo, audit: audit, accountsRepo: accountsRepo}
	for _, dep := range optionalDeps {
		switch v := dep.(type) {
		case productsrepo.Repository:
			svc.productRepo = v
		case customersrepo.Repository:
			svc.customerRepo = v
		case warehousesrepo.Repository:
			svc.warehouseRepo = v
		case *mongo.Client:
			svc.client = v
		}
	}
	return svc
}

func (s *Service) Create(ctx context.Context, req dto.CreateSalesDocumentRequest, auditCtx AuditContext) (*salesmodel.SalesDocument, error) {
	if len(req.Items) == 0 {
		return nil, errors.ErrInvalidRequest
	}
	docType := strings.ToLower(strings.TrimSpace(req.DocType))
	if docType == "" {
		return nil, errors.ErrInvalidRequest
	}
	items := make([]salesmodel.SalesItem, 0, len(req.Items))
	for _, item := range req.Items {
		if item.Quantity <= 0 || item.UnitPrice < 0 {
			return nil, errors.ErrInvalidRequest
		}
		lineTotal := float64(item.Quantity) * item.UnitPrice
		items = append(items, salesmodel.SalesItem{ID: primitive.NewObjectID(), ProductID: item.ProductID, WarehouseID: item.WarehouseID, Quantity: item.Quantity, UnitPrice: item.UnitPrice, DiscountRate: item.DiscountRate, TaxRate: item.TaxRate, Description: item.Description, LineTotal: lineTotal})
	}
	if docType != string(salesmodel.DocumentTypeQuotation) && docType != string(salesmodel.DocumentTypeReturn) {
		if err := s.ensureAvailableStock(ctx, items); err != nil {
			return nil, err
		}
	}
	number := s.nextDocumentNumber(ctx, docType)
	now := time.Now().UTC()
	dueDate := now.Add(30 * 24 * time.Hour)
	doc := &salesmodel.SalesDocument{DocType: docType, DocumentNumber: number, CustomerID: req.CustomerID, WarehouseID: req.WarehouseID, IssueDate: now, DueDate: dueDate, Currency: strings.ToUpper(strings.TrimSpace(req.Currency)), Status: string(salesmodel.StatusDraft), PaymentStatus: string(salesmodel.PaymentPending), DiscountRate: req.DiscountRate, TaxRate: req.TaxRate, Notes: req.Notes}
	if req.IssueDate != nil {
		doc.IssueDate = *req.IssueDate
	}
	if req.DueDate != nil {
		doc.DueDate = *req.DueDate
	} else if doc.DueDate.IsZero() {
		doc.DueDate = doc.IssueDate.Add(30 * 24 * time.Hour)
	}
	if doc.Currency == "" {
		doc.Currency = "USD"
	}
	doc.Items = items
	doc.Subtotal = s.subtotal(items)
	doc.DiscountAmount = s.discountAmount(doc.Subtotal, doc.DiscountRate)
	doc.TaxAmount = s.taxAmount(doc.Subtotal-doc.DiscountAmount, doc.TaxRate)
	doc.TotalAmount = doc.Subtotal - doc.DiscountAmount + doc.TaxAmount
	if err := s.repo.Create(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, errors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Sales.Document.Create", doc.ID.Hex(), nil, bson.M{"number": doc.DocumentNumber})
	return doc, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*salesmodel.SalesDocument, error) {
	doc, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, errors.ErrNotFound
	}
	return doc, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]salesmodel.SalesDocument, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateSalesDocumentRequest, auditCtx AuditContext) error {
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
	if req.DiscountRate != nil {
		patch["discountRate"] = *req.DiscountRate
	}
	if req.TaxRate != nil {
		patch["taxRate"] = *req.TaxRate
	}
	if req.Notes != "" {
		patch["notes"] = req.Notes
	}
	if len(patch) == 0 {
		return errors.ErrInvalidRequest
	}
	if req.Status != "" && req.Status != oldDoc.Status {
		if err := s.handleStatusTransition(ctx, oldDoc, req.Status, patch, auditCtx); err != nil {
			return err
		}
		s.record(ctx, auditCtx, "Sales.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
		return nil
	}
	if err := s.repo.Update(ctx, id, patch); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Sales.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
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
	s.record(ctx, auditCtx, "Sales.Document.Delete", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, nil)
	return nil
}

func (s *Service) ensureAvailableStock(ctx context.Context, items []salesmodel.SalesItem) error {
	for _, item := range items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				return errors.ErrInvalidRequest
			}
			return err
		}
		if s.availableQuantity(stock) < item.Quantity {
			return errors.ErrInvalidRequest
		}
	}
	return nil
}

func (s *Service) handleStatusTransition(ctx context.Context, doc *salesmodel.SalesDocument, newStatus string, patch bson.M, auditCtx AuditContext) error {
	switch newStatus {
	case string(salesmodel.StatusApproved):
		return s.approveDocument(ctx, doc, patch, auditCtx)
	case string(salesmodel.StatusInvoiced):
		if err := s.validateWorkflow(ctx, doc); err != nil {
			return err
		}
		if err := s.reserveInventory(ctx, doc); err != nil {
			return err
		}
		if err := s.consumeInventory(ctx, doc); err != nil {
			return err
		}
		if err := s.createAccountingEntry(ctx, doc); err != nil {
			return err
		}
		if err := s.updateCustomerBalance(ctx, doc, false); err != nil {
			return err
		}
		return s.repo.Update(ctx, doc.ID, patch)
	case string(salesmodel.StatusCancelled), string(salesmodel.StatusDraft):
		if doc.Status == string(salesmodel.StatusInvoiced) {
			if err := s.reverseInvoice(ctx, doc); err != nil {
				return err
			}
			return s.repo.Update(ctx, doc.ID, patch)
		}
		if doc.Status == string(salesmodel.StatusApproved) {
			if err := s.releaseReservation(ctx, doc); err != nil {
				return err
			}
			return s.repo.Update(ctx, doc.ID, patch)
		}
		return s.repo.Update(ctx, doc.ID, patch)
	default:
		return s.repo.Update(ctx, doc.ID, patch)
	}
}

func (s *Service) approveDocument(ctx context.Context, doc *salesmodel.SalesDocument, patch bson.M, auditCtx AuditContext) error {
	if err := s.validateCustomer(ctx, doc); err != nil {
		fmt.Println("validateCustomer:", err)
		return err
	}
	if err := s.validateProducts(ctx, doc); err != nil {
		fmt.Println("validateProducts:", err)
		return err
	}
	if err := s.validateWarehouses(ctx, doc); err != nil {
		fmt.Println("validateWarehouses:", err)
		return err
	}
	if err := s.verifyInventoryQuantities(ctx, doc); err != nil {
		fmt.Println("verifyInventoryQuantities:", err)
		return err
	}
	if err := s.deductInventory(ctx, doc); err != nil {
		fmt.Println("deductInventory:", err)
		return err
	}
	if err := s.updateProductCurrentStock(ctx, doc); err != nil {
		fmt.Println("updateProductCurrentStock:", err)
		return err
	}
	if err := s.updateCustomerBalance(ctx, doc, false); err != nil {
		fmt.Println("updateCustomerBalance:", err)
		return err
	}
	if err := s.createAccountingEntry(ctx, doc); err != nil {
		fmt.Println("createAccountingEntry:", err)
		return err
	}
	if err := s.saveAuditLog(ctx, auditCtx, doc); err != nil {
		fmt.Println("saveAuditLog:", err)
		return err
	}
	fmt.Println("10. update status")
	return s.repo.Update(ctx, doc.ID, patch)
}

func (s *Service) validateCustomer(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.customerRepo == nil {
		return nil
	}
	customer, err := s.customerRepo.FindByID(ctx, doc.CustomerID)
	if err != nil {
		return err
	}
	if customer.Status != "active" {
		return errors.ErrInvalidRequest
	}
	if customer.CreditLimit > 0 && customer.CurrentBalance+doc.TotalAmount > customer.CreditLimit {
		return errors.ErrInvalidRequest
	}
	return nil
}

func (s *Service) validateProducts(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		if s.productRepo == nil {
			continue
		}
		product, err := s.productRepo.FindByID(ctx, item.ProductID)
		if err != nil {
			return err
		}
		if product.Status != "active" {
			return errors.ErrInvalidRequest
		}
	}
	return nil
}

func (s *Service) validateWarehouses(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		if s.warehouseRepo == nil {
			continue
		}
		warehouse, err := s.warehouseRepo.FindByID(ctx, item.WarehouseID)
		if err != nil {
			return err
		}
		if warehouse.Status != "active" {
			return errors.ErrInvalidRequest
		}
	}
	return nil
}

func (s *Service) verifyInventoryQuantities(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		if s.inventoryRepo == nil {
			continue
		}
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				return errors.ErrInvalidRequest
			}
			return err
		}
		if s.availableQuantity(stock) < item.Quantity {
			return errors.ErrInvalidRequest
		}
	}
	return nil
}

func (s *Service) deductInventory(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			return err
		}
		newQty := stock.QuantityOnHand - item.Quantity
		newAvailable := stock.AvailableQuantity - item.Quantity
		if newAvailable < 0 {
			newAvailable = 0
		}
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sale", Reference: doc.DocumentNumber, Quantity: item.Quantity, UnitCost: stock.AverageCost, Notes: "Sales approval", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) updateProductCurrentStock(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		if s.productRepo == nil {
			continue
		}
		product, err := s.productRepo.FindByID(ctx, item.ProductID)
		if err != nil {
			return err
		}
		if err := s.productRepo.Update(ctx, item.ProductID, bson.M{"currentStock": product.CurrentStock - item.Quantity}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) saveAuditLog(ctx context.Context, auditCtx AuditContext, doc *salesmodel.SalesDocument) error {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return nil
	}
	s.record(ctx, auditCtx, "Sales.Document.Approved", doc.ID.Hex(), bson.M{"status": string(salesmodel.StatusDraft)}, bson.M{"status": string(salesmodel.StatusApproved), "documentNumber": doc.DocumentNumber})
	return nil
}

func (s *Service) validateWorkflow(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.customerRepo != nil {
		customer, err := s.customerRepo.FindByID(ctx, doc.CustomerID)
		if err != nil {
			return err
		}
		if customer.Status != "active" {
			return errors.ErrInvalidRequest
		}
		if customer.CreditLimit > 0 && customer.CurrentBalance+doc.TotalAmount > customer.CreditLimit {
			return errors.ErrInvalidRequest
		}
	}
	for _, item := range doc.Items {
		if s.productRepo != nil {
			product, err := s.productRepo.FindByID(ctx, item.ProductID)
			if err != nil {
				return err
			}
			if product.Status != "active" {
				return errors.ErrInvalidRequest
			}
		}
		if s.warehouseRepo != nil {
			warehouse, err := s.warehouseRepo.FindByID(ctx, item.WarehouseID)
			if err != nil {
				return err
			}
			if warehouse.Status != "active" {
				return errors.ErrInvalidRequest
			}
		}
		if s.inventoryRepo != nil {
			stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
			if err != nil {
				if err == mongo.ErrNoDocuments {
					return errors.ErrInvalidRequest
				}
				return err
			}
			if s.availableQuantity(stock) < item.Quantity {
				return errors.ErrInvalidRequest
			}
		}
	}
	return nil
}

func (s *Service) reserveInventory(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			return err
		}
		if s.availableQuantity(stock) < item.Quantity {
			return errors.ErrInvalidRequest
		}
		newReserved := stock.ReservedQuantity + item.Quantity
		newAvailable := stock.QuantityOnHand - newReserved
		if stock.AvailableQuantity > 0 {
			newAvailable = stock.AvailableQuantity - item.Quantity
		}
		expires := time.Now().UTC().Add(24 * time.Hour)
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "reservation", Reference: doc.DocumentNumber, Quantity: item.Quantity, UnitCost: stock.AverageCost, Notes: "Sales reservation", ReservedBy: doc.DocumentNumber, ExpiresAt: &expires, CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"reservedQuantity": newReserved, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) consumeInventory(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			return err
		}
		if stock.QuantityOnHand < item.Quantity {
			return errors.ErrInvalidRequest
		}
		newQty := stock.QuantityOnHand - item.Quantity
		newReserved := stock.ReservedQuantity - item.Quantity
		if newReserved < 0 {
			newReserved = 0
		}
		newAvailable := newQty - newReserved
		if stock.AvailableQuantity > 0 {
			newAvailable = newQty - newReserved
		}
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sale", Reference: doc.DocumentNumber, Quantity: item.Quantity, UnitCost: stock.AverageCost, Notes: "Sales invoice", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "reservedQuantity": newReserved, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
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
	return nil
}

func (s *Service) releaseReservation(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			return err
		}
		newReserved := stock.ReservedQuantity - item.Quantity
		if newReserved < 0 {
			newReserved = 0
		}
		newAvailable := stock.QuantityOnHand - newReserved
		// append a release transaction for audit
		releaseTxn := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "reservation_release", Reference: doc.DocumentNumber, Quantity: item.Quantity, Notes: "Reservation released", ReservedBy: doc.DocumentNumber, CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, releaseTxn)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"reservedQuantity": newReserved, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reverseInvoice(ctx context.Context, doc *salesmodel.SalesDocument) error {
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err != nil {
			return err
		}
		newQty := stock.QuantityOnHand + item.Quantity
		newReserved := stock.ReservedQuantity
		if newReserved > item.Quantity {
			newReserved -= item.Quantity
		} else {
			newReserved = 0
		}
		newAvailable := newQty - newReserved
		reversalTxn := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sale_reversal", Reference: doc.DocumentNumber, Quantity: item.Quantity, UnitCost: stock.AverageCost, Notes: "Sales invoice reversal", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, reversalTxn)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "reservedQuantity": newReserved, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
			return err
		}
	}
	if err := s.updateCustomerBalance(ctx, doc, true); err != nil {
		return err
	}
	return s.createReversalAccountingEntry(ctx, doc)
}

func (s *Service) availableQuantity(stock *inventorymodel.InventoryItem) int64 {
	if stock == nil {
		return 0
	}
	if stock.AvailableQuantity > 0 {
		return stock.AvailableQuantity
	}
	return stock.QuantityOnHand - stock.ReservedQuantity
}

func (s *Service) updateCustomerBalance(ctx context.Context, doc *salesmodel.SalesDocument, reverse bool) error {
	if s.customerRepo == nil {
		return nil
	}
	customer, err := s.customerRepo.FindByID(ctx, doc.CustomerID)
	if err != nil {
		return err
	}
	newBalance := customer.CurrentBalance + doc.TotalAmount
	if reverse {
		newBalance = customer.CurrentBalance - doc.TotalAmount
	}
	if err := s.customerRepo.Update(ctx, doc.CustomerID, bson.M{"currentBalance": newBalance}); err != nil {
		return err
	}
	return nil
}

func (s *Service) nextDocumentNumber(ctx context.Context, docType string) string {
	prefix := "INV"
	switch docType {
	case string(salesmodel.DocumentTypeQuotation):
		prefix = "QTN"
	case string(salesmodel.DocumentTypeOrder):
		prefix = "SO"
	case string(salesmodel.DocumentTypeDelivery):
		prefix = "DLV"
	case string(salesmodel.DocumentTypeReturn):
		prefix = "RET"
	}
	docs, _, err := s.repo.List(ctx, query.Params{Filters: map[string]string{"docType": docType}})
	if err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().Unix())
	}
	return fmt.Sprintf("%s-%s-%03d", prefix, time.Now().UTC().Format("20060102"), len(docs)+1)
}

func (s *Service) subtotal(items []salesmodel.SalesItem) float64 {
	total := 0.0
	for _, item := range items {
		total += float64(item.Quantity) * item.UnitPrice
	}
	return total
}
func (s *Service) discountAmount(subtotal, rate float64) float64 { return subtotal * rate / 100 }
func (s *Service) taxAmount(subtotal, rate float64) float64      { return subtotal * rate / 100 }

func (s *Service) createAccountingEntry(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.accountsRepo == nil {
		return nil
	}
	arAccount, err := s.ensureAccount(ctx, "AR", "Accounts Receivable", "asset")
	if err != nil {
		return err
	}
	revenueAccount, err := s.ensureAccount(ctx, "REV", "Sales Revenue", "income")
	if err != nil {
		return err
	}
	cogsAccount, err := s.ensureAccount(ctx, "COGS", "Cost of Goods Sold", "expense")
	if err != nil {
		return err
	}
	inventoryAccount, err := s.ensureAccount(ctx, "INV", "Inventory", "asset")
	if err != nil {
		return err
	}
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, Notes: "Sales invoice posting", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: arAccount, Debit: doc.TotalAmount, Narration: "Invoice receivable"}, {AccountID: revenueAccount, Credit: doc.TotalAmount, Narration: "Revenue recognition"}}}
	costTotal := 0.0
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err == nil && stock.AverageCost > 0 {
			costTotal += float64(item.Quantity) * stock.AverageCost
		}
	}
	if costTotal > 0 {
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: cogsAccount, Debit: costTotal, Narration: "Cost of goods sold"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Credit: costTotal, Narration: "Inventory reduction"})
	}
	if err := s.accountsRepo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		account, err := s.accountsRepo.FindAccountByID(ctx, line.AccountID)
		if err != nil {
			continue
		}
		if account == nil {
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

func (s *Service) createReversalAccountingEntry(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.accountsRepo == nil {
		return nil
	}
	arAccount, err := s.ensureAccount(ctx, "AR", "Accounts Receivable", "asset")
	if err != nil {
		return err
	}
	revenueAccount, err := s.ensureAccount(ctx, "REV", "Sales Revenue", "income")
	if err != nil {
		return err
	}
	cogsAccount, err := s.ensureAccount(ctx, "COGS", "Cost of Goods Sold", "expense")
	if err != nil {
		return err
	}
	inventoryAccount, err := s.ensureAccount(ctx, "INV", "Inventory", "asset")
	if err != nil {
		return err
	}
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, Notes: "Sales invoice reversal", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: arAccount, Credit: doc.TotalAmount, Narration: "Reverse receivable"}, {AccountID: revenueAccount, Debit: doc.TotalAmount, Narration: "Reverse revenue"}}}
	costTotal := 0.0
	for _, item := range doc.Items {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err == nil && stock.AverageCost > 0 {
			costTotal += float64(item.Quantity) * stock.AverageCost
		}
	}
	if costTotal > 0 {
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: cogsAccount, Credit: costTotal, Narration: "Reverse cost of sales"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Debit: costTotal, Narration: "Restore inventory"})
	}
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
	accounts, _, err := s.accountsRepo.ListAccounts(ctx,
		query.Params{
			Search:    code,
			SortBy:    "createdAt",
			SortOrder: -1})
	if err != nil {
		return primitive.NilObjectID, err
	}
	for _, account := range accounts {
		if account.Code == code {
			return account.ID, nil
		}
	}
	created := &accountsmodel.Account{ID: primitive.NewObjectID(), Code: code, Name: name, AccountType: accountType, Currency: "USD", OpeningBal: 0, Balance: 0, Status: "active"}
	if err := s.accountsRepo.CreateAccount(ctx, created); err != nil {
		return primitive.NilObjectID, err
	}
	// Try to find the created account by code in case the repository did not set the ID
	accounts, _, err = s.accountsRepo.ListAccounts(ctx,
		query.Params{
			Search:    code,
			SortBy:    "createdAt",
			SortOrder: -1})
	if err != nil {
		return primitive.NilObjectID, err
	}
	for _, account := range accounts {
		if account.Code == code {
			return account.ID, nil
		}
	}
	return created.ID, nil
}

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "SalesDocument", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
