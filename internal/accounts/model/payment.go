package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type PaymentDirection string

type PaymentType string

type PaymentStatus string

const (
	PaymentDirectionIncoming PaymentDirection = "incoming"
	PaymentDirectionOutgoing PaymentDirection = "outgoing"
	PaymentTypeCash          PaymentType      = "cash"
	PaymentTypeBank          PaymentType      = "bank"
	PaymentTypeCredit        PaymentType      = "credit"
	PaymentStatusPending     PaymentStatus    = "pending"
	PaymentStatusPosted      PaymentStatus    = "posted"
	PaymentStatusReversed    PaymentStatus    = "reversed"
)

type Payment struct {
	ID              primitive.ObjectID  `bson:"_id,omitempty" json:"id,omitempty"`
	IdempotencyKey  string              `bson:"idempotencyKey,omitempty" json:"-"`
	RequestHash     string              `bson:"requestHash,omitempty" json:"-"`
	Direction       PaymentDirection    `bson:"direction" json:"direction"`
	Type            PaymentType         `bson:"type" json:"type"`
	Reference       string              `bson:"reference" json:"reference"`
	CustomerID      *primitive.ObjectID `bson:"customerId,omitempty" json:"customerId,omitempty"`
	SupplierID      *primitive.ObjectID `bson:"supplierId,omitempty" json:"supplierId,omitempty"`
	CreatedBy       primitive.ObjectID  `bson:"createdBy,omitempty" json:"createdBy,omitempty"`
	Amount          float64             `bson:"amount" json:"amount"`
	AppliedAmount   float64             `bson:"appliedAmount" json:"appliedAmount"`
	UnappliedAmount float64             `bson:"unappliedAmount" json:"unappliedAmount"`
	Currency        string              `bson:"currency" json:"currency"`
	Status          PaymentStatus       `bson:"status" json:"status"`
	Notes           string              `bson:"notes,omitempty" json:"notes,omitempty"`
	PostedAt        time.Time           `bson:"postedAt" json:"postedAt"`
	CreatedAt       time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt       time.Time           `bson:"updatedAt" json:"updatedAt"`
	DeletedAt       *time.Time          `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}

type PaymentAllocation struct {
	ID             primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	IdempotencyKey string             `bson:"idempotencyKey,omitempty" json:"-"`
	RequestHash    string             `bson:"requestHash,omitempty" json:"-"`
	PaymentID      primitive.ObjectID `bson:"paymentId" json:"paymentId"`
	DocumentType   string             `bson:"documentType" json:"documentType"`
	DocumentID     primitive.ObjectID `bson:"documentId" json:"documentId"`
	Amount         float64            `bson:"amount" json:"amount"`
	CreatedAt      time.Time          `bson:"createdAt" json:"createdAt"`
}

type PaymentAllocationHistory struct {
	ID              primitive.ObjectID `bson:"allocationId" json:"id"`
	PaymentID       primitive.ObjectID `bson:"paymentId" json:"paymentId"`
	DocumentType    string             `bson:"documentType" json:"documentType"`
	DocumentID      primitive.ObjectID `bson:"documentId" json:"documentId"`
	Amount          float64            `bson:"amount" json:"amount"`
	AllocatedAt     time.Time          `bson:"allocatedAt" json:"allocatedAt"`
	Reference       string             `bson:"reference" json:"reference"`
	Direction       PaymentDirection   `bson:"direction" json:"direction"`
	Type            PaymentType        `bson:"type" json:"type"`
	PaymentAmount   float64            `bson:"paymentAmount" json:"paymentAmount"`
	Currency        string             `bson:"currency" json:"currency"`
	PaymentStatus   PaymentStatus      `bson:"paymentStatus" json:"paymentStatus"`
	PaymentPostedAt time.Time          `bson:"paymentPostedAt" json:"paymentPostedAt"`
}
