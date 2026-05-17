package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/rabbitmq/amqp091-go"
	"genoseq/analysis-service/pkg/analyzer"
	"genoseq/common/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const (
	maxConcurrentTasks = 2
	maxRetries         = 3
)

type TaskWorker struct {
	channel        *amqp091.Channel
	queue          string
	dbClient       *mongo.Database
	analyzer       *analyzer.BioinformaticsAnalyzer
	workerCount    int
	semaphore      chan struct{}
	activeTasks    map[string]struct{}
	taskMutex      sync.RWMutex
}

func NewTaskWorker(channel *amqp091.Channel, queue string, dbClient *mongo.Database, workerCount int) *TaskWorker {
	if workerCount > maxConcurrentTasks {
		workerCount = maxConcurrentTasks
		log.Printf("Limiting worker count to %d to prevent memory issues", maxConcurrentTasks)
	}

	return &TaskWorker{
		channel:     channel,
		queue:       queue,
		dbClient:    dbClient,
		analyzer:    analyzer.NewBioinformaticsAnalyzer("/tmp/genoseq-work"),
		workerCount: workerCount,
		semaphore:   make(chan struct{}, maxConcurrentTasks),
		activeTasks: make(map[string]struct{}),
	}
}

func (w *TaskWorker) Start() error {
	err := w.channel.Qos(
		1,
		0,
		false,
	)
	if err != nil {
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	for i := 0; i < w.workerCount; i++ {
		go w.startWorker(i)
	}

	go w.monitorMemoryUsage()

	log.Printf("Started %d task workers", w.workerCount)
	return nil
}

func (w *TaskWorker) monitorMemoryUsage() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)

		allocMB := m.Alloc / 1024 / 1024
		sysMB := m.Sys / 1024 / 1024

		log.Printf("Memory Usage: Alloc=%dMB, Sys=%dMB, Goroutines=%d",
			allocMB, sysMB, runtime.NumGoroutine())

		if allocMB > 6000 {
			log.Printf("WARNING: High memory usage detected, forcing GC")
			debug.FreeOSMemory()
		}
	}
}

func (w *TaskWorker) acquireTask(taskID string) bool {
	w.taskMutex.Lock()
	defer w.taskMutex.Unlock()

	if _, exists := w.activeTasks[taskID]; exists {
		log.Printf("Task %s is already being processed, skipping", taskID)
		return false
	}

	w.activeTasks[taskID] = struct{}{}
	return true
}

func (w *TaskWorker) releaseTask(taskID string) {
	w.taskMutex.Lock()
	defer w.taskMutex.Unlock()
	delete(w.activeTasks, taskID)
}

func (w *TaskWorker) startWorker(workerID int) {
	msgs, err := w.channel.Consume(
		w.queue,
		fmt.Sprintf("worker-%d", workerID),
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		log.Printf("Worker %d failed to start consuming: %v", workerID, err)
		return
	}

	log.Printf("Worker %d started and waiting for tasks", workerID)

	for msg := range msgs {
		var taskMsg models.AnalysisMessage
		if err := json.Unmarshal(msg.Body, &taskMsg); err != nil {
			log.Printf("Worker %d failed to unmarshal task: %v", workerID, err)
			msg.Nack(false, false)
			continue
		}

		if !w.acquireTask(taskMsg.TaskID) {
			msg.Nack(false, false)
			continue
		}

		w.semaphore <- struct{}{}

		go func(id int, task models.AnalysisMessage, delivery amqp091.Delivery) {
			defer func() {
				<-w.semaphore
				w.releaseTask(task.TaskID)

				if r := recover(); r != nil {
					log.Printf("Worker %d: Panic recovered while processing task %s: %v",
						id, task.TaskID, r)
					log.Printf("Stack trace: %s", string(debug.Stack()))
					w.markTaskFailed(task.TaskID, fmt.Sprintf("panic: %v", r))
					delivery.Nack(false, false)
				}
			}()

			log.Printf("Worker %d received task: %s", id, task.TaskID)

			if err := w.processTaskWithRetry(id, task); err != nil {
				log.Printf("Worker %d failed to process task %s after retries: %v",
					id, task.TaskID, err)
				delivery.Nack(false, false)
			} else {
				delivery.Ack(false)
			}

			runtime.GC()
		}(workerID, taskMsg, msg)
	}
}

func (w *TaskWorker) processTaskWithRetry(workerID int, taskMsg models.AnalysisMessage) error {
	var lastErr error

	for retry := 0; retry < maxRetries; retry++ {
		if retry > 0 {
			log.Printf("Worker %d: Retrying task %s (attempt %d/%d)",
				workerID, taskMsg.TaskID, retry+1, maxRetries)
			time.Sleep(time.Duration(retry) * 5 * time.Second)
		}

		if err := w.processTask(workerID, taskMsg); err != nil {
			lastErr = err
			log.Printf("Worker %d: Task %s failed (attempt %d): %v",
				workerID, taskMsg.TaskID, retry+1, err)
			continue
		}

		return nil
	}

	return lastErr
}

