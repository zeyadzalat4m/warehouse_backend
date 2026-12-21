package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	"github.com/manufacturing-erp/backend/internal/app"
	approvalsrepo "github.com/manufacturing-erp/backend/internal/approvals/repository"
	authdto "github.com/manufacturing-erp/backend/internal/auth/dto"
	customersmodel "github.com/manufacturing-erp/backend/internal/customers/model"
	customersrepo "github.com/manufacturing-erp/backend/internal/customers/repository"
	inventorymodel "github.com/manufacturing-erp/backend/internal/inventory/model"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	productsmodel "github.com/manufacturing-erp/backend/internal/products/model"
	productsrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	purchasesmodel "github.com/manufacturing-erp/backend/internal/purchases/model"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	rolesrepo "github.com/manufacturing-erp/backend/internal/roles/repository"
	salesmodel "github.com/manufacturing-erp/backend/internal/sales/model"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	suppliersmodel "github.com/manufacturing-erp/backend/internal/suppliers/model"
	suppliersrepo "github.com/manufacturing-erp/backend/internal/suppliers/repository"
	usersdto "github.com/manufacturing-erp/backend/internal/users/dto"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
	usersvc "github.com/manufacturing-erp/backend/internal/users/service"
	warehousesmodel "github.com/manufacturing-erp/backend/internal/warehouses/model"
	warehousesrepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	"github.com/manufacturing-erp/backend/pkg/configs"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/security"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type httpTestResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
	Errors  []string       `json:"errors"`
}

type httpWorkflowClient struct {
	server *httptest.Server
	client *http.Client
}

func newHTTPWorkflowClient(t *testing.T, f *fixture) *httpWorkflowClient {
	t.Helper()
	cfg := configs.Config{
		AppEnv:                "development",
		AppName:               "integration-test",
		HTTPPort:              "0",
		MongoURI:              strings.TrimSpace(os.Getenv("MONGO_INTEGRATION_URI")),
		MongoDatabase:         f.db.Name(),
		JWTAccessSecret:       "integration-access-secret",
		JWTRefreshSecret:      "integration-refresh-secret",
		JWTAccessTTL:          15 * time.Minute,
		JWTRefreshTTL:         time.Hour,
		BcryptCost:            4,
		CORSAllowedOrigins:    []string{"http://localhost:5173"},
		RequestBodyLimitBytes: 1 << 20,
		RateLimitPerMinute:    10000,
	}
	server, cleanup, err := app.NewServer(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("start API against isolated test database: %v", err)
	}
	httpServer := httptest.NewServer(server.Handler)
	t.Cleanup(func() {
		httpServer.Close()
		cleanup()
	})
	return &httpWorkflowClient{server: httpServer, client: httpServer.Client()}
}

