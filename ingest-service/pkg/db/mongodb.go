package db

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"genoseq/common/models"
)

type MongoClient struct {
	client     *mongo.Client
	database   *mongo.Database
	tasksColl  *mongo.Collection
}

func NewMongoClient(uri, dbName string) (*MongoClient, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	db := client.Database(dbName)
	tasksColl := db.Collection("tasks")

	return &MongoClient{
		client:    client,
		database:  db,
		tasksColl: tasksColl,
	}, nil
}

func (m *MongoClient) CreateTask(ctx context.Context, task *models.Task) error {
	now := time.Now()
	task.CreatedAt = now
	task.UpdatedAt = now

	result, err := m.tasksColl.InsertOne(ctx, task)
	if err != nil {
		return fmt.Errorf("failed to create task: %w", err)
	}

	if oid, ok := result.InsertedID.(primitive.ObjectID); ok {
		task.ID = oid.Hex()
	}
	return nil
}

func (m *MongoClient) UpdateTaskStatus(ctx context.Context, taskID string, status models.TaskStatus, progress int, currentStep string) error {
	filter := bson.M{"_id": taskID}
	update := bson.M{
		"$set": bson.M{
			"status":           status,
			"progress_percent": progress,
			"current_step":     currentStep,
			"updated_at":       time.Now(),
		},
	}

	_, err := m.tasksColl.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("failed to update task status: %w", err)
	}
	return nil
}

func (m *MongoClient) GetTask(ctx context.Context, taskID string) (*models.Task, error) {
	var task models.Task
	filter := bson.M{"_id": taskID}

	err := m.tasksColl.FindOne(ctx, filter).Decode(&task)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("task not found")
		}
		return nil, fmt.Errorf("failed to get task: %w", err)
	}
	return &task, nil
}

func (m *MongoClient) ListTasks(ctx context.Context, page, pageSize int, filterStatus string) ([]models.Task, int64, error) {
	skip := (page - 1) * pageSize

	filter := bson.M{}
	if filterStatus != "" {
		filter["status"] = filterStatus
	}

	opts := options.Find().
		SetSort(bson.M{"created_at": -1}).
		SetSkip(int64(skip)).
		SetLimit(int64(pageSize))

	cursor, err := m.tasksColl.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list tasks: %w", err)
	}
	defer cursor.Close(ctx)

	var tasks []models.Task
	if err := cursor.All(ctx, &tasks); err != nil {
		return nil, 0, fmt.Errorf("failed to decode tasks: %w", err)
	}

	total, err := m.tasksColl.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count tasks: %w", err)
	}

	return tasks, total, nil
}

func (m *MongoClient) Close(ctx context.Context) error {
	return m.client.Disconnect(ctx)
}
