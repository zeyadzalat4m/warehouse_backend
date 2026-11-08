package integration

import (
	"context"
	"errors"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventorysvc "github.com/manufacturing-erp/backend/internal/inventory/service"
	warehousemodel "github.com/manufacturing-erp/backend/internal/warehouses/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestIntegrationInventoryIdempotencyHTTPContract(t *testing.T) {
	f := newFixture(t)
	api, token := newDashboardTestAPI(t, f)
	productID, fromWarehouseID, _ := f.createStock(t, 10, 2)
	destination := &warehousemodel.Warehouse{
		Code: "W-" + primitive.NewObjectID().Hex(), Name: "HTTP Destination", Status: "active",
	}
	if err := f.warehouseRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}

	adjustment := map[string]any{
		"productId": productID.Hex(), "warehouseId": fromWarehouseID.Hex(), "delta": 2, "reason": "HTTP adjustment",
	}
	api.requireStatus(t, http.StatusBadRequest, http.MethodPost, "/api/v1/inventory/adjustments", token, adjustment, nil)
	api.requireStatus(t, http.StatusBadRequest, http.MethodPost, "/api/v1/inventory/adjustments", token, adjustment, map[string]string{"Idempotency-Key": " "})
	api.requireStatus(t, http.StatusBadRequest, http.MethodPost, "/api/v1/inventory/adjustments", token, adjustment, map[string]string{"Idempotency-Key": strings.Repeat("k", 129)})
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("invalid idempotency requests changed stock to %d", got)
	}

	adjustmentKey := primitive.NewObjectID().Hex()
	firstStatus, first := api.do(t, http.MethodPost, "/api/v1/inventory/adjustments", token, adjustment, map[string]string{"Idempotency-Key": adjustmentKey})
	if firstStatus != http.StatusOK || !first.Success || first.Message != "inventory stock adjusted" {
		t.Fatalf("first adjustment response: status=%d success=%t message=%q", firstStatus, first.Success, first.Message)
	}
	retryStatus, retry := api.do(t, http.MethodPost, "/api/v1/inventory/adjustments", token, adjustment, map[string]string{"Idempotency-Key": adjustmentKey})
	if retryStatus != firstStatus || !reflect.DeepEqual(retry, first) {
		t.Fatalf("repeated adjustment response differs: first=%#v retry=%#v", first, retry)
	}
	changed := map[string]any{
		"productId": productID.Hex(), "warehouseId": fromWarehouseID.Hex(), "delta": 3, "reason": "HTTP adjustment",
	}
	api.requireStatus(t, http.StatusConflict, http.MethodPost, "/api/v1/inventory/adjustments", token, changed, map[string]string{"Idempotency-Key": adjustmentKey})
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 12 {
		t.Fatalf("repeated adjustment changed quantity to %d, want 12", got)
	}

	transfer := map[string]any{
		"productId": productID.Hex(), "fromWarehouseId": fromWarehouseID.Hex(),
		"toWarehouseId": destination.ID.Hex(), "quantity": 3, "reason": "HTTP transfer",
	}
	transferKey := primitive.NewObjectID().Hex()
	firstStatus, first = api.do(t, http.MethodPost, "/api/v1/inventory/transfers", token, transfer, map[string]string{"Idempotency-Key": transferKey})
	if firstStatus != http.StatusOK || !first.Success || first.Message != "inventory stock transferred" {
		t.Fatalf("first transfer response: status=%d success=%t message=%q", firstStatus, first.Success, first.Message)
	}
	retryStatus, retry = api.do(t, http.MethodPost, "/api/v1/inventory/transfers", token, transfer, map[string]string{"Idempotency-Key": transferKey})
	if retryStatus != firstStatus || !reflect.DeepEqual(retry, first) {
		t.Fatalf("repeated transfer response differs: first=%#v retry=%#v", first, retry)
	}
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 9 {
		t.Fatalf("repeated transfer changed source quantity to %d, want 9", got)
	}
	destinationItem := f.stock(t, productID, destination.ID)
	if destinationItem.QuantityOnHand != 3 || len(destinationItem.Transactions) != 1 {
		t.Fatalf("repeated transfer duplicated destination effects: quantity=%d movements=%d", destinationItem.QuantityOnHand, len(destinationItem.Transactions))
	}
}

