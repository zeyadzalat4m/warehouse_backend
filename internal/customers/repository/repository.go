package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/customers/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	Create(context.Context, *model.Customer) error
	FindByID(context.Context, primitive.ObjectID) (*model.Customer, error)
	List(context.Context, query.Params) ([]model.Customer, int64, error)
	Update(context.Context, primitive.ObjectID, bson.M) error
	SoftDelete(context.Context, primitive.ObjectID) error
	AddNote(context.Context, primitive.ObjectID, model.Note) error
	AddAttachment(context.Context, primitive.ObjectID, model.Attachment) error
}

type MongoRepository struct {
	collection   *mongo.Collection
	transactions *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{
		collection:   db.Collection("customers"),
		transactions: db.Collection("customer_transactions"),
	}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetName("customers_code_active_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})},
		{Keys: bson.D{{Key: "name", Value: 1}}},
		{Keys: bson.D{{Key: "category", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
	})
	if err != nil {
		return err
	}
	_, err = r.transactions.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "customerId", Value: 1}, {Key: "date", Value: -1}}, Options: options.Index().SetName("customer_transactions_statement")},
		{Keys: bson.D{{Key: "idempotencyKey", Value: 1}}, Options: options.Index().SetName("customer_transactions_idempotency_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"idempotencyKey": bson.M{"$exists": true}})},
	})
	return err
}

func (r *MongoRepository) Create(ctx context.Context, customer *model.Customer) error {
	now := time.Now().UTC()
	customer.ID = primitive.NewObjectID()
	customer.CreatedAt = now
	customer.UpdatedAt = now
	_, err := r.collection.InsertOne(ctx, customer)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Customer, error) {
	var customer model.Customer
	err := r.collection.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&customer)
	if err != nil {
		return nil, err
	}
	return &customer, nil
}

func (r *MongoRepository) List(ctx context.Context, qp query.Params) ([]model.Customer, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Status != "" {
		filter["status"] = qp.Status
	}
	if category := qp.Filters["category"]; category != "" {
		filter["category"] = category
	}
	if qp.From != nil || qp.To != nil {
		dateRange := bson.M{}
		if qp.From != nil {
			dateRange["$gte"] = *qp.From
		}
		if qp.To != nil {
			dateRange["$lte"] = qp.To.Add(24*time.Hour - time.Nanosecond)
		}
		filter["createdAt"] = dateRange
	}
	if qp.Search != "" {
		filter["$or"] = []bson.M{
			{"code": bson.M{"$regex": qp.Search, "$options": "i"}},
			{"name": bson.M{"$regex": qp.Search, "$options": "i"}},
			{"email": bson.M{"$regex": qp.Search, "$options": "i"}},
			{"phone": bson.M{"$regex": qp.Search, "$options": "i"}},
			{"taxNumber": bson.M{"$regex": qp.Search, "$options": "i"}},
		}
	}
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	cursor, err := r.collection.Find(ctx, filter, options.Find().SetSkip(qp.Skip()).SetLimit(qp.Limit).SetSort(bson.D{{Key: qp.SortBy, Value: qp.SortOrder}}))
	if err != nil {
		return nil, 0, err
	}
	defer cursor.Close(ctx)
	customers := make([]model.Customer, 0)
	if err := cursor.All(ctx, &customers); err != nil {
		return nil, 0, err
	}
	return customers, total, nil
}

func (r *MongoRepository) Update(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}

func (r *MongoRepository) AdjustBalance(ctx context.Context, id primitive.ObjectID, delta float64) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{
		"$inc": bson.M{"currentBalance": delta},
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

func (r *MongoRepository) UpdateBalances(ctx context.Context, id primitive.ObjectID, expectedBalance, expectedCredit, balance, credit float64) error {
	creditFilter := any(expectedCredit)
	if expectedCredit == 0 {
		creditFilter = bson.M{"$in": []any{0, nil}}
	}
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"_id": id, "deletedAt": bson.M{"$exists": false},
		"currentBalance": expectedBalance, "creditBalance": creditFilter,
	}, bson.M{"$set": bson.M{
		"currentBalance": balance, "creditBalance": credit, "updatedAt": time.Now().UTC(),
	}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}

func (r *MongoRepository) CreateTransaction(ctx context.Context, transaction *model.Transaction) error {
	_, err := r.transactions.InsertOne(ctx, transaction)
	return err
}

func (r *MongoRepository) ListTransactions(ctx context.Context, customerID primitive.ObjectID) ([]model.Transaction, error) {
	cursor, err := r.transactions.Find(ctx, bson.M{"customerId": customerID}, options.Find().SetSort(bson.D{{Key: "date", Value: -1}, {Key: "_id", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	transactions := make([]model.Transaction, 0)
	if err := cursor.All(ctx, &transactions); err != nil {
		return nil, err
	}
	return transactions, nil
}

func (r *MongoRepository) SoftDelete(ctx context.Context, id primitive.ObjectID) error {
	now := time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": bson.M{"deletedAt": now, "updatedAt": now}})
	return err
}

func (r *MongoRepository) AddNote(ctx context.Context, id primitive.ObjectID, note model.Note) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$push": bson.M{"notes": note}, "$set": bson.M{"updatedAt": time.Now().UTC()}})
	return err
}

func (r *MongoRepository) AddAttachment(ctx context.Context, id primitive.ObjectID, attachment model.Attachment) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$push": bson.M{"attachments": attachment}, "$set": bson.M{"updatedAt": time.Now().UTC()}})
	return err
}
