package integration

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	accountsmodel "github.com/manufacturing-erp/backend/internal/accounts/model"
	"github.com/manufacturing-erp/backend/internal/purchases/model"
	rolesrepo "github.com/manufacturing-erp/backend/internal/roles/repository"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	usersdto "github.com/manufacturing-erp/backend/internal/users/dto"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
	usersvc "github.com/manufacturing-erp/backend/internal/users/service"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/security"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func newDashboardTestAPI(t *testing.T, f *fixture) (*httpWorkflowClient, string) {
	t.Helper()
	api := newHTTPWorkflowClient(t, f)
	roles, _, err := rolesrepo.NewMongoRepository(f.db).List(context.Background(), query.Params{
		Limit: 100, SortBy: "name", SortOrder: 1,
	})
	if err != nil {
		t.Fatalf("list seeded roles: %v", err)
	}
	var adminRoleID primitive.ObjectID
	for _, role := range roles {
		if role.Name == "Super Admin" {
			adminRoleID = role.ID
			break
		}
	}
	if adminRoleID.IsZero() {
		t.Fatal("Super Admin role was not seeded")
	}
	admin, err := usersvc.New(usersrepo.NewMongoRepository(f.db), security.NewPasswordHasher(4)).Create(
		context.Background(),
		usersdto.CreateUserRequest{
			Email: "dashboard-test-admin@example.test", Password: "integration-password",
			FirstName: "Dashboard", LastName: "Test", Status: "active",
			RoleIDs: []primitive.ObjectID{adminRoleID},
		},
	)
	if err != nil {
		t.Fatalf("create isolated dashboard test administrator: %v", err)
	}
	return api, api.login(t, admin.Email, "integration-password")
}

