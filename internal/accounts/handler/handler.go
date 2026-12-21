package handler

import (
	"errors"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/accounts/dto"
	"github.com/manufacturing-erp/backend/internal/accounts/service"
	httpx "github.com/manufacturing-erp/backend/internal/platform/http"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"github.com/manufacturing-erp/backend/pkg/response"
	"github.com/manufacturing-erp/backend/pkg/validator"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Handler struct{ service *service.Service }

func New(service *service.Service) *Handler { return &Handler{service: service} }
func (h *Handler) CreateAccount(c *gin.Context) {
	var req dto.CreateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	account, err := h.service.CreateAccount(c.Request.Context(), req, auditContext(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "account created", account)
}
func (h *Handler) ListAccounts(c *gin.Context) {
	qp := query.Parse(c)
	accounts, total, err := h.service.ListAccounts(c.Request.Context(), qp)
	if err != nil {
		respondError(c, err)
		return
	}
	response.List(c, "accounts retrieved", accounts, response.Pagination{Page: qp.Page, Limit: qp.Limit, Total: total, TotalPages: int64(math.Ceil(float64(total) / float64(qp.Limit)))})
}
func (h *Handler) GetAccount(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	account, err := h.service.FindAccount(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "account retrieved", account)
}
func (h *Handler) UpdateAccount(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req dto.UpdateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.UpdateAccount(c.Request.Context(), id, req, auditContext(c)); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "account updated", nil)
}
func (h *Handler) CreateJournalEntry(c *gin.Context) {
	var req dto.CreateJournalEntryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	req.IdempotencyKey = c.GetHeader("Idempotency-Key")
	entry, err := h.service.CreateJournalEntry(c.Request.Context(), req, auditContext(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "journal entry created", entry)
}
func (h *Handler) ListJournalEntries(c *gin.Context) {
	qp := query.Parse(c)
	entries, total, err := h.service.ListJournalEntries(c.Request.Context(), qp)
	if err != nil {
		respondError(c, err)
		return
	}
	response.List(c, "journal entries retrieved", entries, response.Pagination{Page: qp.Page, Limit: qp.Limit, Total: total, TotalPages: int64(math.Ceil(float64(total) / float64(qp.Limit)))})
}
func (h *Handler) CreatePayment(c *gin.Context) {
	var req dto.CreatePaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	req.IdempotencyKey = c.GetHeader("Idempotency-Key")
	payment, err := h.service.CreatePayment(c.Request.Context(), req, auditContext(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "payment created", payment)
}

func (h *Handler) CreateCustomerPayment(c *gin.Context) {
	customerID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid customer id")
		return
	}
	var req dto.CustomerPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	payment, err := h.service.CreateCustomerPayment(
		c.Request.Context(), customerID, req, c.GetHeader("Idempotency-Key"), auditContext(c),
	)
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "customer payment recorded", payment)
}

func (h *Handler) AllocatePayment(c *gin.Context) {
	var req dto.AllocatePaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	req.IdempotencyKey = c.GetHeader("Idempotency-Key")
	allocation, err := h.service.AllocatePayment(c.Request.Context(), req, auditContext(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "payment allocated", allocation)
}
func (h *Handler) ListPaymentAllocationsForDocument(c *gin.Context) {
	documentID, err := primitive.ObjectIDFromHex(c.Param("documentId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid document id")
		return
	}
	history, err := h.service.ListPaymentAllocationsForDocument(
		c.Request.Context(),
		c.Param("documentType"),
		documentID,
	)
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "payment allocation history retrieved", history)
}
func (h *Handler) CreateFiscalPeriod(c *gin.Context) {
	var req dto.FiscalPeriodRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	period, err := h.service.CreateFiscalPeriod(c.Request.Context(), req)
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "fiscal period created", period)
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
	email, _ := c.Get(httpx.EmailKey)
	actorEmail, _ := email.(string)
	return service.AuditContext{ActorID: httpx.UserID(c), ActorEmail: actorEmail, IP: httpx.ClientIP(c), UserAgent: c.Request.UserAgent()}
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
