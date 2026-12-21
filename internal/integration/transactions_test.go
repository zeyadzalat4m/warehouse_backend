package integration

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	accountsdto "github.com/manufacturing-erp/backend/internal/accounts/dto"
	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	accountssvc "github.com/manufacturing-erp/backend/internal/accounts/service"
	approvalmodel "github.com/manufacturing-erp/backend/internal/approvals/model"
	approvalsrepo "github.com/manufacturing-erp/backend/internal/approvals/repository"
	approvalssvc "github.com/manufacturing-erp/backend/internal/approvals/service"
	customersmodel "github.com/manufacturing-erp/backend/internal/customers/model"
	customersrepo "github.com/manufacturing-erp/backend/internal/customers/repository"
	inventorydto "github.com/manufacturing-erp/backend/internal/inventory/dto"
	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	inventorysvc "github.com/manufacturing-erp/backend/internal/inventory/service"
	"github.com/manufacturing-erp/backend/internal/platform/database"
	productmodel "github.com/manufacturing-erp/backend/internal/products/model"
	productrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	purchasesdto "github.com/manufacturing-erp/backend/internal/purchases/dto"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	purchasessvc "github.com/manufacturing-erp/backend/internal/purchases/service"
	salesdto "github.com/manufacturing-erp/backend/internal/sales/dto"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	salessvc "github.com/manufacturing-erp/backend/internal/sales/service"
	suppliersmodel "github.com/manufacturing-erp/backend/internal/suppliers/model"
	suppliersrepo "github.com/manufacturing-erp/backend/internal/suppliers/repository"
	warehousemodel "github.com/manufacturing-erp/backend/internal/warehouses/model"
	warehouserepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	"github.com/manufacturing-erp/backend/pkg/configs"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const integrationDatabasePrefix = "erp_integration_"

type fixture struct {
	client        *mongo.Client
	db            *mongo.Database
	salesRepo     *salesrepo.MongoRepository
	purchaseRepo  *purchasesrepo.MongoRepository
	inventoryRepo *inventoryrepo.MongoRepository
	accountsRepo  *accountsrepo.MongoRepository
	approvalsRepo *approvalsrepo.MongoRepository
	customerRepo  *customersrepo.MongoRepository
	productRepo   *productrepo.MongoRepository
	warehouseRepo *warehouserepo.MongoRepository
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	uri := strings.TrimSpace(os.Getenv("MONGO_INTEGRATION_URI"))
	if uri == "" {
		t.Skip("set MONGO_INTEGRATION_URI to an isolated local MongoDB replica set")
	}
	parsed, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("parse MONGO_INTEGRATION_URI: %v", err)
	}
	host := parsed.Hostname()
	if parsed.Scheme != "mongodb" || strings.Contains(parsed.Host, ",") ||
		(host != "localhost" && host != "127.0.0.1" && host != "::1") {
		t.Fatalf("integration tests only accept a local MongoDB URI, got host %q", host)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dbName := integrationDatabasePrefix + primitive.NewObjectID().Hex()
	client, db, err := database.Connect(ctx, configs.Config{MongoURI: uri, MongoDatabase: dbName})
	if err != nil {
		t.Fatalf("connect to transaction-capable local MongoDB: %v", err)
	}
	f := &fixture{
		client:        client,
		db:            db,
		salesRepo:     salesrepo.NewMongoRepository(db),
		purchaseRepo:  purchasesrepo.NewMongoRepository(db),
		inventoryRepo: inventoryrepo.NewMongoRepository(db),
		accountsRepo:  accountsrepo.NewMongoRepository(db),
		approvalsRepo: approvalsrepo.NewMongoRepository(db),
		customerRepo:  customersrepo.NewMongoRepository(db),
		productRepo:   productrepo.NewMongoRepository(db),
		warehouseRepo: warehouserepo.NewMongoRepository(db),
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if err := db.Drop(cleanupCtx); err != nil {
			t.Errorf("drop isolated integration database %q: %v", dbName, err)
		}
		if err := client.Disconnect(cleanupCtx); err != nil {
			t.Errorf("disconnect integration MongoDB client: %v", err)
		}
	})
	for _, ensure := range []func(context.Context) error{
		f.salesRepo.EnsureIndexes,
		f.purchaseRepo.EnsureIndexes,
		f.inventoryRepo.EnsureIndexes,
		f.accountsRepo.EnsureIndexes,
		f.approvalsRepo.EnsureIndexes,
		f.customerRepo.EnsureIndexes,
		f.productRepo.EnsureIndexes,
		f.warehouseRepo.EnsureIndexes,
	} {
		if err := ensure(ctx); err != nil {
			t.Fatalf("create integration indexes: %v", err)
		}
	}
	return f
}

func (f *fixture) createStock(t *testing.T, quantity int64, cost float64) (primitive.ObjectID, primitive.ObjectID, *inventorymodel.InventoryItem) {
	t.Helper()
	product := &productmodel.Product{Code: "P-" + primitive.NewObjectID().Hex(), Name: "Integration Product", CostPrice: cost, SellingPrice: cost + 1, CurrentStock: quantity, Status: "active"}
	if err := f.productRepo.Create(context.Background(), product); err != nil {
		t.Fatalf("create integration product: %v", err)
	}
	warehouse := &warehousemodel.Warehouse{Code: "W-" + primitive.NewObjectID().Hex(), Name: "Integration Warehouse", Status: "active"}
	if err := f.warehouseRepo.Create(context.Background(), warehouse); err != nil {
		t.Fatalf("create integration warehouse: %v", err)
	}
	productID, warehouseID := product.ID, warehouse.ID
	item := &inventorymodel.InventoryItem{
		ProductID: productID, WarehouseID: warehouseID,
		QuantityOnHand: quantity, AvailableQuantity: quantity,
		AverageCost: cost, Status: "active",
		Transactions: []inventorymodel.InventoryTransaction{{ID: primitive.NewObjectID(), Type: "initial", Quantity: quantity, CreatedAt: time.Now().UTC()}},
	}
	if err := f.inventoryRepo.Create(context.Background(), item); err != nil {
		t.Fatalf("create initial stock: %v", err)
	}
	return productID, warehouseID, item
}

func (f *fixture) createSale(t *testing.T, productID, warehouseID primitive.ObjectID, status string) *salesmodel.SalesDocument {
	t.Helper()
	customer := &customersmodel.Customer{
		Code: "C-" + primitive.NewObjectID().Hex(), Name: "Integration Customer",
		Currency: "USD", Status: "active", CreditLimit: 1000,
	}
	if err := f.customerRepo.Create(context.Background(), customer); err != nil {
		t.Fatalf("create integration customer: %v", err)
	}
	doc := &salesmodel.SalesDocument{
		DocType: string(salesmodel.DocumentTypeOrder), DocumentNumber: "SO-" + primitive.NewObjectID().Hex(),
		CustomerID: customer.ID, WarehouseID: warehouseID,
		IssueDate: time.Now().UTC(), Currency: "USD", Status: status,
		Items:    []salesmodel.SalesItem{{ID: primitive.NewObjectID(), ProductID: productID, WarehouseID: warehouseID, Quantity: 2, UnitPrice: 5, LineTotal: 10}},
		Subtotal: 10, TotalAmount: 10,
	}
	if err := f.salesRepo.Create(context.Background(), doc); err != nil {
		t.Fatalf("create sale document: %v", err)
	}
	return doc
}

