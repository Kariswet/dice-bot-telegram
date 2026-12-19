package config

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoManager struct {
	client *mongo.Client
	name   string
}

var (
	mongoInstance *MongoManager
	mongoOnce     sync.Once
	mongoInitErr  error
)

func GetMongoInstance() (*MongoManager, error) {
	mongoOnce.Do(func() {
		uri := strings.TrimSpace(os.Getenv("MONGODB_SRV"))
		databaseName := strings.TrimSpace(os.Getenv("MONGODB_NAME"))
		if uri == "" || databaseName == "" {
			mongoInitErr = fmt.Errorf("MongoDB URI and database name are required")
			return
		}
		manager := &MongoManager{name: databaseName}
		mongoInitErr = manager.initMongoConnection(uri)
		if mongoInitErr == nil {
			mongoInstance = manager
		}
	})
	if mongoInitErr != nil {
		return nil, mongoInitErr
	}
	databaseName := strings.TrimSpace(os.Getenv("MONGODB_NAME"))
	if mongoInstance.name != databaseName {
		return nil, fmt.Errorf("MongoDB was already initialized with a different database name")
	}
	return mongoInstance, nil
}

func (m *MongoManager) initMongoConnection(uri string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return fmt.Errorf("MongoDB connection failed: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return fmt.Errorf("MongoDB ping failed: %w", err)
	}
	m.client = client
	return nil
}

func (m *MongoManager) GetCollection(collectionName string) *mongo.Collection {
	return m.client.Database(m.name).Collection(collectionName)
}

func (m *MongoManager) Close() error {
	if m.client == nil {
		return nil
	}
	return m.client.Disconnect(context.Background())
}
