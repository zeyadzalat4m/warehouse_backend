package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type SalesDocumentType string

type SalesStatus string

type PaymentStatus string

const (
	DocumentTypeQuotation SalesDocumentType = "quotation"
	DocumentTypeOrder     SalesDocumentType = "order"
	DocumentTypeDelivery  SalesDocumentType = "delivery"
	DocumentTypeInvoice   SalesDocumentType = "invoice"
	DocumentTypeReturn    SalesDocumentType = "return"

	StatusDraft     SalesStatus = "draft"
	StatusApproved  SalesStatus = "approved"
	StatusDelivered SalesStatus = "delivered"
	StatusInvoiced  SalesStatus = "invoiced"
	StatusCancelled SalesStatus = "cancelled"
	StatusClosed    SalesStatus = "closed"

	PaymentPending PaymentStatus = "pending"
	PaymentPartial PaymentStatus = "partial"
	PaymentPaid    PaymentStatus = "paid"
	PaymentOverdue PaymentStatus = "overdue"
)

type SalesItem struct {
	ID           primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	ProductID    primitive.ObjectID `bson:"productId" json:"productId"`
	WarehouseID  primitive.ObjectID `bson:"warehouseId" json:"warehouseId"`
	Quantity     int64              `bson:"quantity" json:"quantity"`
	UnitPrice    float64            `bson:"unitPrice" json:"unitPrice"`
	DiscountRate float64            `bson:"discountRate" json:"discountRate"`
	TaxRate      float64            `bson:"taxRate" json:"taxRate"`
	Description  string             `bson:"description,omitempty" json:"description,omitempty"`
	LineTotal    float64            `bson:"lineTotal" json:"lineTotal"`
}

type SalesDocument struct {
	ID                       primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	DocType                  string             `bson:"docType" json:"docType"`
	DocumentNumber           string             `bson:"documentNumber" json:"documentNumber"`
	CustomerID               primitive.ObjectID `bson:"customerId" json:"customerId"`
	WarehouseID              primitive.ObjectID `bson:"warehouseId" json:"warehouseId"`
	IssueDate                time.Time          `bson:"issueDate" json:"issueDate"`
	DueDate                  time.Time          `bson:"dueDate,omitempty" json:"dueDate,omitempty"`
	Currency                 string             `bson:"currency" json:"currency"`
	Items                    []SalesItem        `bson:"items" json:"items"`
	Subtotal                 float64            `bson:"subtotal" json:"subtotal"`
	DiscountAmount           float64            `bson:"discountAmount" json:"discountAmount"`
	TaxAmount                float64            `bson:"taxAmount" json:"taxAmount"`
	TotalAmount              float64            `bson:"totalAmount" json:"totalAmount"`
	Status                   string             `bson:"status" json:"status"`
	PaymentStatus            string             `bson:"paymentStatus" json:"paymentStatus"`
	PaymentAllocationVersion int64              `bson:"paymentAllocationVersion" json:"-"`
	CustomerCreditApplied    float64            `bson:"customerCreditApplied,omitempty" json:"customerCreditApplied,omitempty"`
	CustomerCreditCreated    float64            `bson:"customerCreditCreated,omitempty" json:"customerCreditCreated,omitempty"`
	DiscountRate             float64            `bson:"discountRate" json:"discountRate"`
	TaxRate                  float64            `bson:"taxRate" json:"taxRate"`
	Notes                    string             `bson:"notes,omitempty" json:"notes,omitempty"`
	CreatedAt                time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt                time.Time          `bson:"updatedAt" json:"updatedAt"`
	DeletedAt                *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}
