package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/purchases/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	documents := group.Group("/purchases")
	documents.GET("", authmiddleware.RequirePermission("Purchase.View"), h.List)
	documents.POST("", authmiddleware.RequirePermission("Purchase.Create"), h.Create)
	documents.GET("/:id", authmiddleware.RequirePermission("Purchase.View"), h.Get)
	documents.PUT("/:id", authmiddleware.RequirePermission("Purchase.Edit"), h.Update)
	documents.DELETE("/:id", authmiddleware.RequirePermission("Purchase.Delete"), h.Delete)
}
