package handler

import (
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/platform/http"
	"github.com/manufacturing-erp/backend/internal/sales/dto"
	"github.com/manufacturing-erp/backend/internal/sales/service"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/response"
	"github.com/manufacturing-erp/backend/pkg/validator"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Handler struct{ service *service.Service }

func New(service *service.Service) *Handler { return &Handler{service: service} }

func (h *Handler) Create(c *gin.Context) {
	var req dto.CreateSalesDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	doc, err := h.service.Create(c.Request.Context(), req, auditContext(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "sales document created", doc)
}

func (h *Handler) List(c *gin.Context) {
	qp := query.Parse(c)
	qp.Filters["docType"] = c.Query("docType")
	documents, total, err := h.service.List(c.Request.Context(), qp)
	if err != nil {
		respondError(c, err)
		return
	}
	response.List(c, "sales documents retrieved", documents, response.Pagination{Page: qp.Page, Limit: qp.Limit, Total: total, TotalPages: int64(math.Ceil(float64(total) / float64(qp.Limit)))})
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	doc, err := h.service.FindByID(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "sales document retrieved", doc)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateSalesDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.Update(c.Request.Context(), id, req, auditContext(c)); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "sales document updated", nil)
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), id, auditContext(c)); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "sales document deleted", nil)
}

func parseID(c *gin.Context) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid id")
		return primitive.NilObjectID, false
	}
	return id, true
}

func auditContext(c *gin.Context) service.AuditContext {
	return service.AuditContext{ActorID: httpx.UserID(c), IP: httpx.ClientIP(c), UserAgent: c.Request.UserAgent()}
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apperrors.ErrNotFound):
		response.Error(c, http.StatusNotFound, "sales document not found")
	case errors.Is(err, apperrors.ErrConflict):
		response.Error(c, http.StatusConflict, "sales document state conflict")
	case errors.Is(err, apperrors.ErrInvalidRequest):
		message := strings.TrimPrefix(err.Error(), apperrors.ErrInvalidRequest.Error()+": ")
		if message == "" || message == apperrors.ErrInvalidRequest.Error() {
			message = apperrors.ErrInvalidRequest.Error()
		}
		response.Error(c, http.StatusBadRequest, message)
	default:
		response.Error(c, http.StatusInternalServerError, "internal server error")
	}
}
