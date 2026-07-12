package handler

import (
	"errors"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/warehouses/dto"
	"github.com/manufacturing-erp/backend/internal/warehouses/service"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/response"
	"github.com/manufacturing-erp/backend/pkg/validator"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Handler struct{ service *service.Service }

func New(service *service.Service) *Handler { return &Handler{service: service} }

func (h *Handler) Create(c *gin.Context) {
	var req dto.CreateWarehouseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	warehouse, err := h.service.Create(c.Request.Context(), req, service.AuditContext{ActorID: actorIDFromContext(c), IP: c.ClientIP(), UserAgent: c.Request.UserAgent()})
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "warehouse created", warehouse)
}

func (h *Handler) List(c *gin.Context) {
	qp := query.Parse(c)
	warehouses, total, err := h.service.List(c.Request.Context(), qp)
	if err != nil {
		respondError(c, err)
		return
	}
	response.List(c, "warehouses retrieved", warehouses, response.Pagination{Page: qp.Page, Limit: qp.Limit, Total: total, TotalPages: int64(math.Ceil(float64(total) / float64(qp.Limit)))})
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	warehouse, err := h.service.FindByID(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "warehouse retrieved", warehouse)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateWarehouseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.Update(c.Request.Context(), id, req, service.AuditContext{ActorID: actorIDFromContext(c), IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "warehouse updated", nil)
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id, service.AuditContext{ActorID: actorIDFromContext(c), IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "warehouse deleted", nil)
}

func parseID(c *gin.Context) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid id")
		return primitive.NilObjectID, false
	}
	return id, true
}

func actorIDFromContext(c *gin.Context) primitive.ObjectID {
	value, ok := c.Get("userID")
	if !ok {
		return primitive.NilObjectID
	}
	if id, ok := value.(primitive.ObjectID); ok {
		return id
	}
	return primitive.NilObjectID
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apperrors.ErrNotFound):
		response.Error(c, http.StatusNotFound, "resource not found")
	case errors.Is(err, apperrors.ErrConflict):
		response.Error(c, http.StatusConflict, "resource already exists")
	case errors.Is(err, apperrors.ErrInvalidRequest):
		response.Error(c, http.StatusBadRequest, "invalid request")
	default:
		response.Error(c, http.StatusInternalServerError, "internal server error")
	}
}