func TestIntegrationInventoryAdjustmentRetryPreservesMovementAndAccounting(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()

	first, err := service.AdjustStock(context.Background(), productID, warehouseID, 3, "cycle count", inventorysvc.AuditContext{ActorID: actorID}, key)
	if err != nil {
		t.Fatalf("apply inventory adjustment: %v", err)
	}
	retry, err := service.AdjustStock(context.Background(), productID, warehouseID, 3, "cycle count", inventorysvc.AuditContext{ActorID: actorID}, key)
	if err != nil {
		t.Fatalf("retry inventory adjustment: %v", err)
	}
	if first.QuantityOnHand != 13 || retry.QuantityOnHand != 13 {
		t.Fatalf("adjustment result quantities = %d/%d, want 13/13", first.QuantityOnHand, retry.QuantityOnHand)
	}
	if _, err := service.AdjustStock(context.Background(), productID, warehouseID, 4, "cycle count", inventorysvc.AuditContext{ActorID: actorID}, key); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("same key with a different request should conflict, got %v", err)
	}

	item := f.stock(t, productID, warehouseID)
	if item.QuantityOnHand != 13 || item.AvailableQuantity != 13 || len(item.Transactions) != 2 {
		t.Fatalf("adjustment retry changed stock or movement count: quantity=%d available=%d movements=%d", item.QuantityOnHand, item.AvailableQuantity, len(item.Transactions))
	}
	movement := item.Transactions[1]
	if movement.Type != "adjustment" || movement.Quantity != 3 || movement.UnitCost != 2 {
		t.Fatalf("unexpected adjustment movement: %#v", movement)
	}
	product, err := f.productRepo.FindByID(context.Background(), productID)
	if err != nil {
		t.Fatalf("read adjusted product current stock: %v", err)
	}
	if product.CurrentStock != 13 {
		t.Fatalf("product current stock = %d, want 13", product.CurrentStock)
	}
	entries := f.journalEntries(t)
	if len(entries) != 1 {
		t.Fatalf("adjustment retry created %d journal entries, want one", len(entries))
	}
	entry := entries[0]
	if entry.EntryType != "inventory_adjustment" || entry.SourceDocumentID == nil || *entry.SourceDocumentID != movement.ID {
		t.Fatalf("adjustment movement is not linked to its journal entry: movement=%s entry=%#v", movement.ID.Hex(), entry)
	}
	if len(entry.Lines) != 2 || entry.Lines[0].Debit != 6 || entry.Lines[0].Credit != 0 ||
		entry.Lines[1].Debit != 0 || entry.Lines[1].Credit != 6 {
		t.Fatalf("adjustment journal is not balanced for 3 units at cost 2: %#v", entry.Lines)
	}
	if got := f.accountBalance(t, "INV"); got != 6 {
		t.Fatalf("inventory account balance = %v, want 6", got)
	}
	if got := f.accountBalance(t, "ADJ"); got != -6 {
		t.Fatalf("adjustment account balance = %v, want -6", got)
	}
	if got, err := f.db.Collection("inventory_operations").CountDocuments(context.Background(), bson.M{"actorId": actorID}); err != nil || got != 1 {
		t.Fatalf("persisted operation count = %d, err=%v, want one", got, err)
	}
}

func TestIntegrationConcurrentInventoryAdjustmentRetryAppliesOnce(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 0)
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()
	const workers = 8
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := service.AdjustStock(context.Background(), productID, warehouseID, 2, "concurrent retry", inventorysvc.AuditContext{ActorID: actorID}, key)
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent adjustment retry failed: %v", err)
		}
	}
	item := f.stock(t, productID, warehouseID)
	if item.QuantityOnHand != 12 || item.AvailableQuantity != 12 || len(item.Transactions) != 2 {
		t.Fatalf("concurrent retry applied adjustment more than once: quantity=%d available=%d movements=%d", item.QuantityOnHand, item.AvailableQuantity, len(item.Transactions))
	}
	if got := len(f.journalEntries(t)); got != 0 {
		t.Fatalf("zero-cost adjustment created %d journal entries, want none", got)
	}
}

