package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/reports/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	reports := group.Group("/reports")
	reports.GET("/sales", authmiddleware.RequirePermission("Reports.View"), h.SalesReport)
	reports.GET("/purchases", authmiddleware.RequirePermission("Reports.View"), h.PurchaseReport)
	reports.GET("/inventory", authmiddleware.RequirePermission("Reports.View"), h.InventoryReport)
	reports.GET("/customers/statement", authmiddleware.RequirePermission("Reports.View"), h.CustomerStatement)
	reports.GET("/suppliers/statement", authmiddleware.RequirePermission("Reports.View"), h.SupplierStatement)
	reports.GET("/profit", authmiddleware.RequirePermission("Reports.View"), h.ProfitReport)
}
