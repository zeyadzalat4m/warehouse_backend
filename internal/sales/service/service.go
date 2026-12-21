package service

import (
	"context"
	"fmt"
	"math"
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
		return nil, invalidRequest("at least one sales item is required")
	}
	if !validRate(req.DiscountRate) || !validRate(req.TaxRate) {
		return nil, invalidRequest("discount and tax rates must be between 0 and 100")
	}
	docType := strings.ToLower(strings.TrimSpace(req.DocType))
	if docType == "" {
		return nil, invalidRequest("document type is required")
	}
	items := make([]salesmodel.SalesItem, 0, len(req.Items))
	for _, item := range req.Items {
		if item.Quantity <= 0 || item.UnitPrice < 0 || !finite(item.UnitPrice) ||
			!validRate(item.DiscountRate) || !validRate(item.TaxRate) {
			return nil, invalidRequest("each item must have a positive quantity, a non-negative unit price, and discount and tax rates between 0 and 100")
		}
		lineTotal := float64(item.Quantity) * item.UnitPrice
		if !finite(lineTotal) {
			return nil, invalidRequest("an item total is too large")
		}
		items = append(items, salesmodel.SalesItem{ID: primitive.NewObjectID(), ProductID: item.ProductID, WarehouseID: item.WarehouseID, Quantity: item.Quantity, UnitPrice: item.UnitPrice, DiscountRate: item.DiscountRate, TaxRate: item.TaxRate, Description: item.Description, LineTotal: lineTotal})
	}
	if docType != string(salesmodel.DocumentTypeQuotation) && docType != string(salesmodel.DocumentTypeReturn) {
		if err := s.ensureAvailableStock(ctx, items); err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	dueDate := now.Add(30 * 24 * time.Hour)
	doc := &salesmodel.SalesDocument{DocType: docType, CustomerID: req.CustomerID, WarehouseID: req.WarehouseID, IssueDate: now, DueDate: dueDate, Currency: strings.ToUpper(strings.TrimSpace(req.Currency)), Status: string(salesmodel.StatusDraft), PaymentStatus: string(salesmodel.PaymentPending), DiscountRate: req.DiscountRate, TaxRate: req.TaxRate, Notes: req.Notes}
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
	if !finite(doc.TotalAmount) || doc.TotalAmount < 0 {
		return nil, invalidRequest("sales document total is invalid")
	}
	for attempt := 0; attempt < 10; attempt++ {
		documentNumber, err := s.nextDocumentNumber(ctx, docType)
		if err != nil {
			return nil, err
		}
		doc.DocumentNumber = documentNumber
		if err := s.repo.Create(ctx, doc); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				continue
			}
			return nil, err
		}
		s.record(ctx, auditCtx, "Sales.Document.Create", doc.ID.Hex(), nil, bson.M{"number": doc.DocumentNumber})
		return doc, nil
	}
	return nil, errors.ErrConflict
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
	if req.Status == string(salesmodel.StatusApproved) {
		return errors.ErrInvalidRequest
	}
	patch := bson.M{}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if req.DiscountRate != nil {
		if !validRate(*req.DiscountRate) {
			return errors.ErrInvalidRequest
		}
		patch["discountRate"] = *req.DiscountRate
	}
	if req.TaxRate != nil {
		if !validRate(*req.TaxRate) {
			return errors.ErrInvalidRequest
		}
		patch["taxRate"] = *req.TaxRate
	}
	if req.Notes != "" {
		patch["notes"] = req.Notes
	}
	if len(patch) == 0 {
		return errors.ErrInvalidRequest
	}
	if req.Status != "" {
		if req.Status == oldDoc.Status {
			if len(patch) == 1 {
				return nil
			}
			delete(patch, "status")
			if err := s.applyTotalRecalculation(ctx, id, oldDoc, patch); err != nil {
				return err
			}
			s.record(ctx, auditCtx, "Sales.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
			return nil
		}
		transitionErr := s.withTransaction(ctx, func(tx context.Context) error {
			current, err := s.repo.FindByID(tx, id)
			if err != nil {
				return err
			}
			return s.handleStatusTransition(tx, current, req.Status, patch, auditCtx)
		})
		if transitionErr != nil {
			return transitionErr
		}
		s.record(ctx, auditCtx, "Sales.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
		return nil
	}
	if err := s.applyTotalRecalculation(ctx, id, oldDoc, patch); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Sales.Document.Edit", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, patch)
	return nil
}

func (s *Service) applyTotalRecalculation(ctx context.Context, id primitive.ObjectID, oldDoc *salesmodel.SalesDocument, patch bson.M) error {
	if patch == nil {
		patch = bson.M{}
	}
	hasDiscount := false
	hasTax := false
	if rate, ok := patch["discountRate"]; ok {
		if val, okVal := rate.(float64); okVal {
			if !validRate(val) {
				return errors.ErrInvalidRequest
			}
			hasDiscount = true
		} else {
			return errors.ErrInvalidRequest
		}
	}
	if rate, ok := patch["taxRate"]; ok {
		if val, okVal := rate.(float64); okVal {
			if !validRate(val) {
				return errors.ErrInvalidRequest
			}
			hasTax = true
		} else {
			return errors.ErrInvalidRequest
		}
	}
	if !hasDiscount && !hasTax && len(patch) == 0 {
		return errors.ErrInvalidRequest
	}
	if oldDoc.Status == string(salesmodel.StatusApproved) || oldDoc.Status == string(salesmodel.StatusInvoiced) || oldDoc.Status == string(salesmodel.StatusCancelled) || oldDoc.Status == string(salesmodel.StatusClosed) {
		if hasDiscount || hasTax {
			return errors.ErrInvalidRequest
		}
	}
	current := *oldDoc
	if rate, ok := patch["discountRate"]; ok {
		current.DiscountRate = rate.(float64)
	}
	if rate, ok := patch["taxRate"]; ok {
		current.TaxRate = rate.(float64)
	}
	if note, ok := patch["notes"]; ok {
		current.Notes = note.(string)
	}
	current.Subtotal = s.subtotal(current.Items)
	current.DiscountAmount = s.discountAmount(current.Subtotal, current.DiscountRate)
	current.TaxAmount = s.taxAmount(current.Subtotal-current.DiscountAmount, current.TaxRate)
	current.TotalAmount = current.Subtotal - current.DiscountAmount + current.TaxAmount
	if !finite(current.TotalAmount) || current.TotalAmount < 0 {
		return errors.ErrInvalidRequest
	}
	patch["subtotal"] = current.Subtotal
	patch["discountAmount"] = current.DiscountAmount
	patch["taxAmount"] = current.TaxAmount
	patch["totalAmount"] = current.TotalAmount
	if err := s.repo.Update(ctx, id, patch); err != nil {
		return err
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldDoc, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if oldDoc.Status == string(salesmodel.StatusApproved) || oldDoc.Status == string(salesmodel.StatusInvoiced) {
		return errors.ErrInvalidRequest
	}
	if err := s.softDeleteIfStatus(ctx, id, oldDoc.Status); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Sales.Document.Delete", id.Hex(), bson.M{"number": oldDoc.DocumentNumber, "status": oldDoc.Status}, nil)
	return nil
}

func (s *Service) ApproveFromApproval(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	doc, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if doc.Status != string(salesmodel.StatusDraft) {
		return errors.ErrConflict
	}
	return s.approveDocument(ctx, doc, bson.M{"status": string(salesmodel.StatusApproved)}, auditCtx)
}

func (s *Service) ValidateApprovalInventory(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if doc == nil {
		return invalidRequest("sales document is required for approval")
	}
	if doc.DocType == string(salesmodel.DocumentTypeReturn) {
		return nil
	}
	return s.ensureAvailableStock(ctx, doc.Items)
}

func (s *Service) ensureAvailableStock(ctx context.Context, items []salesmodel.SalesItem) error {
	if s.inventoryRepo == nil {
		return nil
	}
	expected := aggregateSalesQuantities(items)
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			if err == mongo.ErrNoDocuments {
				return invalidRequest("no inventory found for product %s in warehouse %s", key.productID.Hex(), key.warehouseID.Hex())
			}
			return err
		}
		available := s.availableQuantity(stock)
		if available < qty {
			return invalidRequest("insufficient inventory for product %s in warehouse %s: requested %d, available %d", key.productID.Hex(), key.warehouseID.Hex(), qty, available)
		}
	}
	return nil
}

