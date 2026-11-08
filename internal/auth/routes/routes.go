package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/auth/handler"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	authsvc "github.com/manufacturing-erp/backend/internal/auth/service"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
)

func Register(group *gin.RouterGroup, handler *handler.Handler, tokens authsvc.TokenManager, users usersrepo.Repository) {
	auth := group.Group("/auth")
	auth.POST("/register", handler.Register)
	auth.POST("/login", handler.Login)
	auth.POST("/refresh", handler.Refresh)
	auth.POST("/logout", handler.Logout)
	auth.POST("/forgot-password", handler.ForgotPassword)
	auth.POST("/reset-password", handler.ResetPassword)
	auth.POST("/verify-email", handler.VerifyEmail)
	auth.PATCH("/change-password", authmiddleware.Authenticate(tokens, users), handler.ChangePassword)
}
