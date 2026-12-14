// Package enum 是全部枚举的唯一转换处（00 §5.2）。
// 存储与接口用英文；模型输出、界面与平台回填用中文。
package enum

import "strings"

// 用户等级与角色。
const (
	AuthorityCobuilder  = "cobuilder"
	AuthorityBasic      = "basic"
	RoleUser            = "user"
	RoleAdmin           = "admin"
	StatusActive        = "active"
	StatusSuspended     = "suspended"
	StatusDeleted       = "deleted"
	RegisteredViaInvite = "invite"
	RegisteredViaPublic = "public"
)

// 档位。
const (
	RigorFull = "full"
	RigorNorm = "norm"
	RigorLite = "lite"
)

// 采纳情况。
const (
	Adopt        = "adopt"
	Rewrite      = "rewrite"
	Undetermined = "undetermined"
	NoNeed       = "no_need"
	Ambiguous    = "ambiguous"
)

// 证据反馈与来源。
const (
	FeedbackRelated    = "related"
	FeedbackUnrelated  = "unrelated"
	FeedbackUnreviewed = "unreviewed"

	SourceHuman   = "human"
	SourceCopilot = "copilot"
	SourceModel   = "model"
)

// 标注任务阶段与状态。
const (
	StageVerify  = "verify"
	StageConfirm = "confirm"
	StageFinish  = "finish"
	StageIgnore  = "ignore"
)

// 批次阶段。
const (
	BatchRunning    = "running"
	BatchPaused     = "paused"
	BatchCancelling = "cancelling"
	BatchFinished   = "finished"
	BatchCancelled  = "cancelled"
)

var adoptionToChinese = map[string]string{
	Adopt: "采纳", Rewrite: "改写", Undetermined: "无法确定", NoNeed: "无需查证", Ambiguous: "语义不明",
}

var adoptionFromChinese = func() map[string]string {
	out := make(map[string]string, len(adoptionToChinese))
	for k, v := range adoptionToChinese {
		out[v] = k
	}
	return out
}()

// AdoptionToChinese 英文 → 中文（界面 / 导出 / 回填）。
func AdoptionToChinese(v string) string { return adoptionToChinese[v] }

// AdoptionFromChinese 中文 → 英文；未知值返回空串（解析层按失败处理）。
func AdoptionFromChinese(v string) string { return adoptionFromChinese[strings.TrimSpace(v)] }

// IsValidAdoption 校验五值。
func IsValidAdoption(v string) bool {
	_, ok := adoptionToChinese[v]
	return ok
}

// RigorsFor 返回该等级可用档位；basic 不含 lite（B7）。
func RigorsFor(authority string) []string {
	if authority == AuthorityCobuilder {
		return []string{RigorFull, RigorNorm, RigorLite}
	}
	return []string{RigorFull, RigorNorm}
}

// CanUseRigor 判定档位权限。
func CanUseRigor(authority, rigor string) bool {
	for _, r := range RigorsFor(authority) {
		if r == rigor {
			return true
		}
	}
	return false
}

// ValidRigor 判定是否合法档位值。
func ValidRigor(rigor string) bool {
	return rigor == RigorFull || rigor == RigorNorm || rigor == RigorLite
}

// FeedbackToChinese 反馈值中文。
func FeedbackToChinese(v string) string {
	switch v {
	case FeedbackRelated:
		return "相关"
	case FeedbackUnrelated:
		return "无关"
	default:
		return ""
	}
}

// StateForStatus 把内部状态折叠为用户态四值（06/03 §7）。
func StateForStatus(status string) string {
	switch status {
	case "verify_queued", "verify_processing", "verify_retry_wait", "verify_ready":
		return "processing"
	case "verify_failed", "verify_blocked", "confirm_queued", "confirm_processing", "confirm_retry":
		return "pending"
	case "finish":
		return "done"
	case "ignore":
		return "archived"
	default:
		return ""
	}
}

// StatusesForState 把用户态翻译为内部状态集合；未知值返回 nil。
func StatusesForState(state string) []string {
	switch state {
	case "processing":
		return []string{"verify_queued", "verify_processing", "verify_retry_wait", "verify_ready"}
	case "pending":
		return []string{"verify_failed", "verify_blocked", "confirm_queued", "confirm_processing", "confirm_retry"}
	case "done":
		return []string{"finish"}
	case "archived":
		return []string{"ignore"}
	default:
		return nil
	}
}

// ValidWorkflow 返回规范化后的 workflow：ignore 为保留值，其余按原值截断。
func ValidWorkflow(raw string) string {
	w := strings.TrimSpace(raw)
	if w == "" {
		return "pending"
	}
	switch w {
	case "忽略", "跳过", "ignore":
		return "ignore"
	case "待处理", "pending":
		return "pending"
	}
	if len([]rune(w)) > 32 {
		return string([]rune(w)[:32])
	}
	return w
}

// StageForStatus 由状态推导阶段（版本回退与历史视图使用）。
func StageForStatus(status string) string {
	switch status {
	case "verify_queued", "verify_processing", "verify_retry_wait", "verify_blocked", "verify_failed", "verify_ready":
		return StageVerify
	case "confirm_queued", "confirm_processing", "confirm_retry":
		return StageConfirm
	case "finish":
		return StageFinish
	case "ignore":
		return StageIgnore
	default:
		return ""
	}
}
