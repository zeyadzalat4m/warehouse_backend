package handler

import (
	"errors"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/roles/dto"
	rolesvc "github.com/manufacturing-erp/backend/internal/roles/service"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/response"
	"github.com/manufacturing-erp/backend/pkg/validator"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Handler struct {
	service *rolesvc.Service
}

func New(service *rolesvc.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(c *gin.Context) {
	var req dto.CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	role, err := h.service.Create(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "role created", role)
}

func (h *Handler) List(c *gin.Context) {
	qp := query.Parse(c)
	roles, total, err := h.service.List(c.Request.Context(), qp)
	if err != nil {
		respondError(c, err)
		return
	}
	response.List(c, "roles retrieved", roles, response.Pagination{
		Page:       qp.Page,
		Limit:      qp.Limit,
		Total:      total,
		TotalPages: int64(math.Ceil(float64(total) / float64(qp.Limit))),
	})
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	role, err := h.service.FindByID(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "role retrieved", role)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.Update(c.Request.Context(), id, req); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "role updated", nil)
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "role deleted", nil)
}

func (h *Handler) Permissions(c *gin.Context) {
	response.OK(c, "permissions retrieved", rolesvc.DefaultPermissions())
}

func parseID(c *gin.Context) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid id")
		return primitive.NilObjectID, false
	}
	return id, true
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apperrors.ErrNotFound):
		response.Error(c, http.StatusNotFound, "resource not found")
	case errors.Is(err, apperrors.ErrForbidden):
		response.Error(c, http.StatusForbidden, "system roles cannot be modified")
	case errors.Is(err, apperrors.ErrConflict):
		response.Error(c, http.StatusConflict, "role already exists")
	case errors.Is(err, apperrors.ErrInvalidRequest):
		response.Error(c, http.StatusBadRequest, "invalid permissions or empty update")
	default:
		response.Error(c, http.StatusInternalServerError, "internal server error")
	}
}
