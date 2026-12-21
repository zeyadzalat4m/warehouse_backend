package dto

import "go.mongodb.org/mongo-driver/bson/primitive"

type CreateAccountRequest struct {
	Code        string              `json:"code" binding:"required"`
	Name        string              `json:"name" binding:"required"`
	AccountType string              `json:"accountType" binding:"required"`
	ParentID    *primitive.ObjectID `json:"parentId,omitempty"`
	Currency    string              `json:"currency,omitempty"`
	OpeningBal  float64             `json:"openingBal,omitempty"`
	Status      string              `json:"status,omitempty"`
}

type UpdateAccountRequest struct {
	Name        string              `json:"name,omitempty"`
	AccountType string              `json:"accountType,omitempty"`
	ParentID    *primitive.ObjectID `json:"parentId,omitempty"`
	Currency    string              `json:"currency,omitempty"`
	OpeningBal  *float64            `json:"openingBal,omitempty"`
	Status      string              `json:"status,omitempty"`
}

type CreateJournalEntryRequest struct {
	EntryDate      string                    `json:"entryDate" binding:"required"`
	IdempotencyKey string                    `json:"-"`
	Reference      string                    `json:"reference,omitempty"`
	Notes          string                    `json:"notes,omitempty"`
	Lines          []JournalEntryLineRequest `json:"lines" binding:"required,dive"`
}

type JournalEntryLineRequest struct {
	AccountID primitive.ObjectID `json:"accountId" binding:"required"`
	Debit     float64            `json:"debit,omitempty"`
	Credit    float64            `json:"credit,omitempty"`
	Narration string             `json:"narration,omitempty"`
}

type CreatePaymentRequest struct {
	IdempotencyKey string              `json:"-"`
	Direction      string              `json:"direction" binding:"required"`
	Type           string              `json:"type,omitempty"`
	Reference      string              `json:"reference,omitempty"`
	CustomerID     *primitive.ObjectID `json:"customerId,omitempty"`
	SupplierID     *primitive.ObjectID `json:"supplierId,omitempty"`
	Amount         float64             `json:"amount" binding:"required"`
	Currency       string              `json:"currency,omitempty"`
	Notes          string              `json:"notes,omitempty"`
}

type CustomerPaymentRequest struct {
	Type   string  `json:"type" binding:"required,oneof=cash bank"`
	Amount float64 `json:"amount" binding:"required,gt=0"`
	Date   string  `json:"date" binding:"required"`
	Notes  string  `json:"notes,omitempty" binding:"omitempty,max=2000"`
}

type AllocatePaymentRequest struct {
	IdempotencyKey string             `json:"-"`
	PaymentID      primitive.ObjectID `json:"paymentId" binding:"required"`
	DocumentType   string             `json:"documentType" binding:"required"`
	DocumentID     primitive.ObjectID `json:"documentId" binding:"required"`
	Amount         float64            `json:"amount" binding:"required"`
}

type FiscalPeriodRequest struct {
	ID        string `json:"id" binding:"required"`
	Name      string `json:"name" binding:"required"`
	StartDate string `json:"startDate" binding:"required"`
	EndDate   string `json:"endDate" binding:"required"`
}