func TestIntegrationFailedAdjustmentRollsBackAndDoesNotConsumeKey(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, item := f.createStock(t, 10, 2)
	if err := f.inventoryRepo.Update(context.Background(), item.ID, bson.M{"averageCost": -1}); err != nil {
		t.Fatalf("prepare invalid valuation for rollback: %v", err)
	}
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()

	_, err := service.AdjustStock(context.Background(), productID, warehouseID, 2, "failed adjustment", inventorysvc.AuditContext{ActorID: actorID}, key)
	if !errors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("negative average cost adjustment should fail explicitly, got %v", err)
	}
	unchanged := f.stock(t, productID, warehouseID)
	if unchanged.QuantityOnHand != 10 || len(unchanged.Transactions) != 1 {
		t.Fatalf("failed adjustment partially changed inventory: quantity=%d movements=%d", unchanged.QuantityOnHand, len(unchanged.Transactions))
	}
	product, err := f.productRepo.FindByID(context.Background(), productID)
	if err != nil {
		t.Fatalf("read product after failed adjustment: %v", err)
	}
	if product.CurrentStock != 10 || len(f.journalEntries(t)) != 0 {
		t.Fatalf("failed adjustment partially changed product/accounting: stock=%d journals=%d", product.CurrentStock, len(f.journalEntries(t)))
	}
	if got, err := f.db.Collection("inventory_operations").CountDocuments(context.Background(), bson.M{"actorId": actorID}); err != nil || got != 0 {
		t.Fatalf("failed adjustment left %d idempotency records, err=%v", got, err)
	}

	if err := f.inventoryRepo.Update(context.Background(), item.ID, bson.M{"averageCost": 2}); err != nil {
		t.Fatalf("restore valid average cost: %v", err)
	}
	if _, err := service.AdjustStock(context.Background(), productID, warehouseID, 2, "failed adjustment", inventorysvc.AuditContext{ActorID: actorID}, key); err != nil {
		t.Fatalf("retry failed operation with same key after fixing cause: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 12 {
		t.Fatalf("successful retry after rollback left quantity %d, want 12", got)
	}
}