func invalidRequest(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errors.ErrInvalidRequest, fmt.Sprintf(format, args...))
}

func (s *Service) handleStatusTransition(ctx context.Context, doc *salesmodel.SalesDocument, newStatus string, patch bson.M, auditCtx AuditContext) error {
	if newStatus == string(salesmodel.StatusInvoiced) && doc.Status == string(salesmodel.StatusApproved) {
		if err := s.updateStatus(ctx, doc.ID, doc.Status, patch); err != nil {
			return err
		}
		return s.recordRequired(ctx, auditCtx, "Sales.Document.Invoiced", doc.ID.Hex(), bson.M{"status": doc.Status}, bson.M{"status": newStatus})
	}
	if newStatus == string(salesmodel.StatusCancelled) &&
		(doc.Status == string(salesmodel.StatusApproved) || doc.Status == string(salesmodel.StatusInvoiced)) {
		if s.accountsRepo != nil {
			allocated, err := s.accountsRepo.AllocationTotalForDocument(ctx, doc.DocType, doc.ID)
			if err != nil {
				return err
			}
			if allocated > 1e-8 {
				return errors.ErrConflict
			}
		}
		if doc.DocType == string(salesmodel.DocumentTypeReturn) {
			if err := s.reverseReturn(ctx, doc); err != nil {
				return err
			}
		} else {
			if err := s.reverseInvoice(ctx, doc); err != nil {
				return err
			}
		}
		if err := s.updateStatus(ctx, doc.ID, doc.Status, patch); err != nil {
			return err
		}
		return s.recordRequired(ctx, auditCtx, "Sales.Document.Cancelled", doc.ID.Hex(), bson.M{"status": doc.Status}, bson.M{"status": newStatus})
	}
	return errors.ErrInvalidRequest
}

