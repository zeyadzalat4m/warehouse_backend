package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/auth/dto"
	"github.com/manufacturing-erp/backend/internal/auth/service"
	httpx "github.com/manufacturing-erp/backend/internal/platform/http"
	usersdto "github.com/manufacturing-erp/backend/internal/users/dto"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/response"
	"github.com/manufacturing-erp/backend/pkg/validator"
)

type Handler struct {
	service *service.Service
}

func New(service *service.Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Register(c *gin.Context) {
	var req usersdto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	auth, user, err := h.service.Register(c.Request.Context(), req, c.GetHeader("X-Device-ID"), c.Request.UserAgent(), httpx.ClientIP(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.Created(c, "registered successfully", gin.H{"auth": auth, "user": user})
}

func (h *Handler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	auth, user, err := h.service.Login(c.Request.Context(), req, c.Request.UserAgent(), httpx.ClientIP(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "logged in successfully", gin.H{"auth": auth, "user": user})
}

func (h *Handler) Refresh(c *gin.Context) {
	var req dto.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	auth, err := h.service.Refresh(c.Request.Context(), req, c.Request.UserAgent(), httpx.ClientIP(c))
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "token refreshed", auth)
}

func (h *Handler) Logout(c *gin.Context) {
	var req dto.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "logged out", nil)
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req dto.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.ChangePassword(c.Request.Context(), httpx.UserID(c), req); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "password changed", nil)
}

func (h *Handler) ForgotPassword(c *gin.Context) {
	var req dto.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	_ = h.service.ForgotPassword(c.Request.Context(), req)
	response.OK(c, "if the email exists, reset instructions will be sent", nil)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	var req dto.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.ResetPassword(c.Request.Context(), req); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "password reset", nil)
}

func (h *Handler) VerifyEmail(c *gin.Context) {
	var req dto.VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "validation failed", validator.Friendly(err)...)
		return
	}
	if err := h.service.VerifyEmail(c.Request.Context(), req); err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, "email verified", nil)
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, apperrors.ErrUnauthorized):
		response.Error(c, http.StatusUnauthorized, "invalid credentials")
	case errors.Is(err, apperrors.ErrForbidden):
		response.Error(c, http.StatusForbidden, "access denied")
	case errors.Is(err, apperrors.ErrConflict):
		response.Error(c, http.StatusConflict, "resource already exists")
	case errors.Is(err, apperrors.ErrInvalidRequest):
		response.Error(c, http.StatusBadRequest, "invalid request")
	default:
		response.Error(c, http.StatusInternalServerError, "internal server error")
	}
}
