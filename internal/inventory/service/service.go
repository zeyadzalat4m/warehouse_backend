package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	"github.com/manufacturing-erp/backend/internal/inventory/dto"
	"github.com/manufacturing-erp/backend/internal/inventory/model"
	"github.com/manufacturing-erp/backend/internal/inventory/repository"
	inventoryvalidator "github.com/manufacturing-erp/backend/internal/inventory/validator"
	productsrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	productvalidator "github.com/manufacturing-erp/backend/internal/products/validator"
	warehousesrepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	warehousevalidator "github.com/manufacturing-erp/backend/internal/warehouses/validator"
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
	repo           repository.Repository
	operations     operationRepository
	audit          *auditsvc.Service
	client         *mongo.Client
	accountsRepo   accountsrepo.Repository
	productsRepo   productsrepo.Repository
	warehousesRepo warehousesrepo.Repository
}

func New(repo repository.Repository, audit *auditsvc.Service, optionalDeps ...interface{}) *Service {
	svc := &Service{repo: repo, audit: audit}
	if operations, ok := repo.(operationRepository); ok {
		svc.operations = operations
	}
	for _, dep := range optionalDeps {
		switch v := dep.(type) {
		case *mongo.Client:
			svc.client = v
		case accountsrepo.Repository:
			svc.accountsRepo = v
		case productsrepo.Repository:
			svc.productsRepo = v
		case warehousesrepo.Repository:
			svc.warehousesRepo = v
		}
	}
	return svc
}

func (s *Service) Create(ctx context.Context, req dto.CreateInventoryRequest, auditCtx AuditContext) (*model.InventoryItem, error) {
	if req.ProductID.IsZero() || req.WarehouseID.IsZero() || req.QuantityOnHand < 0 || req.ReorderLevel < 0 {
		return nil, apperrors.ErrInvalidRequest
	}
	status := req.Status
	if status == "" {
		status = inventoryvalidator.StatusActive
	}
	if status != inventoryvalidator.StatusActive && status != inventoryvalidator.StatusInactive {
		return nil, apperrors.ErrInvalidRequest
	}
	item := &model.InventoryItem{ProductID: req.ProductID, WarehouseID: req.WarehouseID, QuantityOnHand: req.QuantityOnHand, AvailableQuantity: req.QuantityOnHand, ReservedQuantity: 0, ReorderLevel: req.ReorderLevel, Status: status, Transactions: []model.InventoryTransaction{{ID: primitive.NewObjectID(), Type: "initial", Quantity: req.QuantityOnHand, CreatedAt: time.Now().UTC()}}}
	if err := s.withTransaction(ctx, func(tx context.Context) error {
		if err := s.validateActiveReferences(tx, req.ProductID, req.WarehouseID); err != nil {
			return err
		}
		if err := s.repo.Create(tx, item); err != nil {
			return err
		}
		if req.QuantityOnHand > 0 {
			return s.productsRepo.AdjustCurrentStock(tx, req.ProductID, req.QuantityOnHand)
		}
		return nil
	}); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, apperrors.ErrConflict
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Inventory.Create", item.ID.Hex(), nil, bson.M{"productId": item.ProductID.Hex(), "warehouseId": item.WarehouseID.Hex()})
	return item, nil
}

func (s *Service) FindByID(ctx context.Context, id primitive.ObjectID) (*model.InventoryItem, error) {
	item, err := s.repo.FindByID(ctx, id)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return item, err
}

func (s *Service) FindByProductAndWarehouse(ctx context.Context, productID, warehouseID primitive.ObjectID) (*model.InventoryItem, error) {
	item, err := s.repo.FindByProductAndWarehouse(ctx, productID, warehouseID)
	if err == mongo.ErrNoDocuments {
		return nil, apperrors.ErrNotFound
	}
	return item, err
}

func (s *Service) List(ctx context.Context, qp query.Params) ([]model.InventoryItem, int64, error) {
	return s.repo.List(ctx, qp)
}