func (s *Service) approveDocument(ctx context.Context, doc *salesmodel.SalesDocument, patch bson.M, auditCtx AuditContext) error {
	if doc.TotalAmount < 0 || !finite(doc.TotalAmount) {
		return invalidRequest("sales document total is invalid")
	}
	if err := s.validateCustomer(ctx, doc); err != nil {
		return err
	}
	if err := s.validateProducts(ctx, doc); err != nil {
		return err
	}
	if err := s.validateWarehouses(ctx, doc); err != nil {
		return err
	}
	if doc.DocType == string(salesmodel.DocumentTypeReturn) {
		if err := s.restoreInventory(ctx, doc); err != nil {
			return err
		}
		if err := s.updateProductCurrentStock(ctx, doc, true); err != nil {
			return err
		}
		if err := s.updateCustomerBalance(ctx, doc, true); err != nil {
			return err
		}
		patch["customerCreditApplied"] = 0
		patch["customerCreditCreated"] = doc.CustomerCreditCreated
		if err := s.createAccountingEntry(ctx, doc); err != nil {
			return err
		}
		if err := s.saveAuditLog(ctx, auditCtx, doc); err != nil {
			return err
		}
		return s.updateStatus(ctx, doc.ID, doc.Status, patch)
	}
	if err := s.verifyInventoryQuantities(ctx, doc); err != nil {
		return err
	}
	if err := s.deductInventory(ctx, doc); err != nil {
		return err
	}
	if err := s.updateProductCurrentStock(ctx, doc, false); err != nil {
		return err
	}
	if err := s.updateCustomerBalance(ctx, doc, false); err != nil {
		return err
	}
	patch["customerCreditApplied"] = doc.CustomerCreditApplied
	switch {
	case doc.TotalAmount-doc.CustomerCreditApplied <= 1e-8:
		patch["paymentStatus"] = string(salesmodel.PaymentPaid)
	case doc.CustomerCreditApplied > 1e-8:
		patch["paymentStatus"] = string(salesmodel.PaymentPartial)
	}
	if err := s.createAccountingEntry(ctx, doc); err != nil {
		return err
	}
	if err := s.saveAuditLog(ctx, auditCtx, doc); err != nil {
		return err
	}
	return s.updateStatus(ctx, doc.ID, doc.Status, patch)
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
		return invalidRequest("customer is inactive")
	}
	if doc.DocType == string(salesmodel.DocumentTypeReturn) {
		return nil
	}
	availableCredit := math.Max(customer.CreditBalance, 0) + math.Max(-customer.CurrentBalance, 0)
	creditApplied := math.Min(availableCredit, doc.TotalAmount)
	if customer.CreditLimit > 0 && math.Max(customer.CurrentBalance, 0)+doc.TotalAmount-creditApplied > customer.CreditLimit {
		return invalidRequest("customer credit limit exceeded")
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
			return invalidRequest("product %s is inactive", product.Name)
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
			return invalidRequest("warehouse %s is inactive", warehouse.Name)
		}
	}
	return nil
}

