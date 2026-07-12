package dto

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type PurchaseItemRequest struct {
	ProductID    primitive.ObjectID `json:"productId" binding:"required"`
	WarehouseID  primitive.ObjectID `json:"warehouseId" binding:"required"`
	Quantity     int64              `json:"quantity" binding:"required"`
	UnitCost     float64            `json:"unitCost" binding:"required"`
	Description  string             `json:"description,omitempty"`
}

type CreatePurchaseDocumentRequest struct {
	DocType      string                `json:"docType" binding:"required"`
	SupplierID   primitive.ObjectID    `json:"supplierId" binding:"required"`
	WarehouseID  primitive.ObjectID    `json:"warehouseId" binding:"required"`
	IssueDate    *time.Time            `json:"issueDate,omitempty"`
	DueDate      *time.Time            `json:"dueDate,omitempty"`
	Currency     string                `json:"currency,omitempty"`
	Notes        string                `json:"notes,omitempty"`
	Items        []PurchaseItemRequest `json:"items" binding:"required,dive"`
}

type UpdatePurchaseDocumentRequest struct {
	Status        string  `json:"status,omitempty"`
	PaymentStatus string  `json:"paymentStatus,omitempty"`
	Notes         string  `json:"notes,omitempty"`
}
