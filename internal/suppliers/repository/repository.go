package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/suppliers/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	Create(context.Context, *model.Supplier) error
	FindByID(context.Context, primitive.ObjectID) (*model.Supplier, error)
	List(context.Context, query.Params) ([]model.Supplier, int64, error)
	Update(context.Context, primitive.ObjectID, bson.M) error
	SoftDelete(context.Context, primitive.ObjectID) error
	AddNote(context.Context, primitive.ObjectID, model.Note) error
	AddAttachment(context.Context, primitive.ObjectID, model.Attachment) error
}

type MongoRepository struct {
	collection *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("suppliers")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetName("suppliers_code_active_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})},
		{Keys: bson.D{{Key: "name", Value: 1}}},
		{Keys: bson.D{{Key: "category", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
	})
	return err
}

func (r *MongoRepository) Create(ctx context.Context, supplier *model.Supplier) error {
	now := time.Now().UTC()
	supplier.ID = primitive.NewObjectID()
	supplier.CreatedAt = now
	supplier.UpdatedAt = now
	_, err := r.collection.InsertOne(ctx, supplier)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Supplier, error) {
	var supplier model.Supplier
	err := r.collection.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&supplier)
	if err != nil {
		return nil, err
	}
	return &supplier, nil
}

func (r *MongoRepository) List(ctx context.Context, qp query.Params) ([]model.Supplier, int64, error) {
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
	var suppliers []model.Supplier
	if err := cursor.All(ctx, &suppliers); err != nil {
		return nil, 0, err
	}
	return suppliers, total, nil
}

func (r *MongoRepository) Update(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}

func (r *MongoRepository) AdjustOutstandingBalance(ctx context.Context, id primitive.ObjectID, delta float64) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{
		"$inc": bson.M{"outstandingBalance": delta},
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