func TestIntegrationAdjustmentAccountingFailureRollsBackEveryWrite(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	failingAccounts := failBalanceRepository{f.accountsRepo}
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, failingAccounts, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()

	_, err := service.AdjustStock(context.Background(), productID, warehouseID, 1, "account rollback", inventorysvc.AuditContext{ActorID: actorID}, key)
	if err == nil {
		t.Fatal("injected account-balance failure unexpectedly succeeded")
	}
	item := f.stock(t, productID, warehouseID)
	product, productErr := f.productRepo.FindByID(context.Background(), productID)
	if productErr != nil {
		t.Fatalf("read product after accounting failure: %v", productErr)
	}
	if item.QuantityOnHand != 10 || len(item.Transactions) != 1 || product.CurrentStock != 10 {
		t.Fatalf("accounting failure left partial stock effects: quantity=%d movements=%d productStock=%d", item.QuantityOnHand, len(item.Transactions), product.CurrentStock)
	}
	if got := len(f.journalEntries(t)); got != 0 {
		t.Fatalf("accounting failure left %d journal entries", got)
	}
	if got, err := f.db.Collection("accounts").CountDocuments(context.Background(), bson.M{}); err != nil || got != 0 {
		t.Fatalf("accounting failure left %d accounts, err=%v", got, err)
	}
	if got, err := f.db.Collection("inventory_operations").CountDocuments(context.Background(), bson.M{"actorId": actorID}); err != nil || got != 0 {
		t.Fatalf("accounting failure left %d idempotency records, err=%v", got, err)
	}

	service = inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	if _, err := service.AdjustStock(context.Background(), productID, warehouseID, 1, "account rollback", inventorysvc.AuditContext{ActorID: actorID}, key); err != nil {
		t.Fatalf("retry adjustment after transaction rollback: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 11 {
		t.Fatalf("successful retry after accounting failure left quantity %d, want 11", got)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("successful retry after accounting failure created %d journals, want 1", got)
	}
}

func TestIntegrationInventoryTransferPreservesValuationAndRetries(t *testing.T) {
	f := newFixture(t)
	productID, fromWarehouseID, source := f.createStock(t, 7, 3.3333)
	destinationWarehouse := &warehousemodel.Warehouse{
		Code: "W-" + primitive.NewObjectID().Hex(), Name: "Costed Destination", Status: "active",
	}
	if err := f.warehouseRepo.Create(context.Background(), destinationWarehouse); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}
	destination := &inventorymodel.InventoryItem{
		ProductID: productID, WarehouseID: destinationWarehouse.ID,
		QuantityOnHand: 2, AvailableQuantity: 2, AverageCost: 1.1111, Status: "active",
		Transactions: []inventorymodel.InventoryTransaction{{ID: primitive.NewObjectID(), Type: "initial", Quantity: 2, UnitCost: 1.1111, CreatedAt: time.Now().UTC()}},
	}
	if err := f.inventoryRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination inventory: %v", err)
	}
	if err := f.productRepo.AdjustCurrentStock(context.Background(), productID, 2); err != nil {
		t.Fatalf("include destination quantity in product stock: %v", err)
	}

	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()
	initialValue := float64(7)*source.AverageCost + float64(2)*destination.AverageCost
	for attempt := 0; attempt < 2; attempt++ {
		if err := service.TransferStock(context.Background(), productID, fromWarehouseID, destinationWarehouse.ID, 3, "warehouse rebalance", inventorysvc.AuditContext{ActorID: actorID}, key); err != nil {
			t.Fatalf("transfer attempt %d: %v", attempt+1, err)
		}
	}
	if err := service.TransferStock(context.Background(), productID, fromWarehouseID, destinationWarehouse.ID, 4, "warehouse rebalance", inventorysvc.AuditContext{ActorID: actorID}, key); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("same transfer key with a different quantity should conflict, got %v", err)
	}

	updatedSource := f.stock(t, productID, fromWarehouseID)
	updatedDestination := f.stock(t, productID, destinationWarehouse.ID)
	expectedDestinationCost := (float64(2)*1.1111 + float64(3)*3.3333) / 5
	if updatedSource.QuantityOnHand != 4 || updatedSource.AvailableQuantity != 4 ||
		updatedDestination.QuantityOnHand != 5 || updatedDestination.AvailableQuantity != 5 {
		t.Fatalf("partial transfer quantities are wrong: source=%d/%d destination=%d/%d", updatedSource.QuantityOnHand, updatedSource.AvailableQuantity, updatedDestination.QuantityOnHand, updatedDestination.AvailableQuantity)
	}
	if math.Abs(updatedDestination.AverageCost-expectedDestinationCost) > 1e-12 {
		t.Fatalf("destination average cost = %.12f, want %.12f", updatedDestination.AverageCost, expectedDestinationCost)
	}
	finalValue := float64(updatedSource.QuantityOnHand)*updatedSource.AverageCost +
		float64(updatedDestination.QuantityOnHand)*updatedDestination.AverageCost
	if math.Abs(finalValue-initialValue) > 1e-10 {
		t.Fatalf("transfer changed total inventory valuation: before=%.12f after=%.12f", initialValue, finalValue)
	}
	if len(updatedSource.Transactions) != 2 || len(updatedDestination.Transactions) != 2 {
		t.Fatalf("transfer retry duplicated movement records: source=%d destination=%d", len(updatedSource.Transactions), len(updatedDestination.Transactions))
	}
	outbound, inbound := updatedSource.Transactions[1], updatedDestination.Transactions[1]
	if outbound.Type != "transfer" || outbound.Quantity != -3 || outbound.UnitCost != 3.3333 ||
		inbound.Type != "transfer" || inbound.Quantity != 3 || inbound.UnitCost != 3.3333 ||
		outbound.Reference != "warehouse rebalance" || inbound.Reference != "warehouse rebalance" {
		t.Fatalf("transfer movement linkage or unit cost is wrong: outbound=%#v inbound=%#v", outbound, inbound)
	}
	product, err := f.productRepo.FindByID(context.Background(), productID)
	if err != nil {
		t.Fatalf("read product after transfer: %v", err)
	}
	if product.CurrentStock != 9 {
		t.Fatalf("transfer changed product-wide quantity to %d, want 9", product.CurrentStock)
	}
	if got := len(f.journalEntries(t)); got != 0 {
		t.Fatalf("value-preserving warehouse transfer created %d journal entries, want none", got)
	}
}

