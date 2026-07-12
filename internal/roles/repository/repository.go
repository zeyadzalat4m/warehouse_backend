package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/roles/model"
	"github.com/manufacturing-erp/backend/pkg/query"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	Create(context.Context, *model.Role) error
	FindByID(context.Context, primitive.ObjectID) (*model.Role, error)
	FindByIDs(context.Context, []primitive.ObjectID) ([]model.Role, error)
	List(context.Context, query.Params) ([]model.Role, int64, error)
	Update(context.Context, primitive.ObjectID, bson.M) error
	SoftDelete(context.Context, primitive.ObjectID) error
	UpsertSystemRole(context.Context, model.Role) error
}

type MongoRepository struct {
	collection *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{collection: db.Collection("roles")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "name", Value: 1}}, Options: options.Index().SetName("roles_name_active_unique").SetUnique(true).SetPartialFilterExpression(bson.M{"deletedAt": nil})},
		{Keys: bson.D{{Key: "systemRole", Value: 1}}},
		{Keys: bson.D{{Key: "createdAt", Value: -1}}},
	})
	return err
}

func (r *MongoRepository) Create(ctx context.Context, role *model.Role) error {
	now := time.Now().UTC()
	role.ID = primitive.NewObjectID()
	role.SystemRole = false
	role.CreatedAt = now
	role.UpdatedAt = now
	_, err := r.collection.InsertOne(ctx, role)
	return err
}

func (r *MongoRepository) FindByID(ctx context.Context, id primitive.ObjectID) (*model.Role, error) {
	var role model.Role
	err := r.collection.FindOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}}).Decode(&role)
	if err != nil {
		return nil, err
	}
	return &role, nil
}

func (r *MongoRepository) FindByIDs(ctx context.Context, ids []primitive.ObjectID) ([]model.Role, error) {
	cursor, err := r.collection.Find(ctx, bson.M{"_id": bson.M{"$in": ids}, "deletedAt": bson.M{"$exists": false}})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var roles []model.Role
	if err := cursor.All(ctx, &roles); err != nil {
		return nil, err
	}
	return roles, nil
}

func (r *MongoRepository) List(ctx context.Context, qp query.Params) ([]model.Role, int64, error) {
	filter := bson.M{"deletedAt": bson.M{"$exists": false}}
	if qp.Search != "" {
		filter["$or"] = []bson.M{
			{"name": bson.M{"$regex": qp.Search, "$options": "i"}},
			{"description": bson.M{"$regex": qp.Search, "$options": "i"}},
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
	var roles []model.Role
	if err := cursor.All(ctx, &roles); err != nil {
		return nil, 0, err
	}
	return roles, total, nil
}

func (r *MongoRepository) Update(ctx context.Context, id primitive.ObjectID, patch bson.M) error {
	patch["updatedAt"] = time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}, "systemRole": false}, bson.M{"$set": patch})
	return err
}

func (r *MongoRepository) SoftDelete(ctx context.Context, id primitive.ObjectID) error {
	now := time.Now().UTC()
	_, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "deletedAt": bson.M{"$exists": false}, "systemRole": false}, bson.M{"$set": bson.M{"deletedAt": now, "updatedAt": now}})
	return err
}

func (r *MongoRepository) UpsertSystemRole(ctx context.Context, role model.Role) error {
	now := time.Now().UTC()
	if role.ID.IsZero() {
		role.ID = primitive.NewObjectID()
	}
	role.SystemRole = true
	role.UpdatedAt = now
	if role.CreatedAt.IsZero() {
		role.CreatedAt = now
	}
	_, err := r.collection.UpdateOne(ctx, bson.M{"name": role.Name}, bson.M{"$set": buildRoleUpsertUpdate(role)}, options.Update().SetUpsert(true))
	return err
}

func buildRoleUpsertUpdate(role model.Role) bson.M {
	update := bson.M{
		"name":        role.Name,
		"description": role.Description,
		"permissions": role.Permissions,
		"systemRole":  role.SystemRole,
		"updatedAt":   role.UpdatedAt,
	}
	if !role.CreatedAt.IsZero() {
		update["createdAt"] = role.CreatedAt
	}
	if role.DeletedAt != nil {
		update["deletedAt"] = role.DeletedAt
	}
	return update
}
