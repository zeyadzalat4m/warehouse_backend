package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/roles/handler"
)

func Register(group *gin.RouterGroup, handler *handler.Handler) {
	roles := group.Group("/roles")
	roles.GET("", authmiddleware.RequirePermission("User.View"), handler.List)
	roles.POST("", authmiddleware.RequirePermission("User.Create"), handler.Create)
	roles.GET("/:id", authmiddleware.RequirePermission("User.View"), handler.Get)
	roles.PUT("/:id", authmiddleware.RequirePermission("User.Edit"), handler.Update)
	roles.DELETE("/:id", authmiddleware.RequirePermission("User.Delete"), handler.Delete)
	group.GET("/permissions", authmiddleware.RequirePermission("User.View"), handler.Permissions)
}