func TestIntegrationDashboardAndSalesReportMongoQueries(t *testing.T) {
	f := newFixture(t)
	api, token := newDashboardTestAPI(t, f)

	emptyReport := api.requireStatus(t, http.StatusOK, http.MethodGet, "/api/v1/reports/sales", token, nil, nil)
	if got := emptyReport.Data["count"]; got != float64(0) {
		t.Fatalf("empty sales report count = %v, want 0", got)
	}
	emptyDashboard := api.requireStatus(t, http.StatusOK, http.MethodGet, "/api/v1/dashboard/stats", token, nil, nil)
	for _, field := range []string{"revenue", "expenses", "profit", "inventoryValue"} {
		if got := emptyDashboard.Data[field]; got != float64(0) {
			t.Fatalf("empty dashboard %s = %v, want 0", field, got)
		}
	}

	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	sales := []struct {
		status        string
		paymentStatus string
		amount        float64
		date          time.Time
	}{
		{status: string(salesmodel.StatusDraft), paymentStatus: "pending", amount: 10, date: day},
		{status: string(salesmodel.StatusApproved), paymentStatus: "partial", amount: 20, date: day.Add(12 * time.Hour)},
		{status: string(salesmodel.StatusInvoiced), paymentStatus: "paid", amount: 30, date: day.Add(23*time.Hour + 59*time.Minute + 59*time.Second + 999999999*time.Nanosecond)},
		{status: string(salesmodel.StatusCancelled), paymentStatus: "overdue", amount: 40, date: day.Add(6 * time.Hour)},
		{status: string(salesmodel.StatusDraft), paymentStatus: "pending", amount: 5, date: day.Add(-time.Nanosecond)},
		{status: string(salesmodel.StatusApproved), paymentStatus: "pending", amount: 50, date: day.AddDate(0, 0, 1)},
	}
	var fullyPaidSaleID, cancelledSaleID primitive.ObjectID
	for index, record := range sales {
		doc := &salesmodel.SalesDocument{
			DocType:        string(salesmodel.DocumentTypeOrder),
			DocumentNumber: fmt.Sprintf("SO-REPORT-%02d", index),
			CustomerID:     primitive.NewObjectID(), WarehouseID: primitive.NewObjectID(),
			IssueDate: record.date, Currency: "USD", Status: record.status,
			PaymentStatus: record.paymentStatus,
			TotalAmount:   record.amount,
		}
		if err := f.salesRepo.Create(context.Background(), doc); err != nil {
			t.Fatalf("insert representative sales record %d: %v", index, err)
		}
		if record.paymentStatus == "paid" {
			fullyPaidSaleID = doc.ID
		}
		if record.status == string(salesmodel.StatusCancelled) {
			cancelledSaleID = doc.ID
		}
	}

	purchaseStatuses := []struct {
		status        string
		paymentStatus string
		amount        float64
	}{
		{status: "draft", paymentStatus: "pending", amount: 7},
		{status: "approved", paymentStatus: "partial", amount: 11},
		{status: "received", paymentStatus: "partial", amount: 19},
		{status: "received", paymentStatus: "paid", amount: 13},
		{status: "cancelled", paymentStatus: "pending", amount: 17},
	}
	for index, record := range purchaseStatuses {
		doc := &model.PurchaseDocument{
			DocType: "order", DocumentNumber: fmt.Sprintf("PO-DASH-%02d", index),
			SupplierID: primitive.NewObjectID(), WarehouseID: primitive.NewObjectID(),
			IssueDate: day.Add(8 * time.Hour), Currency: "USD",
			Status: record.status, PaymentStatus: record.paymentStatus, TotalAmount: record.amount,
		}
		if err := f.purchaseRepo.Create(context.Background(), doc); err != nil {
			t.Fatalf("insert representative purchase record %d: %v", index, err)
		}
	}
	var partiallyPaidPurchaseID, fullyPaidPurchaseID primitive.ObjectID
	purchaseRecordsForAllocations, _, err := f.purchaseRepo.List(context.Background(), query.Params{SortBy: "createdAt", SortOrder: -1})
	if err != nil {
		t.Fatalf("list purchase fixtures for payment allocations: %v", err)
	}
	for _, doc := range purchaseRecordsForAllocations {
		switch doc.DocumentNumber {
		case "PO-DASH-02":
			partiallyPaidPurchaseID = doc.ID
		case "PO-DASH-03":
			fullyPaidPurchaseID = doc.ID
		}
	}
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionIncoming, accountsmodel.PaymentStatusPosted, fullyPaidSaleID, 30)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionOutgoing, accountsmodel.PaymentStatusPosted, partiallyPaidPurchaseID, 6)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionOutgoing, accountsmodel.PaymentStatusPosted, fullyPaidPurchaseID, 13)

	revenueAccount := &accountsmodel.Account{Code: "QA-REV", Name: "QA Revenue", AccountType: "income", Currency: "USD", Status: "active"}
	expenseAccount := &accountsmodel.Account{Code: "QA-COGS", Name: "QA Cost of Goods Sold", AccountType: "expense", Currency: "USD", Status: "active"}
	assetAccount := &accountsmodel.Account{Code: "QA-AR", Name: "QA Receivable", AccountType: "asset", Currency: "USD", Status: "active"}
	liabilityAccount := &accountsmodel.Account{Code: "QA-INV", Name: "QA Inventory", AccountType: "asset", Currency: "USD", Status: "active"}
	for _, account := range []*accountsmodel.Account{revenueAccount, expenseAccount, assetAccount, liabilityAccount} {
		if err := f.accountsRepo.CreateAccount(context.Background(), account); err != nil {
			t.Fatalf("create accounting report fixture account: %v", err)
		}
	}
	for _, entry := range []*accountsmodel.JournalEntry{
		{EntryDate: day.Add(12 * time.Hour), Reference: "QA-SALES", Status: "posted", Lines: []accountsmodel.JournalEntryLine{
			{AccountID: assetAccount.ID, Debit: 50}, {AccountID: revenueAccount.ID, Credit: 50},
		}},
		{EntryDate: day.Add(13 * time.Hour), Reference: "QA-COGS", Status: "posted", Lines: []accountsmodel.JournalEntryLine{
			{AccountID: expenseAccount.ID, Debit: 12}, {AccountID: liabilityAccount.ID, Credit: 12},
		}},
	} {
		if err := f.accountsRepo.CreateJournalEntry(context.Background(), entry); err != nil {
			t.Fatalf("insert posted accounting report fixture: %v", err)
		}
	}
	for _, entry := range []*accountsmodel.JournalEntry{
		{EntryDate: day.Add(14 * time.Hour), Reference: "QA-SALE-REVERSED", SourceDocumentID: &cancelledSaleID, EntryType: "sales_posting", Status: "posted", Lines: []accountsmodel.JournalEntryLine{
			{AccountID: assetAccount.ID, Debit: 40}, {AccountID: revenueAccount.ID, Credit: 40},
			{AccountID: expenseAccount.ID, Debit: 4}, {AccountID: liabilityAccount.ID, Credit: 4},
		}},
		{EntryDate: day.Add(15 * time.Hour), Reference: "QA-SALE-REVERSED", SourceDocumentID: &cancelledSaleID, EntryType: "sales_reversal", Status: "posted", Lines: []accountsmodel.JournalEntryLine{
			{AccountID: assetAccount.ID, Credit: 40}, {AccountID: revenueAccount.ID, Debit: 40},
			{AccountID: expenseAccount.ID, Credit: 4}, {AccountID: liabilityAccount.ID, Debit: 4},
		}},
	} {
		if err := f.accountsRepo.CreateJournalEntry(context.Background(), entry); err != nil {
			t.Fatalf("insert accounting reversal fixture: %v", err)
		}
	}

	f.createStock(t, 5, 2)
	f.createStock(t, 3, 0)

	rangeQuery := "?from=2026-06-10&to=2026-06-10"
	report := api.requireStatus(t, http.StatusOK, http.MethodGet, "/api/v1/reports/sales"+rangeQuery, token, nil, nil)
	rows, ok := report.Data["rows"].([]any)
	if !ok {
		t.Fatalf("sales report rows have type %T, want []any", report.Data["rows"])
	}
	if got := report.Data["count"]; got != float64(4) || len(rows) != 4 {
		t.Fatalf("sales report count/rows = %v/%d, want 4/4", got, len(rows))
	}
	gotNumbers := make(map[string]bool, len(rows))
	var reportTotal float64
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("sales report row has type %T, want object", raw)
		}
		gotNumbers[row["documentNumber"].(string)] = true
		reportTotal += row["totalAmount"].(float64)
	}
	for _, expected := range []string{"SO-REPORT-00", "SO-REPORT-01", "SO-REPORT-02", "SO-REPORT-03"} {
		if !gotNumbers[expected] {
			t.Fatalf("sales report omitted in-range supported status record %s", expected)
		}
	}
	if reportTotal != 100 {
		t.Fatalf("sales report record total = %v, want 100", reportTotal)
	}

	dashboard := api.requireStatus(t, http.StatusOK, http.MethodGet, "/api/v1/dashboard/stats"+rangeQuery, token, nil, nil)
	assertNumber(t, dashboard.Data, "revenue", 50)
	assertNumber(t, dashboard.Data, "expenses", 12)
	assertNumber(t, dashboard.Data, "profit", 38)
	assertNumber(t, dashboard.Data, "inventoryValue", 10)
	assertNumber(t, dashboard.Data, "pendingPayments", 1)
	assertNumber(t, dashboard.Data, "outstandingReceivables", 20)
	assertNumber(t, dashboard.Data, "outstandingPayables", 13)

	salesRecords, total, err := f.salesRepo.List(context.Background(), query.Params{
		SortBy: "createdAt", SortOrder: -1,
	})
	if err != nil {
		t.Fatalf("list sales records underlying dashboard totals: %v", err)
	}
	if total != int64(len(sales)) || len(salesRecords) != len(sales) {
		t.Fatalf("underlying sales records total = %d/%d, want %d/%d", total, len(salesRecords), len(sales), len(sales))
	}
	var allSalesTotal float64
	for _, record := range salesRecords {
		allSalesTotal += record.TotalAmount
	}
	if allSalesTotal != 155 {
		t.Fatalf("underlying sales records total amount = %v, want 155", allSalesTotal)
	}
	var postedSalesTotal float64
	for _, record := range salesRecords {
		if record.IssueDate.Before(day) || !record.IssueDate.Before(day.AddDate(0, 0, 1)) {
			continue
		}
		if record.Status == string(salesmodel.StatusApproved) || record.Status == string(salesmodel.StatusInvoiced) {
			postedSalesTotal += record.TotalAmount
		}
	}
	if postedSalesTotal != 50 {
		t.Fatalf("underlying posted sales total = %v, want 50", postedSalesTotal)
	}
	purchaseRecords, purchaseCount, err := f.purchaseRepo.List(context.Background(), query.Params{
		SortBy: "createdAt", SortOrder: -1,
	})
	if err != nil {
		t.Fatalf("list purchase records underlying dashboard totals: %v", err)
	}
	var allPurchasesTotal float64
	for _, record := range purchaseRecords {
		allPurchasesTotal += record.TotalAmount
	}
	if purchaseCount != int64(len(purchaseStatuses)) || len(purchaseRecords) != len(purchaseStatuses) || allPurchasesTotal != 67 {
		t.Fatalf("underlying purchase records count/amount = %d/%d/%v, want %d/%d/67", purchaseCount, len(purchaseRecords), allPurchasesTotal, len(purchaseStatuses), len(purchaseStatuses))
	}
	var receivedPurchaseTotal float64
	for _, record := range purchaseRecords {
		if record.Status == "received" {
			receivedPurchaseTotal += record.TotalAmount
		}
	}
	if receivedPurchaseTotal != 32 {
		t.Fatalf("underlying received purchase total = %v, want 32", receivedPurchaseTotal)
	}
	inventoryRecords, inventoryCount, err := f.inventoryRepo.List(context.Background(), query.Params{
		SortBy: "createdAt", SortOrder: -1,
	})
	if err != nil {
		t.Fatalf("list inventory records underlying dashboard valuation: %v", err)
	}
	var inventoryTotal float64
	for _, record := range inventoryRecords {
		inventoryTotal += float64(record.QuantityOnHand) * record.AverageCost
	}
	if inventoryCount != int64(len(inventoryRecords)) || inventoryTotal != 10 {
		t.Fatalf("underlying inventory count/value = %d/%v, want %d/10", inventoryCount, inventoryTotal, len(inventoryRecords))
	}
}