func (s *Service) Update(ctx context.Context, id primitive.ObjectID, req dto.UpdateInventoryRequest, auditCtx AuditContext) error {
	if (req.ReorderLevel != nil && *req.ReorderLevel < 0) ||
		(req.Status != "" && req.Status != inventoryvalidator.StatusActive && req.Status != inventoryvalidator.StatusInactive) {
		return apperrors.ErrInvalidRequest
	}
	oldItem, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.ReorderLevel != nil {
		patch["reorderLevel"] = *req.ReorderLevel
	}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if len(patch) == 0 && req.QuantityOnHand == nil {
		return apperrors.ErrInvalidRequest
	}
	if req.QuantityOnHand != nil && *req.QuantityOnHand < oldItem.ReservedQuantity {
		return apperrors.ErrInvalidRequest
	}
	if req.QuantityOnHand != nil && *req.QuantityOnHand == oldItem.QuantityOnHand && len(patch) == 0 {
		return nil
	}
	if err := s.withTransaction(ctx, func(tx context.Context) error {
		current, err := s.FindByID(tx, id)
		if err != nil {
			return err
		}
		if req.QuantityOnHand != nil && *req.QuantityOnHand != current.QuantityOnHand {
			if *req.QuantityOnHand < current.ReservedQuantity {
				return apperrors.ErrInvalidRequest
			}
			if err := s.validateActiveReferences(tx, current.ProductID, current.WarehouseID); err != nil {
				return err
			}
			delta := *req.QuantityOnHand - current.QuantityOnHand
			movement := model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "adjustment", Reference: "inventory update", Quantity: delta, UnitCost: current.AverageCost, CreatedAt: time.Now().UTC()}
			if err := s.setQuantity(tx, current.ID, current.QuantityOnHand, current.ReservedQuantity, *req.QuantityOnHand, movement); err != nil {
				return err
			}
			if err := s.productsRepo.AdjustCurrentStock(tx, current.ProductID, delta); err != nil {
				return err
			}
			if err := s.postAdjustment(tx, movement, delta, current.AverageCost); err != nil {
				return err
			}
		}
		if len(patch) == 0 {
			return nil
		}
		return s.repo.Update(tx, current.ID, patch)
	}); err != nil {
		return err
	}
	newValue := bson.M{"quantityOnHand": oldItem.QuantityOnHand}
	for key, value := range patch {
		newValue[key] = value
	}
	if req.QuantityOnHand != nil {
		newValue["quantityOnHand"] = *req.QuantityOnHand
	}
	s.record(ctx, auditCtx, "Inventory.Edit", id.Hex(), bson.M{"quantityOnHand": oldItem.QuantityOnHand, "status": oldItem.Status}, newValue)
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldItem, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if oldItem.QuantityOnHand != 0 || oldItem.ReservedQuantity != 0 {
		return apperrors.ErrConflict
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Inventory.Delete", id.Hex(), bson.M{"quantityOnHand": oldItem.QuantityOnHand, "status": oldItem.Status}, nil)
	return nil
}

func (s *Service) AdjustStock(ctx context.Context, productID, warehouseID primitive.ObjectID, delta int64, reason string, auditCtx AuditContext, idempotencyKey string) (*model.InventoryItem, error) {
	if delta == 0 {
		return nil, apperrors.ErrInvalidRequest
	}
	operation, replayed, err := s.prepareOperation(ctx, idempotencyKey, auditCtx.ActorID, "adjustment", struct {
		ProductID   primitive.ObjectID
		WarehouseID primitive.ObjectID
		Delta       int64
		Reason      string
	}{productID, warehouseID, delta, reason})
	if err != nil {
		return nil, err
	}
	if replayed {
		return operation.Result, nil
	}
	var result *model.InventoryItem
	err = s.withTransaction(ctx, func(tx context.Context) error {
		if err := s.operations.CreateOperation(tx, operation); err != nil {
			return err
		}
		if err := s.validateActiveReferences(tx, productID, warehouseID); err != nil {
			return err
		}
		item, err := s.FindByProductAndWarehouse(tx, productID, warehouseID)
		if err != nil {
			return err
		}
		movement := model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "adjustment", Reference: reason, Quantity: delta, UnitCost: item.AverageCost, CreatedAt: time.Now().UTC()}
		if err := s.adjustQuantity(tx, item.ID, delta, movement); err != nil {
			return err
		}
		if err := s.productsRepo.AdjustCurrentStock(tx, productID, delta); err != nil {
			return err
		}
		if err := s.postAdjustment(tx, movement, delta, item.AverageCost); err != nil {
			return err
		}
		result, err = s.FindByID(tx, item.ID)
		if err != nil {
			return err
		}
		return s.operations.CompleteOperation(tx, operation.ID, result)
	})
	if err != nil {
		stored, found, lookupErr := s.findOperation(ctx, operation)
		if lookupErr != nil {
			return nil, errors.Join(err, lookupErr)
		}
		if found {
			return stored.Result, nil
		}
		return nil, err
	}
	s.record(ctx, auditCtx, "Inventory.Adjust", result.ID.Hex(), nil, bson.M{"quantityDelta": delta, "reference": reason})
	return result, nil
}

