package dto

// WSTaskInput 是 task.submit 的单条标注任务。
type WSTaskInput struct {
	BatchID   string `json:"batch_id"`
	BatchName string `json:"batch_name"`
	FactID    string `json:"fact_id"`
	TaskText  string `json:"task_text"`
	Rigor     string `json:"rigor"`
}

// WSTaskResult 是逐条处理结果。
type WSTaskResult struct {
	Task    *TaskView `json:"task,omitempty"`
	Created bool      `json:"created"`
	FactID  string    `json:"fact_id"`
	Code    string    `json:"code,omitempty"`
}

// ReviewInput 是 task.review 的处置。
type ReviewInput struct {
	TaskID         string `json:"task_id"`
	Action         string `json:"action"`
	ExternalAction string `json:"external_action"`
}

// ProbeResult 是 probe.report 的单条探测结果。
type ProbeResult struct {
	ContentID string `json:"content_id"`
	PageState string `json:"page_state"`
	HitResult string `json:"hit_result"`
}
