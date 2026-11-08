package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/approvals/model"
	"github.com/manufacturing-erp/backend/internal/approvals/service"
	httpx "github.com/manufacturing-erp/backend/internal/platform/http"
	salessvc "github.com/manufacturing-erp/backend/internal/sales/service"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/response"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Handler struct {
	service      *service.Service
	salesService *salessvc.Service
}

func New(service *service.Service, salesService *salessvc.Service) *Handler {
	return &Handler{service: service, salesService: salesService}
}

type decisionRequest struct {
	Approved *bool  `json:"approved" binding:"required"`
	Reason   string `json:"reason,omitempty"`
}

func (h *Handler) RequestSalesApproval(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	doc, err := h.salesService.FindByID(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	if doc.Status != "draft" {
		respondError(c, fmt.Errorf("%w: only draft sales documents can be submitted for approval", apperrors.ErrInvalidRequest))
		return
	}
	if err := h.salesService.ValidateApprovalInventory(c.Request.Context(), doc); err != nil {
		respondError(c, err)
		return
	}
	req, err := h.service.RequestApproval(c.Request.Context(), "sales", doc.ID.Hex(), httpx.UserID(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "sales approval requested", req)
}

func (h *Handler) ListSalesApprovals(c *gin.Context) {
	requests, err := h.service.List(c.Request.Context(), "sales")
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "sales approval requests retrieved", requests)
}

func (h *Handler) DecideSalesApproval(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req decisionRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Approved == nil {
		response.Error(c, http.StatusBadRequest, "validation failed")
		return
	}
	decided, err := h.service.DecideApproval(c.Request.Context(), id, httpx.UserID(c), *req.Approved, req.Reason,
		func(ctx context.Context, request *model.ApprovalRequest) error {
			if request.Module != "sales" {
				return apperrors.ErrInvalidRequest
			}
			documentID, err := primitive.ObjectIDFromHex(request.Reference)
			if err != nil {
				return apperrors.ErrInvalidRequest
			}
			return h.salesService.ApproveFromApproval(ctx, documentID, salessvc.AuditContext{
				ActorID: httpx.UserID(c), IP: httpx.ClientIP(c), UserAgent: c.Request.UserAgent(),
			})
		})
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "sales approval decided", decided)
}

func parseID(c *gin.Context, name string) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.Param(name))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid id")
		return primitive.NilObjectID, false
	}
	return id, true
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, mongo.ErrNoDocuments), errors.Is(err, apperrors.ErrNotFound):
		response.Error(c, http.StatusNotFound, "resource not found")
	case errors.Is(err, apperrors.ErrConflict):
		response.Error(c, http.StatusConflict, "approval request conflict")
	case errors.Is(err, apperrors.ErrForbidden):
		response.Error(c, http.StatusForbidden, "permission denied")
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
