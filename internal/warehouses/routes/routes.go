package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/warehouses/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	warehouses := group.Group("/warehouses")
	warehouses.GET("", authmiddleware.RequirePermission("Warehouses.View"), h.List)
	warehouses.POST("", authmiddleware.RequirePermission("Warehouses.Create"), h.Create)
	warehouses.GET("/:id", authmiddleware.RequirePermission("Warehouses.View"), h.Get)
	warehouses.PUT("/:id", authmiddleware.RequirePermission("Warehouses.Edit"), h.Update)
	warehouses.DELETE("/:id", authmiddleware.RequirePermission("Warehouses.Delete"), h.Delete)
}
