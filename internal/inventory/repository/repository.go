package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/inventory/model"
	apperrors "github.com/manufacturing-erp/backend/pkg/errors"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	Create(context.Context, *model.InventoryItem) error
	FindByID(context.Context, primitive.ObjectID) (*model.InventoryItem, error)
	FindByProductAndWarehouse(context.Context, primitive.ObjectID, primitive.ObjectID) (*model.InventoryItem, error)
	List(context.Context, query.Params) ([]model.InventoryItem, int64, error)
	Update(context.Context, primitive.ObjectID, bson.M) error
	SoftDelete(context.Context, primitive.ObjectID) error
}

type MongoRepository struct {
	collection *mongo.Collection
	operations *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("inventory"), operations: db.Collection("inventory_operations")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "productId", Value: 1}, {Key: "warehouseId", Value: 1}}, Options: options.Index().SetName("inventory_product_warehouse_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})},
		{Keys: bson.D{{Key: "productId", Value: 1}}},
		{Keys: bson.D{{Key: "warehouseId", Value: 1}}},
		{Keys: bson.D{{Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
	})
	if err != nil {
		return err
	}
	_, err = r.operations.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "actorId", Value: 1}, {Key: "keyHash", Value: 1}},
		Options: options.Index().SetName("inventory_operation_actor_key_unique").SetUnique(true),
	})
	return err
}

func (r *MongoRepository) CreateOperation(ctx context.Context, operation *model.InventoryOperation) error {
	operation.ID = primitive.NewObjectID()
	operation.CreatedAt = time.Now().UTC()
	_, err := r.operations.InsertOne(ctx, operation)
	return err
}

func (r *MongoRepository) FindOperation(ctx context.Context, actorID primitive.ObjectID, keyHash string) (*model.InventoryOperation, error) {
	var operation model.InventoryOperation
	err := r.operations.FindOne(ctx, bson.M{"actorId": actorID, "keyHash": keyHash}).Decode(&operation)
	if err != nil {
		return nil, err
	}
	return &operation, nil
}

func (r *MongoRepository) CompleteOperation(ctx context.Context, id primitive.ObjectID, result *model.InventoryItem) error {
	update, err := r.operations.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"result": result}})
	if err != nil {
		return err
	}
	if update.MatchedCount == 0 {
		return apperrors.ErrNotFound
	}
	return nil
}

func (r *MongoRepository) Create(ctx context.Context, item *model.InventoryItem) error {
	now := time.Now().UTC()
	item.ID = primitive.NewObjectID()
	item.CreatedAt = now
	item.UpdatedAt = now
	_, err := r.collection.InsertOne(ctx, item)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.InventoryItem, error) {
	var item model.InventoryItem
	err := r.collection.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&item)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *MongoRepository) FindByProductAndWarehouse(ctx context.Context, productID, warehouseID primitive.ObjectID) (*model.InventoryItem, error) {
	var item model.InventoryItem
	err := r.collection.FindOne(ctx, bson.M{"productId": productID, "warehouseId": warehouseID, "deletedAt": bson.M{"$exists": false}}).Decode(&item)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *MongoRepository) List(ctx context.Context, qp query.Params) ([]model.InventoryItem, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Status != "" {
		filter["status"] = qp.Status
	}
	if qp.Search != "" {
		filter["$or"] = []bson.M{{"productId": bson.M{"$regex": qp.Search, "$options": "i"}}}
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
	var items []model.InventoryItem
	if err := cursor.All(ctx, &items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *MongoRepository) Update(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}, bson.M{"$set": patch})
	return err
}

func (r *MongoRepository) SetQuantity(ctx context.Context, id primitive.ObjectID, expectedQuantity, expectedReserved, quantity int64, transaction model.InventoryTransaction) error {
	result, err := r.collection.UpdateOne(ctx, bson.M{
		"_id": id, "quantityOnHand": expectedQuantity, "reservedQuantity": expectedReserved,
		"deletedAt": bson.M{"$exists": false},
	}, bson.M{
		"$set": bson.M{
			"quantityOnHand":    quantity,
			"availableQuantity": quantity - expectedReserved,
			"updatedAt":         time.Now().UTC(),
		},
		"$push": bson.M{"transactions": transaction},
	})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return apperrors.ErrConflict
	}
	return nil
}

func (r *MongoRepository) AdjustQuantity(ctx context.Context, id primitive.ObjectID, delta int64, transaction model.InventoryTransaction) error {
	filter := bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}
	if delta < 0 {
		filter["quantityOnHand"] = bson.M{"$gte": -delta}
		filter["availableQuantity"] = bson.M{"$gte": -delta}
	}
	result, err := r.collection.UpdateOne(ctx, filter, bson.M{
		"$inc":  bson.M{"quantityOnHand": delta, "availableQuantity": delta},
		"$push": bson.M{"transactions": transaction},
		"$set":  bson.M{"updatedAt": time.Now().UTC()},
	})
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