func (s *Service) verifyInventoryQuantities(ctx context.Context, doc *salesmodel.SalesDocument) error {
	return s.ensureAvailableStock(ctx, doc.Items)
}

func (s *Service) deductInventory(ctx context.Context, doc *salesmodel.SalesDocument) error {
	expected := aggregateSalesQuantities(doc.Items)
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			return err
		}
		if s.availableQuantity(stock) < qty {
			return errors.ErrConflict
		}
		newQty := stock.QuantityOnHand - qty
		newAvailable := s.availableQuantity(stock) - qty
		if newQty < 0 || newAvailable < 0 {
			return errors.ErrConflict
		}
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sale", Reference: doc.DocumentNumber, Quantity: qty, UnitCost: stock.AverageCost, Notes: "Sales approval", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) updateProductCurrentStock(ctx context.Context, doc *salesmodel.SalesDocument, reverse bool) error {
	for _, item := range doc.Items {
		if s.productRepo == nil {
			continue
		}
		adjuster, ok := s.productRepo.(interface {
			AdjustCurrentStock(context.Context, primitive.ObjectID, int64) error
		})
		if !ok {
			return fmt.Errorf("product repository does not support atomic stock adjustments")
		}
		delta := -item.Quantity
		if reverse {
			delta = item.Quantity
		}
		if err := adjuster.AdjustCurrentStock(ctx, item.ProductID, delta); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) restoreInventory(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.inventoryRepo == nil {
		return nil
	}
	expected := aggregateSalesQuantities(doc.Items)
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			return err
		}
		newQty := stock.QuantityOnHand + qty
		newAvailable := s.availableQuantity(stock) + qty
		transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sales_return", Reference: doc.DocumentNumber, Quantity: qty, UnitCost: stock.AverageCost, Notes: "Sales return approval", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, transaction)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) saveAuditLog(ctx context.Context, auditCtx AuditContext, doc *salesmodel.SalesDocument) error {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return nil
	}
	actorID := auditCtx.ActorID
	return s.audit.Record(ctx, &actorID, "Sales.Document.Approved", "SalesDocument", doc.ID.Hex(), auditCtx.IP, auditCtx.UserAgent, bson.M{"status": string(salesmodel.StatusDraft)}, bson.M{"status": string(salesmodel.StatusApproved), "documentNumber": doc.DocumentNumber})
}

func (s *Service) reverseReturn(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.inventoryRepo != nil {
		expected := aggregateSalesQuantities(doc.Items)
		for key, qty := range expected {
			stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
			if err != nil {
				return err
			}
			newQty := stock.QuantityOnHand - qty
			newAvailable := s.availableQuantity(stock) - qty
			if newQty < 0 || newAvailable < 0 {
				return errors.ErrConflict
			}
			transaction := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sales_return_reversal", Reference: doc.DocumentNumber, Quantity: qty, UnitCost: stock.AverageCost, Notes: "Sales return reversal", CreatedAt: time.Now().UTC()}
			transactions := append(stock.Transactions, transaction)
			if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
				return err
			}
			if s.productRepo != nil {
				adjuster, ok := s.productRepo.(interface {
					AdjustCurrentStock(context.Context, primitive.ObjectID, int64) error
				})
				if !ok {
					return fmt.Errorf("product repository does not support atomic stock adjustments")
				}
				if err := adjuster.AdjustCurrentStock(ctx, key.productID, -qty); err != nil {
					return err
				}
			}
		}
	}
	if err := s.updateCustomerBalance(ctx, doc, false); err != nil {
		return err
	}
	return s.createReturnReversalAccountingEntry(ctx, doc)
}