func TestIntegrationDashboardOutstandingBalancesUsePostedAllocations(t *testing.T) {
	f := newFixture(t)
	api, token := newDashboardTestAPI(t, f)
	day := time.Now().UTC().Truncate(24 * time.Hour)
	sales := []struct {
		number, status, paymentStatus, docType string
		amount                                 float64
	}{
		{"AR-UNPAID", "approved", "pending", "order", 100},
		{"AR-PARTIAL", "invoiced", "partial", "invoice", 200},
		{"AR-PAID", "approved", "paid", "order", 75},
		{"AR-CANCELLED", "cancelled", "pending", "invoice", 60},
		{"AR-RETURN", "invoiced", "pending", "return", 40},
	}
	salesIDs := make(map[string]primitive.ObjectID, len(sales))
	for _, record := range sales {
		doc := &salesmodel.SalesDocument{
			DocType: record.docType, DocumentNumber: record.number,
			CustomerID: primitive.NewObjectID(), WarehouseID: primitive.NewObjectID(),
			IssueDate: day, Currency: "USD", Status: record.status,
			PaymentStatus: record.paymentStatus, TotalAmount: record.amount,
		}
		if err := f.salesRepo.Create(context.Background(), doc); err != nil {
			t.Fatalf("create sales balance fixture %s: %v", record.number, err)
		}
		salesIDs[record.number] = doc.ID
	}
	purchases := []struct {
		number, status, paymentStatus, docType string
		amount                                 float64
	}{
		{"AP-UNPAID", "received", "pending", "order", 80},
		{"AP-PARTIAL", "received", "partial", "invoice", 150},
		{"AP-PAID", "received", "paid", "order", 25},
		{"AP-REVERSED-PAYMENT", "received", "partial", "order", 60},
		{"AP-CANCELLED", "cancelled", "pending", "invoice", 70},
		{"AP-RETURN", "received", "pending", "return", 30},
	}
	purchaseIDs := make(map[string]primitive.ObjectID, len(purchases))
	for _, record := range purchases {
		doc := &model.PurchaseDocument{
			DocType: record.docType, DocumentNumber: record.number,
			SupplierID: primitive.NewObjectID(), WarehouseID: primitive.NewObjectID(),
			IssueDate: day, Currency: "USD", Status: record.status,
			PaymentStatus: record.paymentStatus, TotalAmount: record.amount,
		}
		if err := f.purchaseRepo.Create(context.Background(), doc); err != nil {
			t.Fatalf("create purchase balance fixture %s: %v", record.number, err)
		}
		purchaseIDs[record.number] = doc.ID
	}

	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionIncoming, accountsmodel.PaymentStatusPosted, salesIDs["AR-PARTIAL"], 50)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionIncoming, accountsmodel.PaymentStatusPosted, salesIDs["AR-PAID"], 75)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionIncoming, accountsmodel.PaymentStatusPosted, salesIDs["AR-CANCELLED"], 10)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionOutgoing, accountsmodel.PaymentStatusPosted, purchaseIDs["AP-PARTIAL"], 40)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionOutgoing, accountsmodel.PaymentStatusPosted, purchaseIDs["AP-PAID"], 25)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionOutgoing, accountsmodel.PaymentStatusReversed, purchaseIDs["AP-REVERSED-PAYMENT"], 30)
	insertPaymentAllocation(t, f, accountsmodel.PaymentDirectionOutgoing, accountsmodel.PaymentStatusPosted, purchaseIDs["AP-CANCELLED"], 10)

	rangeQuery := "?from=" + day.Format(time.DateOnly) + "&to=" + day.Format(time.DateOnly)
	dashboard := api.requireStatus(t, http.StatusOK, http.MethodGet, "/api/v1/dashboard/stats"+rangeQuery, token, nil, nil)
	assertNumber(t, dashboard.Data, "outstandingReceivables", 250)
	assertNumber(t, dashboard.Data, "outstandingPayables", 250)
	assertNumber(t, dashboard.Data, "pendingPayments", 2)
}