func (w *TaskWorker) processTask(workerID int, taskMsg models.AnalysisMessage) error {
	ctx := context.Background()
	tasksColl := w.dbClient.Collection("tasks")

	_, err := tasksColl.UpdateOne(ctx, bson.M{"_id": taskMsg.TaskID}, bson.M{
		"$set": bson.M{
			"status":           models.StatusAligning,
			"progress_percent": 0,
			"current_step":     "Aligning reads to reference genome",
			"updated_at":       time.Now(),
		},
	})
	if err != nil {
		log.Printf("Failed to update task status to aligning: %v", err)
		w.markTaskFailed(taskMsg.TaskID, err.Error())
		return err
	}

	bamPath, err := w.analyzer.MockRunAlignment(taskMsg.TaskID, func(progress int) {
		adjustedProgress := progress / 2
		tasksColl.UpdateOne(ctx, bson.M{"_id": taskMsg.TaskID}, bson.M{
			"$set": bson.M{
				"progress_percent": adjustedProgress,
				"updated_at":       time.Now(),
			},
		})
	})
	if err != nil {
		log.Printf("Alignment failed for task %s: %v", taskMsg.TaskID, err)
		w.markTaskFailed(taskMsg.TaskID, err.Error())
		return err
	}
	log.Printf("Worker %d completed alignment for task %s", workerID, taskMsg.TaskID)

	runtime.GC()

	_, err = tasksColl.UpdateOne(ctx, bson.M{"_id": taskMsg.TaskID}, bson.M{
		"$set": bson.M{
			"status":           models.StatusVariantCalling,
			"progress_percent": 50,
			"current_step":     "Detecting variants with GATK",
			"updated_at":       time.Now(),
		},
	})
	if err != nil {
		log.Printf("Failed to update task status to variant calling: %v", err)
		w.markTaskFailed(taskMsg.TaskID, err.Error())
		return err
	}

	vcfPath, snpCount, indelCount, err := w.analyzer.MockRunVariantCalling(taskMsg.TaskID, func(progress int) {
		adjustedProgress := 50 + progress/2
		tasksColl.UpdateOne(ctx, bson.M{"_id": taskMsg.TaskID}, bson.M{
			"$set": bson.M{
				"progress_percent": adjustedProgress,
				"updated_at":       time.Now(),
			},
		})
	})
	if err != nil {
		log.Printf("Variant calling failed for task %s: %v", taskMsg.TaskID, err)
		w.markTaskFailed(taskMsg.TaskID, err.Error())
		return err
	}
	log.Printf("Worker %d completed variant calling for task %s", workerID, taskMsg.TaskID)

	runtime.GC()

	_, err = tasksColl.UpdateOne(ctx, bson.M{"_id": taskMsg.TaskID}, bson.M{
		"$set": bson.M{
			"status":           "QUALITY_FILTERING",
			"progress_percent": 90,
			"current_step":     "Filtering low quality variants with GATK VariantFiltration",
			"updated_at":       time.Now(),
		},
	})
	if err != nil {
		log.Printf("Failed to update task status to quality filtering: %v", err)
	}

	filteredVcfPath, err := w.analyzer.MockRunVariantFiltration(taskMsg.TaskID)
	if err != nil {
		log.Printf("Quality filtering failed for task %s: %v", taskMsg.TaskID, err)
	}
	log.Printf("Worker %d completed quality filtering for task %s", workerID, taskMsg.TaskID)

	runtime.GC()

	qualityStats := w.analyzer.MockCalculateQualityStats()

	now := time.Now()
	_, err = tasksColl.UpdateOne(ctx, bson.M{"_id": taskMsg.TaskID}, bson.M{
		"$set": bson.M{
			"status":                models.StatusCompleted,
			"progress_percent":      100,
			"current_step":          "Analysis completed",
			"vcf_file_path":         vcfPath,
			"filtered_vcf_file_path": filteredVcfPath,
			"snp_count":             snpCount,
			"indel_count":           indelCount,
			"quality_stats": bson.M{
				"total_variants":      qualityStats.TotalVariants,
				"passed_variants":     qualityStats.PassedVariants,
				"low_quality_variants": qualityStats.LowQualityVariants,
				"low_qd_count":        qualityStats.LowQDCount,
				"high_fs_count":       qualityStats.HighFSCount,
				"low_qual_count":      qualityStats.LowQualCount,
				"passed_snps":         qualityStats.PassedSNPs,
				"passed_indels":       qualityStats.PassedIndels,
				"low_quality_snps":    qualityStats.LowQualitySNPs,
				"low_quality_indels":  qualityStats.LowQualityIndels,
			},
			"updated_at":  now,
			"completed_at": now,
		},
	})
	if err != nil {
		log.Printf("Failed to mark task as completed: %v", err)
		return err
	}

	go w.analyzer.CleanupTempFiles(taskMsg.TaskID)

	log.Printf("Worker %d successfully completed task %s - SNPs: %d, Indels: %d",
		workerID, taskMsg.TaskID, snpCount, indelCount)

	return nil
}

func (w *TaskWorker) markTaskFailed(taskID, errorMessage string) {
	ctx := context.Background()
	tasksColl := w.dbClient.Collection("tasks")

	_, err := tasksColl.UpdateOne(ctx, bson.M{"_id": taskID}, bson.M{
		"$set": bson.M{
			"status":           models.StatusFailed,
			"current_step":     "Failed",
			"error_message":    errorMessage,
			"updated_at":       time.Now(),
		},
	})
	if err != nil {
		log.Printf("Failed to mark task as failed: %v", err)
	}

	go w.analyzer.CleanupTempFiles(taskID)
}
