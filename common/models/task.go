package models

import (
	"time"
)

type TaskStatus string

const (
	StatusPending        TaskStatus = "PENDING"
	StatusUploading    TaskStatus = "UPLOADING"
	StatusQueued       TaskStatus = "QUEUED"
	StatusAligning      TaskStatus = "ALIGNING"
	StatusVariantCalling TaskStatus = "VARIANT_CALLING"
	StatusCompleted     TaskStatus = "COMPLETED"
	StatusFailed        TaskStatus = "FAILED"
)

type Task struct {
	ID                    string                `bson:"_id,omitempty" json:"id"`
	SampleName            string                `bson:"sample_name" json:"sample_name"`
	Status                TaskStatus            `bson:"status" json:"status"`
	ProgressPercent       int                   `bson:"progress_percent" json:"progress_percent"`
	CurrentStep           string                `bson:"current_step" json:"current_step"`
	FastqFilePath         string                `bson:"fastq_file_path" json:"fastq_file_path"`
	ReferenceGenome       string                `bson:"reference_genome" json:"reference_genome"`
	VcfFilePath           string                `bson:"vcf_file_path,omitempty" json:"vcf_file_path,omitempty"`
	FilteredVcfFilePath   string                `bson:"filtered_vcf_file_path,omitempty" json:"filtered_vcf_file_path,omitempty"`
	SnpCount              int                   `bson:"snp_count,omitempty" json:"snp_count,omitempty"`
	IndelCount            int                   `bson:"indel_count,omitempty" json:"indel_count,omitempty"`
	QualityStats          *VariantQualityStats   `bson:"quality_stats,omitempty" json:"quality_stats,omitempty"`
	ErrorMessage          string                `bson:"error_message,omitempty" json:"error_message,omitempty"`
	CreatedAt             time.Time             `bson:"created_at" json:"created_at"`
	UpdatedAt             time.Time             `bson:"updated_at" json:"updated_at"`
	CompletedAt           *time.Time            `bson:"completed_at,omitempty" json:"completed_at,omitempty"`
}

type VariantQualityStats struct {
	TotalVariants      int `bson:"total_variants" json:"total_variants"`
	PassedVariants     int `bson:"passed_variants" json:"passed_variants"`
	LowQualityVariants  int `bson:"low_quality_variants" json:"low_quality_variants"`
	LowQDCount         int `bson:"low_qd_count" json:"low_qd_count"`
	HighFSCount        int `bson:"high_fs_count" json:"high_fs_count"`
	LowQualCount       int `bson:"low_qual_count" json:"low_qual_count"`
	PassedSNPs        int `bson:"passed_snps" json:"passed_snps"`
	PassedIndels       int `bson:"passed_indels" json:"passed_indels"`
	LowQualitySNPs     int `bson:"low_quality_snps" json:"low_quality_snps"`
	LowQualityIndels    int `bson:"low_quality_indels" json:"low_quality_indels"`
}

type AnalysisMessage struct {
	TaskID          string `json:"task_id"`
	FastqFilePath   string `json:"fastq_file_path"`
	ReferenceGenome string `json:"reference_genome"`
	SampleName      string `json:"sample_name"`
}
