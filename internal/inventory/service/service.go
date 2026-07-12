package service

import (
	"context"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	"github.com/manufacturing-erp/backend/internal/inventory/dto"
	"github.com/manufacturing-erp/backend/internal/inventory/model"
	"github.com/manufacturing-erp/backend/internal/inventory/repository"
	inventoryvalidator "github.com/manufacturing-erp/backend/internal/inventory/validator"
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
	repo         repository.Repository
	audit        *auditsvc.Service
	client       *mongo.Client
	accountsRepo accountsrepo.Repository
}

func New(repo repository.Repository, audit *auditsvc.Service, optionalDeps ...interface{}) *Service {
	svc := &Service{repo: repo, audit: audit}
	for _, dep := range optionalDeps {
		switch v := dep.(type) {
		case *mongo.Client:
			svc.client = v
		case accountsrepo.Repository:
			svc.accountsRepo = v
		}
	}
	return svc
}

func (s *Service) Create(ctx context.Context, req dto.CreateInventoryRequest, auditCtx AuditContext) (*model.InventoryItem, error) {
	status := req.Status
	if status == "" {
		status = inventoryvalidator.StatusActive
	}
	item := &model.InventoryItem{ProductID: req.ProductID, WarehouseID: req.WarehouseID, QuantityOnHand: req.QuantityOnHand, AvailableQuantity: req.QuantityOnHand, ReservedQuantity: 0, ReorderLevel: req.ReorderLevel, Status: status, Transactions: []model.InventoryTransaction{{ID: primitive.NewObjectID(), Type: "initial", Quantity: req.QuantityOnHand, CreatedAt: time.Now().UTC()}}}
	if err := s.repo.Create(ctx, item); err != nil {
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
	oldItem, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	patch := bson.M{}
	if req.QuantityOnHand != nil {
		if *req.QuantityOnHand < oldItem.ReservedQuantity {
			return apperrors.ErrInvalidRequest
		}
		patch["quantityOnHand"] = *req.QuantityOnHand
		patch["availableQuantity"] = *req.QuantityOnHand - oldItem.ReservedQuantity
		if *req.QuantityOnHand != oldItem.QuantityOnHand {
			oldItem.Transactions = append(oldItem.Transactions, model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "adjustment", Quantity: *req.QuantityOnHand - oldItem.QuantityOnHand, CreatedAt: time.Now().UTC()})
			patch["transactions"] = oldItem.Transactions
		}
	}
	if req.ReorderLevel != nil {
		patch["reorderLevel"] = *req.ReorderLevel
	}
	if req.Status != "" {
		patch["status"] = req.Status
	}
	if len(patch) == 0 {
		return apperrors.ErrInvalidRequest
	}
	if err := s.repo.Update(ctx, id, patch); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Inventory.Edit", id.Hex(), bson.M{"quantityOnHand": oldItem.QuantityOnHand, "status": oldItem.Status}, patch)
	return nil
}

func (s *Service) Delete(ctx context.Context, id primitive.ObjectID, auditCtx AuditContext) error {
	oldItem, err := s.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.record(ctx, auditCtx, "Inventory.Delete", id.Hex(), bson.M{"quantityOnHand": oldItem.QuantityOnHand, "status": oldItem.Status}, nil)
	return nil
}

