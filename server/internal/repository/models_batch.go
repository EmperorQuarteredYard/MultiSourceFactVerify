package repository

import (
	"time"

	"gorm.io/datatypes"
)

// AnnotationBatch 是标注批次（对外 batch_id / batch_name 均用户内唯一）。
type AnnotationBatch struct {
	ID              int64          `gorm:"column:id;primaryKey;autoIncrement"`
	OwnerID         int64          `gorm:"column:owner_id"`
	PublicID        string         `gorm:"column:public_id"`
	BatchID         string         `gorm:"column:batch_id"`
	BatchName       string         `gorm:"column:batch_name"`
	Stage           string         `gorm:"column:stage"`
	Rigor           string         `gorm:"column:rigor"`
	TotalTasks      int            `gorm:"column:total_tasks"`
	QueueLength     int            `gorm:"column:queue_length"`
	PreloadSize     int            `gorm:"column:preload_size"`
	MetadataJSON    datatypes.JSON `gorm:"column:metadata_json"`
	LastPauseReason *string        `gorm:"column:last_pause_reason"`
	FinishedAt      *time.Time     `gorm:"column:finished_at"`
	CreatedAt       time.Time      `gorm:"column:created_at"`
	UpdatedAt       time.Time      `gorm:"column:updated_at"`
}

func (AnnotationBatch) TableName() string { return "annotation_batches" }

// AnnotationTask 是工作流状态的单一来源（00 §2.3）。
type AnnotationTask struct {
	ID               int64      `gorm:"column:id;primaryKey;autoIncrement"`
	PublicID         string     `gorm:"column:public_id"`
	OwnerID          int64      `gorm:"column:owner_id"`
	BatchID          string     `gorm:"column:batch_id"`
	FactID           string     `gorm:"column:fact_id"`
	TaskText         string     `gorm:"column:task_text"`
	RowSeq           *int       `gorm:"column:row_seq"`
	Workflow         string     `gorm:"column:workflow"`
	Stage            string     `gorm:"column:stage"`
	Status           string     `gorm:"column:status"`
	PromptVersion    string     `gorm:"column:prompt_version"`
	RetryCount       int        `gorm:"column:retry_count"`
	ManualRetryCount int        `gorm:"column:manual_retry_count"`
	CurrentAttempt   int        `gorm:"column:current_attempt"`
	LastErrorCode    *string    `gorm:"column:last_error_code"`
	DeletedAt        *time.Time `gorm:"column:deleted_at"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
}

func (AnnotationTask) TableName() string { return "annotation_tasks" }

// VerifyResult 是核验版本；attempt = 0 为当前版本，数值越大越旧。
type VerifyResult struct {
	ID                int64          `gorm:"column:id;primaryKey;autoIncrement"`
	AnnotationTaskID  int64          `gorm:"column:annotation_task_id"`
	Attempt           int            `gorm:"column:attempt"`
	PublicID          string         `gorm:"column:public_id"`
	Source            string         `gorm:"column:source"`
	DeletedAt         *time.Time     `gorm:"column:deleted_at"`
	StatusSnapshot    string         `gorm:"column:status_snapshot"`
	AdoptionStatus    *string        `gorm:"column:adoption_status"`
	RewrittenClaim    string         `gorm:"column:rewritten_claim"`
	BodyJSON          datatypes.JSON `gorm:"column:body_json"`
	ExplanationRaw    string         `gorm:"column:explanation_raw"`
	Explanation       string         `gorm:"column:explanation"`
	ExplanationSource string         `gorm:"column:explanation_source"`
	PromptVersion     string         `gorm:"column:prompt_version"`
	Rigor             string         `gorm:"column:rigor"`
	Provider          string         `gorm:"column:provider"`
	Model             string         `gorm:"column:model"`
	RawResponse       string         `gorm:"column:raw_response"`
	TTFTMs            *int           `gorm:"column:ttft_ms"`
	TTAFTMs           *int           `gorm:"column:ttaft_ms"`
	TokensPerSec      *float64       `gorm:"column:tokens_per_sec"`
	DurationMs        *int           `gorm:"column:duration_ms"`
	SearchCalls       int            `gorm:"column:search_calls"`
	FetchCalls        int            `gorm:"column:fetch_calls"`
	TokensTotal       int            `gorm:"column:tokens_total"`
	BudgetExhausted   bool           `gorm:"column:budget_exhausted"`
	Version           int            `gorm:"column:version"`
	CreatedAt         time.Time      `gorm:"column:created_at"`
}

func (VerifyResult) TableName() string { return "verify_results" }

// EvidenceLink 挂在 verify_results 上；argument 永不进入用户 DTO（B5）。
type EvidenceLink struct {
	ID             int64          `gorm:"column:id;primaryKey;autoIncrement"`
	ResultID       int64          `gorm:"column:result_id"`
	FactPointSeq   int            `gorm:"column:fact_point_seq"`
	ContentSeq     int            `gorm:"column:content_seq"`
	ContentID      string         `gorm:"column:content_id"`
	URL            string         `gorm:"column:url"`
	URLHash        string         `gorm:"column:url_hash"`
	URLNorm        string         `gorm:"column:url_norm"`
	Domain         string         `gorm:"column:domain"`
	Argument       string         `gorm:"column:argument"`
	RawKeyTextJSON datatypes.JSON `gorm:"column:raw_key_text_json"`
	Authority      bool           `gorm:"column:authority"`
	AuthorityBasis string         `gorm:"column:authority_basis"`
	Feedback       string         `gorm:"column:feedback"`
	FeedbackSource string         `gorm:"column:feedback_source"`
	PageState      string         `gorm:"column:page_state"`
	HitResult      string         `gorm:"column:hit_result"`
}

func (EvidenceLink) TableName() string { return "evidence_links" }

// FeedbackHistory 只增不改。
type FeedbackHistory struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement"`
	EvidenceLinkID int64     `gorm:"column:evidence_link_id"`
	FromValue      string    `gorm:"column:from_value"`
	ToValue        string    `gorm:"column:to_value"`
	Source         string    `gorm:"column:source"`
	Reason         string    `gorm:"column:reason"`
	Operator       string    `gorm:"column:operator"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

func (FeedbackHistory) TableName() string { return "feedback_history" }
