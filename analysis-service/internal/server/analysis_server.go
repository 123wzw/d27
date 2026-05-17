package server

import (
	"context"
	"fmt"
	"math"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	pb "genoseq/proto"
)

type AnalysisServer struct {
	pb.UnimplementedAnalysisServiceServer
	dbClient *mongo.Database
}

func NewAnalysisServer(dbClient *mongo.Database) *AnalysisServer {
	return &AnalysisServer{
		dbClient: dbClient,
	}
}

func (s *AnalysisServer) GetTaskStatus(ctx context.Context, req *pb.GetTaskStatusRequest) (*pb.GetTaskStatusResponse, error) {
	var task struct {
		TaskID         string    `bson:"_id"`
		Status         string    `bson:"status"`
		ProgressPercent int      `bson:"progress_percent"`
		CurrentStep    string    `bson:"current_step"`
		ErrorMessage   string    `bson:"error_message,omitempty"`
		CreatedAt      int64     `bson:"created_at"`
		UpdatedAt      int64     `bson:"updated_at"`
	}

	filter := bson.M{"_id": req.TaskId}
	err := s.dbClient.Collection("tasks").FindOne(ctx, filter).Decode(&task)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("task not found: %s", req.TaskId)
		}
		return nil, fmt.Errorf("failed to get task: %w", err)
	}

	status, err := convertToProtoStatus(task.Status)
	if err != nil {
		return nil, err
	}

	return &pb.GetTaskStatusResponse{
		TaskId:         task.TaskID,
		Status:         status,
		ProgressPercent: int32(task.ProgressPercent),
		CurrentStep:    task.CurrentStep,
		ErrorMessage:   task.ErrorMessage,
		CreatedAt:      task.CreatedAt,
		UpdatedAt:      task.UpdatedAt,
	}, nil
}

func (s *AnalysisServer) GetTaskResult(ctx context.Context, req *pb.GetTaskResultRequest) (*pb.GetTaskResultResponse, error) {
	var task struct {
		TaskID         string    `bson:"_id"`
		SampleName     string    `bson:"sample_name"`
		Status         string    `bson:"status"`
		SnpCount       int       `bson:"snp_count,omitempty"`
		IndelCount     int       `bson:"indel_count,omitempty"`
		VcfFilePath    string    `bson:"vcf_file_path,omitempty"`
		CompletedAt    int64     `bson:"completed_at,omitempty"`
	}

	filter := bson.M{"_id": req.TaskId}
	err := s.dbClient.Collection("tasks").FindOne(ctx, filter).Decode(&task)
	if err != nil {
		if err == mongo.ErrNoDocuments {
			return nil, fmt.Errorf("task not found: %s", req.TaskId)
		}
		return nil, fmt.Errorf("failed to get task: %w", err)
	}

	status, err := convertToProtoStatus(task.Status)
	if err != nil {
		return nil, err
	}

	return &pb.GetTaskResultResponse{
		TaskId:      task.TaskID,
		SampleName:  task.SampleName,
		Status:      status,
		SnpCount:    int32(task.SnpCount),
		IndelCount:  int32(task.IndelCount),
		VcfFilePath: task.VcfFilePath,
		CompletedAt: task.CompletedAt,
	}, nil
}

func (s *AnalysisServer) ListTasks(ctx context.Context, req *pb.ListTasksRequest) (*pb.ListTasksResponse, error) {
	page := int(req.Page)
	if page < 1 {
		page = 1
	}
	pageSize := int(req.PageSize)
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	skip := (page - 1) * pageSize

	filter := bson.M{}
	if req.FilterStatus != pb.TaskStatus_STATUS_UNSPECIFIED {
		statusStr := convertFromProtoStatus(req.FilterStatus)
		filter["status"] = statusStr
	}

	opts := options.Find().
		SetSort(bson.M{"created_at": -1}).
		SetSkip(int64(skip)).
		SetLimit(int64(pageSize))

	cursor, err := s.dbClient.Collection("tasks").Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list tasks: %w", err)
	}
	defer cursor.Close(ctx)

	var tasks []*pb.TaskSummary
	for cursor.Next(ctx) {
		var task struct {
			TaskID          string `bson:"_id"`
			SampleName      string `bson:"sample_name"`
			Status          string `bson:"status"`
			ProgressPercent int    `bson:"progress_percent"`
			CurrentStep     string `bson:"current_step"`
			CreatedAt       int64  `bson:"created_at"`
		}
		if err := cursor.Decode(&task); err != nil {
			continue
		}

		status, _ := convertToProtoStatus(task.Status)
		tasks = append(tasks, &pb.TaskSummary{
			TaskId:          task.TaskID,
			SampleName:      task.SampleName,
			Status:          status,
			ProgressPercent: int32(task.ProgressPercent),
			CurrentStep:     task.CurrentStep,
			CreatedAt:       task.CreatedAt,
		})
	}

	totalCount, err := s.dbClient.Collection("tasks").CountDocuments(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to count tasks: %w", err)
	}

	totalPages := int32(math.Ceil(float64(totalCount) / float64(pageSize)))

	return &pb.ListTasksResponse{
		Tasks:      tasks,
		TotalCount: int32(totalCount),
		TotalPages: totalPages,
	}, nil
}

func convertToProtoStatus(status string) (pb.TaskStatus, error) {
	switch status {
	case "PENDING":
		return pb.TaskStatus_PENDING, nil
	case "UPLOADING":
		return pb.TaskStatus_UPLOADING, nil
	case "QUEUED":
		return pb.TaskStatus_QUEUED, nil
	case "ALIGNING":
		return pb.TaskStatus_ALIGNING, nil
	case "VARIANT_CALLING":
		return pb.TaskStatus_VARIANT_CALLING, nil
	case "COMPLETED":
		return pb.TaskStatus_COMPLETED, nil
	case "FAILED":
		return pb.TaskStatus_FAILED, nil
	default:
		return pb.TaskStatus_STATUS_UNSPECIFIED, fmt.Errorf("unknown status: %s", status)
	}
}

func convertFromProtoStatus(status pb.TaskStatus) string {
	switch status {
	case pb.TaskStatus_PENDING:
		return "PENDING"
	case pb.TaskStatus_UPLOADING:
		return "UPLOADING"
	case pb.TaskStatus_QUEUED:
		return "QUEUED"
	case pb.TaskStatus_ALIGNING:
		return "ALIGNING"
	case pb.TaskStatus_VARIANT_CALLING:
		return "VARIANT_CALLING"
	case pb.TaskStatus_COMPLETED:
		return "COMPLETED"
	case pb.TaskStatus_FAILED:
		return "FAILED"
	default:
		return ""
	}
}
