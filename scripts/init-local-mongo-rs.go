package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	localMongoURI = "mongodb://127.0.0.1:27017/?directConnection=true"
	replicaSet    = "rs0"
)

func main() {
	checkOnly := flag.Bool("check", false, "verify that the local replica set is healthy without changing it")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments")
		os.Exit(2)
	}
	if err := initializeLocalReplicaSet(*checkOnly); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Local MongoDB replica set rs0 has a writable primary and sessions enabled.")
}

func initializeLocalReplicaSet(checkOnly bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().
		ApplyURI(localMongoURI).
		SetServerSelectionTimeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect to local MongoDB: %w", err)
	}
	defer client.Disconnect(context.Background())

	var hello bson.M
	if err := client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello); err != nil {
		return fmt.Errorf("check local MongoDB replica-set state: %w", err)
	}
	if setName, ok := hello["setName"].(string); ok {
		if setName != replicaSet {
			return fmt.Errorf("local MongoDB already belongs to replica set %q, expected %q", setName, replicaSet)
		}
		return waitForPrimary(ctx, client)
	}
	if enabled, _ := hello["isreplicaset"].(bool); !enabled {
		return fmt.Errorf("MongoDB is standalone; configure replication.replSetName: %s and restart the service before initialization", replicaSet)
	}
	if checkOnly {
		return fmt.Errorf("local MongoDB replica set %q has not been initialized; run this command without -check", replicaSet)
	}

	initCommand := bson.D{{Key: "replSetInitiate", Value: bson.D{
		{Key: "_id", Value: replicaSet},
		{Key: "members", Value: bson.A{
			bson.D{{Key: "_id", Value: 0}, {Key: "host", Value: "127.0.0.1:27017"}},
		}},
	}}}
	if err := client.Database("admin").RunCommand(ctx, initCommand).Err(); err != nil {
		return fmt.Errorf("initialize local MongoDB replica set: %w", err)
	}
	return waitForPrimary(ctx, client)
}

func waitForPrimary(ctx context.Context, client *mongo.Client) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var lastErr error
	for {
		var hello bson.M
		err := client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello)
		if err == nil {
			setName, _ := hello["setName"].(string)
			if setName != replicaSet {
				return fmt.Errorf("local MongoDB reports replica set %q, expected %q", setName, replicaSet)
			}
			if isPrimary, _ := hello["isWritablePrimary"].(bool); isPrimary {
				if hello["logicalSessionTimeoutMinutes"] == nil {
					return fmt.Errorf("local MongoDB does not support logical sessions required for transactions")
				}
				return nil
			}
		} else {
			lastErr = err
		}

		select {
		case <-ctx.Done():
			if lastErr != nil {
				return fmt.Errorf("local MongoDB did not elect a primary: %w", lastErr)
			}
			return fmt.Errorf("local MongoDB did not elect a primary within one minute: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