func (f *fixture) journalEntries(t *testing.T) []accountsmodel.JournalEntry {
	t.Helper()
	entries, _, err := f.accountsRepo.ListJournalEntries(context.Background(), query.Params{SortBy: "createdAt", SortOrder: -1, Limit: 100})
	if err != nil {
		t.Fatalf("list journal entries: %v", err)
	}
	return entries
}

func (f *fixture) stock(t *testing.T, productID, warehouseID primitive.ObjectID) *inventorymodel.InventoryItem {
	t.Helper()
	item, err := f.inventoryRepo.FindByProductAndWarehouse(context.Background(), productID, warehouseID)
	if err != nil {
		t.Fatalf("read inventory: %v", err)
	}
	return item
}

func (f *fixture) customerBalance(t *testing.T, customerID primitive.ObjectID) float64 {
	t.Helper()
	customer, err := f.customerRepo.FindByID(context.Background(), customerID)
	if err != nil {
		t.Fatalf("read customer balance: %v", err)
	}
	return customer.CurrentBalance
}

func (f *fixture) accountBalance(t *testing.T, code string) float64 {
	t.Helper()
	accounts, _, err := f.accountsRepo.ListAccounts(context.Background(), query.Params{Search: code, SortBy: "createdAt", SortOrder: -1, Limit: 100})
	if err != nil {
		t.Fatalf("list account %q: %v", code, err)
	}
	for _, account := range accounts {
		if account.Code == code {
			return account.Balance
		}
	}
	t.Fatalf("account %q was not created", code)
	return 0
}

func newSalesService(f *fixture) *salessvc.Service {
	return salessvc.New(f.salesRepo, f.inventoryRepo, nil, f.accountsRepo, f.customerRepo, f.client)
}

func requestSalesApproval(t *testing.T, f *fixture, docID primitive.ObjectID) (*approvalssvc.Service, *approvalmodel.ApprovalRequest, primitive.ObjectID) {
	t.Helper()
	approvalService := approvalssvc.New(f.approvalsRepo, f.client)
	requestedBy, decidedBy := primitive.NewObjectID(), primitive.NewObjectID()
	request, err := approvalService.RequestApproval(context.Background(), "sales", docID.Hex(), requestedBy)
	if err != nil {
		t.Fatalf("request sales approval: %v", err)
	}
	return approvalService, request, decidedBy
}

func decideSalesApproval(t *testing.T, approvalService *approvalssvc.Service, request *approvalmodel.ApprovalRequest, decidedBy primitive.ObjectID, salesService *salessvc.Service, docID primitive.ObjectID) error {
	t.Helper()
	_, err := approvalService.DecideApproval(context.Background(), request.ID, decidedBy, true, "", func(ctx context.Context, req *approvalmodel.ApprovalRequest) error {
		if req.Module != "sales" || req.Reference != docID.Hex() {
			t.Fatalf("unexpected approval reference: %+v", req)
		}
		return salesService.ApproveFromApproval(ctx, docID, salessvc.AuditContext{ActorID: decidedBy})
	})
	return err
}

func TestIntegrationSalesApprovalInvoiceAndCancellationAreIdempotent(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	doc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	service := newSalesService(f)

	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, doc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, doc.ID); err != nil {
		t.Fatalf("approve sale: %v", err)
	}
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, doc.ID); err != nil {
		t.Fatalf("retry approval decision: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 8 {
		t.Fatalf("approval should deduct two units once, got quantity %d", got)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("approval should post one journal entry, got %d", got)
	}
	if got := f.customerBalance(t, doc.CustomerID); got != 10 {
		t.Fatalf("approval should increase customer balance once, got %v", got)
	}
	for code, want := range map[string]float64{"AR": 10, "REV": -10, "COGS": 4, "INV": -4} {
		if got := f.accountBalance(t, code); got != want {
			t.Errorf("account %s balance after approval = %v, want %v", code, got, want)
		}
	}

	invoice := salesdto.UpdateSalesDocumentRequest{Status: string(salesmodel.StatusInvoiced)}
	if err := service.Update(context.Background(), doc.ID, invoice, salessvc.AuditContext{}); err != nil {
		t.Fatalf("mark sale invoiced: %v", err)
	}
	if err := service.Update(context.Background(), doc.ID, invoice, salessvc.AuditContext{}); err != nil {
		t.Fatalf("retry invoice transition: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 8 {
		t.Fatalf("invoicing should not repeat approval stock posting, got quantity %d", got)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("invoicing should not duplicate approval journal entry, got %d", got)
	}
	if got := f.customerBalance(t, doc.CustomerID); got != 10 {
		t.Fatalf("invoicing should not change customer balance again, got %v", got)
	}

	cancel := salesdto.UpdateSalesDocumentRequest{Status: string(salesmodel.StatusCancelled)}
	if err := service.Update(context.Background(), doc.ID, cancel, salessvc.AuditContext{}); err != nil {
		t.Fatalf("cancel invoiced sale: %v", err)
	}
	if err := service.Update(context.Background(), doc.ID, cancel, salessvc.AuditContext{}); err != nil {
		t.Fatalf("retry cancellation: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("cancellation should restore exactly two units, got quantity %d", got)
	}
	entries := f.journalEntries(t)
	if len(entries) != 2 {
		t.Fatalf("expected one posting and one reversal entry, got %d", len(entries))
	}
	if got := f.customerBalance(t, doc.CustomerID); got != 0 {
		t.Fatalf("cancellation should reverse customer balance once, got %v", got)
	}
	for _, code := range []string{"AR", "REV", "COGS", "INV"} {
		if got := f.accountBalance(t, code); got != 0 {
			t.Errorf("account %s balance after cancellation = %v, want 0", code, got)
		}
	}
	types := map[string]int{}
	for _, entry := range entries {
		types[entry.EntryType]++
		if entry.SourceDocumentID == nil || *entry.SourceDocumentID != doc.ID {
			t.Fatalf("journal entry %q is not traceable to sale %s", entry.EntryType, doc.ID.Hex())
		}
	}
	if types["sales_posting"] != 1 || types["sales_reversal"] != 1 {
		t.Fatalf("unexpected sales journal entry types: %#v", types)
	}
}

type failJournalRepository struct {
	accountsrepo.Repository
}

func (r failJournalRepository) CreateJournalEntry(context.Context, *accountsmodel.JournalEntry) error {
	return errors.New("injected journal insert failure")
}

type failBalanceRepository struct {
	accountsrepo.Repository
}

func (r failBalanceRepository) AdjustAccountBalance(context.Context, primitive.ObjectID, float64) error {
	return errors.New("injected account balance failure")
}

func TestIntegrationSalesPostingFailureRollsBackAllWrites(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	doc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	service := salessvc.New(f.salesRepo, f.inventoryRepo, nil, failJournalRepository{f.accountsRepo}, f.customerRepo, f.client)

	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, doc.ID)
	err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, doc.ID)
	if err == nil {
		t.Fatal("expected injected journal failure")
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("failed posting partially changed stock, got quantity %d", got)
	}
	current, err := f.salesRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read sale after rollback: %v", err)
	}
	if current.Status != string(salesmodel.StatusDraft) {
		t.Fatalf("failed posting changed status to %q", current.Status)
	}
	if got := len(f.journalEntries(t)); got != 0 {
		t.Fatalf("failed posting left %d journal entries", got)
	}
	if got := f.customerBalance(t, doc.CustomerID); got != 0 {
		t.Fatalf("failed posting partially changed customer balance to %v", got)
	}
	accounts, _, err := f.accountsRepo.ListAccounts(context.Background(), query.Params{SortBy: "createdAt", SortOrder: -1, Limit: 100})
	if err != nil {
		t.Fatalf("list accounts after rollback: %v", err)
	}
	if len(accounts) != 0 {
		t.Fatalf("account setup partially committed with failed posting: %d accounts", len(accounts))
	}
}

