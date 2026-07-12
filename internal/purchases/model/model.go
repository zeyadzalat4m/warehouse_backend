package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type PurchaseDocumentType string

type PurchaseStatus string

type PaymentStatus string

const (
	DocumentTypeRequest PurchaseDocumentType = "request"
	DocumentTypeOrder    PurchaseDocumentType = "order"
	DocumentTypeReceipt  PurchaseDocumentType = "receipt"
	DocumentTypeInvoice  PurchaseDocumentType = "invoice"
	DocumentTypeReturn   PurchaseDocumentType = "return"

	StatusDraft     PurchaseStatus = "draft"
	StatusApproved  PurchaseStatus = "approved"
	StatusReceived  PurchaseStatus = "received"
	StatusCancelled PurchaseStatus = "cancelled"

	PaymentPending PaymentStatus = "pending"
	PaymentPartial PaymentStatus = "partial"
	PaymentPaid    PaymentStatus = "paid"
)

type PurchaseItem struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	ProductID   primitive.ObjectID `bson:"productId" json:"productId"`
	WarehouseID primitive.ObjectID `bson:"warehouseId" json:"warehouseId"`
	Quantity    int64              `bson:"quantity" json:"quantity"`
	UnitCost    float64            `bson:"unitCost" json:"unitCost"`
	Description string             `bson:"description,omitempty" json:"description,omitempty"`
	LineTotal   float64            `bson:"lineTotal" json:"lineTotal"`
}

type PurchaseDocument struct {
	ID             primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	DocType        string             `bson:"docType" json:"docType"`
	DocumentNumber string             `bson:"documentNumber" json:"documentNumber"`
	SupplierID     primitive.ObjectID `bson:"supplierId" json:"supplierId"`
	WarehouseID    primitive.ObjectID `bson:"warehouseId" json:"warehouseId"`
	IssueDate      time.Time          `bson:"issueDate" json:"issueDate"`
	DueDate        time.Time          `bson:"dueDate,omitempty" json:"dueDate,omitempty"`
	Currency       string             `bson:"currency" json:"currency"`
	Items          []PurchaseItem     `bson:"items" json:"items"`
	Subtotal       float64            `bson:"subtotal" json:"subtotal"`
	TotalAmount    float64            `bson:"totalAmount" json:"totalAmount"`
	Status         string             `bson:"status" json:"status"`
	PaymentStatus  string             `bson:"paymentStatus" json:"paymentStatus"`
	Notes          string             `bson:"notes,omitempty" json:"notes,omitempty"`
	CreatedAt      time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt      time.Time          `bson:"updatedAt" json:"updatedAt"`
	DeletedAt      *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}
