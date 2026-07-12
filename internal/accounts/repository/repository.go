package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/accounts/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	CreateAccount(context.Context, *model.Account) error
	ListAccounts(context.Context, query.Params) ([]model.Account, int64, error)
	FindAccountByID(context.Context, primitive.ObjectID) (*model.Account, error)
	UpdateAccount(context.Context, primitive.ObjectID, bson.M) error
	CreateJournalEntry(context.Context, *model.JournalEntry) error
	ListJournalEntries(context.Context, query.Params) ([]model.JournalEntry, int64, error)
	CreatePayment(context.Context, *model.Payment) error
	FindPaymentByID(context.Context, primitive.ObjectID) (*model.Payment, error)
	UpdatePayment(context.Context, primitive.ObjectID, bson.M) error
	CreatePaymentAllocation(context.Context, *model.PaymentAllocation) error
	CreateFiscalPeriod(context.Context, *model.FiscalPeriod) error
}

type MongoRepository struct {
	accounts       *mongo.Collection
	journalEntries *mongo.Collection
	payments       *mongo.Collection
	allocations    *mongo.Collection
	fiscalPeriods  *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{accounts: db.Collection("accounts"), journalEntries: db.Collection("journal_entries"), payments: db.Collection("payments"), allocations: db.Collection("payment_allocations"), fiscalPeriods: db.Collection("fiscal_periods")}
}
func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.accounts.Indexes().CreateMany(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetName("accounts_code_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})}, {Keys: bson.D{{Key: "name", Value: 1}}}, {Keys: bson.D{{Key: "status", Value: 1}}}})
	if err != nil {
		return err
	}
	_, err = r.journalEntries.Indexes().CreateMany(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "entryDate", Value: -1}}}, {Keys: bson.D{{Key: "reference", Value: 1}}}})
	return err
}
func (r *MongoRepository) CreateAccount(ctx context.Context, account *model.Account) error {
	now := time.Now().UTC()
	account.ID = primitive.NewObjectID()
	account.CreatedAt = now
	account.UpdatedAt = now
	_, err := r.accounts.InsertOne(ctx, account)
	return err
}
func (r *MongoRepository) FindAccountByID(ctx context.Context, id primitive.ObjectID) (*model.Account, error) {
	var account model.Account
	err := r.accounts.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&account)
	if err != nil {
		return nil, err
	}
	return &account, nil
}
func (r *MongoRepository) ListAccounts(ctx context.Context, qp query.Params) ([]model.Account, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Status != "" {
		filter["status"] = qp.Status
	}
	if qp.Search != "" {
		filter["$or"] = []bson.M{{"code": bson.M{"$regex": qp.Search, "$options": "i"}}, {"name": bson.M{"$regex": qp.Search, "$options": "i"}}}
	}
	total, err := r.accounts.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := r.accounts.Find(ctx, filter, options.Find().SetSkip(qp.Skip()).SetLimit(qp.Limit).SetSort(bson.D{{Key: qp.SortBy, Value: qp.SortOrder}}))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)
	var accounts []model.Account
	if err := cursor.All(ctx, &accounts); err != nil {
		return nil, 0, err
	}
	return accounts, total, nil
}
func (r *MongoRepository) UpdateAccount(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.accounts.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}
func (r *MongoRepository) CreateJournalEntry(ctx context.Context, entry *model.JournalEntry) error {
	now := time.Now().UTC()
	entry.ID = primitive.NewObjectID()
	entry.CreatedAt = now
	entry.UpdatedAt = now
	_, err := r.journalEntries.InsertOne(ctx, entry)
	return err
}
func (r *MongoRepository) ListJournalEntries(ctx context.Context, qp query.Params) ([]model.JournalEntry, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Search != "" {
		filter["reference"] = bson.M{"$regex": qp.Search, "$options": "i"}
	}
	total, err := r.journalEntries.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := r.journalEntries.Find(ctx, filter, options.Find().SetSkip(qp.Skip()).SetLimit(qp.Limit).SetSort(bson.D{{Key: qp.SortBy, Value: qp.SortOrder}}))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)
	var entries []model.JournalEntry
	if err := cursor.All(ctx, &entries); err != nil {
		return nil, 0, err
	}
	return entries, total, nil
}
func (r *MongoRepository) CreatePayment(ctx context.Context, payment *model.Payment) error {
	_, err := r.payments.InsertOne(ctx, payment)
	return err
}
func (r *MongoRepository) FindPaymentByID(ctx context.Context, id primitive.ObjectID) (*model.Payment, error) {
	var payment model.Payment
	err := r.payments.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&payment)
	if err != nil {
		return nil, err
	}
	return &payment, nil
}
func (r *MongoRepository) UpdatePayment(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.payments.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}
func (r *MongoRepository) CreatePaymentAllocation(ctx context.Context, allocation *model.PaymentAllocation) error {
	_, err := r.allocations.InsertOne(ctx, allocation)
	return err
}
func (r *MongoRepository) CreateFiscalPeriod(ctx context.Context, period *model.FiscalPeriod) error {
	_, err := r.fiscalPeriods.InsertOne(ctx, period)
	return err
}
