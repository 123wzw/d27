package server

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/google/uuid"
	"genoseq/common/models"
	"genoseq/ingest-service/pkg/db"
	"genoseq/ingest-service/pkg/queue"
	"genoseq/ingest-service/pkg/storage"
	pb "genoseq/proto"
)

type IngestServer struct {
	pb.UnimplementedIngestServiceServer
	storageClient *storage.CephClient
	dbClient      *db.MongoClient
	queueClient   *queue.RabbitMQClient
	chunks        map[string][][]byte
	chunksMutex   sync.Mutex
}

func NewIngestServer(storageClient *storage.CephClient, dbClient *db.MongoClient, queueClient *queue.RabbitMQClient) *IngestServer {
	return &IngestServer{
		storageClient: storageClient,
		dbClient:      dbClient,
		queueClient:   queueClient,
		chunks:        make(map[string][][]byte),
	}
}

func (s *IngestServer) UploadFastq(stream pb.IngestService_UploadFastqServer) error {
	var taskID string
	var filename string
	var totalChunks int64
	receivedChunks := make(map[int64][]byte)

	for {
		req, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to receive chunk: %w", err)
		}

		taskID = req.TaskId
		filename = req.Filename
		totalChunks = req.TotalChunks
		receivedChunks[req.ChunkNumber] = req.ChunkData

		if len(receivedChunks)%10 == 0 {
			fmt.Printf("Received %d/%d chunks for task %s\n", len(receivedChunks), totalChunks, taskID)
		}
	}

	if int64(len(receivedChunks)) != totalChunks {
		return stream.SendAndClose(&pb.UploadFastqResponse{
			Success: false,
			Message: fmt.Sprintf("Missing chunks: received %d, expected %d", len(receivedChunks), totalChunks),
		})
	}

	ctx := context.Background()
	for i := int64(0); i < totalChunks; i++ {
		if err := s.storageClient.UploadChunk(ctx, taskID, filename, i, receivedChunks[i]); err != nil {
			return stream.SendAndClose(&pb.UploadFastqResponse{
				Success: false,
				Message: fmt.Sprintf("Failed to upload chunk %d: %v", i, err),
			})
		}
	}

	filePath, err := s.storageClient.MergeChunks(ctx, taskID, filename, totalChunks)
	if err != nil {
		return stream.SendAndClose(&pb.UploadFastqResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to merge chunks: %v", err),
		})
	}

	return stream.SendAndClose(&pb.UploadFastqResponse{
		Success:  true,
		Message:  "File uploaded successfully",
		FilePath: filePath,
	})
}

func (s *IngestServer) CreateAnalysisTask(ctx context.Context, req *pb.CreateAnalysisTaskRequest) (*pb.CreateAnalysisTaskResponse, error) {
	taskID := uuid.New().String()

	task := &models.Task{
		ID:              taskID,
		SampleName:      req.SampleName,
		Status:          models.StatusQueued,
		ProgressPercent: 0,
		CurrentStep:     "Queued for analysis",
		FastqFilePath:   req.FastqFilePath,
		ReferenceGenome: req.ReferenceGenome,
	}

	if err := s.dbClient.CreateTask(ctx, task); err != nil {
		return &pb.CreateAnalysisTaskResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to create task: %v", err),
		}, nil
	}

	msg := models.AnalysisMessage{
		TaskID:          taskID,
		FastqFilePath:   req.FastqFilePath,
		ReferenceGenome: req.ReferenceGenome,
		SampleName:      req.SampleName,
	}

	if err := s.queueClient.PublishAnalysisTask(ctx, msg); err != nil {
		return &pb.CreateAnalysisTaskResponse{
			Success: false,
			Message: fmt.Sprintf("Failed to queue task: %v", err),
		}, nil
	}

	return &pb.CreateAnalysisTaskResponse{
		Success: true,
		TaskId:  taskID,
		Message: "Analysis task created and queued successfully",
	}, nil
}
