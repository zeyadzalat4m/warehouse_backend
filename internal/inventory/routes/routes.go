package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/inventory/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	inventory := group.Group("/inventory")
	inventory.GET("", authmiddleware.RequirePermission("Inventory.View"), h.List)
	inventory.POST("", authmiddleware.RequirePermission("Inventory.Create"), h.Create)
	inventory.POST("/adjustments", authmiddleware.RequirePermission("Inventory.Edit"), h.AdjustStock)
	inventory.POST("/transfers", authmiddleware.RequirePermission("Inventory.Edit"), h.TransferStock)
	inventory.GET("/:id", authmiddleware.RequirePermission("Inventory.View"), h.Get)
	inventory.PUT("/:id", authmiddleware.RequirePermission("Inventory.Edit"), h.Update)
	inventory.DELETE("/:id", authmiddleware.RequirePermission("Inventory.Delete"), h.Delete)
}
