package model

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Account struct {
	ID          primitive.ObjectID  `bson:"_id,omitempty" json:"id,omitempty"`
	Code        string              `bson:"code" json:"code"`
	Name        string              `bson:"name" json:"name"`
	AccountType string              `bson:"accountType" json:"accountType"`
	ParentID    *primitive.ObjectID `bson:"parentId,omitempty" json:"parentId,omitempty"`
	Currency    string              `bson:"currency" json:"currency"`
	OpeningBal  float64             `bson:"openingBal" json:"openingBal"`
	Balance     float64             `bson:"balance" json:"balance"`
	Status      string              `bson:"status" json:"status"`
	CreatedAt   time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time           `bson:"updatedAt" json:"updatedAt"`
	DeletedAt   *time.Time          `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}

type JournalEntry struct {
	ID               primitive.ObjectID  `bson:"_id,omitempty" json:"id,omitempty"`
	EntryDate        time.Time           `bson:"entryDate" json:"entryDate"`
	Reference        string              `bson:"reference" json:"reference"`
	IdempotencyKey   string              `bson:"idempotencyKey,omitempty" json:"-"`
	SourceDocumentID *primitive.ObjectID `bson:"sourceDocumentId,omitempty" json:"sourceDocumentId,omitempty"`
	EntryType        string              `bson:"entryType,omitempty" json:"entryType,omitempty"`
	Notes            string              `bson:"notes,omitempty" json:"notes,omitempty"`
	Lines            []JournalEntryLine  `bson:"lines" json:"lines"`
	TotalDebit       float64             `bson:"totalDebit" json:"totalDebit"`
	TotalCredit      float64             `bson:"totalCredit" json:"totalCredit"`
	Status           string              `bson:"status" json:"status"`
	CreatedAt        time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt        time.Time           `bson:"updatedAt" json:"updatedAt"`
	DeletedAt        *time.Time          `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
}

type JournalEntryLine struct {
	AccountID primitive.ObjectID `bson:"accountId" json:"accountId"`
	Debit     float64            `bson:"debit" json:"debit"`
	Credit    float64            `bson:"credit" json:"credit"`
	Narration string             `bson:"narration,omitempty" json:"narration,omitempty"`
}
