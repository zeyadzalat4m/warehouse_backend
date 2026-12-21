package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/customers/handler"
)

func Register(group *gin.RouterGroup, handler *handler.Handler) {
	customers := group.Group("/customers")
	customers.GET("", authmiddleware.RequirePermission("Customers.View"), handler.List)
	customers.POST("", authmiddleware.RequirePermission("Customers.Create"), handler.Create)
	customers.GET("/:id", authmiddleware.RequirePermission("Customers.View"), handler.Get)
	customers.GET("/:id/transactions", authmiddleware.RequirePermission("Customers.View"), handler.ListTransactions)
	customers.PUT("/:id", authmiddleware.RequirePermission("Customers.Edit"), handler.Update)
	customers.DELETE("/:id", authmiddleware.RequirePermission("Customers.Delete"), handler.Delete)
	customers.POST("/:id/notes", authmiddleware.RequirePermission("Customers.Edit"), handler.AddNote)
	customers.POST("/:id/attachments", authmiddleware.RequirePermission("Customers.Edit"), handler.AddAttachment)
}
