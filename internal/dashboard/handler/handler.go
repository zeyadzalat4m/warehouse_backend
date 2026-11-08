package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/dashboard/service"
	"github.com/manufacturing-erp/backend/internal/platform/logging"
	"github.com/manufacturing-erp/backend/pkg/response"
)

type Handler struct{ service *service.Service }

func New(service *service.Service) *Handler { return &Handler{service: service} }
func (h *Handler) Stats(c *gin.Context) {
	stats, err := h.service.Stats(c.Request.Context(), map[string]string{"from": c.Query("from"), "to": c.Query("to")})
	if err != nil {
		logging.BackendError(c.Request.Context(), "dashboard stats query failed", err)
		response.Error(c, http.StatusInternalServerError, "dashboard stats unavailable")
		return
	}
	response.OK(c, "dashboard stats retrieved", stats)
}