func (c *httpWorkflowClient) do(t *testing.T, method, path, token string, payload any, headers map[string]string) (int, httpTestResponse) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("encode %s request: %v", path, err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, c.server.URL+path, body)
	if err != nil {
		t.Fatalf("create %s request: %v", path, err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := c.client.Do(request)
	if err != nil {
		t.Fatalf("send %s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	var wire struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
		Errors  []string        `json:"errors"`
	}
	if err := json.NewDecoder(response.Body).Decode(&wire); err != nil && err != io.EOF {
		t.Fatalf("decode %s response: %v", path, err)
	}
	result := httpTestResponse{Success: wire.Success, Message: wire.Message, Errors: wire.Errors}
	if len(wire.Data) > 0 && wire.Data[0] == '{' {
		if err := json.Unmarshal(wire.Data, &result.Data); err != nil {
			t.Fatalf("decode %s data: %v", path, err)
		}
	}
	return response.StatusCode, result
}

func (c *httpWorkflowClient) login(t *testing.T, email, password string) string {
	t.Helper()
	accessToken, _ := c.loginSession(t, email, password)
	return accessToken
}

func (c *httpWorkflowClient) loginSession(t *testing.T, email, password string) (string, string) {
	t.Helper()
	status, response := c.do(t, http.MethodPost, "/api/v1/auth/login", "", authdto.LoginRequest{
		Email: email, Password: password, DeviceID: "integration-test",
	}, nil)
	if status != http.StatusOK {
		t.Fatalf("login %q: status=%d message=%q errors=%v", email, status, response.Message, response.Errors)
	}
	auth, ok := response.Data["auth"].(map[string]any)
	if !ok {
		t.Fatalf("login %q response lacks auth data", email)
	}
	token, ok := auth["accessToken"].(string)
	if !ok || token == "" {
		t.Fatalf("login %q response lacks access token", email)
	}
	refreshToken, ok := auth["refreshToken"].(string)
	if !ok || refreshToken == "" {
		t.Fatalf("login %q response lacks refresh token", email)
	}
	return token, refreshToken
}

func (c *httpWorkflowClient) createAssignedUser(t *testing.T, adminToken, roleID, email string) string {
	t.Helper()
	status, response := c.do(t, http.MethodPost, "/api/v1/users", adminToken, map[string]any{
		"email": email, "password": "integration-password",
		"firstName": "Integration", "lastName": "User",
		"status": "active", "roleIds": []string{roleID},
	}, nil)
	if status != http.StatusCreated {
		t.Fatalf("create role-assigned user %q: status=%d message=%q errors=%v", email, status, response.Message, response.Errors)
	}
	return c.login(t, email, "integration-password")
}

func (c *httpWorkflowClient) requireStatus(t *testing.T, want int, method, path, token string, payload any, headers map[string]string) httpTestResponse {
	t.Helper()
	status, response := c.do(t, method, path, token, payload, headers)
	if status != want {
		t.Fatalf("%s %s: status=%d, want %d; message=%q errors=%v", method, path, status, want, response.Message, response.Errors)
	}
	if status >= http.StatusBadRequest {
		if response.Success || response.Message == "" {
			t.Fatalf("%s %s returned an invalid error envelope: success=%t message=%q", method, path, response.Success, response.Message)
		}
	} else if !response.Success {
		t.Fatalf("%s %s returned a failure envelope for HTTP %d: message=%q", method, path, status, response.Message)
	}
	return response
}

func TestIntegrationAuthenticatedHTTPWorkflows(t *testing.T) {
	f := newFixture(t)
	api := newHTTPWorkflowClient(t, f)

	api.requireStatus(t, http.StatusUnauthorized, http.MethodGet, "/api/v1/sales", "", nil, nil)

	register := map[string]string{
		"email": "unassigned@example.test", "password": "integration-password",
		"firstName": "Unassigned", "lastName": "User",
	}
	api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/auth/register", "", register, nil)
	unassignedToken, oldRefreshToken := api.loginSession(t, register["email"], register["password"])
	api.requireStatus(t, http.StatusForbidden, http.MethodGet, "/api/v1/sales", unassignedToken, nil, nil)
	refreshStatus, refreshed := api.do(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{
		"refreshToken": oldRefreshToken, "deviceId": "integration-test",
	}, nil)
	if refreshStatus != http.StatusOK {
		t.Fatalf("refresh valid session: status=%d message=%q errors=%v", refreshStatus, refreshed.Message, refreshed.Errors)
	}
	newRefreshToken, ok := refreshed.Data["refreshToken"].(string)
	if !ok || newRefreshToken == "" || newRefreshToken == oldRefreshToken {
		t.Fatal("refresh did not rotate the opaque refresh token")
	}
	api.requireStatus(t, http.StatusUnauthorized, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refreshToken": oldRefreshToken}, nil)
	api.requireStatus(t, http.StatusOK, http.MethodPost, "/api/v1/auth/logout", "", map[string]string{"refreshToken": newRefreshToken}, nil)
	api.requireStatus(t, http.StatusUnauthorized, http.MethodPost, "/api/v1/auth/refresh", "", map[string]string{"refreshToken": newRefreshToken}, nil)

	roleRepository := rolesrepo.NewMongoRepository(f.db)
	roles, _, err := roleRepository.List(context.Background(), query.Params{Limit: 100, SortBy: "name", SortOrder: 1})
	if err != nil {
		t.Fatalf("read seeded roles: %v", err)
	}
	roleIDs := make(map[string]string, len(roles))
	for _, role := range roles {
		roleIDs[role.Name] = role.ID.Hex()
	}
	for _, roleName := range []string{"Super Admin", "Sales Employee", "Sales Manager", "Purchasing Manager", "Accountant", "Read Only"} {
		if roleIDs[roleName] == "" {
			t.Fatalf("server did not seed required QA role %q", roleName)
		}
	}

	userRepository := usersrepo.NewMongoRepository(f.db)
	userService := usersvc.New(userRepository, security.NewPasswordHasher(4))
	admin, err := userService.Create(context.Background(), usersdto.CreateUserRequest{
		Email: "bootstrap-admin@example.test", Password: "integration-password",
		FirstName: "Bootstrap", LastName: "Admin", Status: "active",
		RoleIDs: []primitive.ObjectID{mustObjectID(t, roleIDs["Super Admin"])},
	})
	if err != nil {
		t.Fatalf("seed first admin through user service in isolated database: %v", err)
	}
	adminToken := api.login(t, admin.Email, "integration-password")
	salesEmployeeToken := api.createAssignedUser(t, adminToken, roleIDs["Sales Employee"], "sales-employee@example.test")
	salesManagerToken := api.createAssignedUser(t, adminToken, roleIDs["Sales Manager"], "sales-manager@example.test")
	purchaseManagerToken := api.createAssignedUser(t, adminToken, roleIDs["Purchasing Manager"], "purchasing-manager@example.test")
	accountantToken := api.createAssignedUser(t, adminToken, roleIDs["Accountant"], "accountant@example.test")
	readOnlyToken := api.createAssignedUser(t, adminToken, roleIDs["Read Only"], "read-only@example.test")

	productID, warehouseID, customerID, supplierID := seedHTTPWorkflowEntities(t, f)
	saleID := createHTTPDocument(t, api, http.MethodPost, "/api/v1/sales", salesEmployeeToken, map[string]any{
		"docType": "order", "customerId": customerID.Hex(), "warehouseId": warehouseID.Hex(),
		"items": []map[string]any{{
			"productId": productID.Hex(), "warehouseId": warehouseID.Hex(),
			"quantity": 2, "unitPrice": 5,
		}},
	})

	api.requireStatus(t, http.StatusForbidden, http.MethodPut, "/api/v1/sales/"+saleID, salesEmployeeToken, map[string]string{"status": "approved"}, nil)
	api.requireStatus(t, http.StatusForbidden, http.MethodPut, "/api/v1/sales/"+saleID, readOnlyToken, map[string]string{"status": "approved"}, nil)
	assertSaleStatus(t, f, saleID, string(salesmodel.StatusDraft))
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("forbidden sales transitions changed stock to %d", got)
	}

	api.requireStatus(t, http.StatusBadRequest, http.MethodPut, "/api/v1/sales/"+saleID, salesManagerToken, map[string]string{"status": "delivered"}, nil)
	assertSaleStatus(t, f, saleID, string(salesmodel.StatusDraft))
	api.requireStatus(t, http.StatusBadRequest, http.MethodPut, "/api/v1/sales/"+saleID, salesManagerToken, map[string]string{"status": "approved"}, nil)
	api.requireStatus(t, http.StatusBadRequest, http.MethodPut, "/api/v1/sales/"+saleID, salesManagerToken, map[string]string{"paymentStatus": "paid"}, nil)
	assertSaleStatus(t, f, saleID, string(salesmodel.StatusDraft))
	approvalResponse := api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/sales/"+saleID+"/approval-requests", salesEmployeeToken, nil, nil)
	api.requireStatus(t, http.StatusConflict, http.MethodPost, "/api/v1/sales/"+saleID+"/approval-requests", salesEmployeeToken, nil, nil)
	api.requireStatus(t, http.StatusOK, http.MethodGet, "/api/v1/approvals", salesManagerToken, nil, nil)
	approvalRequestID, ok := approvalResponse.Data["id"].(string)
	if !ok || approvalRequestID == "" {
		t.Fatalf("approval request response lacks id: %#v", approvalResponse.Data)
	}
	api.requireStatus(t, http.StatusForbidden, http.MethodPost, "/api/v1/approvals/"+approvalRequestID+"/decision", salesEmployeeToken, map[string]any{"approved": true}, nil)
	api.requireStatus(t, http.StatusOK, http.MethodPost, "/api/v1/approvals/"+approvalRequestID+"/decision", salesManagerToken, map[string]any{"approved": true}, nil)
	api.requireStatus(t, http.StatusOK, http.MethodPost, "/api/v1/approvals/"+approvalRequestID+"/decision", salesManagerToken, map[string]any{"approved": true}, nil)
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 8 {
		t.Fatalf("approval retries changed sales stock more than once, got %d", got)
	}
	if got := f.customerBalance(t, customerID); got != 10 {
		t.Fatalf("approved sale customer balance = %v, want 10", got)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("retry approval should create only one journal entry, got %d", got)
	}
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/sales/"+saleID, salesManagerToken, map[string]string{"status": "invoiced"}, nil)
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 8 {
		t.Fatalf("invoicing changed sales stock, got %d", got)
	}
	if got := len(f.journalEntries(t)); got != 1 {
		t.Fatalf("invoicing should not duplicate the sales journal entry, got %d", got)
	}
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/sales/"+saleID, salesManagerToken, map[string]string{"status": "cancelled"}, nil)
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 10 {
		t.Fatalf("sales approval and cancellation should restore initial stock, got %d", got)
	}
	if got := f.customerBalance(t, customerID); got != 0 {
		t.Fatalf("cancelled sale left customer balance %v", got)
	}
	for _, code := range []string{"AR", "REV", "COGS", "INV"} {
		if got := f.accountBalance(t, code); got != 0 {
			t.Fatalf("cancelled sale left %s account balance %v", code, got)
		}
	}
	if got := len(f.journalEntries(t)); got != 2 {
		t.Fatalf("sale posting and cancellation should create two journal entries, got %d", got)
	}

	paymentSaleID := createHTTPDocument(t, api, http.MethodPost, "/api/v1/sales", salesEmployeeToken, map[string]any{
		"docType": "order", "customerId": customerID.Hex(), "warehouseId": warehouseID.Hex(),
		"items": []map[string]any{{"productId": productID.Hex(), "warehouseId": warehouseID.Hex(), "quantity": 1, "unitPrice": 10}},
	})
	api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/sales/"+paymentSaleID+"/approval-requests", salesEmployeeToken, nil, nil)
	approvals, err := approvalsrepo.NewMongoRepository(f.db).List(context.Background(), "sales")
	if err != nil || len(approvals) != 2 {
		t.Fatalf("list persisted sales approval requests: count=%d err=%v", len(approvals), err)
	}
	var paymentApprovalID string
	for _, approval := range approvals {
		if approval.Reference == mustObjectID(t, paymentSaleID).Hex() {
			paymentApprovalID = approval.ID.Hex()
		}
	}
	if paymentApprovalID == "" {
		t.Fatal("no approval request found for payment sales document")
	}
	api.requireStatus(t, http.StatusOK, http.MethodPost, "/api/v1/approvals/"+paymentApprovalID+"/decision", salesManagerToken, map[string]any{"approved": true}, nil)
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/sales/"+paymentSaleID, salesManagerToken, map[string]string{"status": "invoiced"}, nil)
	paymentBody := map[string]any{
		"direction": "incoming", "reference": "http-payment", "customerId": customerID.Hex(),
		"amount": 10, "currency": "USD",
	}
	api.requireStatus(t, http.StatusForbidden, http.MethodPost, "/api/v1/payments", salesManagerToken, paymentBody, map[string]string{"Idempotency-Key": "http-payment-denied"})
	createdPayment := api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/payments", accountantToken, paymentBody, map[string]string{"Idempotency-Key": "http-payment-create"})
	paymentID, ok := createdPayment.Data["id"].(string)
	if !ok || paymentID == "" {
		t.Fatalf("payment creation response lacks id: %#v", createdPayment.Data)
	}
	retriedPayment := api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/payments", accountantToken, paymentBody, map[string]string{"Idempotency-Key": "http-payment-create"})
	if retriedPayment.Data["id"] != paymentID {
		t.Fatalf("payment retry created a different payment id: got %v want %s", retriedPayment.Data["id"], paymentID)
	}
	allocationBody := map[string]any{
		"paymentId": paymentID, "documentType": "order", "documentId": paymentSaleID, "amount": 5,
	}
	api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/payments/allocations", accountantToken, allocationBody, map[string]string{"Idempotency-Key": "http-payment-allocation-partial"})
	api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/payments/allocations", accountantToken, allocationBody, map[string]string{"Idempotency-Key": "http-payment-allocation-partial"})
	if doc, err := f.salesRepo.FindByID(context.Background(), mustObjectID(t, paymentSaleID)); err != nil || doc.PaymentStatus != string(salesmodel.PaymentPartial) {
		t.Fatalf("partial allocation payment status = %v, err=%v", doc, err)
	}
	for code, want := range map[string]float64{"AR": 5, "CASH": 10, "UNAPPLIED_AR": -5} {
		if got := f.accountBalance(t, code); got != want {
			t.Errorf("partial allocation account %s balance = %v, want %v", code, got, want)
		}
	}
	if got := f.customerBalance(t, customerID); got != 5 {
		t.Errorf("partial allocation customer balance = %v, want 5", got)
	}
	allocationBody["amount"] = 5
	api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/payments/allocations", accountantToken, allocationBody, map[string]string{"Idempotency-Key": "http-payment-allocation-final"})
	if doc, err := f.salesRepo.FindByID(context.Background(), mustObjectID(t, paymentSaleID)); err != nil || doc.PaymentStatus != string(salesmodel.PaymentPaid) {
		t.Fatalf("full allocation payment status = %v, err=%v", doc, err)
	}
	historyRequest, err := http.NewRequest(http.MethodGet,
		api.server.URL+"/api/v1/payments/allocations/order/"+paymentSaleID, nil)
	if err != nil {
		t.Fatalf("create payment history request: %v", err)
	}
	historyRequest.Header.Set("Authorization", "Bearer "+accountantToken)
	historyHTTPResponse, err := api.client.Do(historyRequest)
	if err != nil {
		t.Fatalf("get payment allocation history: %v", err)
	}
	defer historyHTTPResponse.Body.Close()
	var historyResponse struct {
		Success bool             `json:"success"`
		Data    []map[string]any `json:"data"`
	}
	if err := json.NewDecoder(historyHTTPResponse.Body).Decode(&historyResponse); err != nil {
		t.Fatalf("decode payment allocation history: %v", err)
	}
	if historyHTTPResponse.StatusCode != http.StatusOK || !historyResponse.Success || len(historyResponse.Data) != 2 {
		t.Fatalf("payment allocation history response: status=%d success=%t data=%#v",
			historyHTTPResponse.StatusCode, historyResponse.Success, historyResponse.Data)
	}
	for _, allocation := range historyResponse.Data {
		if allocation["paymentId"] != paymentID || allocation["reference"] != "http-payment" ||
			allocation["currency"] != "USD" || allocation["amount"] != float64(5) {
			t.Fatalf("unexpected payment history allocation: %#v", allocation)
		}
	}
	if got := f.customerBalance(t, customerID); got != 0 {
		t.Errorf("full allocation customer balance = %v, want 0", got)
	}
	api.requireStatus(t, http.StatusConflict, http.MethodPut, "/api/v1/sales/"+paymentSaleID, salesManagerToken, map[string]string{"status": "cancelled"}, nil)

	initialInventoryBalance := f.accountBalance(t, "INV")
	purchaseID := createHTTPDocument(t, api, http.MethodPost, "/api/v1/purchases", purchaseManagerToken, map[string]any{
		"docType": "order", "supplierId": supplierID.Hex(), "warehouseId": warehouseID.Hex(),
		"items": []map[string]any{{
			"productId": productID.Hex(), "warehouseId": warehouseID.Hex(),
			"quantity": 2, "unitCost": 3,
		}},
	})
	api.requireStatus(t, http.StatusForbidden, http.MethodPut, "/api/v1/purchases/"+purchaseID, salesManagerToken, map[string]string{"status": "approved"}, nil)
	assertPurchaseStatus(t, f, purchaseID, string(purchasesmodel.StatusDraft))
	api.requireStatus(t, http.StatusBadRequest, http.MethodPut, "/api/v1/purchases/"+purchaseID, purchaseManagerToken, map[string]string{"status": "received"}, nil)
	assertPurchaseStatus(t, f, purchaseID, string(purchasesmodel.StatusDraft))
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 9 {
		t.Fatalf("invalid purchase transition changed inventory to %d", got)
	}
	if got := len(f.journalEntries(t)); got != 6 {
		t.Fatalf("invalid purchase transition changed journal entry count to %d", got)
	}
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/purchases/"+purchaseID, purchaseManagerToken, map[string]string{"status": "approved"}, nil)
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/purchases/"+purchaseID, purchaseManagerToken, map[string]string{"status": "received"}, nil)
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/purchases/"+purchaseID, purchaseManagerToken, map[string]string{"status": "received"}, nil)
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 11 {
		t.Fatalf("purchase receipt should add two units, got %d", got)
	}
	supplier, err := suppliersrepo.NewMongoRepository(f.db).FindByID(context.Background(), supplierID)
	if err != nil {
		t.Fatalf("read supplier after purchase receipt: %v", err)
	}
	if supplier.OutstandingBalance != 6 {
		t.Fatalf("purchase receipt outstanding balance = %v, want 6", supplier.OutstandingBalance)
	}
	if got := len(f.journalEntries(t)); got != 7 {
		t.Fatalf("receipt retry should create only one purchase journal entry, got %d", got-2)
	}
	if got := f.accountBalance(t, "AP"); got != -6 {
		t.Fatalf("purchase receipt accounts payable balance = %v, want -6", got)
	}
	api.requireStatus(t, http.StatusOK, http.MethodPut, "/api/v1/purchases/"+purchaseID, purchaseManagerToken, map[string]string{"status": "cancelled"}, nil)
	if got := f.stock(t, productID, warehouseID).QuantityOnHand; got != 9 {
		t.Fatalf("purchase cancellation should restore initial stock, got %d", got)
	}
	supplier, err = suppliersrepo.NewMongoRepository(f.db).FindByID(context.Background(), supplierID)
	if err != nil {
		t.Fatalf("read supplier after purchase cancellation: %v", err)
	}
	if supplier.OutstandingBalance != 0 {
		t.Fatalf("purchase cancellation left supplier outstanding balance %v", supplier.OutstandingBalance)
	}
	if got := len(f.journalEntries(t)); got != 8 {
		t.Fatalf("sales and purchase posting/reversals should create four journal entries, got %d", got)
	}
	for _, code := range []string{"INV", "AP"} {
		want := 0.0
		if code == "INV" {
			want = initialInventoryBalance
		}
		if got := f.accountBalance(t, code); got != want {
			t.Fatalf("purchase cancellation left %s account balance %v", code, got)
		}
	}

	api.requireStatus(t, http.StatusForbidden, http.MethodPost, "/api/v1/accounts/journal-entries", readOnlyToken,
		map[string]any{"entryDate": time.Now().UTC().Format(time.DateOnly), "lines": []map[string]any{}},
		map[string]string{"Idempotency-Key": primitive.NewObjectID().Hex()})
	debitID := createHTTPAccount(t, api, adminToken, "QA-DEBIT", "asset")
	creditID := createHTTPAccount(t, api, adminToken, "QA-CREDIT", "income")
	key := primitive.NewObjectID().Hex()
	journalBody := map[string]any{
		"entryDate": time.Now().UTC().Format(time.DateOnly), "reference": "qa-http-journal",
		"lines": []map[string]any{
			{"accountId": debitID, "debit": 7},
			{"accountId": creditID, "credit": 7},
		},
	}
	api.requireStatus(t, http.StatusBadRequest, http.MethodPost, "/api/v1/accounts/journal-entries", accountantToken,
		map[string]any{"entryDate": journalBody["entryDate"], "lines": []map[string]any{
			{"accountId": debitID, "debit": 7}, {"accountId": creditID, "credit": 6},
		}},
		map[string]string{"Idempotency-Key": key})
	assertHTTPAccountBalance(t, f, debitID, 0)
	assertHTTPAccountBalance(t, f, creditID, 0)
	if got := len(f.journalEntries(t)); got != 8 {
		t.Fatalf("unbalanced journal request changed journal count to %d", got)
	}

	first := api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/accounts/journal-entries", accountantToken, journalBody, map[string]string{"Idempotency-Key": key})
	retry := api.requireStatus(t, http.StatusCreated, http.MethodPost, "/api/v1/accounts/journal-entries", accountantToken, journalBody, map[string]string{"Idempotency-Key": key})
	firstID := first.Data["id"]
	if firstID == nil || retry.Data["id"] != firstID {
		t.Fatalf("journal retry returned a different entry: first=%v retry=%v", firstID, retry.Data["id"])
	}
	changedBody := map[string]any{
		"entryDate": journalBody["entryDate"], "reference": "qa-http-journal-different",
		"lines": []map[string]any{
			{"accountId": debitID, "debit": 8}, {"accountId": creditID, "credit": 8},
		},
	}
	api.requireStatus(t, http.StatusConflict, http.MethodPost, "/api/v1/accounts/journal-entries", accountantToken, changedBody, map[string]string{"Idempotency-Key": key})
	assertHTTPAccountBalance(t, f, debitID, 7)
	assertHTTPAccountBalance(t, f, creditID, -7)
	if got := len(f.journalEntries(t)); got != 9 {
		t.Fatalf("journal idempotency should leave one manual entry, total entries=%d", got)
	}
}

func seedHTTPWorkflowEntities(t *testing.T, f *fixture) (primitive.ObjectID, primitive.ObjectID, primitive.ObjectID, primitive.ObjectID) {
	t.Helper()
	ctx := context.Background()
	productID, warehouseID := primitive.NewObjectID(), primitive.NewObjectID()
	customer := &customersmodel.Customer{
		Code: "HTTP-" + primitive.NewObjectID().Hex(), Name: "HTTP Integration Customer",
		Currency: "USD", Status: "active", CreditLimit: 1000,
	}
	supplier := &suppliersmodel.Supplier{
		Code: "HTTP-" + primitive.NewObjectID().Hex(), Name: "HTTP Integration Supplier",
		Currency: "USD", Status: "active",
	}
	product := &productsmodel.Product{
		Code: "HTTP-" + primitive.NewObjectID().Hex(), Name: "HTTP Integration Product",
		CostPrice: 2, SellingPrice: 5, CurrentStock: 10, TrackInventory: true, Status: "active",
	}
	warehouse := &warehousesmodel.Warehouse{
		Code: "HTTP-" + primitive.NewObjectID().Hex(), Name: "HTTP Integration Warehouse", Status: "active",
	}
	if err := customersrepo.NewMongoRepository(f.db).Create(ctx, customer); err != nil {
		t.Fatalf("create integration customer: %v", err)
	}
	if err := suppliersrepo.NewMongoRepository(f.db).Create(ctx, supplier); err != nil {
		t.Fatalf("create integration supplier: %v", err)
	}
	if err := productsrepo.NewMongoRepository(f.db).Create(ctx, product); err != nil {
		t.Fatalf("create integration product: %v", err)
	}
	productID = product.ID
	if err := warehousesrepo.NewMongoRepository(f.db).Create(ctx, warehouse); err != nil {
		t.Fatalf("create integration warehouse: %v", err)
	}
	warehouseID = warehouse.ID
	if err := inventoryrepo.NewMongoRepository(f.db).Create(ctx, &inventorymodel.InventoryItem{
		ProductID: productID, WarehouseID: warehouseID, QuantityOnHand: 10,
		AvailableQuantity: 10, AverageCost: 2, Status: "active",
		Transactions: []inventorymodel.InventoryTransaction{{
			ID: primitive.NewObjectID(), Type: "initial", Quantity: 10, CreatedAt: time.Now().UTC(),
		}},
	}); err != nil {
		t.Fatalf("create initial integration inventory: %v", err)
	}
	return productID, warehouseID, customer.ID, supplier.ID
}

func createHTTPDocument(t *testing.T, api *httpWorkflowClient, method, path, token string, payload any) string {
	t.Helper()
	response := api.requireStatus(t, http.StatusCreated, method, path, token, payload, nil)
	id, ok := response.Data["id"].(string)
	if !ok || id == "" {
		t.Fatalf("%s response lacks document id", path)
	}
	return id
}

func createHTTPAccount(t *testing.T, api *httpWorkflowClient, token, code, accountType string) string {
	t.Helper()
	return createHTTPDocument(t, api, http.MethodPost, "/api/v1/accounts", token, map[string]any{
		"code": code, "name": code, "accountType": accountType, "currency": "USD",
	})
}

func assertSaleStatus(t *testing.T, f *fixture, id, want string) {
	t.Helper()
	record, err := salesrepo.NewMongoRepository(f.db).FindByID(context.Background(), mustObjectID(t, id))
	if err != nil {
		t.Fatalf("read workflow state: %v", err)
	}
	if record.Status != want {
		t.Fatalf("sales status = %q, want %q", record.Status, want)
	}
}

func assertPurchaseStatus(t *testing.T, f *fixture, id, want string) {
	t.Helper()
	record, err := purchasesrepo.NewMongoRepository(f.db).FindByID(context.Background(), mustObjectID(t, id))
	if err != nil {
		t.Fatalf("read workflow state: %v", err)
	}
	if record.Status != want {
		t.Fatalf("purchase status = %q, want %q", record.Status, want)
	}
}

func assertHTTPAccountBalance(t *testing.T, f *fixture, id string, want float64) {
	t.Helper()
	account, err := accountsrepo.NewMongoRepository(f.db).FindAccountByID(context.Background(), mustObjectID(t, id))
	if err != nil {
		t.Fatalf("read account %s after journal request: %v", id, err)
	}
	if account.Balance != want {
		t.Fatalf("account %q balance = %v, want %v", account.Code, account.Balance, want)
	}
}

func mustObjectID(t *testing.T, value string) primitive.ObjectID {
	t.Helper()
	id, err := primitive.ObjectIDFromHex(value)
	if err != nil {
		t.Fatalf("parse ObjectID %q: %v", value, err)
	}
	return id
}