func TestIntegrationCancelApprovedSaleReversesPosting(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	doc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	service := newSalesService(f)
	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, doc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, doc.ID); err != nil {
		t.Fatalf("approve sale: %v", err)
	}
	if err := service.Update(context.Background(), doc.ID, salesdto.UpdateSalesDocumentRequest{Status: string(salesmodel.StatusCancelled)}, salessvc.AuditContext{}); err != nil {
		t.Fatalf("cancel approved sale: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("approved sale cancellation should restore deducted stock, got %d", got)
	}
	if got := len(f.journalEntries(t)); got != 2 {
		t.Fatalf("approved sale cancellation should reverse the original journal, got %d entries", got)
	}
	if got := f.customerBalance(t, doc.CustomerID); got != 0 {
		t.Fatalf("approved sale cancellation should reverse customer balance, got %v", got)
	}
}

func TestIntegrationConcurrentSaleApprovalAndCancellationStayConsistent(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	doc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	service := newSalesService(f)
	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, doc.ID)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, approve := range []bool{true, false} {
		wg.Add(1)
		go func(approve bool) {
			defer wg.Done()
			<-start
			if approve {
				errs <- decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, doc.ID)
				return
			}
			errs <- service.Update(context.Background(), doc.ID, salesdto.UpdateSalesDocumentRequest{Status: string(salesmodel.StatusCancelled)}, salessvc.AuditContext{})
		}(approve)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && !errors.Is(err, apperrors.ErrConflict) && !errors.Is(err, apperrors.ErrInvalidRequest) {
			t.Errorf("unexpected concurrent sale transition error: %v", err)
		}
	}
	current, err := f.salesRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read sale after concurrent transitions: %v", err)
	}
	switch current.Status {
	case string(salesmodel.StatusApproved):
		if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 8 {
			t.Fatalf("approved sale has inconsistent stock quantity %d", got)
		}
		if got := len(f.journalEntries(t)); got != 1 {
			t.Fatalf("approved sale should have one posting, got %d", got)
		}
	case string(salesmodel.StatusCancelled):
		if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
			t.Fatalf("cancelled sale has inconsistent stock quantity %d", got)
		}
		if got := len(f.journalEntries(t)); got != 2 {
			t.Fatalf("cancelled sale should have a posting and reversal, got %d", got)
		}
	default:
		t.Fatalf("unexpected final sale status %q", current.Status)
	}
}

func TestIntegrationSalesReturnReversesRevenueAndRestoresStock(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	saleDoc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	service := newSalesService(f)
	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, saleDoc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, saleDoc.ID); err != nil {
		t.Fatalf("approve sale before return: %v", err)
	}
	returnDoc := &salesmodel.SalesDocument{
		DocType:        string(salesmodel.DocumentTypeReturn),
		DocumentNumber: "RET-" + primitive.NewObjectID().Hex(),
		CustomerID:     saleDoc.CustomerID,
		WarehouseID:    warehouseID,
		IssueDate:      time.Now().UTC(),
		Currency:       "USD",
		Status:         string(salesmodel.StatusDraft),
		PaymentStatus:  string(salesmodel.PaymentPending),
		Items:          []salesmodel.SalesItem{{ID: primitive.NewObjectID(), ProductID: productID, WarehouseID: warehouseID, Quantity: 2, UnitPrice: 5, LineTotal: 10}},
		Subtotal:       10,
		TotalAmount:    10,
	}
	if err := f.salesRepo.Create(context.Background(), returnDoc); err != nil {
		t.Fatalf("create sales return: %v", err)
	}
	approvalService, approvalRequest, decidedBy = requestSalesApproval(t, f, returnDoc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, returnDoc.ID); err != nil {
		t.Fatalf("approve sales return: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("sales return should restore stock to 10, got %d", got)
	}
	if got := len(f.journalEntries(t)); got != 2 {
		t.Fatalf("sales return should add a second journal entry, got %d", got)
	}
	for code, want := range map[string]float64{"AR": 0, "REV": 0, "COGS": 0, "INV": 0} {
		if got := f.accountBalance(t, code); got != want {
			t.Fatalf("account %s balance after sales return = %v, want %v", code, got, want)
		}
	}
	if got := f.customerBalance(t, saleDoc.CustomerID); got != 0 {
		t.Fatalf("sales return should reverse customer receivable to zero, got %v", got)
	}
	for _, entry := range f.journalEntries(t) {
		if entry.EntryType == "sales_return_posting" && entry.SourceDocumentID != nil && *entry.SourceDocumentID == returnDoc.ID {
			return
		}
	}
	t.Fatal("sales return journal entry was not linked to the return document")
}