func (s *Service) ensureAccount(ctx context.Context, code, name, accountType string) (primitive.ObjectID, error) {
	if s.accountsRepo == nil {
		return primitive.NilObjectID, apperrors.ErrNotFound
	}
	accounts, _, err := s.accountsRepo.ListAccounts(ctx, query.Params{Search: code, SortBy: "createdAt", SortOrder: -1, Limit: 100})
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
	return created.ID, nil
}

func (s *Service) postAdjustment(ctx context.Context, movement model.InventoryTransaction, delta int64, unitCost float64) error {
	if s.accountsRepo == nil {
		return nil
	}
	if unitCost < 0 || math.IsNaN(unitCost) || math.IsInf(unitCost, 0) {
		return apperrors.ErrInvalidRequest
	}
	amount := math.Abs(float64(delta)) * unitCost
	if amount == 0 {
		return nil
	}
	if math.IsInf(amount, 0) || math.IsNaN(amount) {
		return apperrors.ErrInvalidRequest
	}
	inventoryAccount, err := s.ensureAccount(ctx, "INV", "Inventory", "asset")
	if err != nil {
		return err
	}
	adjustmentAccount, err := s.ensureAccount(ctx, "ADJ", "Inventory Adjustment", "expense")
	if err != nil {
		return err
	}
	entry := &accountsmodel.JournalEntry{
		EntryDate:        time.Now().UTC(),
		Reference:        movement.Reference,
		SourceDocumentID: &movement.ID,
		EntryType:        "inventory_adjustment",
		Notes:            "Inventory adjustment",
		Status:           "posted",
	}
	if delta > 0 {
		entry.Lines = []accountsmodel.JournalEntryLine{
			{AccountID: inventoryAccount, Debit: amount, Narration: "Inventory increase"},
			{AccountID: adjustmentAccount, Credit: amount, Narration: "Adjustment offset"},
		}
	} else {
		entry.Lines = []accountsmodel.JournalEntryLine{
			{AccountID: adjustmentAccount, Debit: amount, Narration: "Adjustment expense"},
			{AccountID: inventoryAccount, Credit: amount, Narration: "Inventory decrease"},
		}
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

func (s *Service) validateActiveReferences(ctx context.Context, productID, warehouseID primitive.ObjectID) error {
	if s.productsRepo == nil || s.warehousesRepo == nil {
		return fmt.Errorf("product and warehouse repositories are required for inventory writes")
	}
	product, err := s.productsRepo.FindByID(ctx, productID)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return apperrors.ErrNotFound
		}
		return err
	}
	if product.Status != productvalidator.StatusActive {
		return apperrors.ErrInvalidRequest
	}
	warehouse, err := s.warehousesRepo.FindByID(ctx, warehouseID)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return apperrors.ErrNotFound
		}
		return err
	}
	if warehouse.Status != warehousevalidator.StatusActive {
		return apperrors.ErrInvalidRequest
	}
	return nil
}