func (s *Service) reverseInvoice(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if _, err := s.postedCostTotal(ctx, doc); err != nil {
		return err
	}
	expected := aggregateSalesQuantities(doc.Items)
	for key, qty := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			return err
		}
		postedQuantity := int64(0)
		for _, movement := range stock.Transactions {
			if movement.Type == "sale" && movement.Reference == doc.DocumentNumber {
				if movement.Quantity <= 0 || movement.UnitCost < 0 || !finite(movement.UnitCost) {
					return errors.ErrConflict
				}
				postedQuantity += movement.Quantity
			}
		}
		if postedQuantity != qty {
			return errors.ErrConflict
		}
		newQty := stock.QuantityOnHand + qty
		newAvailable := s.availableQuantity(stock) + qty
		if newQty < 0 || newAvailable < 0 {
			return errors.ErrConflict
		}
		reversalTxn := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "sale_reversal", Reference: doc.DocumentNumber, Quantity: qty, UnitCost: stock.AverageCost, Notes: "Sales invoice reversal", CreatedAt: time.Now().UTC()}
		transactions := append(stock.Transactions, reversalTxn)
		if err := s.inventoryRepo.Update(ctx, stock.ID, bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "reservedQuantity": stock.ReservedQuantity, "transactions": transactions}); err != nil {
			return err
		}
		for _, item := range doc.Items {
			if item.ProductID == key.productID && item.WarehouseID == key.warehouseID {
				if s.productRepo != nil {
					adjuster, ok := s.productRepo.(interface {
						AdjustCurrentStock(context.Context, primitive.ObjectID, int64) error
					})
					if !ok {
						return fmt.Errorf("product repository does not support atomic stock adjustments")
					}
					if err := adjuster.AdjustCurrentStock(ctx, item.ProductID, item.Quantity); err != nil {
						return err
					}
				}
				break
			}
		}
	}
	if err := s.updateCustomerBalance(ctx, doc, true); err != nil {
		return err
	}
	return s.createReversalAccountingEntry(ctx, doc)
}

func (s *Service) postedCostTotal(ctx context.Context, doc *salesmodel.SalesDocument) (float64, error) {
	expected := aggregateSalesQuantities(doc.Items)
	total := 0.0
	for key, quantity := range expected {
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, key.productID, key.warehouseID)
		if err != nil {
			return 0, err
		}
		var postedQuantity int64
		for _, movement := range stock.Transactions {
			if movement.Type == "sale" && movement.Reference == doc.DocumentNumber {
				postedQuantity += movement.Quantity
				total += float64(movement.Quantity) * movement.UnitCost
			}
		}
		if postedQuantity != quantity {
			return 0, errors.ErrConflict
		}
	}
	return total, nil
}

func (s *Service) availableQuantity(stock *inventorymodel.InventoryItem) int64 {
	if stock == nil {
		return 0
	}
	if stock.AvailableQuantity >= 0 && stock.AvailableQuantity <= stock.QuantityOnHand {
		return stock.AvailableQuantity
	}
	return stock.QuantityOnHand - stock.ReservedQuantity
}

func validRate(rate float64) bool {
	return finite(rate) && rate >= 0 && rate <= 100
}

func aggregateSalesQuantities(items []salesmodel.SalesItem) map[productWarehouseKey]int64 {
	result := make(map[productWarehouseKey]int64)
	for _, item := range items {
		key := productWarehouseKey{productID: item.ProductID, warehouseID: item.WarehouseID}
		result[key] += item.Quantity
	}
	return result
}

type productWarehouseKey struct {
	productID   primitive.ObjectID
	warehouseID primitive.ObjectID
}

