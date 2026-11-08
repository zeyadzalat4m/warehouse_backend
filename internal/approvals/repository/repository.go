package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/approvals/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoRepository struct {
	collection *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("approval_requests")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "module", Value: 1}, {Key: "reference", Value: 1}},
		Options: options.Index().SetName("approval_pending_module_reference_unique").SetUnique(true).
			SetPartialFilterExpression(bson.M{"status": model.ApprovalPending}),
	})
	return err
}

func (r *MongoRepository) Create(ctx context.Context, req *model.ApprovalRequest) error {
	_, err := r.collection.InsertOne(ctx, req)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.ApprovalRequest, error) {
	var req model.ApprovalRequest
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&req)
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func (r *MongoRepository) UpdateStatus(ctx context.Context, id primitive.ObjectID, expected model.ApprovalStatus, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "status": expected}, bson.M{"$set": patch})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}

func (r *MongoRepository) List(ctx context.Context, module string) ([]model.ApprovalRequest, error) {
	filter := bson.M{}
	if module != "" {
		filter["module"] = module
	}
	cursor, err := r.collection.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "requestedAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var requests []model.ApprovalRequest
	if err := cursor.All(ctx, &requests); err != nil {
		return nil, err
	}
	return requests, nil
}