func TestIntegrationConcurrentInventoryTransferRetryAppliesOnce(t *testing.T) {
	f := newFixture(t)
	productID, fromWarehouseID, _ := f.createStock(t, 20, 0)
	destination := &warehousemodel.Warehouse{
		Code: "W-" + primitive.NewObjectID().Hex(), Name: "Concurrent Destination", Status: "active",
	}
	if err := f.warehouseRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()
	const workers = 8
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- service.TransferStock(context.Background(), productID, fromWarehouseID, destination.ID, 3, "concurrent transfer", inventorysvc.AuditContext{ActorID: actorID}, key)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent transfer retry failed: %v", err)
		}
	}
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 17 {
		t.Fatalf("concurrent transfer retry changed source quantity to %d, want 17", got)
	}
	toStock, err := f.inventoryRepo.FindByProductAndWarehouse(context.Background(), productID, destination.ID)
	if err != nil {
		t.Fatalf("read concurrent transfer destination: %v", err)
	}
	if toStock.QuantityOnHand != 3 || len(toStock.Transactions) != 1 {
		t.Fatalf("concurrent transfer retry duplicated destination effects: quantity=%d movements=%d", toStock.QuantityOnHand, len(toStock.Transactions))
	}
}

func TestIntegrationTransferFailureRollsBackAndDoesNotConsumeKey(t *testing.T) {
	f := newFixture(t)
	productID, fromWarehouseID, _ := f.createStock(t, 10, 2)
	destination := &warehousemodel.Warehouse{
		Code: "W-" + primitive.NewObjectID().Hex(), Name: "Rollback Destination", Status: "active",
	}
	if err := f.warehouseRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}
	destinationStock := &inventorymodel.InventoryItem{
		ProductID: productID, WarehouseID: destination.ID,
		QuantityOnHand: 1, AvailableQuantity: 1, AverageCost: 2, Status: "active",
		Transactions: []inventorymodel.InventoryTransaction{{ID: primitive.NewObjectID(), Type: "initial", Quantity: 1, UnitCost: 2, CreatedAt: time.Now().UTC()}},
	}
	if err := f.inventoryRepo.Create(context.Background(), destinationStock); err != nil {
		t.Fatalf("create rollback destination inventory: %v", err)
	}
	if err := f.productRepo.AdjustCurrentStock(context.Background(), productID, 1); err != nil {
		t.Fatalf("include destination quantity in product stock: %v", err)
	}
	validator := bson.M{"$or": bson.A{
		bson.M{"warehouseId": bson.M{"$ne": destination.ID}},
		bson.M{"quantityOnHand": bson.M{"$lte": 1}},
	}}
	if err := f.db.RunCommand(context.Background(), bson.D{
		{Key: "collMod", Value: "inventory"},
		{Key: "validator", Value: validator},
	}).Err(); err != nil {
		t.Fatalf("install isolated destination-only quantity constraint: %v", err)
	}

	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	actorID := primitive.NewObjectID()
	key := primitive.NewObjectID().Hex()
	err := service.TransferStock(context.Background(), productID, fromWarehouseID, destination.ID, 1, "rollback test", inventorysvc.AuditContext{ActorID: actorID}, key)
	if err == nil {
		t.Fatal("transfer violating the destination database constraint unexpectedly succeeded")
	}
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("failed transfer did not roll back source stock, got %d", got)
	}
	if got := f.stock(t, productID, destination.ID).QuantityOnHand; got != 1 {
		t.Fatalf("failed transfer changed destination stock, got %d", got)
	}
	product, err := f.productRepo.FindByID(context.Background(), productID)
	if err != nil {
		t.Fatalf("read product after transfer rollback: %v", err)
	}
	if product.CurrentStock != 11 || len(f.journalEntries(t)) != 0 {
		t.Fatalf("failed transfer partially changed product/accounting: stock=%d journals=%d", product.CurrentStock, len(f.journalEntries(t)))
	}
	if got, err := f.db.Collection("inventory_operations").CountDocuments(context.Background(), bson.M{"actorId": actorID}); err != nil || got != 0 {
		t.Fatalf("failed transfer left %d idempotency records, err=%v", got, err)
	}

	if err := f.db.RunCommand(context.Background(), bson.D{
		{Key: "collMod", Value: "inventory"},
		{Key: "validator", Value: bson.M{}},
	}).Err(); err != nil {
		t.Fatalf("remove test-only inventory constraint: %v", err)
	}
	if err := service.TransferStock(context.Background(), productID, fromWarehouseID, destination.ID, 1, "rollback test", inventorysvc.AuditContext{ActorID: actorID}, key); err != nil {
		t.Fatalf("retry rolled-back transfer with same key: %v", err)
	}
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 9 {
		t.Fatalf("successful retry after rollback left source quantity %d, want 9", got)
	}
	if got := f.stock(t, productID, destination.ID).QuantityOnHand; got != 2 {
		t.Fatalf("successful retry after rollback left destination quantity %d, want 2", got)
	}
}
