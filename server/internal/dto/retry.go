package dto

// RetryResponse 是 POST /tasks/{task}/retry 的响应。
type RetryResponse struct {
	TaskID           string     `json:"task_id"`
	Status           string     `json:"status"`
	RetryCount       int        `json:"retry_count"`
	ManualRetryCount int        `json:"manual_retry_count"`
	Quota            RetryQuota `json:"quota"`
}

// RetryQuota 是预检后的剩余额度。
type RetryQuota struct {
	TaskRemaining int64 `json:"task_remaining"`
	UserRemaining int64 `json:"user_remaining"`
}

// RecheckResponse 是 POST /tasks/{task}/recheck 的响应。
type RecheckResponse struct {
	TaskID               string `json:"task_id"`
	Status               string `json:"status"`
	Attempt              int    `json:"attempt"`
	PreviousAttempt      int    `json:"previous_attempt"`
	ChargedUnitsEstimate int    `json:"charged_units_estimate"`
}