func TestIntegrationPaymentAllocationUpdatesStatusAndRejectsOverAllocation(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	saleDoc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	service := newSalesService(f)
	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, saleDoc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, service, saleDoc.ID); err != nil {
		t.Fatalf("approve sale before payment allocation: %v", err)
	}
	paymentService := accountssvc.New(f.accountsRepo, nil, f.client, f.salesRepo, f.purchaseRepo, f.customerRepo)
	customerID := saleDoc.CustomerID
	payment, err := paymentService.CreatePayment(context.Background(), accountsdto.CreatePaymentRequest{
		IdempotencyKey: "payment-create-once",
		Direction:      string(accountsmodel.PaymentDirectionIncoming),
		Reference:      "payment-alloc",
		CustomerID:     &customerID,
		Amount:         10,
		Currency:       "USD",
	}, accountssvc.AuditContext{})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	retriedPayment, err := paymentService.CreatePayment(context.Background(), accountsdto.CreatePaymentRequest{
		IdempotencyKey: "payment-create-once",
		Direction:      string(accountsmodel.PaymentDirectionIncoming),
		Reference:      "payment-alloc",
		CustomerID:     &customerID,
		Amount:         10,
		Currency:       "USD",
	}, accountssvc.AuditContext{})
	if err != nil || retriedPayment.ID != payment.ID {
		t.Fatalf("retry payment creation was not idempotent: payment=%v err=%v", retriedPayment, err)
	}
	allocation, err := paymentService.AllocatePayment(context.Background(), accountsdto.AllocatePaymentRequest{
		IdempotencyKey: "allocation-once",
		PaymentID:      payment.ID,
		DocumentType:   string(salesmodel.DocumentTypeOrder),
		DocumentID:     saleDoc.ID,
		Amount:         10,
	}, accountssvc.AuditContext{})
	if err != nil {
		t.Fatalf("allocate payment: %v", err)
	}
	retriedAllocation, err := paymentService.AllocatePayment(context.Background(), accountsdto.AllocatePaymentRequest{
		IdempotencyKey: "allocation-once",
		PaymentID:      payment.ID,
		DocumentType:   string(salesmodel.DocumentTypeOrder),
		DocumentID:     saleDoc.ID,
		Amount:         10,
	}, accountssvc.AuditContext{})
	if err != nil || retriedAllocation.ID != allocation.ID {
		t.Fatalf("retry allocation was not idempotent: allocation=%v err=%v", retriedAllocation, err)
	}
	currentDoc, err := f.salesRepo.FindByID(context.Background(), saleDoc.ID)
	if err != nil {
		t.Fatalf("read sale after allocation: %v", err)
	}
	if currentDoc.PaymentStatus != string(salesmodel.PaymentPaid) {
		t.Fatalf("sale payment status = %q, want %q", currentDoc.PaymentStatus, salesmodel.PaymentPaid)
	}
	updatedPayment, err := f.accountsRepo.FindPaymentByID(context.Background(), payment.ID)
	if err != nil {
		t.Fatalf("read payment after allocation: %v", err)
	}
	if updatedPayment.UnappliedAmount != 0 {
		t.Fatalf("payment unapplied amount = %v, want 0", updatedPayment.UnappliedAmount)
	}
	if got := f.customerBalance(t, saleDoc.CustomerID); got != 0 {
		t.Fatalf("fully allocated receipt left customer balance %v, want 0", got)
	}
	for code, want := range map[string]float64{"AR": 0, "CASH": 10, "UNAPPLIED_AR": 0} {
		if got := f.accountBalance(t, code); got != want {
			t.Errorf("account %s balance = %v, want %v", code, got, want)
		}
	}
	if _, err := paymentService.AllocatePayment(context.Background(), accountsdto.AllocatePaymentRequest{
		IdempotencyKey: "allocation-overflow",
		PaymentID:      payment.ID,
		DocumentType:   string(salesmodel.DocumentTypeOrder),
		DocumentID:     saleDoc.ID,
		Amount:         1,
	}, accountssvc.AuditContext{}); err == nil {
		t.Fatal("expected over-allocation to be rejected")
	}
}

func TestIntegrationConcurrentSalesAllocationsCannotExceedInvoice(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 10, 2)
	saleDoc := f.createSale(t, productID, warehouseID, string(salesmodel.StatusDraft))
	salesService := newSalesService(f)
	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, saleDoc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, salesService, saleDoc.ID); err != nil {
		t.Fatalf("approve sale before concurrent allocations: %v", err)
	}

	paymentService := accountssvc.New(f.accountsRepo, nil, f.client, f.salesRepo, f.purchaseRepo, f.customerRepo)
	customerID := saleDoc.CustomerID
	payments := make([]*accountsmodel.Payment, 2)
	for i := range payments {
		payment, err := paymentService.CreatePayment(context.Background(), accountsdto.CreatePaymentRequest{
			IdempotencyKey: fmt.Sprintf("concurrent-payment-%d", i),
			Direction:      string(accountsmodel.PaymentDirectionIncoming),
			CustomerID:     &customerID,
			Amount:         saleDoc.TotalAmount,
			Currency:       saleDoc.Currency,
		}, accountssvc.AuditContext{})
		if err != nil {
			t.Fatalf("create concurrent payment %d: %v", i, err)
		}
		payments[i] = payment
	}

	start := make(chan struct{})
	errs := make(chan error, len(payments))
	var wg sync.WaitGroup
	for i, payment := range payments {
		wg.Add(1)
		go func(i int, payment *accountsmodel.Payment) {
			defer wg.Done()
			<-start
			_, err := paymentService.AllocatePayment(context.Background(), accountsdto.AllocatePaymentRequest{
				IdempotencyKey: fmt.Sprintf("concurrent-allocation-%d", i),
				PaymentID:      payment.ID,
				DocumentType:   string(salesmodel.DocumentTypeOrder),
				DocumentID:     saleDoc.ID,
				Amount:         saleDoc.TotalAmount,
			}, accountssvc.AuditContext{})
			errs <- err
		}(i, payment)
	}
	close(start)
	wg.Wait()
	close(errs)

	successes := 0
	for err := range errs {
		if err == nil {
			successes++
			continue
		}
		if !errors.Is(err, apperrors.ErrConflict) && !errors.Is(err, apperrors.ErrInvalidRequest) {
			t.Fatalf("unexpected concurrent allocation error: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful full allocations = %d, want exactly one", successes)
	}
	allocated, err := f.accountsRepo.AllocationTotalForDocument(context.Background(), string(salesmodel.DocumentTypeOrder), saleDoc.ID)
	if err != nil {
		t.Fatalf("read concurrent allocation total: %v", err)
	}
	if allocated != saleDoc.TotalAmount {
		t.Fatalf("concurrent allocations total = %v, want %v", allocated, saleDoc.TotalAmount)
	}
	if got := f.customerBalance(t, customerID); got != 0 {
		t.Fatalf("concurrent full payment left customer balance %v", got)
	}
	if got := f.accountBalance(t, "AR"); got != 0 {
		t.Fatalf("concurrent full payment left receivable balance %v", got)
	}
}

func TestIntegrationJournalAndBalanceFailureRollBackTogether(t *testing.T) {
	f := newFixture(t)
	debit := &accountsmodel.Account{Code: "DEBIT", Name: "Debit", AccountType: "asset", Currency: "USD", Status: "active"}
	credit := &accountsmodel.Account{Code: "CREDIT", Name: "Credit", AccountType: "income", Currency: "USD", Status: "active"}
	if err := f.accountsRepo.CreateAccount(context.Background(), debit); err != nil {
		t.Fatalf("create debit account: %v", err)
	}
	if err := f.accountsRepo.CreateAccount(context.Background(), credit); err != nil {
		t.Fatalf("create credit account: %v", err)
	}
	service := accountssvc.New(failBalanceRepository{f.accountsRepo}, nil, f.client)

	_, err := service.CreateJournalEntry(context.Background(), accountsdto.CreateJournalEntryRequest{
		EntryDate:      time.Now().UTC().Format(time.DateOnly),
		IdempotencyKey: primitive.NewObjectID().Hex(),
		Reference:      "injected-balance-failure",
		Lines: []accountsdto.JournalEntryLineRequest{
			{AccountID: debit.ID, Debit: 10},
			{AccountID: credit.ID, Credit: 10},
		},
	}, accountssvc.AuditContext{})
	if err == nil {
		t.Fatal("expected injected account balance failure")
	}
	if got := len(f.journalEntries(t)); got != 0 {
		t.Fatalf("failed account balance write left %d journal entries", got)
	}
	account, err := f.accountsRepo.FindAccountByID(context.Background(), debit.ID)
	if err != nil {
		t.Fatalf("read debit account: %v", err)
	}
	if account.Balance != 0 {
		t.Fatalf("failed journal transaction changed account balance to %v", account.Balance)
	}
}

