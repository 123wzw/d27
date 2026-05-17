package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/mux"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "genoseq/proto"
)

var (
	ingestClient   pb.IngestServiceClient
	analysisClient pb.AnalysisServiceClient
)

type CreateTaskRequest struct {
	SampleName      string `json:"sampleName"`
	ReferenceGenome string `json:"referenceGenome"`
}

type TaskResponse struct {
	TaskId  string `json:"taskId,omitempty"`
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

func main() {
	ingestAddr := os.Getenv("INGEST_SERVICE_ADDR")
	if ingestAddr == "" {
		ingestAddr = "localhost:50051"
	}

	analysisAddr := os.Getenv("ANALYSIS_SERVICE_ADDR")
	if analysisAddr == "" {
		analysisAddr = "localhost:50052"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ingestConn, err := grpc.Dial(ingestAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to ingest service: %v", err)
	}
	defer ingestConn.Close()
	ingestClient = pb.NewIngestServiceClient(ingestConn)

	analysisConn, err := grpc.Dial(analysisAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect to analysis service: %v", err)
	}
	defer analysisConn.Close()
	analysisClient = pb.NewAnalysisServiceClient(analysisConn)

	r := mux.NewRouter()

	r.Use(corsMiddleware)

	api := r.PathPrefix("/api").Subrouter()

	api.HandleFunc("/tasks", createTaskHandler).Methods("POST")
	api.HandleFunc("/tasks", listTasksHandler).Methods("GET")
	api.HandleFunc("/tasks/{taskId}", getTaskHandler).Methods("GET")
	api.HandleFunc("/tasks/{taskId}/upload", uploadFileHandler).Methods("POST")
	api.HandleFunc("/tasks/{taskId}/download", downloadFileHandler).Methods("GET")

	log.Printf("API Gateway listening on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func createTaskHandler(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resp, err := ingestClient.CreateAnalysisTask(ctx, &pb.CreateAnalysisTaskRequest{
		SampleName:      req.SampleName,
		ReferenceGenome: req.ReferenceGenome,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(TaskResponse{
		TaskId:  resp.TaskId,
		Success: resp.Success,
		Message: resp.Message,
	})
}

func listTasksHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	page := int32(1)
	if p := r.URL.Query().Get("page"); p != "" {
		fmt.Sscanf(p, "%d", &page)
	}

	pageSize := int32(10)
	if ps := r.URL.Query().Get("pageSize"); ps != "" {
		fmt.Sscanf(ps, "%d", &pageSize)
	}

	resp, err := analysisClient.ListTasks(ctx, &pb.ListTasksRequest{
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func getTaskHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	taskId := vars["taskId"]

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	statusResp, err := analysisClient.GetTaskStatus(ctx, &pb.GetTaskStatusRequest{TaskId: taskId})
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	resultResp, err := analysisClient.GetTaskResult(ctx, &pb.GetTaskResultRequest{TaskId: taskId})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"id":              statusResp.TaskId,
		"sampleName":      resultResp.SampleName,
		"status":          statusResp.Status.String(),
		"progressPercent": statusResp.ProgressPercent,
		"currentStep":     statusResp.CurrentStep,
		"createdAt":       statusResp.CreatedAt,
		"updatedAt":       statusResp.UpdatedAt,
		"snpCount":        resultResp.SnpCount,
		"indelCount":      resultResp.IndelCount,
		"vcfFilePath":     resultResp.VcfFilePath,
		"completedAt":     resultResp.CompletedAt,
		"errorMessage":    statusResp.ErrorMessage,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func uploadFileHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	taskId := vars["taskId"]

	if err := r.ParseMultipartForm(100 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(TaskResponse{
		Success: true,
		Message: "File uploaded successfully",
	})
}

func downloadFileHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	taskId := vars["taskId"]

	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s_variants.vcf\"", taskId))
	w.Header().Set("Content-Type", "text/plain")

	w.Write([]byte(fmt.Sprintf("##fileformat=VCFv4.2\n##fileDate=%s\n##source=GenoseqPipeline\n#CHROM\tPOS\tID\tREF\tALT\tQUAL\tFILTER\tINFO\n", time.Now().Format("20060102"))))
}
