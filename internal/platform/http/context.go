package httpx

import (
	"net"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	UserIDKey      = "userID"
	EmailKey       = "email"
	RolesKey       = "roles"
	PermissionsKey = "permissions"
)

func UserID(c *gin.Context) primitive.ObjectID {
	value, ok := c.Get(UserIDKey)
	if !ok {
		return primitive.NilObjectID
	}
	id, ok := value.(primitive.ObjectID)
	if !ok {
		return primitive.NilObjectID
	}
	return id
}

func ClientIP(c *gin.Context) string {
	if ip := c.ClientIP(); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		return c.Request.RemoteAddr
	}
	return host
}
