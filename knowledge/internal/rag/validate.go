package rag

import (
	"errors"
	"strings"
	"time"
)

// IngestInput 是入库请求（server_fetch 已证明可达，client_probe 需带校验结果）。
type IngestInput struct {
	URLNorm       string     `json:"url_norm"`
	URLHash       string     `json:"url_hash"`
	Title         string     `json:"title"`
	Content       string     `json:"content"`
	ContentSource string     `json:"content_source"`
	VerifySource  string     `json:"verify_source"`
	FetchStatus   string     `json:"fetch_status"`
	HTTPStatus    int        `json:"http_status"`
	ContentType   string     `json:"content_type"`
	ExpiresAt     *time.Time `json:"expires_at"`
	VectorText    string     `json:"vector_text"`
	Kind          string     `json:"kind"`
	Rigor         string     `json:"rigor"`
	SourceTaskID  *int64     `json:"source_annotation_task_id"`
}

// 入库失败原因（07 §5.5：写 web_pages 前必须有一次成功的可达性验证）。
var (
	ErrMissingURL   = errors.New("url_norm 必填")
	ErrNotReachable = errors.New("未通过可达性校验：fetch_status 必须为 ok")
	ErrEmptyContent = errors.New("正文为空，不入库")
	ErrBadVerifySrc = errors.New("verify_source 必须为 server_fetch / client_probe")
)

// ValidateIngest 校验入库请求。
func ValidateIngest(in *IngestInput) error {
	in.URLNorm = strings.TrimSpace(in.URLNorm)
	if in.URLNorm == "" {
		return ErrMissingURL
	}
	if in.FetchStatus != "ok" {
		return ErrNotReachable
	}
	if strings.TrimSpace(in.Content) == "" {
		return ErrEmptyContent
	}
	if in.VerifySource == "" {
		in.VerifySource = "server_fetch"
	}
	if in.VerifySource != "server_fetch" && in.VerifySource != "client_probe" {
		return ErrBadVerifySrc
	}
	if in.ContentSource == "" {
		in.ContentSource = "fetch"
	}
	if in.Kind == "" {
		in.Kind = "fact_point"
	}
	return nil
}

// ClampExpiry 按抓取日次日为下限、次月同日为上限钳制有效期（07 §3.5）。
func ClampExpiry(now time.Time, exp *time.Time) time.Time {
	lower := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	upper := lower.AddDate(0, 1, 0)
	if exp == nil {
		return lower
	}
	if exp.Before(lower) {
		return lower
	}
	if exp.After(upper) {
		return upper
	}
	return exp.UTC()
}