func insertPaymentAllocation(t *testing.T, f *fixture, direction accountsmodel.PaymentDirection, status accountsmodel.PaymentStatus, documentID primitive.ObjectID, amount float64) {
	t.Helper()
	payment := &accountsmodel.Payment{
		ID: primitive.NewObjectID(), Direction: direction, Type: accountsmodel.PaymentTypeCash,
		Reference: "QA-" + primitive.NewObjectID().Hex(), Amount: amount, AppliedAmount: amount,
		UnappliedAmount: 0, Currency: "USD", Status: status, PostedAt: time.Now().UTC(),
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if _, err := f.db.Collection("payments").InsertOne(context.Background(), payment); err != nil {
		t.Fatalf("insert payment balance fixture: %v", err)
	}
	allocation := &accountsmodel.PaymentAllocation{
		ID: primitive.NewObjectID(), PaymentID: payment.ID, DocumentType: "invoice",
		DocumentID: documentID, Amount: amount, CreatedAt: time.Now().UTC(),
	}
	if _, err := f.db.Collection("payment_allocations").InsertOne(context.Background(), allocation); err != nil {
		t.Fatalf("insert payment allocation balance fixture: %v", err)
	}
}

func assertNumber(t *testing.T, values map[string]any, key string, expected float64) {
	t.Helper()
	got, ok := values[key].(float64)
	if !ok || got != expected {
		t.Fatalf("dashboard %s = %v (%T), want %v", key, values[key], values[key], expected)
	}
}