func (s *Service) TransferStock(ctx context.Context, fromProductID, fromWarehouseID, toWarehouseID primitive.ObjectID, quantity int64, reason string, auditCtx AuditContext, idempotencyKey string) error {
	if quantity <= 0 || fromWarehouseID == toWarehouseID {
		return apperrors.ErrInvalidRequest
	}
	operation, replayed, err := s.prepareOperation(ctx, idempotencyKey, auditCtx.ActorID, "transfer", struct {
		ProductID       primitive.ObjectID
		FromWarehouseID primitive.ObjectID
		ToWarehouseID   primitive.ObjectID
		Quantity        int64
		Reason          string
	}{fromProductID, fromWarehouseID, toWarehouseID, quantity, reason})
	if err != nil {
		return err
	}
	if replayed {
		return nil
	}
	err = s.withTransaction(ctx, func(tx context.Context) error {
		if err := s.operations.CreateOperation(tx, operation); err != nil {
			return err
		}
		if err := s.validateActiveReferences(tx, fromProductID, fromWarehouseID); err != nil {
			return err
		}
		if err := s.validateActiveReferences(tx, fromProductID, toWarehouseID); err != nil {
			return err
		}
		fromStock, err := s.FindByProductAndWarehouse(tx, fromProductID, fromWarehouseID)
		if err != nil {
			return err
		}
		if fromStock.Status != inventoryvalidator.StatusActive ||
			fromStock.QuantityOnHand < 0 || fromStock.ReservedQuantity < 0 ||
			fromStock.AvailableQuantity != fromStock.QuantityOnHand-fromStock.ReservedQuantity ||
			fromStock.AvailableQuantity < quantity {
			return apperrors.ErrInvalidRequest
		}
		toStock, err := s.FindByProductAndWarehouse(tx, fromProductID, toWarehouseID)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
			return err
		}
		if errors.Is(err, apperrors.ErrNotFound) {
			toStock = &model.InventoryItem{ProductID: fromProductID, WarehouseID: toWarehouseID, QuantityOnHand: 0, AvailableQuantity: 0, AverageCost: fromStock.AverageCost, Status: inventoryvalidator.StatusActive}
			if err := s.repo.Create(tx, toStock); err != nil {
				return err
			}
		}
		destinationQuantity := toStock.QuantityOnHand + quantity
		destinationAvailable := toStock.AvailableQuantity + quantity
		if toStock.QuantityOnHand < 0 || toStock.AvailableQuantity < 0 ||
			toStock.ReservedQuantity < 0 ||
			toStock.AvailableQuantity != toStock.QuantityOnHand-toStock.ReservedQuantity ||
			toStock.Status != inventoryvalidator.StatusActive ||
			destinationQuantity < toStock.QuantityOnHand || destinationAvailable < toStock.AvailableQuantity ||
			destinationAvailable > destinationQuantity ||
			!validUnitCost(fromStock.AverageCost) || !validUnitCost(toStock.AverageCost) {
			return apperrors.ErrInvalidRequest
		}
		destinationCost := (float64(toStock.QuantityOnHand)*toStock.AverageCost + float64(quantity)*fromStock.AverageCost) / float64(destinationQuantity)
		if math.IsNaN(destinationCost) || math.IsInf(destinationCost, 0) {
			return apperrors.ErrInvalidRequest
		}
		fromMovement := model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "transfer", Reference: reason, Quantity: -quantity, UnitCost: fromStock.AverageCost, CreatedAt: time.Now().UTC()}
		toMovement := model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "transfer", Reference: reason, Quantity: quantity, UnitCost: fromStock.AverageCost, CreatedAt: time.Now().UTC()}
		fromPatch := bson.M{"quantityOnHand": fromStock.QuantityOnHand - quantity, "availableQuantity": fromStock.AvailableQuantity - quantity, "transactions": append(fromStock.Transactions, fromMovement)}
		if err := s.repo.Update(tx, fromStock.ID, fromPatch); err != nil {
			return err
		}
		toPatch := bson.M{"quantityOnHand": destinationQuantity, "availableQuantity": destinationAvailable, "averageCost": destinationCost, "transactions": append(toStock.Transactions, toMovement)}
		return s.repo.Update(tx, toStock.ID, toPatch)
	})
	if err != nil {
		_, found, lookupErr := s.findOperation(ctx, operation)
		if lookupErr != nil {
			return errors.Join(err, lookupErr)
		}
		if found {
			return nil
		}
		return err
	}
	s.record(ctx, auditCtx, "Inventory.Transfer", operation.ID.Hex(), nil, bson.M{"productId": fromProductID.Hex(), "quantity": quantity, "reference": reason})
	return nil
}

type operationRepository interface {
	CreateOperation(context.Context, *model.InventoryOperation) error
	FindOperation(context.Context, primitive.ObjectID, string) (*model.InventoryOperation, error)
	CompleteOperation(context.Context, primitive.ObjectID, *model.InventoryItem) error
}

func (s *Service) prepareOperation(ctx context.Context, key string, actorID primitive.ObjectID, kind string, request any) (*model.InventoryOperation, bool, error) {
	if !validIdempotencyKey(key) {
		return nil, false, apperrors.ErrInvalidRequest
	}
	if s.operations == nil {
		return nil, false, fmt.Errorf("inventory operation repository is required for idempotent writes")
	}
	payload, err := json.Marshal(struct {
		Kind    string
		Request any
	}{Kind: kind, Request: request})
	if err != nil {
		return nil, false, fmt.Errorf("encode inventory operation identity: %w", err)
	}
	keyHash := sha256.Sum256([]byte(key))
	requestHash := sha256.Sum256(payload)
	operation := &model.InventoryOperation{
		ActorID: actorID, KeyHash: hex.EncodeToString(keyHash[:]),
		RequestHash: hex.EncodeToString(requestHash[:]),
	}
	stored, found, err := s.findOperation(ctx, operation)
	if err != nil {
		return nil, false, err
	}
	if found {
		return stored, true, nil
	}
	return operation, false, nil
}

