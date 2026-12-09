package dto

// FeedbackItem 是批量反馈的一项。
type FeedbackItem struct {
	TaskID    string `json:"task_id" binding:"required"`
	ContentID string `json:"content_id" binding:"required"`
	Feedback  string `json:"feedback" binding:"required"`
	Reason    string `json:"reason"`
	Source    string `json:"source"`
}

// FeedbackRequest 是 POST /feedback 的入参。
type FeedbackRequest struct {
	Items []FeedbackItem `json:"items" binding:"required"`
}

// FeedbackResult 是逐条处理结果。
type FeedbackResult struct {
	TaskID    string `json:"task_id"`
	ContentID string `json:"content_id"`
	OK        bool   `json:"ok"`
	Code      string `json:"code,omitempty"`
}

// FeedbackResponse 是批量反馈响应。
type FeedbackResponse struct {
	Results []FeedbackResult `json:"results"`
	Updated int              `json:"updated"`
	Skipped int              `json:"skipped"`
}
