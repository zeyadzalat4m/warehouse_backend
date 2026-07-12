package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/products/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	products := group.Group("/products")
	products.GET("", authmiddleware.RequirePermission("Products.View"), h.List)
	products.POST("", authmiddleware.RequirePermission("Products.Create"), h.Create)
	products.GET("/:id", authmiddleware.RequirePermission("Products.View"), h.Get)
	products.PUT("/:id", authmiddleware.RequirePermission("Products.Edit"), h.Update)
	products.DELETE("/:id", authmiddleware.RequirePermission("Products.Delete"), h.Delete)
}
