package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/notifications/dto"
	"github.com/manufacturing-erp/backend/internal/notifications/service"
	"github.com/manufacturing-erp/backend/pkg/response"
)

type Handler struct{ service *service.Service }

func New(service *service.Service) *Handler { return &Handler{service: service} }
func (h *Handler) Send(c *gin.Context) {
	var req dto.NotificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed")
		return
	}
	result, err := h.service.Send(c.Request.Context(), req)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "notification processing failed")
		return
	}
	response.OK(c, "notification request processed", result)
}
