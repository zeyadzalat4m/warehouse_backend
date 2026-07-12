package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/users/handler"
)

func Register(group *gin.RouterGroup, handler *handler.Handler) {
	users := group.Group("/users")
	users.GET("", authmiddleware.RequirePermission("User.View"), handler.List)
	users.POST("", authmiddleware.RequirePermission("User.Create"), handler.Create)
	users.GET("/:id", authmiddleware.RequirePermission("User.View"), handler.Get)
	users.PUT("/:id", authmiddleware.RequirePermission("User.Edit"), handler.Update)
	users.DELETE("/:id", authmiddleware.RequirePermission("User.Delete"), handler.Delete)
}
