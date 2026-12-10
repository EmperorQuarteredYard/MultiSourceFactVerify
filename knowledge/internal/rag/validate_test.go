package rag

import (
	"testing"
	"time"
)

func TestValidateIngest(t *testing.T) {
	base := func() *IngestInput {
		return &IngestInput{URLNorm: "https://a/x", Content: "正文", FetchStatus: "ok"}
	}
	if err := ValidateIngest(base()); err != nil {
		t.Fatalf("合法请求不应失败: %v", err)
	}
	bad := base()
	bad.FetchStatus = "error"
	if err := ValidateIngest(bad); err == nil {
		t.Fatal("不可达页面应拒绝")
	}
	empty := base()
	empty.Content = "  "
	if err := ValidateIngest(empty); err == nil {
		t.Fatal("空正文应拒绝")
	}
}

func TestClampExpiry(t *testing.T) {
	now := time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC)
	if got := ClampExpiry(now, nil); !got.Equal(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("默认下限错误: %v", got)
	}
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := ClampExpiry(now, &past); !got.Equal(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("过早时间应抬到下限: %v", got)
	}
	far := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := ClampExpiry(now, &far); !got.Equal(time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("过远时间应压到上限: %v", got)
	}
}