func (s *Service) updateCustomerBalance(ctx context.Context, doc *salesmodel.SalesDocument, reverse bool) error {
	if s.customerRepo == nil {
		return nil
	}
	adjuster, ok := s.customerRepo.(interface {
		UpdateBalances(context.Context, primitive.ObjectID, float64, float64, float64, float64) error
	})
	if !ok {
		return fmt.Errorf("customer repository does not support atomic balance and credit adjustments")
	}
	customer, err := s.customerRepo.FindByID(ctx, doc.CustomerID)
	if err != nil {
		return err
	}
	currentDebt := math.Max(customer.CurrentBalance, 0)
	availableCredit := math.Max(customer.CreditBalance, 0) + math.Max(-customer.CurrentBalance, 0)
	if doc.DocType == string(salesmodel.DocumentTypeReturn) {
		if reverse {
			debtReduction := math.Min(currentDebt, doc.TotalAmount)
			doc.CustomerCreditCreated = doc.TotalAmount - debtReduction
			return adjuster.UpdateBalances(
				ctx, doc.CustomerID, customer.CurrentBalance, customer.CreditBalance,
				currentDebt-debtReduction, availableCredit+doc.CustomerCreditCreated,
			)
		}
		if availableCredit+1e-8 < doc.CustomerCreditCreated {
			return errors.ErrConflict
		}
		return adjuster.UpdateBalances(
			ctx, doc.CustomerID, customer.CurrentBalance, customer.CreditBalance,
			currentDebt+doc.TotalAmount-doc.CustomerCreditCreated, availableCredit-doc.CustomerCreditCreated,
		)
	}
	if reverse {
		netCharge := doc.TotalAmount - doc.CustomerCreditApplied
		debtReduction := math.Min(currentDebt, netCharge)
		return adjuster.UpdateBalances(
			ctx, doc.CustomerID, customer.CurrentBalance, customer.CreditBalance,
			currentDebt-debtReduction,
			availableCredit+doc.CustomerCreditApplied+netCharge-debtReduction,
		)
	}
	creditApplied := math.Min(availableCredit, doc.TotalAmount)
	doc.CustomerCreditApplied = creditApplied
	return adjuster.UpdateBalances(
		ctx, doc.CustomerID, customer.CurrentBalance, customer.CreditBalance,
		currentDebt+doc.TotalAmount-creditApplied, availableCredit-creditApplied,
	)
}

func (s *Service) nextDocumentNumber(ctx context.Context, docType string) (string, error) {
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
	docs, _, err := s.repo.List(ctx, query.Params{
		Filters:   map[string]string{"docType": docType},
		SortBy:    "createdAt",
		SortOrder: -1,
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%s-%03d", prefix, time.Now().UTC().Format("20060102"), len(docs)+1), nil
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

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (s *Service) createAccountingEntry(ctx context.Context, doc *salesmodel.SalesDocument) error {
	if s.accountsRepo == nil {
		return nil
	}
	if doc.DocType == string(salesmodel.DocumentTypeReturn) {
		return s.createReturnAccountingEntry(ctx, doc)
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
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID, EntryType: "sales_posting", Notes: "Sales approval posting", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: arAccount, Debit: doc.TotalAmount, Narration: "Invoice receivable"}, {AccountID: revenueAccount, Credit: doc.TotalAmount, Narration: "Revenue recognition"}}}
	costTotal, err := s.postedCostTotal(ctx, doc)
	if err != nil {
		return err
	}
	if costTotal > 0 {
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: cogsAccount, Debit: costTotal, Narration: "Cost of goods sold"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Credit: costTotal, Narration: "Inventory reduction"})
	}
	if err := s.accountsRepo.CreateJournalEntry(ctx, entry); err != nil {
		return err
	}
	for _, line := range entry.Lines {
		if err := s.accountsRepo.AdjustAccountBalance(ctx, line.AccountID, line.Debit-line.Credit); err != nil {
			return err
		}
	}
	if doc.CustomerCreditApplied > 0 {
		creditAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		creditEntry := &accountsmodel.JournalEntry{
			EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID,
			EntryType: "customer_credit_application", Notes: "Apply customer credit to sales document",
			Status: "posted", Lines: []accountsmodel.JournalEntryLine{
				{AccountID: creditAccount, Debit: doc.CustomerCreditApplied, Narration: "Apply customer credit"},
				{AccountID: arAccount, Credit: doc.CustomerCreditApplied, Narration: "Reduce invoice receivable"},
			},
		}
		if err := s.accountsRepo.CreateJournalEntry(ctx, creditEntry); err != nil {
			return err
		}
		for _, line := range creditEntry.Lines {
			if err := s.accountsRepo.AdjustAccountBalance(ctx, line.AccountID, line.Debit-line.Credit); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) createReturnAccountingEntry(ctx context.Context, doc *salesmodel.SalesDocument) error {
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
	costTotal := 0.0
	for _, item := range doc.Items {
		if s.inventoryRepo == nil {
			continue
		}
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err == nil && stock != nil {
			costTotal += float64(item.Quantity) * stock.AverageCost
		}
	}
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID, EntryType: "sales_return_posting", Notes: "Sales return posting", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: arAccount, Credit: doc.TotalAmount - doc.CustomerCreditCreated, Narration: "Reduce receivable for return"}, {AccountID: revenueAccount, Debit: doc.TotalAmount, Narration: "Reverse sales revenue"}}}
	if doc.CustomerCreditCreated > 0 {
		creditAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: creditAccount, Credit: doc.CustomerCreditCreated, Narration: "Create customer credit from return"})
	}
	if costTotal > 0 {
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: cogsAccount, Credit: costTotal, Narration: "Reverse cost of goods sold"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Debit: costTotal, Narration: "Restore inventory"})
	}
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

