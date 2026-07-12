package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/notifications/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	notifications := group.Group("/notifications")
	notifications.POST("", authmiddleware.RequirePermission("Notifications.Create"), h.Send)
}
