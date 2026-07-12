package dto

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type SalesItemRequest struct {
	ProductID     primitive.ObjectID `json:"productId" binding:"required"`
	WarehouseID   primitive.ObjectID `json:"warehouseId" binding:"required"`
	Quantity      int64              `json:"quantity" binding:"required"`
	UnitPrice     float64            `json:"unitPrice" binding:"required"`
	DiscountRate  float64            `json:"discountRate,omitempty"`
	TaxRate       float64            `json:"taxRate,omitempty"`
	Description   string             `json:"description,omitempty"`
}

type CreateSalesDocumentRequest struct {
	DocType         string               `json:"docType" binding:"required"`
	CustomerID      primitive.ObjectID   `json:"customerId" binding:"required"`
	WarehouseID     primitive.ObjectID   `json:"warehouseId" binding:"required"`
	IssueDate       *time.Time           `json:"issueDate,omitempty"`
	DueDate         *time.Time           `json:"dueDate,omitempty"`
	Currency        string               `json:"currency,omitempty"`
	DiscountRate    float64              `json:"discountRate,omitempty"`
	TaxRate         float64              `json:"taxRate,omitempty"`
	Notes           string               `json:"notes,omitempty"`
	Items           []SalesItemRequest   `json:"items" binding:"required,dive"`
}

type UpdateSalesDocumentRequest struct {
	Status         string  `json:"status,omitempty"`
	PaymentStatus  string  `json:"paymentStatus,omitempty"`
	DiscountRate   *float64 `json:"discountRate,omitempty"`
	TaxRate        *float64 `json:"taxRate,omitempty"`
	Notes          string  `json:"notes,omitempty"`
}
