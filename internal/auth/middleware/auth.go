package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	authsvc "github.com/manufacturing-erp/backend/internal/auth/service"
	httpx "github.com/manufacturing-erp/backend/internal/platform/http"
	"github.com/manufacturing-erp/backend/pkg/response"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func Authenticate(tokens authsvc.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			response.Error(c, http.StatusUnauthorized, "missing bearer token")
			c.Abort()
			return
		}
		claims, err := tokens.ParseAccessToken(strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "invalid token")
			c.Abort()
			return
		}
		userID, err := primitive.ObjectIDFromHex(claims.UserID)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "invalid token subject")
			c.Abort()
			return
		}
		c.Set(httpx.UserIDKey, userID)
		c.Set(httpx.EmailKey, claims.Email)
		c.Set(httpx.RolesKey, claims.Roles)
		c.Set(httpx.PermissionsKey, claims.Permissions)
		c.Next()
	}
}

func RequirePermission(permission string) gin.HandlerFunc {
	return func(c *gin.Context) {
		value, ok := c.Get(httpx.PermissionsKey)
		if !ok {
			response.Error(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		permissions, ok := value.([]string)
		if !ok {
			response.Error(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		for _, existing := range permissions {
			if existing == permission {
				c.Next()
				return
			}
		}
		response.Error(c, http.StatusForbidden, "permission denied")
		c.Abort()
	}
}
