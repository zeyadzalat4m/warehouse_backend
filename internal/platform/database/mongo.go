package database

import (
	"context"
	"fmt"
	"time"

	"github.com/manufacturing-erp/backend/pkg/configs"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

func Connect(ctx context.Context, cfg configs.Config) (*mongo.Client, *mongo.Database, error) {
	client, err := mongo.Connect(ctx, options.Client().
		ApplyURI(cfg.MongoURI).
		SetMaxPoolSize(100).
		SetMinPoolSize(5).
		SetServerSelectionTimeout(10*time.Second))
	if err != nil {
		return nil, nil, err
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		_ = client.Disconnect(ctx)
		return nil, nil, err
	}
	var hello bson.M
	if err := client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		_ = client.Disconnect(ctx)
		return nil, nil, fmt.Errorf("check MongoDB transaction support: %w", err)
	}
	_, replicaSet := hello["setName"].(string)
	shardedCluster, _ := hello["msg"].(string)
	if (!replicaSet && shardedCluster != "isdbgrid") || hello["logicalSessionTimeoutMinutes"] == nil {
		_ = client.Disconnect(ctx)
		return nil, nil, fmt.Errorf("MongoDB transactions require a replica set or sharded cluster with logical sessions enabled")
	}
	return client, client.Database(cfg.MongoDatabase), nil
}
