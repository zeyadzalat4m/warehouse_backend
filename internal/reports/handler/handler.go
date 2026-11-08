package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/manufacturing-erp/backend/internal/platform/logging"
	"github.com/manufacturing-erp/backend/internal/reports/dto"
	"github.com/manufacturing-erp/backend/internal/reports/service"
	"github.com/manufacturing-erp/backend/pkg/response"
)

type Handler struct{ service *service.Service }

func New(service *service.Service) *Handler { return &Handler{service: service} }
func (h *Handler) SalesReport(c *gin.Context) {
	filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}
	result, err := h.service.SalesReport(c.Request.Context(), filters)
	writeReport(c, "sales report generated", result, err)
}
func (h *Handler) PurchaseReport(c *gin.Context) {
	filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}
	result, err := h.service.PurchaseReport(c.Request.Context(), filters)
	writeReport(c, "purchase report generated", result, err)
}
func (h *Handler) InventoryReport(c *gin.Context) {
	filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}
	result, err := h.service.InventoryReport(c.Request.Context(), filters)
	writeReport(c, "inventory report generated", result, err)
}
func (h *Handler) CustomerStatement(c *gin.Context) {
	filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}
	result, err := h.service.CustomerStatement(c.Request.Context(), filters)
	writeReport(c, "customer statement generated", result, err)
}
func (h *Handler) SupplierStatement(c *gin.Context) {
	filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}
	result, err := h.service.SupplierStatement(c.Request.Context(), filters)
	writeReport(c, "supplier statement generated", result, err)
}
func (h *Handler) ProfitReport(c *gin.Context) {
	filters := dto.ReportFilters{From: c.Query("from"), To: c.Query("to")}
	result, err := h.service.ProfitReport(c.Request.Context(), filters)
	writeReport(c, "profit report generated", result, err)
}
func (h *Handler) Health(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }

func writeReport(c *gin.Context, message string, result map[string]any, err error) {
	if err != nil {
		logging.BackendError(c.Request.Context(), "report query failed", err)
		response.Error(c, http.StatusInternalServerError, "report generation failed")
		return
	}
	response.OK(c, message, result)
}
