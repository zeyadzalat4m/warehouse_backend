package dto

import "github.com/manufacturing-erp/backend/internal/suppliers/model"

type CreateSupplierRequest struct {
	Code                  string          `json:"code" binding:"required,max=40"`
	Name                  string          `json:"name" binding:"required,max=180"`
	Category              string          `json:"category" binding:"omitempty,max=100"`
	TaxNumber             string          `json:"taxNumber" binding:"omitempty,max=80"`
	Email                 string          `json:"email" binding:"omitempty,email,max=160"`
	Phone                 string          `json:"phone" binding:"omitempty,max=40"`
	Website               string          `json:"website" binding:"omitempty,url,max=200"`
	Address               model.Address   `json:"address"`
	Contacts              []model.Contact `json:"contacts" binding:"omitempty,dive"`
	CreditLimit           float64         `json:"creditLimit" binding:"gte=0"`
	OpeningBalance        float64         `json:"openingBalance"`
	Currency              string          `json:"currency" binding:"omitempty,len=3"`
	PaymentTerms          string          `json:"paymentTerms" binding:"omitempty,max=120"`
	PreferredLeadTimeDays int             `json:"preferredLeadTimeDays" binding:"omitempty,gte=0,lte=365"`
	Status                string          `json:"status" binding:"omitempty,oneof=active inactive blocked"`
}

type UpdateSupplierRequest struct {
	Name                  string          `json:"name" binding:"omitempty,max=180"`
	Category              string          `json:"category" binding:"omitempty,max=100"`
	TaxNumber             string          `json:"taxNumber" binding:"omitempty,max=80"`
	Email                 string          `json:"email" binding:"omitempty,email,max=160"`
	Phone                 string          `json:"phone" binding:"omitempty,max=40"`
	Website               string          `json:"website" binding:"omitempty,url,max=200"`
	Address               *model.Address  `json:"address"`
	Contacts              []model.Contact `json:"contacts" binding:"omitempty,dive"`
	CreditLimit           *float64        `json:"creditLimit" binding:"omitempty,gte=0"`
	OpeningBalance        *float64        `json:"openingBalance"`
	Currency              string          `json:"currency" binding:"omitempty,len=3"`
	PaymentTerms          string          `json:"paymentTerms" binding:"omitempty,max=120"`
	PreferredLeadTimeDays *int            `json:"preferredLeadTimeDays" binding:"omitempty,gte=0,lte=365"`
	Status                string          `json:"status" binding:"omitempty,oneof=active inactive blocked"`
}

type AddNoteRequest struct {
	Body string `json:"body" binding:"required,max=2000"`
}

type AddAttachmentRequest struct {
	FileName    string `json:"fileName" binding:"required,max=240"`
	ContentType string `json:"contentType" binding:"required,max=120"`
	SizeBytes   int64  `json:"sizeBytes" binding:"required,gte=1"`
	URL         string `json:"url" binding:"required,url,max=500"`
}
