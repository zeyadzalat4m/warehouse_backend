package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/dashboard/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	dashboard := group.Group("/dashboard")
	dashboard.GET("/stats", authmiddleware.RequirePermission("Dashboard.View"), h.Stats)
}
