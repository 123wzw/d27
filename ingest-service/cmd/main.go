package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"genoseq/ingest-service/internal/server"
	"genoseq/ingest-service/pkg/db"
	"genoseq/ingest-service/pkg/queue"
	"genoseq/ingest-service/pkg/storage"
	pb "genoseq/proto"
)

func main() {
	cephEndpoint := getEnv("CEPH_ENDPOINT", "http://localhost:7480")
	cephAccessKey := getEnv("CEPH_ACCESS_KEY", "access_key")
	cephSecretKey := getEnv("CEPH_SECRET_KEY", "secret_key")
	cephBucket := getEnv("CEPH_BUCKET", "sequencing-data")

	mongoURI := getEnv("MONGO_URI", "mongodb://localhost:27017")
	mongoDB := getEnv("MONGO_DB", "genoseq")

	rabbitmqURL := getEnv("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/")
	rabbitmqQueue := getEnv("RABBITMQ_QUEUE", "analysis_tasks")

	grpcPort := getEnv("GRPC_PORT", "50051")

	storageClient, err := storage.NewCephClient(cephEndpoint, cephAccessKey, cephSecretKey, cephBucket)
	if err != nil {
		log.Fatalf("Failed to create Ceph client: %v", err)
	}
	log.Println("Connected to Ceph storage successfully")

	dbClient, err := db.NewMongoClient(mongoURI, mongoDB)
	if err != nil {
		log.Fatalf("Failed to create MongoDB client: %v", err)
	}
	log.Println("Connected to MongoDB successfully")

	queueClient, err := queue.NewRabbitMQClient(rabbitmqURL, rabbitmqQueue)
	if err != nil {
		log.Fatalf("Failed to create RabbitMQ client: %v", err)
	}
	log.Println("Connected to RabbitMQ successfully")

	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer()
	ingestServer := server.NewIngestServer(storageClient, dbClient, queueClient)
	pb.RegisterIngestServiceServer(s, ingestServer)

	reflection.Register(s)

	go func() {
		log.Printf("Ingest Service gRPC server listening on port %s", grpcPort)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down gRPC server...")
	s.GracefulStop()

	log.Println("Closing database connections...")
	dbClient.Close(context.Background())
	queueClient.Close()

	log.Println("Server exited properly")
}

func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}
