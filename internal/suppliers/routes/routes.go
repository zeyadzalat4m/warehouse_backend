package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/suppliers/handler"
)

func Register(group *gin.RouterGroup, handler *handler.Handler) {
	suppliers := group.Group("/suppliers")
	suppliers.GET("", authmiddleware.RequirePermission("Suppliers.View"), handler.List)
	suppliers.POST("", authmiddleware.RequirePermission("Suppliers.Create"), handler.Create)
	suppliers.GET("/:id", authmiddleware.RequirePermission("Suppliers.View"), handler.Get)
	suppliers.PUT("/:id", authmiddleware.RequirePermission("Suppliers.Edit"), handler.Update)
	suppliers.DELETE("/:id", authmiddleware.RequirePermission("Suppliers.Delete"), handler.Delete)
	suppliers.POST("/:id/notes", authmiddleware.RequirePermission("Suppliers.Edit"), handler.AddNote)
	suppliers.POST("/:id/attachments", authmiddleware.RequirePermission("Suppliers.Edit"), handler.AddAttachment)
}