func TestIntegrationJournalEntryIdempotencyKeyPreventsDuplicatePosting(t *testing.T) {
	f := newFixture(t)
	debit := &accountsmodel.Account{Code: "IDEMPOTENT-DEBIT", Name: "Debit", AccountType: "asset", Currency: "USD", Status: "active"}
	credit := &accountsmodel.Account{Code: "IDEMPOTENT-CREDIT", Name: "Credit", AccountType: "income", Currency: "USD", Status: "active"}
	for _, account := range []*accountsmodel.Account{debit, credit} {
		if err := f.accountsRepo.CreateAccount(context.Background(), account); err != nil {
			t.Fatalf("create account: %v", err)
		}
	}
	service := accountssvc.New(f.accountsRepo, nil, f.client)
	req := accountsdto.CreateJournalEntryRequest{
		EntryDate:      time.Now().UTC().Format(time.DateOnly),
		IdempotencyKey: primitive.NewObjectID().Hex(),
		Reference:      "idempotent-manual-entry",
		Lines: []accountsdto.JournalEntryLineRequest{
			{AccountID: debit.ID, Debit: 12},
			{AccountID: credit.ID, Credit: 12},
		},
	}
	first, err := service.CreateJournalEntry(context.Background(), req, accountssvc.AuditContext{})
	if err != nil {
		t.Fatalf("create first journal entry: %v", err)
	}
	second, err := service.CreateJournalEntry(context.Background(), req, accountssvc.AuditContext{})
	if err != nil {
		t.Fatalf("retry journal entry: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("retry returned a different journal entry: %s != %s", first.ID, second.ID)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("retry created %d journal entries, want one", got)
	}
	for account, want := range map[*accountsmodel.Account]float64{debit: 12, credit: -12} {
		actual, err := f.accountsRepo.FindAccountByID(context.Background(), account.ID)
		if err != nil {
			t.Fatalf("read account balance: %v", err)
		}
		if actual.Balance != want {
			t.Fatalf("retry changed account %q balance to %v, want %v", account.Code, actual.Balance, want)
		}
	}
}

func TestIntegrationConcurrentInventoryAdjustmentsDoNotLoseUpdates(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 20, 0)
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	const workers = 8
	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := service.AdjustStock(context.Background(), productID, warehouseID, 1, "integration-concurrency", inventorysvc.AuditContext{}, primitive.NewObjectID().Hex())
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent adjustment failed: %v", err)
		}
	}
	item := f.stock(t, productID, warehouseID)
	if item.QuantityOnHand != 20+workers || item.AvailableQuantity != 20+workers {
		t.Fatalf("concurrent adjustments lost updates: onHand=%d available=%d", item.QuantityOnHand, item.AvailableQuantity)
	}
}

func TestIntegrationPurchaseReceiveAndCancelAreSerialized(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 5, 1)
	doc := &purchasesmodel.PurchaseDocument{
		DocType: string(purchasesmodel.DocumentTypeOrder), DocumentNumber: "PO-" + primitive.NewObjectID().Hex(),
		SupplierID: primitive.NewObjectID(), WarehouseID: warehouseID,
		IssueDate: time.Now().UTC(), Currency: "USD", Status: string(purchasesmodel.StatusApproved),
		Items:    []purchasesmodel.PurchaseItem{{ID: primitive.NewObjectID(), ProductID: productID, WarehouseID: warehouseID, Quantity: 2, UnitCost: 3, LineTotal: 6}},
		Subtotal: 6, TotalAmount: 6,
	}
	if err := f.purchaseRepo.Create(context.Background(), doc); err != nil {
		t.Fatalf("create purchase document: %v", err)
	}
	service := purchasessvc.New(f.purchaseRepo, f.inventoryRepo, nil, f.accountsRepo, f.productRepo, f.client)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, status := range []string{string(purchasesmodel.StatusReceived), string(purchasesmodel.StatusCancelled)} {
		wg.Add(1)
		go func(status string) {
			defer wg.Done()
			<-start
			errs <- service.Update(context.Background(), doc.ID, purchasesdto.UpdatePurchaseDocumentRequest{Status: status}, purchasessvc.AuditContext{})
		}(status)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && !errors.Is(err, apperrors.ErrConflict) && !errors.Is(err, apperrors.ErrInvalidRequest) {
			t.Errorf("unexpected purchase transition error: %v", err)
		}
	}
	current, err := f.purchaseRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read purchase after concurrent transitions: %v", err)
	}
	if current.Status != string(purchasesmodel.StatusCancelled) {
		t.Fatalf("concurrent cancellation should leave the document cancelled, got %q", current.Status)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 5 {
		t.Fatalf("receipt/cancellation race left stock at %d instead of 5", got)
	}
	entries := f.journalEntries(t)
	if len(entries) != 0 && len(entries) != 2 {
		t.Fatalf("receipt/cancellation race left incomplete accounting entries: %d", len(entries))
	}
}

