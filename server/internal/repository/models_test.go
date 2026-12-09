package repository

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestModelTableNames(t *testing.T) {
	cases := []struct {
		model any
		want  string
	}{
		{&User{}, "users"},
		{&RefreshToken{}, "refresh_tokens"},
		{&PasswordResetToken{}, "password_reset_tokens"},
		{&APIKey{}, "api_keys"},
		{&InviteCode{}, "invite_codes"},
		{&CreditLedger{}, "credit_ledger"},
		{&ConsumeRecord{}, "consume_records"},
		{&Order{}, "orders"},
		{&AnnotationBatch{}, "annotation_batches"},
		{&AnnotationTask{}, "annotation_tasks"},
		{&VerifyResult{}, "verify_results"},
		{&EvidenceLink{}, "evidence_links"},
		{&FeedbackHistory{}, "feedback_history"},
		{&TaskCostLog{}, "task_cost_logs"},
		{&ToolCallLog{}, "tool_call_logs"},
		{&ModelCallLog{}, "model_call_logs"},
		{&RetryQuotaUsage{}, "retry_quota_usage"},
		{&ProviderQuotaSnapshot{}, "provider_quota_snapshots"},
		{&PromptVersion{}, "prompt_versions"},
		{&DomainRule{}, "domain_rules"},
		{&SignupRiskEvent{}, "signup_risk_events"},
		{&AuditLog{}, "audit_logs"},
		{&SystemConfig{}, "system_config"},
	}
	for _, c := range cases {
		if got := tableOf(t, c.model); got != c.want {
			t.Errorf("%T 表名 = %q，期望 %q", c.model, got, c.want)
		}
	}
}

func TestModelCriticalColumns(t *testing.T) {
	cases := []struct {
		model any
		cols  []string
	}{
		{&VerifyResult{}, []string{"annotation_task_id", "attempt", "public_id", "body_json", "explanation", "status_snapshot", "ttft_ms", "ttaft_ms", "tokens_per_sec", "budget_exhausted"}},
		{&EvidenceLink{}, []string{"result_id", "content_id", "url", "url_hash", "argument", "authority", "feedback", "page_state", "hit_result"}},
		{&AnnotationTask{}, []string{"owner_id", "batch_id", "fact_id", "row_seq", "workflow", "stage", "status", "current_attempt", "manual_retry_count", "deleted_at"}},
		{&User{}, []string{"public_id", "email", "authority", "role", "credit_balance", "default_rigor"}},
	}
	for _, c := range cases {
		s, err := schema.Parse(c.model, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatalf("解析 %T 失败: %v", c.model, err)
		}
		for _, col := range c.cols {
			if s.LookUpField(col) == nil {
				t.Errorf("%T 缺少列 %q", c.model, col)
			}
		}
	}
}

func tableOf(t *testing.T, m any) string {
	t.Helper()
	s, err := schema.Parse(m, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("解析 %T 失败: %v", m, err)
	}
	return s.Table
}
