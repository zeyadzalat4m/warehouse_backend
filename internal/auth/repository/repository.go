package repository

import (
	"context"
	"time"

	"github.com/manufacturing-erp/backend/internal/auth/model"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Repository interface {
	StoreRefreshToken(context.Context, model.RefreshToken) error
	FindRefreshToken(context.Context, string) (*model.RefreshToken, error)
	ConsumeRefreshToken(context.Context, string) (*model.RefreshToken, error)
	RevokeRefreshToken(context.Context, string) error
	RevokeUserTokens(context.Context, primitive.ObjectID) error
}

type MongoRepository struct {
	refreshTokens *mongo.Collection
}

func NewMongoRepository(db *mongo.Database) *MongoRepository {
	return &MongoRepository{refreshTokens: db.Collection("refresh_tokens")}
}

func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.refreshTokens.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "tokenHash", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "userId", Value: 1}}},
		{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
	})
	return err
}

func (r *MongoRepository) StoreRefreshToken(ctx context.Context, token model.RefreshToken) error {
	_, err := r.refreshTokens.InsertOne(ctx, token)
	return err
}

func (r *MongoRepository) FindRefreshToken(ctx context.Context, tokenHash string) (*model.RefreshToken, error) {
	var token model.RefreshToken
	err := r.refreshTokens.FindOne(ctx, bson.M{"tokenHash": tokenHash, "revokedAt": bson.M{"$exists": false}, "expiresAt": bson.M{"$gt": time.Now().UTC()}}).Decode(&token)
	if err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *MongoRepository) ConsumeRefreshToken(ctx context.Context, tokenHash string) (*model.RefreshToken, error) {
	var token model.RefreshToken
	err := r.refreshTokens.FindOneAndUpdate(ctx, bson.M{
		"tokenHash": tokenHash,
		"revokedAt": bson.M{"$exists": false},
		"expiresAt": bson.M{"$gt": time.Now().UTC()},
	}, bson.M{"$set": bson.M{"revokedAt": time.Now().UTC()}}, options.FindOneAndUpdate().SetReturnDocument(options.Before)).Decode(&token)
	if err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *MongoRepository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	now := time.Now().UTC()
	_, err := r.refreshTokens.UpdateOne(ctx, bson.M{"tokenHash": tokenHash}, bson.M{"$set": bson.M{"revokedAt": now}})
	return err
}

func (r *MongoRepository) RevokeUserTokens(ctx context.Context, userID primitive.ObjectID) error {
	now := time.Now().UTC()
	_, err := r.refreshTokens.UpdateMany(ctx, bson.M{"userId": userID, "revokedAt": bson.M{"$exists": false}}, bson.M{"$set": bson.M{"revokedAt": now}})
	return err
}
