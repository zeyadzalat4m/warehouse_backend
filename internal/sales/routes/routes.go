package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/sales/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	documents := group.Group("/sales")
	documents.GET("", authmiddleware.RequirePermission("Sales.View"), h.List)
	documents.POST("", authmiddleware.RequirePermission("Sales.Create"), h.Create)
	documents.GET("/:id", authmiddleware.RequirePermission("Sales.View"), h.Get)
	documents.PUT("/:id", authmiddleware.RequirePermission("Sales.Edit"), h.Update)
	documents.DELETE("/:id", authmiddleware.RequirePermission("Sales.Delete"), h.Delete)
}