func (s *Service) findOperation(ctx context.Context, operation *model.InventoryOperation) (*model.InventoryOperation, bool, error) {
	stored, err := s.operations.FindOperation(ctx, operation.ActorID, operation.KeyHash)
	if err == nil {
		if stored.RequestHash != operation.RequestHash {
			return nil, false, apperrors.ErrConflict
		}
		return stored, true, nil
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("read inventory idempotency record: %w", err)
}

func validIdempotencyKey(key string) bool {
	if key == "" || len(key) > 128 || strings.TrimSpace(key) != key {
		return false
	}
	for _, character := range key {
		if character < 0x21 || character > 0x7e {
			return false
		}
	}
	return true
}

func validUnitCost(unitCost float64) bool {
	return unitCost >= 0 && !math.IsNaN(unitCost) && !math.IsInf(unitCost, 0)
}

func (s *Service) withTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.client == nil {
		return fmt.Errorf("MongoDB client is required for inventory transactions")
	}
	session, err := s.client.StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) { return nil, fn(sc) })
	return err
}

func (s *Service) setQuantity(ctx context.Context, id primitive.ObjectID, expectedQuantity, expectedReserved, quantity int64, movement model.InventoryTransaction) error {
	updater, ok := s.repo.(interface {
		SetQuantity(context.Context, primitive.ObjectID, int64, int64, int64, model.InventoryTransaction) error
	})
	if !ok {
		return fmt.Errorf("inventory repository does not support conditional quantity updates")
	}
	return updater.SetQuantity(ctx, id, expectedQuantity, expectedReserved, quantity, movement)
}

func (s *Service) adjustQuantity(ctx context.Context, id primitive.ObjectID, delta int64, movement model.InventoryTransaction) error {
	adjuster, ok := s.repo.(interface {
		AdjustQuantity(context.Context, primitive.ObjectID, int64, model.InventoryTransaction) error
	})
	if !ok {
		return fmt.Errorf("inventory repository does not support atomic quantity adjustments")
	}
	return adjuster.AdjustQuantity(ctx, id, delta, movement)
}

// Ledger returns the inventory transaction ledger for a given product and warehouse.
func (s *Service) Ledger(ctx context.Context, productID, warehouseID primitive.ObjectID) ([]model.InventoryTransaction, error) {
	item, err := s.repo.FindByProductAndWarehouse(ctx, productID, warehouseID)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, apperrors.ErrNotFound
		}
		return nil, err
	}
	return item.Transactions, nil
}

// ExpireReservations scans inventory and releases reservations that have expired.
func (s *Service) ExpireReservations(ctx context.Context) error {
	return s.withTransaction(ctx, func(tx context.Context) error {
		items, _, err := s.repo.List(tx, query.Params{})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, item := range items {
			reservations := make(map[string]int64)
			for _, t := range item.Transactions {
				if t.Type == "reservation" && t.ExpiresAt != nil && t.ExpiresAt.Before(now) {
					reservations[t.ReservedBy] += t.Quantity
				}
				if (t.Type == "reservation_release" || t.Type == "reservation_expire") && t.ReservedBy != "" {
					reservations[t.ReservedBy] -= t.Quantity
				}
			}
			for reservedBy, expired := range reservations {
				if expired <= 0 {
					continue
				}
				if item.ReservedQuantity < expired {
					return apperrors.ErrConflict
				}
				newReserved := item.ReservedQuantity - expired
				newAvailable := item.QuantityOnHand - newReserved
				releaseTxn := model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "reservation_expire", Reference: reservedBy, ReservedBy: reservedBy, Quantity: expired, Notes: "Expired reservations released", CreatedAt: now}
				item.Transactions = append(item.Transactions, releaseTxn)
				if err := s.repo.Update(tx, item.ID, bson.M{"reservedQuantity": newReserved, "availableQuantity": newAvailable, "transactions": item.Transactions}); err != nil {
					return err
				}
				item.ReservedQuantity = newReserved
			}
		}
		return nil
	})
}

func (s *Service) record(ctx context.Context, auditCtx AuditContext, action, entityID string, oldValue, newValue bson.M) {
	if s.audit == nil || auditCtx.ActorID.IsZero() {
		return
	}
	actorID := auditCtx.ActorID
	s.audit.Record(ctx, &actorID, action, "Inventory", entityID, auditCtx.IP, auditCtx.UserAgent, oldValue, newValue)
}
