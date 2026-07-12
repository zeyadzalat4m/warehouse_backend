package dto

import "github.com/gin-gonic/gin"

type DashboardStats struct {
	TodaySales             float64  `json:"todaySales"`
	MonthlySales           float64  `json:"monthlySales"`
	Revenue                float64  `json:"revenue"`
	Expenses               float64  `json:"expenses"`
	Profit                 float64  `json:"profit"`
	TopCustomers           []string `json:"topCustomers"`
	TopProducts            []string `json:"topProducts"`
	InventoryValue         float64  `json:"inventoryValue"`
	LowStock               int64    `json:"lowStock"`
	PendingPayments        int64    `json:"pendingPayments"`
	OutstandingReceivables float64  `json:"outstandingReceivables"`
	OutstandingPayables    float64  `json:"outstandingPayables"`
}

func Parse(c *gin.Context) map[string]string {
	return map[string]string{"from": c.Query("from"), "to": c.Query("to")}
}
