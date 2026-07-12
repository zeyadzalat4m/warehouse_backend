package repository

import (
	"context"

	"github.com/manufacturing-erp/backend/internal/audit/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type Repository interface {
	Log(context.Context, model.AuditLog) error
}

type MongoRepository struct {
	collection *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("audit_logs")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "actorId", Value: 1}}},
		{Keys: bson.D{{Key: "entity", Value: 1}, {Key: "entityId", Value: 1}}},
		{Keys: bson.D{{Key: "occurredAt", Value: -1}}},
	})
	return err
}

func (r *MongoRepository) Log(ctx context.Context, log model.AuditLog) error {
	_, err := r.collection.InsertOne(ctx, log)
	return err
}
