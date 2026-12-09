package dto

import "time"

// EvidenceView 是用户可见证据项（argument 永不出现，B5）。
type EvidenceView struct {
	ContentID  string   `json:"content_id"`
	Link       string   `json:"link"`
	RawKeyText []string `json:"raw_key_text"`
	Authority  bool     `json:"authority"`
	Feedback   string   `json:"feedback"`
}

// TaskView 是用户可见标注任务（00 §1.3 白名单）。
type TaskView struct {
	TaskID         string         `json:"task_id"`
	BatchID        string         `json:"batch_id"`
	FactID         string         `json:"fact_id"`
	RowSeq         *int           `json:"row_seq"`
	TaskText       string         `json:"task_text"`
	Stage          string         `json:"stage"`
	Status         string         `json:"status"`
	AdoptionStatus *string        `json:"adoption_status"`
	RewrittenClaim string         `json:"rewritten_claim"`
	Explanation    string         `json:"explanation"`
	EvidenceLinks  []EvidenceView `json:"evidence_links"`
	Attempt        int            `json:"attempt"`
	Version        int            `json:"version"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// PatchEvidence 是人工编辑时的证据项：只带 content_id 表示保留，带 link 表示新增。
type PatchEvidence struct {
	ContentID  string   `json:"content_id"`
	Link       string   `json:"link"`
	RawKeyText []string `json:"raw_key_text"`
	Authority  *bool    `json:"authority"`
}

// PatchTaskRequest 是 PATCH /tasks/{task} 的入参；所有字段可选但至少一个。
type PatchTaskRequest struct {
	AdoptionStatus *string         `json:"adoption_status"`
	RewrittenClaim *string         `json:"rewritten_claim"`
	Explanation    *string         `json:"explanation"`
	EvidenceLinks  []PatchEvidence `json:"evidence_links"`
	Confirm        *bool           `json:"confirm"`
}

// DeleteTaskResponse 是 DELETE /tasks/{task} 的响应。
type DeleteTaskResponse struct {
	TaskID   string  `json:"task_id"`
	Deleted  bool    `json:"deleted"`
	Restored bool    `json:"restored"`
	Status   *string `json:"status"`
}

// VersionItem 是历史版本列表项。
type VersionItem struct {
	TaskID         string    `json:"task_id"`
	Attempt        int       `json:"attempt"`
	Current        bool      `json:"current"`
	AdoptionStatus *string   `json:"adoption_status"`
	StatusSnapshot string    `json:"status_snapshot"`
	Provider       *string   `json:"provider"`
	CreatedAt      time.Time `json:"created_at"`
}

// ResultBody 是 verify_results.body_json 的结构（含 argument，仅内部使用）。
type ResultBody struct {
	Head     string          `json:"head"`
	SubFacts []ResultSubFact `json:"sub_facts"`
	Tail     string          `json:"tail"`
}

// ResultSubFact 是子事实点。
type ResultSubFact struct {
	FactPoint string           `json:"fact_point"`
	Head      string           `json:"head"`
	Evidences []ResultEvidence `json:"evidences"`
	Tail      string           `json:"tail"`
}

// ResultEvidence 是证据项（argument 不进入用户 DTO）。
type ResultEvidence struct {
	Link       string   `json:"link"`
	Argument   string   `json:"argument"`
	RawKeyText []string `json:"raw_key_text"`
	Authority  bool     `json:"authority"`
}
