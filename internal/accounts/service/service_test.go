package service

import (
	"testing"
	"time"

	"github.com/manufacturing-erp/backend/internal/accounts/model"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestValidateJournalEntry(t *testing.T) {
	accountA, accountB := primitive.NewObjectID(), primitive.NewObjectID()
	tests := []struct {
		name    string
		entry   model.JournalEntry
		wantErr bool
	}{
		{
			name: "balanced entry",
			entry: model.JournalEntry{Lines: []model.JournalEntryLine{
				{AccountID: accountA, Debit: 12.5},
				{AccountID: accountB, Credit: 12.5},
			}, TotalDebit: 12.5, TotalCredit: 12.5, EntryDate: time.Now()},
		},
		{
			name: "unbalanced entry",
			entry: model.JournalEntry{Lines: []model.JournalEntryLine{
				{AccountID: accountA, Debit: 12},
				{AccountID: accountB, Credit: 11},
			}, TotalDebit: 12, TotalCredit: 11},
			wantErr: true,
		},
		{
			name: "line with both debit and credit",
			entry: model.JournalEntry{Lines: []model.JournalEntryLine{
				{AccountID: accountA, Debit: 10, Credit: 10},
				{AccountID: accountB, Debit: 1, Credit: 1},
			}, TotalDebit: 11, TotalCredit: 11},
			wantErr: true,
		},
		{
			name: "negative amount",
			entry: model.JournalEntry{Lines: []model.JournalEntryLine{
				{AccountID: accountA, Debit: -1},
				{AccountID: accountB, Credit: -1},
			}, TotalDebit: -1, TotalCredit: -1},
			wantErr: true,
		},
		{
			name: "missing account",
			entry: model.JournalEntry{Lines: []model.JournalEntryLine{
				{Debit: 1},
				{AccountID: accountB, Credit: 1},
			}, TotalDebit: 1, TotalCredit: 1},
			wantErr: true,
		},
		{
			name:    "entry without lines",
			entry:   model.JournalEntry{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateJournalEntry(&tt.entry)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateJournalEntry() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCalculateCustomerPaymentBalances(t *testing.T) {
	tests := []struct {
		name                 string
		balance, credit, pay float64
		wantBalance          float64
		wantCredit           float64
		wantDebtPaid         float64
	}{
		{name: "payment reduces outstanding debt", balance: 80, credit: 0, pay: 30, wantBalance: 50, wantDebtPaid: 30},
		{name: "overpayment becomes customer credit", balance: 20, pay: 35, wantCredit: 15, wantDebtPaid: 20},
		{name: "payment with no debt adds to existing credit", credit: 10, pay: 5, wantCredit: 15},
		{name: "credit remains when payment only partly settles debt", balance: 20, credit: 10, pay: 25, wantCredit: 15, wantDebtPaid: 20},
		{name: "legacy negative balance is converted into available credit", balance: -5, credit: 10, pay: 2, wantCredit: 17},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			balance, credit, debtPaid := calculateCustomerPaymentBalances(tt.balance, tt.credit, tt.pay)
			if balance != tt.wantBalance || credit != tt.wantCredit || debtPaid != tt.wantDebtPaid {
				t.Fatalf("calculateCustomerPaymentBalances() = (%v, %v, %v), want (%v, %v, %v)",
					balance, credit, debtPaid, tt.wantBalance, tt.wantCredit, tt.wantDebtPaid)
			}
		})
	}
}
