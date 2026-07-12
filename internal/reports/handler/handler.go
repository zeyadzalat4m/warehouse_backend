package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/reports/dto"
	"github.com/manufacturing-erp/backend/internal/reports/service"
	"github.com/manufacturing-erp/backend/pkg/response"
)

type Handler struct{ service *service.Service }
func New(service *service.Service) *Handler { return &Handler{service: service} }
func (h *Handler) SalesReport(c *gin.Context) { filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}; response.OK(c, "sales report generated", h.service.SalesReport(c.Request.Context(), filters)) }
func (h *Handler) PurchaseReport(c *gin.Context) { filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}; response.OK(c, "purchase report generated", h.service.PurchaseReport(c.Request.Context(), filters)) }
func (h *Handler) InventoryReport(c *gin.Context) { filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}; response.OK(c, "inventory report generated", h.service.InventoryReport(c.Request.Context(), filters)) }
func (h *Handler) CustomerStatement(c *gin.Context) { filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}; response.OK(c, "customer statement generated", h.service.CustomerStatement(c.Request.Context(), filters)) }
func (h *Handler) SupplierStatement(c *gin.Context) { filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}; response.OK(c, "supplier statement generated", h.service.SupplierStatement(c.Request.Context(), filters)) }
func (h *Handler) ProfitReport(c *gin.Context) { filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}; response.OK(c, "profit report generated", h.service.ProfitReport(c.Request.Context(), filters)) }
func (h *Handler) Health(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }
