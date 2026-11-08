package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/accounts/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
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
	AdjustAccountBalance(context.Context, primitive.ObjectID, float64) error
	CreateJournalEntry(context.Context, *model.JournalEntry) error
	FindJournalEntryByIdempotencyKey(context.Context, string) (*model.JournalEntry, error)
	ListJournalEntries(context.Context, query.Params) ([]model.JournalEntry, int64, error)
	CreatePayment(context.Context, *model.Payment) error
	FindPaymentByID(context.Context, primitive.ObjectID) (*model.Payment, error)
	FindPaymentByIdempotencyKey(context.Context, string) (*model.Payment, error)
	UpdatePayment(context.Context, primitive.ObjectID, bson.M) error
	ApplyPaymentAmount(context.Context, primitive.ObjectID, float64) error
	CreatePaymentAllocation(context.Context, *model.PaymentAllocation) error
	FindPaymentAllocationByIdempotencyKey(context.Context, string) (*model.PaymentAllocation, error)
	ListPaymentAllocationsForDocument(context.Context, string, primitive.ObjectID) ([]model.PaymentAllocationHistory, error)
	AllocationTotalForDocument(context.Context, string, primitive.ObjectID) (float64, error)
	CreateFiscalPeriod(context.Context, *model.FiscalPeriod) error
}

type MongoRepository struct {
	accounts       *mongo.Collection
	journalEntries *mongo.Collection
	payments       *mongo.Collection
	allocations    *mongo.Collection
	fiscalPeriods  *mongo.Collection
}

func (r *MongoRepository) AllocatedAmountsByDirection(ctx context.Context, direction model.PaymentDirection) (map[primitive.ObjectID]float64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$lookup", Value: bson.M{
			"from": "payments", "localField": "paymentId", "foreignField": "_id", "as": "payment",
		}}},
		{{Key: "$unwind", Value: "$payment"}},
		{{Key: "$match", Value: bson.M{
			"payment.direction": direction,
			"payment.status":    model.PaymentStatusPosted,
			"payment.deletedAt": bson.M{"$exists": false},
		}}},
		{{Key: "$group", Value: bson.M{
			"_id": "$documentId", "amount": bson.M{"$sum": "$amount"},
		}}},
	}
	cursor, err := r.allocations.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	type allocationTotal struct {
		DocumentID primitive.ObjectID `bson:"_id"`
		Amount     float64            `bson:"amount"`
	}
	var totals []allocationTotal
	if err := cursor.All(ctx, &totals); err != nil {
		return nil, err
	}
	result := make(map[primitive.ObjectID]float64, len(totals))
	for _, total := range totals {
		result[total.DocumentID] = total.Amount
	}
	return result, nil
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
	if err != nil {
		return err
	}
	_, err = r.journalEntries.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "sourceDocumentId", Value: 1}, {Key: "entryType", Value: 1}},
		Options: options.Index().SetName("journal_source_type_unique").SetUnique(true).
			SetPartialFilterExpression(bson.M{"sourceDocumentId": bson.M{"$exists": true}}),
	})
	if err != nil {
		return err
	}
	_, err = r.payments.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "idempotencyKey", Value: 1}},
		Options: options.Index().SetName("payments_idempotency_key_unique").SetUnique(true).
			SetPartialFilterExpression(bson.M{"idempotencyKey": bson.M{"$exists": true}}),
	})
	if err != nil {
		return err
	}
	_, err = r.allocations.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "idempotencyKey", Value: 1}},
		Options: options.Index().SetName("payment_allocations_idempotency_key_unique").SetUnique(true).
			SetPartialFilterExpression(bson.M{"idempotencyKey": bson.M{"$exists": true}}),
	})
	if err != nil {
		return err
	}
	_, err = r.allocations.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "documentType", Value: 1}, {Key: "documentId", Value: 1}, {Key: "createdAt", Value: -1}},
		Options: options.Index().SetName("payment_allocations_document_history"),
	})
	if err != nil {
		return err
	}
	_, err = r.journalEntries.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "idempotencyKey", Value: 1}},
		Options: options.Index().SetName("journal_idempotency_key_unique").SetUnique(true).
			SetPartialFilterExpression(bson.M{"idempotencyKey": bson.M{"$exists": true}}),
	})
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
func (r *MongoRepository) AdjustAccountBalance(ctx context.Context, id primitive.ObjectID, delta float64) error {
	result, err := r.accounts.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{
		"$inc": bson.M{"balance": delta},
		"$set": bson.M{"updatedAt": time.Now().UTC()},
	})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}
func (r *MongoRepository) CreateJournalEntry(ctx context.Context, entry *model.JournalEntry) error {
	now := time.Now().UTC()
	entry.ID = primitive.NewObjectID()
	entry.CreatedAt = now
	entry.UpdatedAt = now
	entry.TotalDebit = 0
	entry.TotalCredit = 0
	for _, line := range entry.Lines {
		entry.TotalDebit += line.Debit
		entry.TotalCredit += line.Credit
	}
	_, err := r.journalEntries.InsertOne(ctx, entry)
	return err
}
func (r *MongoRepository) FindJournalEntryByIdempotencyKey(ctx context.Context, key string) (*model.JournalEntry, error) {
	var entry model.JournalEntry
	err := r.journalEntries.FindOne(ctx, bson.M{"idempotencyKey": key}).Decode(&entry)
	if err != nil {
		return nil, err
	}
	return &entry, nil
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
func (r *MongoRepository) FindPaymentByIdempotencyKey(ctx context.Context, key string) (*model.Payment, error) {
	var payment model.Payment
	err := r.payments.FindOne(ctx, bson.M{"idempotencyKey": key, "deletedAt": bson.M{"$exists": false}}).Decode(&payment)
	if err != nil {
		return nil, err
	}
	return &payment, nil
}
func (r *MongoRepository) UpdatePayment(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	result, err := r.payments.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}
func (r *MongoRepository) ApplyPaymentAmount(ctx context.Context, id primitive.ObjectID, amount float64) error {
	result, err := r.payments.UpdateOne(ctx, bson.M{
		"_id": id, "status": model.PaymentStatusPosted, "deletedAt": bson.M{"$exists": false},
		"unappliedAmount": bson.M{"$gte": amount},
	}, bson.M{"$inc": bson.M{"appliedAmount": amount, "unappliedAmount": -amount}, "$set": bson.M{"updatedAt": time.Now().UTC()}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}
func (r *MongoRepository) CreatePaymentAllocation(ctx context.Context, allocation *model.PaymentAllocation) error {
	_, err := r.allocations.InsertOne(ctx, allocation)
	return err
}
func (r *MongoRepository) FindPaymentAllocationByIdempotencyKey(ctx context.Context, key string) (*model.PaymentAllocation, error) {
	var allocation model.PaymentAllocation
	err := r.allocations.FindOne(ctx, bson.M{"idempotencyKey": key}).Decode(&allocation)
	if err != nil {
		return nil, err
	}
	return &allocation, nil
}

func (r *MongoRepository) ListPaymentAllocationsForDocument(ctx context.Context, documentType string, documentID primitive.ObjectID) ([]model.PaymentAllocationHistory, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"documentType": documentType, "documentId": documentID}}},
		{{Key: "$lookup", Value: bson.M{
			"from": "payments", "localField": "paymentId", "foreignField": "_id", "as": "payment",
		}}},
		{{Key: "$unwind", Value: "$payment"}},
		{{Key: "$match", Value: bson.M{
			"payment.status":    model.PaymentStatusPosted,
			"payment.deletedAt": bson.M{"$exists": false},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}}},
		{{Key: "$project", Value: bson.M{
			"_id":             0,
			"allocationId":    "$_id",
			"paymentId":       "$paymentId",
			"documentType":    "$documentType",
			"documentId":      "$documentId",
			"amount":          "$amount",
			"allocatedAt":     "$createdAt",
			"reference":       "$payment.reference",
			"direction":       "$payment.direction",
			"type":            "$payment.type",
			"paymentAmount":   "$payment.amount",
			"currency":        "$payment.currency",
			"paymentStatus":   "$payment.status",
			"paymentPostedAt": "$payment.postedAt",
		}}},
	}
	cursor, err := r.allocations.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	history := make([]model.PaymentAllocationHistory, 0)
	if err := cursor.All(ctx, &history); err != nil {
		return nil, err
	}
	return history, nil
}

func (r *MongoRepository) AllocationTotalForDocument(ctx context.Context, documentType string, documentID primitive.ObjectID) (float64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"documentType": documentType, "documentId": documentID}}},
		{{Key: "$lookup", Value: bson.M{
			"from": "payments", "localField": "paymentId", "foreignField": "_id", "as": "payment",
		}}},
		{{Key: "$unwind", Value: "$payment"}},
		{{Key: "$match", Value: bson.M{
			"payment.status":    model.PaymentStatusPosted,
			"payment.deletedAt": bson.M{"$exists": false},
		}}},
		{{Key: "$group", Value: bson.M{"_id": "$documentId", "total": bson.M{"$sum": "$amount"}}}},
	}
	cursor, err := r.allocations.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	var result struct {
		Total float64 `bson:"total"`
	}
	if cursor.Next(ctx) {
		if err := cursor.Decode(&result); err != nil {
			return 0, err
		}
	}
	if err := cursor.Err(); err != nil {
		return 0, err
	}
	return result.Total, nil
}

func (r *MongoRepository) CreateFiscalPeriod(ctx context.Context, period *model.FiscalPeriod) error {
	_, err := r.fiscalPeriods.InsertOne(ctx, period)
	return err
}
