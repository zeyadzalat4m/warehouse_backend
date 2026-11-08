package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/approvals/handler"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	group.POST("/sales/:id/approval-requests", authmiddleware.RequirePermission("Sales.SubmitForApproval"), h.RequestSalesApproval)
	group.GET("/approvals", authmiddleware.RequirePermission("Sales.Approve"), h.ListSalesApprovals)
	group.POST("/approvals/:id/decision", authmiddleware.RequirePermission("Sales.Approve"), h.DecideSalesApproval)
}