func TestIntegrationPurchaseReceiptAndCancellationAreIdempotent(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 5, 1)
	doc := &purchasesmodel.PurchaseDocument{
		DocType: string(purchasesmodel.DocumentTypeOrder), DocumentNumber: "PO-" + primitive.NewObjectID().Hex(),
		SupplierID: primitive.NewObjectID(), WarehouseID: warehouseID,
		IssueDate: time.Now().UTC(), Currency: "USD", Status: string(purchasesmodel.StatusApproved),
		Items:    []purchasesmodel.PurchaseItem{{ID: primitive.NewObjectID(), ProductID: productID, WarehouseID: warehouseID, Quantity: 2, UnitCost: 3, LineTotal: 6}},
		Subtotal: 6, TotalAmount: 6,
	}
	if err := f.purchaseRepo.Create(context.Background(), doc); err != nil {
		t.Fatalf("create purchase document: %v", err)
	}
	service := purchasessvc.New(f.purchaseRepo, f.inventoryRepo, nil, f.accountsRepo, f.productRepo, f.client)
	receive := purchasesdto.UpdatePurchaseDocumentRequest{Status: string(purchasesmodel.StatusReceived)}
	if err := service.Update(context.Background(), doc.ID, receive, purchasessvc.AuditContext{}); err != nil {
		t.Fatalf("receive purchase: %v", err)
	}
	if err := service.Update(context.Background(), doc.ID, receive, purchasessvc.AuditContext{}); err != nil {
		t.Fatalf("retry purchase receipt: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 7 {
		t.Fatalf("receipt retry duplicated stock, got quantity %d", got)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("receipt retry duplicated accounting, got %d entries", got)
	}
	cancel := purchasesdto.UpdatePurchaseDocumentRequest{Status: string(purchasesmodel.StatusCancelled)}
	if err := service.Update(context.Background(), doc.ID, cancel, purchasessvc.AuditContext{}); err != nil {
		t.Fatalf("cancel received purchase: %v", err)
	}
	if err := service.Update(context.Background(), doc.ID, cancel, purchasessvc.AuditContext{}); err != nil {
		t.Fatalf("retry purchase cancellation: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 5 {
		t.Fatalf("receipt cancellation should restore stock once, got quantity %d", got)
	}
	if got := len(f.journalEntries(t)); got != 2 {
		t.Fatalf("receipt cancellation should create one reversal, got %d entries", got)
	}
	if err := service.Delete(context.Background(), doc.ID, purchasessvc.AuditContext{}); err != nil {
		t.Fatalf("delete cancelled purchase: %v", err)
	}
}

func TestIntegrationPurchaseCancellationDoesNotClampConsumedStock(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, _ := f.createStock(t, 0, 0)
	doc := &purchasesmodel.PurchaseDocument{
		DocType: string(purchasesmodel.DocumentTypeOrder), DocumentNumber: "PO-" + primitive.NewObjectID().Hex(),
		SupplierID: primitive.NewObjectID(), WarehouseID: warehouseID,
		IssueDate: time.Now().UTC(), Currency: "USD", Status: string(purchasesmodel.StatusApproved),
		Items:    []purchasesmodel.PurchaseItem{{ID: primitive.NewObjectID(), ProductID: productID, WarehouseID: warehouseID, Quantity: 2, UnitCost: 3, LineTotal: 6}},
		Subtotal: 6, TotalAmount: 6,
	}
	if err := f.purchaseRepo.Create(context.Background(), doc); err != nil {
		t.Fatalf("create purchase document: %v", err)
	}
	purchaseService := purchasessvc.New(f.purchaseRepo, f.inventoryRepo, nil, f.accountsRepo, f.productRepo, f.client)
	if err := purchaseService.Update(context.Background(), doc.ID, purchasesdto.UpdatePurchaseDocumentRequest{Status: string(purchasesmodel.StatusReceived)}, purchasessvc.AuditContext{}); err != nil {
		t.Fatalf("receive purchase: %v", err)
	}
	inventoryService := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	if _, err := inventoryService.AdjustStock(context.Background(), productID, warehouseID, -2, "subsequent-consumption", inventorysvc.AuditContext{}, primitive.NewObjectID().Hex()); err != nil {
		t.Fatalf("consume received stock: %v", err)
	}
	journalEntriesBeforeCancel := f.journalEntries(t)
	err := purchaseService.Update(context.Background(), doc.ID, purchasesdto.UpdatePurchaseDocumentRequest{Status: string(purchasesmodel.StatusCancelled)}, purchasessvc.AuditContext{})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("cancellation with consumed stock should conflict, got %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 0 {
		t.Fatalf("failed cancellation clamped or changed consumed stock, got %d", got)
	}
	current, err := f.purchaseRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read purchase after rejected cancellation: %v", err)
	}
	if current.Status != string(purchasesmodel.StatusReceived) {
		t.Fatalf("rejected cancellation changed status to %q", current.Status)
	}
	if got := len(f.journalEntries(t)); got != len(journalEntriesBeforeCancel) {
		t.Fatalf("rejected cancellation changed the journal entry count from %d to %d", len(journalEntriesBeforeCancel), got)
	}
}

func TestIntegrationInventoryQuantityUpdateRejectsStaleAbsoluteWrite(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, item := f.createStock(t, 10, 0)
	movement := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "adjustment", Quantity: 5, CreatedAt: time.Now().UTC()}
	if err := f.inventoryRepo.AdjustQuantity(context.Background(), item.ID, 5, movement); err != nil {
		t.Fatalf("apply concurrent atomic adjustment: %v", err)
	}
	staleMovement := inventorymodel.InventoryTransaction{ID: primitive.NewObjectID(), Type: "adjustment", Quantity: -2, CreatedAt: time.Now().UTC()}
	err := f.inventoryRepo.SetQuantity(context.Background(), item.ID, 10, 0, 8, staleMovement)
	if err == nil {
		t.Fatal("stale absolute quantity update should conflict")
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 15 {
		t.Fatalf("stale write overwrote atomic adjustment, got quantity %d", got)
	}
}

func TestIntegrationInventoryQuantityUpdatePostsBalancedJournalEntry(t *testing.T) {
	f := newFixture(t)
	productID, warehouseID, item := f.createStock(t, 10, 2)
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	quantity := int64(12)

	if err := service.Update(context.Background(), item.ID, inventorydto.UpdateInventoryRequest{QuantityOnHand: &quantity}, inventorysvc.AuditContext{}); err != nil {
		t.Fatalf("update inventory quantity: %v", err)
	}
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != quantity {
		t.Fatalf("inventory quantity = %d, want %d", got, quantity)
	}
	product, err := f.productRepo.FindByID(context.Background(), productID)
	if err != nil {
		t.Fatalf("read product current stock: %v", err)
	}
	if product.CurrentStock != quantity {
		t.Fatalf("product current stock = %d, want %d", product.CurrentStock, quantity)
	}
	entries := f.journalEntries(t)
	if len(entries) != 1 {
		t.Fatalf("quantity adjustment created %d journal entries, want one", len(entries))
	}
	entry := entries[0]
	if entry.EntryType != "inventory_adjustment" || len(entry.Lines) != 2 {
		t.Fatalf("unexpected adjustment entry: %#v", entry)
	}
	if entry.Lines[0].Debit != 4 || entry.Lines[1].Credit != 4 {
		t.Fatalf("adjustment entry is not balanced at the inventory cost: %#v", entry.Lines)
	}

	if err := service.Update(context.Background(), item.ID, inventorydto.UpdateInventoryRequest{QuantityOnHand: &quantity}, inventorysvc.AuditContext{}); err != nil {
		t.Fatalf("retry unchanged inventory quantity: %v", err)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("unchanged quantity retry created %d journal entries, want one", got)
	}
}

func TestIntegrationInventoryCreateUpdatesProductCurrentStock(t *testing.T) {
	f := newFixture(t)
	product := &productmodel.Product{Code: "P-" + primitive.NewObjectID().Hex(), Name: "Opening Stock Product", Status: "active"}
	if err := f.productRepo.Create(context.Background(), product); err != nil {
		t.Fatalf("create product: %v", err)
	}
	warehouse := &warehousemodel.Warehouse{Code: "W-" + primitive.NewObjectID().Hex(), Name: "Opening Stock Warehouse", Status: "active"}
	if err := f.warehouseRepo.Create(context.Background(), warehouse); err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)
	item, err := service.Create(context.Background(), inventorydto.CreateInventoryRequest{
		ProductID: product.ID, WarehouseID: warehouse.ID, QuantityOnHand: 6,
	}, inventorysvc.AuditContext{})
	if err != nil {
		t.Fatalf("create inventory item: %v", err)
	}
	updatedProduct, err := f.productRepo.FindByID(context.Background(), product.ID)
	if err != nil {
		t.Fatalf("read product after stock creation: %v", err)
	}
	if updatedProduct.CurrentStock != 6 || item.QuantityOnHand != 6 {
		t.Fatalf("initial stock mismatch: product=%d inventory=%d", updatedProduct.CurrentStock, item.QuantityOnHand)
	}
}