func (s *Service) AdjustStock(ctx context.Context, productID, warehouseID primitive.ObjectID, delta int64, reason string, auditCtx AuditContext) (*model.InventoryItem, error) {
	var result *model.InventoryItem
	err := s.withTransaction(ctx, func(tx context.Context) error {
		item, err := s.FindByProductAndWarehouse(tx, productID, warehouseID)
		if err != nil {
			return err
		}
		if item.QuantityOnHand+delta < 0 {
			return apperrors.ErrInvalidRequest
		}
		newQty := item.QuantityOnHand + delta
		newAvailable := item.AvailableQuantity + delta
		if newAvailable < 0 {
			newAvailable = 0
		}
		patch := bson.M{"quantityOnHand": newQty, "availableQuantity": newAvailable, "transactions": append(item.Transactions, model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "adjustment", Reference: reason, Quantity: delta, CreatedAt: time.Now().UTC()})}
		if err := s.repo.Update(tx, item.ID, patch); err != nil {
			return err
		}
		result = item
		// create accounting entry for adjustment
		if s.accountsRepo != nil {
			// use average cost if available
			unitCost := item.AverageCost
			amount := float64(delta) * unitCost
			inventoryAccount, aerr := s.ensureAccount(tx, "INV", "Inventory", "asset")
			if aerr == nil {
				adjAccount, aerr2 := s.ensureAccount(tx, "ADJ", "Inventory Adjustment", "expense")
				if aerr2 == nil {
					entry := &accountsmodel.JournalEntry{EntryDate: time.Now().UTC(), Reference: reason, Notes: "Inventory adjustment", Status: "posted", Lines: []accountsmodel.JournalEntryLine{}}
					if delta > 0 {
						entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Debit: amount, Narration: "Inventory increase"}, accountsmodel.JournalEntryLine{AccountID: adjAccount, Credit: amount, Narration: "Adjustment offset"})
					} else {
						// negative delta reduces inventory
						entry.Lines = append(entry.Lines, accountsmodel.JournalEntryLine{AccountID: adjAccount, Debit: -amount, Narration: "Adjustment expense"}, accountsmodel.JournalEntryLine{AccountID: inventoryAccount, Credit: -amount, Narration: "Inventory decrease"})
					}
					if cerr := s.accountsRepo.CreateJournalEntry(tx, entry); cerr != nil {
						return cerr
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ensureAccount(ctx context.Context, code, name, accountType string) (primitive.ObjectID, error) {
	if s.accountsRepo == nil {
		return primitive.NilObjectID, apperrors.ErrNotFound
	}
	accounts, _, err := s.accountsRepo.ListAccounts(ctx, query.Params{Search: code})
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

func (s *Service) TransferStock(ctx context.Context, fromProductID, fromWarehouseID, toWarehouseID primitive.ObjectID, quantity int64, reason string, auditCtx AuditContext) error {
	return s.withTransaction(ctx, func(tx context.Context) error {
		fromStock, err := s.FindByProductAndWarehouse(tx, fromProductID, fromWarehouseID)
		if err != nil {
			return err
		}
		if fromStock.AvailableQuantity < quantity {
			return apperrors.ErrInvalidRequest
		}
		toStock, err := s.FindByProductAndWarehouse(tx, fromProductID, toWarehouseID)
		if err != nil && err != mongo.ErrNoDocuments {
			return err
		}
		if err == mongo.ErrNoDocuments {
			toStock = &model.InventoryItem{ProductID: fromProductID, WarehouseID: toWarehouseID, QuantityOnHand: 0, AvailableQuantity: 0, Status: inventoryvalidator.StatusActive}
			if err := s.repo.Create(tx, toStock); err != nil {
				return err
			}
		}
		fromPatch := bson.M{"quantityOnHand": fromStock.QuantityOnHand - quantity, "availableQuantity": fromStock.AvailableQuantity - quantity, "transactions": append(fromStock.Transactions, model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "transfer", Reference: reason, Quantity: -quantity, CreatedAt: time.Now().UTC()})}
		if err := s.repo.Update(tx, fromStock.ID, fromPatch); err != nil {
			return err
		}
		toPatch := bson.M{"quantityOnHand": toStock.QuantityOnHand + quantity, "availableQuantity": toStock.AvailableQuantity + quantity, "transactions": append(toStock.Transactions, model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "transfer", Reference: reason, Quantity: quantity, CreatedAt: time.Now().UTC()})}
		return s.repo.Update(tx, toStock.ID, toPatch)
	})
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
	_, err = session.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) { return nil, fn(sc) })
	return err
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
			expired := int64(0)
			for _, t := range item.Transactions {
				if t.Type == "reservation" && t.ExpiresAt != nil && t.ExpiresAt.Before(now) {
					expired += t.Quantity
				}
			}
			if expired <= 0 {
				continue
			}
			newReserved := item.ReservedQuantity - expired
			if newReserved < 0 {
				newReserved = 0
			}
			newAvailable := item.QuantityOnHand - newReserved
			releaseTxn := model.InventoryTransaction{ID: primitive.NewObjectID(), Type: "reservation_expire", Reference: "auto-expire", Quantity: expired, Notes: "Expired reservations released", CreatedAt: now}
			transactions := append(item.Transactions, releaseTxn)
			if err := s.repo.Update(tx, item.ID, bson.M{"reservedQuantity": newReserved, "availableQuantity": newAvailable, "transactions": transactions}); err != nil {
				return err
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
