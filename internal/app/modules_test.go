package app

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	accountshandler "github.com/manufacturing-erp/backend/internal/accounts/handler"
	accountsroutes "github.com/manufacturing-erp/backend/internal/accounts/routes"
	dashboardhandler "github.com/manufacturing-erp/backend/internal/dashboard/handler"
	dashboardroutes "github.com/manufacturing-erp/backend/internal/dashboard/routes"
	inventoryhandler "github.com/manufacturing-erp/backend/internal/inventory/handler"
	inventoryroutes "github.com/manufacturing-erp/backend/internal/inventory/routes"
	notificationshandler "github.com/manufacturing-erp/backend/internal/notifications/handler"
	notificationsroutes "github.com/manufacturing-erp/backend/internal/notifications/routes"
	productshandler "github.com/manufacturing-erp/backend/internal/products/handler"
	productsroutes "github.com/manufacturing-erp/backend/internal/products/routes"
	reportshandler "github.com/manufacturing-erp/backend/internal/reports/handler"
	reportsroutes "github.com/manufacturing-erp/backend/internal/reports/routes"
	saleshandler "github.com/manufacturing-erp/backend/internal/sales/handler"
	salesroutes "github.com/manufacturing-erp/backend/internal/sales/routes"
	warehouseshandler "github.com/manufacturing-erp/backend/internal/warehouses/handler"
	warehousesroutes "github.com/manufacturing-erp/backend/internal/warehouses/routes"
)

func TestRegisterModuleRoutesSkipsModulesWithDedicatedRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	v1 := router.Group("/api/v1")

	productsroutes.Register(v1, productshandler.New(nil))
	inventoryroutes.Register(v1, inventoryhandler.New(nil))
	salesroutes.Register(v1, saleshandler.New(nil))
	accountsroutes.Register(v1, accountshandler.New(nil))
	dashboardroutes.Register(v1, dashboardhandler.New(nil))
	reportsroutes.Register(v1, reportshandler.New(nil))
	notificationsroutes.Register(v1, notificationshandler.New(nil))
	warehousesroutes.Register(v1, warehouseshandler.New(nil))

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("registerModuleRoutes panicked: %v", r)
		}
	}()

	registerModuleRoutes(v1)

	count := 0
	for _, route := range router.Routes() {
		if route.Method == "GET" && route.Path == "/api/v1/products" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one GET /api/v1/products route, got %d", count)
	}

	count = 0
	for _, route := range router.Routes() {
		if route.Method == "GET" && strings.HasPrefix(route.Path, "/api/v1/products") {
			count++
		}
	}
	if count < 1 {
		t.Fatalf("expected at least one product route, got %d", count)
	}

	count = 0
	for _, route := range router.Routes() {
		if route.Method == "GET" && route.Path == "/api/v1/warehouses" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one GET /api/v1/warehouses route, got %d", count)
	}
}