func TestIntegrationInventoryTransferCreatesDestinationStock(t *testing.T) {
	f := newFixture(t)
	productID, fromWarehouseID, _ := f.createStock(t, 7, 4)
	destination := &warehousemodel.Warehouse{Code: "W-" + primitive.NewObjectID().Hex(), Name: "Destination Warehouse", Status: "active"}
	if err := f.warehouseRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}
	toWarehouseID := destination.ID
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)

	if err := service.TransferStock(context.Background(), productID, fromWarehouseID, toWarehouseID, 3, "integration transfer", inventorysvc.AuditContext{}, primitive.NewObjectID().Hex()); err != nil {
		t.Fatalf("transfer to empty warehouse: %v", err)
	}
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 4 {
		t.Fatalf("source warehouse quantity = %d, want 4", got)
	}
	if got := f.stock(t, productID, toWarehouseID).QuantityOnHand; got != 3 {
		t.Fatalf("destination warehouse quantity = %d, want 3", got)
	}
	if got := f.stock(t, productID, toWarehouseID).AverageCost; got != 4 {
		t.Fatalf("destination warehouse average cost = %v, want 4", got)
	}
}

func TestIntegrationInventoryTransferBlendsDestinationAverageCost(t *testing.T) {
	f := newFixture(t)
	productID, fromWarehouseID, _ := f.createStock(t, 7, 4)
	destination := &warehousemodel.Warehouse{Code: "W-" + primitive.NewObjectID().Hex(), Name: "Destination Warehouse", Status: "active"}
	if err := f.warehouseRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}
	destinationStock := &inventorymodel.InventoryItem{
		ProductID: productID, WarehouseID: destination.ID,
		QuantityOnHand: 1, AvailableQuantity: 1, AverageCost: 2, Status: "active",
	}
	if err := f.inventoryRepo.Create(context.Background(), destinationStock); err != nil {
		t.Fatalf("create destination stock: %v", err)
	}
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)

	if err := service.TransferStock(context.Background(), productID, fromWarehouseID, destination.ID, 3, "integration transfer", inventorysvc.AuditContext{}, primitive.NewObjectID().Hex()); err != nil {
		t.Fatalf("transfer into existing warehouse stock: %v", err)
	}
	updated := f.stock(t, productID, destination.ID)
	if updated.QuantityOnHand != 4 || updated.AverageCost != 3.5 {
		t.Fatalf("destination valuation after transfer: quantity=%d averageCost=%v, want 4 and 3.5", updated.QuantityOnHand, updated.AverageCost)
	}
}

func TestIntegrationInventoryTransferRejectsInconsistentStock(t *testing.T) {
	f := newFixture(t)
	productID, fromWarehouseID, source := f.createStock(t, 7, 4)
	if err := f.inventoryRepo.Update(context.Background(), source.ID, bson.M{"availableQuantity": 8}); err != nil {
		t.Fatalf("corrupt source availability for regression test: %v", err)
	}
	destination := &warehousemodel.Warehouse{Code: "W-" + primitive.NewObjectID().Hex(), Name: "Destination Warehouse", Status: "active"}
	if err := f.warehouseRepo.Create(context.Background(), destination); err != nil {
		t.Fatalf("create destination warehouse: %v", err)
	}
	service := inventorysvc.New(f.inventoryRepo, nil, f.client, f.accountsRepo, f.productRepo, f.warehouseRepo)

	err := service.TransferStock(context.Background(), productID, fromWarehouseID, destination.ID, 1, "integration transfer", inventorysvc.AuditContext{}, primitive.NewObjectID().Hex())
	if !errors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("transfer with inconsistent source quantities should be rejected, got %v", err)
	}
	if got := f.stock(t, productID, fromWarehouseID).QuantityOnHand; got != 7 {
		t.Fatalf("rejected transfer changed source quantity to %d", got)
	}
	if _, err := f.inventoryRepo.FindByProductAndWarehouse(context.Background(), productID, destination.ID); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("rejected transfer should not create destination stock, got error %v", err)
	}
}

func TestIntegrationDuplicateSourceJournalEntryIsRejected(t *testing.T) {
	f := newFixture(t)
	sourceID := primitive.NewObjectID()
	entry := &accountsmodel.JournalEntry{
		EntryDate: time.Now().UTC(), Reference: "duplicate-source", SourceDocumentID: &sourceID,
		EntryType: "test_posting", Status: "posted",
		Lines: []accountsmodel.JournalEntryLine{},
	}
	if err := f.accountsRepo.CreateJournalEntry(context.Background(), entry); err != nil {
		t.Fatalf("insert first source entry: %v", err)
	}
	duplicate := &accountsmodel.JournalEntry{
		EntryDate: time.Now().UTC(), Reference: "duplicate-source", SourceDocumentID: &sourceID,
		EntryType: "test_posting", Status: "posted",
	}
	err := f.accountsRepo.CreateJournalEntry(context.Background(), duplicate)
	if err == nil {
		t.Fatal("duplicate source/type journal entry unexpectedly succeeded")
	}
	if !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("expected duplicate-key error, got %v", err)
	}
}

func TestIntegrationSupplierPaymentReducesBalanceAndPreventsPurchaseCancellation(t *testing.T) {
	f := newFixture(t)
	supplierRepo := suppliersrepo.NewMongoRepository(f.db)
	if err := supplierRepo.EnsureIndexes(context.Background()); err != nil {
		t.Fatalf("create supplier indexes: %v", err)
	}
	supplier := &suppliersmodel.Supplier{
		Code: "SUP-" + primitive.NewObjectID().Hex(), Name: "Payment Integration Supplier",
		Currency: "USD", Status: "active", OutstandingBalance: 12,
	}
	if err := supplierRepo.Create(context.Background(), supplier); err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	doc := &purchasesmodel.PurchaseDocument{
		DocType: string(purchasesmodel.DocumentTypeReceipt), DocumentNumber: "PO-" + primitive.NewObjectID().Hex(),
		SupplierID: supplier.ID, IssueDate: time.Now().UTC(), Currency: "USD",
		Status: string(purchasesmodel.StatusReceived), PaymentStatus: string(purchasesmodel.PaymentPending),
		TotalAmount: 12,
	}
	if err := f.purchaseRepo.Create(context.Background(), doc); err != nil {
		t.Fatalf("create received purchase: %v", err)
	}

	paymentService := accountssvc.New(f.accountsRepo, nil, f.client, f.purchaseRepo, supplierRepo)
	supplierID := supplier.ID
	payment, err := paymentService.CreatePayment(context.Background(), accountsdto.CreatePaymentRequest{
		IdempotencyKey: "supplier-payment-once", Direction: string(accountsmodel.PaymentDirectionOutgoing),
		SupplierID: &supplierID, Amount: 5, Currency: "USD",
	}, accountssvc.AuditContext{})
	if err != nil {
		t.Fatalf("create supplier payment: %v", err)
	}
	if _, err := paymentService.AllocatePayment(context.Background(), accountsdto.AllocatePaymentRequest{
		IdempotencyKey: "supplier-allocation-once", PaymentID: payment.ID,
		DocumentType: doc.DocType, DocumentID: doc.ID, Amount: 5,
	}, accountssvc.AuditContext{}); err != nil {
		t.Fatalf("allocate supplier payment: %v", err)
	}

	updatedSupplier, err := supplierRepo.FindByID(context.Background(), supplier.ID)
	if err != nil {
		t.Fatalf("read supplier after payment allocation: %v", err)
	}
	if updatedSupplier.OutstandingBalance != 7 {
		t.Fatalf("supplier outstanding balance = %v, want 7", updatedSupplier.OutstandingBalance)
	}
	updatedDocument, err := f.purchaseRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read purchase after payment allocation: %v", err)
	}
	if updatedDocument.PaymentStatus != string(purchasesmodel.PaymentPartial) {
		t.Fatalf("purchase payment status = %q, want partial", updatedDocument.PaymentStatus)
	}

	purchaseService := purchasessvc.New(f.purchaseRepo, f.inventoryRepo, nil, f.accountsRepo, supplierRepo, f.client)
	err = purchaseService.Update(context.Background(), doc.ID, purchasesdto.UpdatePurchaseDocumentRequest{
		PaymentStatus: string(purchasesmodel.PaymentPaid),
	}, purchasessvc.AuditContext{})
	if !errors.Is(err, apperrors.ErrInvalidRequest) {
		t.Fatalf("manually setting purchase payment status should be rejected, got %v", err)
	}
	err = purchaseService.Update(context.Background(), doc.ID, purchasesdto.UpdatePurchaseDocumentRequest{
		Status: string(purchasesmodel.StatusCancelled),
	}, purchasessvc.AuditContext{})
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("cancelling a purchase with an allocated payment should conflict, got %v", err)
	}
	updatedDocument, err = f.purchaseRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read purchase after rejected cancellation: %v", err)
	}
	if updatedDocument.Status != string(purchasesmodel.StatusReceived) {
		t.Fatalf("rejected cancellation changed purchase status to %q", updatedDocument.Status)
	}
}