func (s *Service) createReturnReversalAccountingEntry(ctx context.Context, doc *salesmodel.SalesDocument) error {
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
	costTotal := 0.0
	for _, item := range doc.Items {
		if s.inventoryRepo == nil {
			continue
		}
		stock, err := s.inventoryRepo.FindByProductAndWarehouse(ctx, item.ProductID, item.WarehouseID)
		if err == nil && stock != nil {
			costTotal += float64(item.Quantity) * stock.AverageCost
		}
	}
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID, EntryType: "sales_return_reversal", Notes: "Sales return reversal", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: arAccount, Debit: doc.TotalAmount - doc.CustomerCreditCreated, Narration: "Restore receivable"}, {AccountID: revenueAccount, Credit: doc.TotalAmount, Narration: "Restore sales revenue"}}}
	if doc.CustomerCreditCreated > 0 {
		creditAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: creditAccount, Debit: doc.CustomerCreditCreated, Narration: "Reverse customer credit from return"})
	}
	if costTotal > 0 {
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: cogsAccount, Debit: costTotal, Narration: "Reverse original return expense"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Credit: costTotal, Narration: "Remove returned inventory from stock"})
	}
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
	entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: doc.DocumentNumber, SourceDocumentID: &doc.ID, EntryType: "sales_reversal", Notes: "Sales approval reversal", Status: "posted", Lines: []accountsmodel.JournalEntryLine{{AccountID: arAccount, Credit: doc.TotalAmount, Narration: "Reverse receivable"}, {AccountID: revenueAccount, Debit: doc.TotalAmount, Narration: "Reverse revenue"}}}
	if doc.CustomerCreditApplied > 0 {
		creditAccount, err := s.ensureAccount(ctx, "UNAPPLIED_AR", "Unapplied Customer Receipts", "liability")
		if err != nil {
			return err
		}
		entry.Lines = append(entry.Lines,
			accountsmodel.JournalEntryLine{AccountID: arAccount, Debit: doc.CustomerCreditApplied, Narration: "Restore invoice receivable"},
			accountsmodel.JournalEntryLine{AccountID: creditAccount, Credit: doc.CustomerCreditApplied, Narration: "Restore customer credit"},
		)
	}
	costTotal, err := s.postedCostTotal(ctx, doc)
	if err != nil {
		return err
	}
	if costTotal > 0 {
		entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: cogsAccount, Credit: costTotal, Narration: "Reverse cost of sales"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Debit: costTotal, Narration: "Restore inventory"})
	}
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
	accounts, _, err := s.accountsRepo.ListAccounts(ctx,
		query.Params{
			Search:    code,
			Limit:     100,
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

func (s *Service) recordRequired(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) error {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return nil
	}
	actorID := auditCtx.ActorID
	return s.audit.Record(ctx, &actorID, action, "SalesDocument", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}

func (s *Service) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.client == nil {
		return fmt.Errorf("MongoDB client is required for sales transactions")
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
		return fmt.Errorf("sales repository does not support conditional status transitions")
	}
	return updater.UpdateStatus(ctx, id, expected, patch)
}

func (s *Service) softDeleteIfStatus(ctx context.Context, id primitive.ObjectID, expected string) error {
	deleter, ok := s.repo.(interface {
		SoftDeleteIfStatus(context.Context, primitive.ObjectID, string) error
	})
	if !ok {
		return fmt.Errorf("sales repository does not support conditional deletion")
	}
	return deleter.SoftDeleteIfStatus(ctx, id, expected)
}
