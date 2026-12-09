package dto

import "time"

// CreateBatchRequest 是 POST /batches 的入参。
type CreateBatchRequest struct {
	BatchID     string         `json:"batch_id"`
	BatchName   string         `json:"batch_name"`
	Rigor       string         `json:"rigor"`
	QueueLength *int           `json:"queue_length"`
	PreloadSize *int           `json:"preload_size"`
	Metadata    map[string]any `json:"metadata"`
}

// BatchCountsView 是 counts 结构。
type BatchCountsView struct {
	Total   int64 `json:"total"`
	Verify  int64 `json:"verify"`
	Confirm int64 `json:"confirm"`
	Finish  int64 `json:"finish"`
	Ignore  int64 `json:"ignore"`
	Blocked int64 `json:"blocked"`
	Failed  int64 `json:"failed"`
}

// BatchView 是批次列表项。
type BatchView struct {
	BatchID        string           `json:"batch_id"`
	BatchName      string           `json:"batch_name"`
	Stage          string           `json:"stage"`
	Rigor          string           `json:"rigor"`
	Progress       float64          `json:"progress"`
	Counts         BatchCountsView  `json:"counts"`
	SubmittedToday int64            `json:"submitted_today"`
	CreatedAt      time.Time        `json:"created_at"`
	FinishedAt     *time.Time       `json:"finished_at"`
}

// BatchDetail 是批次详情。
type BatchDetail struct {
	BatchView
	QueueLength     int     `json:"queue_length"`
	PreloadSize     int     `json:"preload_size"`
	LastPauseReason *string `json:"last_pause_reason"`
}

// CreateBatchResponse 是创建批次的响应。
type CreateBatchResponse struct {
	BatchID    string    `json:"batch_id"`
	BatchName  string    `json:"batch_name"`
	Stage      string    `json:"stage"`
	Rigor      string    `json:"rigor"`
	Created    bool      `json:"created"`
	TotalTasks int       `json:"total_tasks"`
	CreatedAt  time.Time `json:"created_at"`
}

// BatchTaskInput 是批量入库的单行。
type BatchTaskInput struct {
	RowSeq      *int   `json:"row_seq"`
	FactID      string `json:"fact_id"`
	TaskText    string `json:"task_text"`
	WorkflowRaw string `json:"workflow_raw"`
}

// BatchTasksRequest 是 POST /batches/{batch}/tasks 的入参。
type BatchTasksRequest struct {
	Tasks []BatchTaskInput `json:"tasks" binding:"required"`
}

// RejectedRow 是被拒绝的行。
type RejectedRow struct {
	Index  int    `json:"index"`
	FactID string `json:"fact_id"`
	Reason string `json:"reason"`
}

// IntakeResponse 是批量入库响应。
type IntakeResponse struct {
	BatchID      string        `json:"batch_id"`
	BatchName    string        `json:"batch_name"`
	AcceptedRows int           `json:"accepted_rows"`
	SkippedRows  int           `json:"skipped_rows"`
	TotalRows    int           `json:"total_rows"`
	RejectedRows []RejectedRow `json:"rejected_rows"`
}

// PatchBatchRequest 是 PATCH /batches/{batch} 的入参。
type PatchBatchRequest struct {
	BatchName   *string `json:"batch_name"`
	Rigor       *string `json:"rigor"`
	QueueLength *int    `json:"queue_length"`
	PreloadSize *int    `json:"preload_size"`
}

// StageResponse 是阶段操作响应。
type StageResponse struct {
	BatchID  string `json:"batch_id"`
	Stage    string `json:"stage"`
	Requeued int64  `json:"requeued"`
}