func TestIntegrationCustomerPaymentIsIdempotentAndCreditAppliesToFutureSales(t *testing.T) {
	f := newFixture(t)
	customer := &customersmodel.Customer{
		Code: "C-" + primitive.NewObjectID().Hex(), Name: "Direct Payment Customer",
		Currency: "USD", Status: "active", CurrentBalance: 20,
	}
	if err := f.customerRepo.Create(context.Background(), customer); err != nil {
		t.Fatalf("create customer: %v", err)
	}

	paymentService := accountssvc.New(f.accountsRepo, nil, f.client, f.salesRepo, f.purchaseRepo, f.customerRepo)
	actorID := primitive.NewObjectID()
	request := accountsdto.CustomerPaymentRequest{
		Type: "bank", Amount: 35, Date: "2026-01-02", Notes: "Customer credit",
	}
	payment, err := paymentService.CreateCustomerPayment(
		context.Background(), customer.ID, request, "customer-payment-once",
		accountssvc.AuditContext{ActorID: actorID, ActorEmail: "recorder@example.test"},
	)
	if err != nil {
		t.Fatalf("record customer payment: %v", err)
	}
	if payment.AppliedAmount != 35 || payment.UnappliedAmount != 0 {
		t.Fatalf("customer payment applied/unapplied amounts = %v/%v, want 35/0", payment.AppliedAmount, payment.UnappliedAmount)
	}

	retried, err := paymentService.CreateCustomerPayment(
		context.Background(), customer.ID, request, "customer-payment-once",
		accountssvc.AuditContext{ActorID: actorID, ActorEmail: "recorder@example.test"},
	)
	if err != nil {
		t.Fatalf("retry customer payment: %v", err)
	}
	if retried.ID != payment.ID {
		t.Fatalf("retry returned payment %s, want original %s", retried.ID.Hex(), payment.ID.Hex())
	}
	changedRequest := request
	changedRequest.Amount = 36
	if _, err := paymentService.CreateCustomerPayment(
		context.Background(), customer.ID, changedRequest, "customer-payment-once",
		accountssvc.AuditContext{ActorID: actorID},
	); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("reusing payment key with a different amount should conflict, got %v", err)
	}

	updatedCustomer, err := f.customerRepo.FindByID(context.Background(), customer.ID)
	if err != nil {
		t.Fatalf("read customer after payment: %v", err)
	}
	if updatedCustomer.CurrentBalance != 0 || updatedCustomer.CreditBalance != 15 {
		t.Fatalf("payment balances = debt %v, credit %v; want 0 and 15", updatedCustomer.CurrentBalance, updatedCustomer.CreditBalance)
	}
	statement, err := f.customerRepo.ListTransactions(context.Background(), customer.ID)
	if err != nil {
		t.Fatalf("read customer statement: %v", err)
	}
	if len(statement) != 1 || statement[0].RecordedBy != actorID || statement[0].RecordedByEmail != "recorder@example.test" {
		t.Fatalf("customer statement did not retain the single receipt and recorder: %+v", statement)
	}

	productID, warehouseID, _ := f.createStock(t, 10, 2)
	doc := &salesmodel.SalesDocument{
		DocType: string(salesmodel.DocumentTypeInvoice), DocumentNumber: "INV-" + primitive.NewObjectID().Hex(),
		CustomerID: customer.ID, WarehouseID: warehouseID, IssueDate: time.Now().UTC(),
		Currency: "USD", Status: string(salesmodel.StatusDraft), PaymentStatus: string(salesmodel.PaymentPending),
		Items: []salesmodel.SalesItem{{
			ID: primitive.NewObjectID(), ProductID: productID, WarehouseID: warehouseID,
			Quantity: 1, UnitPrice: 10, LineTotal: 10,
		}},
		Subtotal: 10, TotalAmount: 10,
	}
	if err := f.salesRepo.Create(context.Background(), doc); err != nil {
		t.Fatalf("create future sales invoice: %v", err)
	}
	salesService := newSalesService(f)
	approvalService, approvalRequest, decidedBy := requestSalesApproval(t, f, doc.ID)
	if err := decideSalesApproval(t, approvalService, approvalRequest, decidedBy, salesService, doc.ID); err != nil {
		t.Fatalf("approve invoice using customer credit: %v", err)
	}

	updatedCustomer, err = f.customerRepo.FindByID(context.Background(), customer.ID)
	if err != nil {
		t.Fatalf("read customer after applying credit: %v", err)
	}
	if updatedCustomer.CurrentBalance != 0 || updatedCustomer.CreditBalance != 5 {
		t.Fatalf("balances after applying credit = debt %v, credit %v; want 0 and 5", updatedCustomer.CurrentBalance, updatedCustomer.CreditBalance)
	}
	postedInvoice, err := f.salesRepo.FindByID(context.Background(), doc.ID)
	if err != nil {
		t.Fatalf("read approved invoice: %v", err)
	}
	if postedInvoice.CustomerCreditApplied != 10 || postedInvoice.PaymentStatus != string(salesmodel.PaymentPaid) {
		t.Fatalf("invoice credit/payment status = %v/%q, want 10/paid", postedInvoice.CustomerCreditApplied, postedInvoice.PaymentStatus)
	}
	if got := f.accountBalance(t, "UNAPPLIED_AR"); got != -5 {
		t.Fatalf("remaining customer credit account balance = %v, want -5", got)
	}
	// The fixture seeds a customer debt of 20 without an opening ledger entry.
	if got := f.accountBalance(t, "AR"); got != -20 {
		t.Fatalf("accounts receivable after applying credit = %v, want -20", got)
	}
}
