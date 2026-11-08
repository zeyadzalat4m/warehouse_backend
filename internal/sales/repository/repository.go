package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/sales/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	Create(context.Context, *model.SalesDocument) error
	FindByID(context.Context, primitive.ObjectID) (*model.SalesDocument, error)
	List(context.Context, query.Params) ([]model.SalesDocument, int64, error)
	Update(context.Context, primitive.ObjectID, bson.M) error
	SoftDelete(context.Context, primitive.ObjectID) error
	FindByNumber(context.Context, string) (*model.SalesDocument, error)
}

type MongoRepository struct {
	collection *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("sales_documents")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "documentNumber", Value: 1}}, Options: options.Index().SetName("sales_document_number_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})},
		{Keys: bson.D{{Key: "customerId", Value: 1}}},
		{Keys: bson.D{{Key: "docType", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
	})
	return err
}

func (r *MongoRepository) Create(ctx context.Context, document *model.SalesDocument) error {
	now := time.Now().UTC()
	document.ID = primitive.NewObjectID()
	document.CreatedAt = now
	document.UpdatedAt = now
	_, err := r.collection.InsertOne(ctx, document)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.SalesDocument, error) {
	var document model.SalesDocument
	err := r.collection.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&document)
	if err != nil {
		return nil, err
	}
	return &document, nil
}

func (r *MongoRepository) FindByNumber(ctx context.Context, number string) (*model.SalesDocument, error) {
	var document model.SalesDocument
	err := r.collection.FindOne(ctx, bson.M{"documentNumber": number, "deletedAt": bson.M{"$exists": false}}).Decode(&document)
	if err != nil {
		return nil, err
	}
	return &document, nil
}

func (r *MongoRepository) List(ctx context.Context, qp query.Params) ([]model.SalesDocument, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Status != "" {
		filter["status"] = qp.Status
	}
	if docType := qp.Filters["docType"]; docType != "" {
		filter["docType"] = docType
	}
	if qp.Search != "" {
		filter["$or"] = []bson.M{{"documentNumber": bson.M{"$regex": qp.Search, "$options": "i"}}, {"notes": bson.M{"$regex": qp.Search, "$options": "i"}}}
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
	var documents []model.SalesDocument
	if err := cursor.All(ctx, &documents); err != nil {
		return nil, 0, err
	}
	return documents, total, nil
}

func (r *MongoRepository) Update(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}

func (r *MongoRepository) UpdateStatus(ctx context.Context, id primitive.ObjectID, expected string, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"_id": id, "status": expected, "deletedAt": bson.M{"$exists": false},
	}, bson.M{"$set": patch})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}

func (r *MongoRepository) UpdatePaymentAllocationState(ctx context.Context, id primitive.ObjectID, expectedVersion int64, paymentStatus string) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"_id":       id,
		"$or":       []bson.M{{"paymentAllocationVersion": expectedVersion}, {"paymentAllocationVersion": bson.M{"$exists": false}}},
		"status":    bson.M{"$in": []string{string(model.StatusApproved), string(model.StatusInvoiced)}},
		"deletedAt": bson.M{"$exists": false},
	}, bson.M{
		"$set": bson.M{"paymentStatus": paymentStatus, "updatedAt": time.Now().UTC()},
		"$inc": bson.M{"paymentAllocationVersion": 1},
	})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}

func (r *MongoRepository) SoftDeleteIfStatus(ctx context.Context, id primitive.ObjectID, expected string) error {
	now := time.Now().UTC()
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"_id": id, "status": expected, "deletedAt": bson.M{"$exists": false},
	}, bson.M{"$set": bson.M{"deletedAt": now, "updatedAt": now}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}

func (r *MongoRepository) SoftDelete(ctx context.Context, id primitive.ObjectID) error {
	now := time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": bson.M{"deletedAt": now, "updatedAt": now}})
	return err
}
