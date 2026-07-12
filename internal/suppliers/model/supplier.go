package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Address struct {
	Line1      string `bson:"line1,omitempty" json:"line1,omitempty"`
	Line2      string `bson:"line2,omitempty" json:"line2,omitempty"`
	City       string `bson:"city,omitempty" json:"city,omitempty"`
	State      string `bson:"state,omitempty" json:"state,omitempty"`
	Country    string `bson:"country,omitempty" json:"country,omitempty"`
	PostalCode string `bson:"postalCode,omitempty" json:"postalCode,omitempty"`
}

type Contact struct {
	Name      string `bson:"name,omitempty" json:"name,omitempty"`
	Title     string `bson:"title,omitempty" json:"title,omitempty"`
	Phone     string `bson:"phone,omitempty" json:"phone,omitempty"`
	Email     string `bson:"email,omitempty" json:"email,omitempty"`
	IsPrimary bool   `bson:"isPrimary" json:"isPrimary"`
}

type Note struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Body      string             `bson:"body" json:"body"`
	CreatedBy primitive.ObjectID `bson:"createdBy" json:"createdBy"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
	DeletedAt *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}

type Attachment struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	FileName    string             `bson:"fileName" json:"fileName"`
	ContentType string             `bson:"contentType" json:"contentType"`
	SizeBytes   int64              `bson:"sizeBytes" json:"sizeBytes"`
	URL         string             `bson:"url" json:"url"`
	UploadedBy  primitive.ObjectID `bson:"uploadedBy" json:"uploadedBy"`
	UploadedAt  time.Time          `bson:"uploadedAt" json:"uploadedAt"`
}

type Supplier struct {
	ID                    primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Code                  string             `bson:"code" json:"code"`
	Name                  string             `bson:"name" json:"name"`
	Category              string             `bson:"category,omitempty" json:"category,omitempty"`
	TaxNumber             string             `bson:"taxNumber,omitempty" json:"taxNumber,omitempty"`
	Email                 string             `bson:"email,omitempty" json:"email,omitempty"`
	Phone                 string             `bson:"phone,omitempty" json:"phone,omitempty"`
	Website               string             `bson:"website,omitempty" json:"website,omitempty"`
	Address               Address            `bson:"address" json:"address"`
	Contacts              []Contact          `bson:"contacts" json:"contacts"`
	CreditLimit           float64            `bson:"creditLimit" json:"creditLimit"`
	OpeningBalance        float64            `bson:"openingBalance" json:"openingBalance"`
	OutstandingBalance    float64            `bson:"outstandingBalance" json:"outstandingBalance"`
	AdvanceBalance        float64            `bson:"advanceBalance" json:"advanceBalance"`
	Currency              string             `bson:"currency" json:"currency"`
	PaymentTerms          string             `bson:"paymentTerms,omitempty" json:"paymentTerms,omitempty"`
	PreferredLeadTimeDays int                `bson:"preferredLeadTimeDays" json:"preferredLeadTimeDays"`
	Status                string             `bson:"status" json:"status"`
	Notes                 []Note             `bson:"notes" json:"notes"`
	Attachments           []Attachment       `bson:"attachments" json:"attachments"`
	CreatedAt             time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt             time.Time          `bson:"updatedAt" json:"updatedAt"`
	DeletedAt             *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}
