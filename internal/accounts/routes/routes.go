package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/accounts/handler"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	group.POST("/payments", authmiddleware.RequirePermission("Payments.Create"), h.CreatePayment)
	group.POST("/payments/allocations", authmiddleware.RequirePermission("Payments.Create"), h.AllocatePayment)
	group.GET("/payments/allocations/:documentType/:documentId", authmiddleware.RequirePermission("Payments.View"), h.ListPaymentAllocationsForDocument)
	group.POST("/customers/:id/payments", authmiddleware.RequirePermission("Payments.Create"), h.CreateCustomerPayment)
	accounts := group.Group("/accounts")
	accounts.GET("", authmiddleware.RequirePermission("Accounts.View"), h.ListAccounts)
	accounts.POST("", authmiddleware.RequirePermission("Accounts.Create"), h.CreateAccount)
	accounts.GET("/:id", authmiddleware.RequirePermission("Accounts.View"), h.GetAccount)
	accounts.PUT("/:id", authmiddleware.RequirePermission("Accounts.Edit"), h.UpdateAccount)
	accounts.POST("/journal-entries", authmiddleware.RequirePermission("Accounts.Create"), h.CreateJournalEntry)
	accounts.GET("/journal-entries", authmiddleware.RequirePermission("Accounts.View"), h.ListJournalEntries)
}
