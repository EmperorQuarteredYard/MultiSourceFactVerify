package dto

// ExportEvidence 是导出用的证据项（只含 link 与 raw_key_text）。
type ExportEvidence struct {
	Link       string   `json:"link"`
	RawKeyText []string `json:"raw_key_text"`
}

// ExportRow 是导出的单行。
type ExportRow struct {
	RowSeq                *int             `json:"row_seq"`
	FactID                string           `json:"fact_id"`
	AdoptionStatus        *string          `json:"adoption_status"`
	AdoptionStatusDisplay string           `json:"adoption_status_display"`
	Explanation           string           `json:"explanation"`
	RewrittenClaim        string           `json:"rewritten_claim"`
	EvidenceLinks         []ExportEvidence `json:"evidence_links"`
	Workflow              string           `json:"workflow"`
}

// ExportDataResponse 是 GET /batches/{batch}/export-data 的响应。
type ExportDataResponse struct {
	BatchID    string      `json:"batch_id"`
	Total      int64       `json:"total"`
	SeqOK      bool        `json:"seq_ok"`
	Rows       []ExportRow `json:"rows"`
	NextCursor *int        `json:"next_cursor"`
}

// StatsResponse 是 GET /batches/{batch}/stats 的响应。
type StatsResponse struct {
	BatchID        string `json:"batch_id"`
	Date           string `json:"date"`
	SubmittedToday int64  `json:"submitted_today"`
	FinishedToday  int64  `json:"finished_today"`
	FailedToday    int64  `json:"failed_today"`
	TotalTasks     int64  `json:"total_tasks"`
}
