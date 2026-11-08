package app

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/pkg/response"
)

var dedicatedRouteModules = map[string]struct{}{
	"products":      {},
	"inventory":     {},
	"sales":         {},
	"purchases":     {},
	"accounts":      {},
	"payments":      {},
	"dashboard":     {},
	"reports":       {},
	"notifications": {},
	"warehouses":    {},
}

var erpModules = []struct {
	Path       string
	Permission string
}{
	{Path: "warehouses", Permission: "Warehouses.View"},
	{Path: "manufacturing", Permission: "Manufacturing.View"},
	{Path: "invoices", Permission: "Invoices.View"},
	{Path: "payments", Permission: "Payments.View"},
	{Path: "reports", Permission: "Reports.View"},
	{Path: "settings", Permission: "Settings.View"},
	{Path: "audit", Permission: "Audit.View"},
}

func registerModuleRoutes(group *gin.RouterGroup) {
	for _, module := range erpModules {
		module := module
		if _, exists := dedicatedRouteModules[module.Path]; exists {
			continue
		}

		routes := group.Group("/" + module.Path)
		routes.Use(authmiddleware.RequirePermission(module.Permission))
		routes.GET("", func(c *gin.Context) {
			response.OK(c, strings.ReplaceAll(module.Path, "-", " ")+" module ready", gin.H{"module": module.Path, "status": "planned"})
		})
		routes.POST("", func(c *gin.Context) {
			response.Error(c, http.StatusNotImplemented, module.Path+" creation is scheduled for a module increment")
		})
	}
}
