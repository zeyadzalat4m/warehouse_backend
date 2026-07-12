package middleware

import (
	"github.com/gin-gonic/gin"
	auditservice "github.com/manufacturing-erp/backend/internal/audit/service"
	platformhttp "github.com/manufacturing-erp/backend/internal/platform/http"
)

func Attach(service *auditservice.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if service == nil { return }
		actorID := platformhttp.UserID(c)
		if actorID.IsZero() { return }
		service.Record(c.Request.Context(), &actorID, c.Request.Method+" "+c.FullPath(), "HTTP", c.Param("id"), platformhttp.ClientIP(c), c.Request.UserAgent(), nil, nil)
	}
}
