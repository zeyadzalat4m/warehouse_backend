package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/warehouses/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	Create(context.Context, *model.Warehouse) error
	FindByID(context.Context, primitive.ObjectID) (*model.Warehouse, error)
	List(context.Context, query.Params) ([]model.Warehouse, int64, error)
	Update(context.Context, primitive.ObjectID, bson.M) error
	SoftDelete(context.Context, primitive.ObjectID) error
}

type MongoRepository struct{ collection *mongo.Collection }

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("warehouses")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetName("warehouses_code_active_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})},
		{Keys: bson.D{{Key: "name", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
	})
	return err
}

func (r *MongoRepository) Create(ctx context.Context, warehouse *model.Warehouse) error {
	now := time.Now().UTC()
	warehouse.ID = primitive.NewObjectID()
	warehouse.CreatedAt = now
	warehouse.UpdatedAt = now
	_, err := r.collection.InsertOne(ctx, warehouse)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Warehouse, error) {
	var warehouse model.Warehouse
	err := r.collection.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&warehouse)
	if err != nil {
		return nil, err
	}
	return &warehouse, nil
}

func (r *MongoRepository) List(ctx context.Context, qp query.Params) ([]model.Warehouse, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Status != "" {
		filter["status"] = qp.Status
	}
	if qp.Search != "" {
		filter["$or"] = []bson.M{{"code": bson.M{"$regex": qp.Search, "$options": "i"}}, {"name": bson.M{"$regex": qp.Search, "$options": "i"}}}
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
	var warehouses []model.Warehouse
	if err := cursor.All(ctx, &warehouses); err != nil {
		return nil, 0, err
	}
	return warehouses, total, nil
}

func (r *MongoRepository) Update(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}

func (r *MongoRepository) SoftDelete(ctx context.Context, id primitive.ObjectID) error {
	now := time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": bson.M{"deletedAt": now, "updatedAt": now}})
	return err
}
