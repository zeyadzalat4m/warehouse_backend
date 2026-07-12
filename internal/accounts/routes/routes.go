package routes

import (
	"github.com/gin-gonic/gin"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	"github.com/manufacturing-erp/backend/internal/accounts/handler"
)

func Register(group *gin.RouterGroup, h *handler.Handler) {
	accounts := group.Group("/accounts")
	accounts.GET("", authmiddleware.RequirePermission("Accounts.View"), h.ListAccounts)
	accounts.POST("", authmiddleware.RequirePermission("Accounts.Create"), h.CreateAccount)
	accounts.GET("/:id", authmiddleware.RequirePermission("Accounts.View"), h.GetAccount)
	accounts.PUT("/:id", authmiddleware.RequirePermission("Accounts.Edit"), h.UpdateAccount)
	accounts.POST("/journal-entries", authmiddleware.RequirePermission("Accounts.Create"), h.CreateJournalEntry)
	accounts.GET("/journal-entries", authmiddleware.RequirePermission("Accounts.View"), h.ListJournalEntries)
}
