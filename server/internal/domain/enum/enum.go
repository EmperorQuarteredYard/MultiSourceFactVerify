// Package enum holds the single bidirectional mapping between stored English
// enums and model/UI Chinese values (02 §5.2). All modules must use this package;
// no module may re-implement the mapping.
package enum

import "strings"

// AdoptionStatus values.
const (
	Adopt        = "adopt"
	Rewrite      = "rewrite"
	Undetermined = "undetermined"
	NoNeed       = "no_need"
	Ambiguous    = "ambiguous"
)

var adoptionZh = map[string]string{
	Adopt:        "采纳",
	Rewrite:      "改写",
	Undetermined: "无法确定",
	NoNeed:       "无需查证",
	Ambiguous:    "语义不明",
}

var adoptionEn = map[string]string{
	"采纳":   Adopt,
	"改写":   Rewrite,
	"无法确定": Undetermined,
	"无需查证": NoNeed,
	"语义不明": Ambiguous,
}

// AdoptionFromModel converts a model-provided Chinese value to storage enum.
// Unknown values are rejected (parse failure) — never defaulted.
func AdoptionFromModel(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if e, ok := adoptionEn[v]; ok {
		return e, true
	}
	// Tolerate models that echo the English enum despite instructions.
	if _, ok := adoptionZh[v]; ok {
		return v, true
	}
	return "", false
}

// AdoptionDisplay converts storage enum to the Chinese UI/platform value.
func AdoptionDisplay(v string) string { return adoptionZh[v] }

// IsAdoption reports whether v is a valid storage enum.
func IsAdoption(v string) bool {
	_, ok := adoptionZh[v]
	return ok
}

// Feedback values.
const (
	FeedbackRelated    = "related"
	FeedbackUnrelated  = "unrelated"
	FeedbackUnreviewed = "unreviewed"
)

var feedbackZh = map[string]string{
	FeedbackRelated:   "相关",
	FeedbackUnrelated: "无关",
}

// FeedbackDisplay converts storage enum to Chinese.
func FeedbackDisplay(v string) string { return feedbackZh[v] }

// IsFeedback reports whether v is a valid feedback value.
func IsFeedback(v string) bool {
	switch v {
	case FeedbackRelated, FeedbackUnrelated, FeedbackUnreviewed:
		return true
	}
	return false
}

// Rigor values.
const (
	RigorFull = "full"
	RigorNorm = "norm"
	RigorLite = "lite"
)

// IsRigor reports whether v is a valid rigor.
func IsRigor(v string) bool {
	switch v {
	case RigorFull, RigorNorm, RigorLite:
		return true
	}
	return false
}

// Task status values (02 §5.1).
const (
	TaskCreated    = "created"
	TaskRunning    = "running"
	TaskPaused     = "paused"
	TaskCancelling = "cancelling"
	TaskCancelled  = "cancelled"
	TaskCompleted  = "completed"
)

// Item status values (02 §5.1).
const (
	ItemQueued    = "queued"
	ItemVerifying = "verifying"
	ItemRetryWait = "retry_wait"
	ItemBlocked   = "blocked"
	ItemFailed    = "failed"
	ItemReady     = "ready"
	ItemEditing   = "editing"
	ItemConfirmed = "confirmed"
	ItemSubmitted = "submitted"
	ItemArchived  = "archived"
)

// User-facing item states (05 §1.6). Internal statuses never leave the server
// as a filter value: one user state spans several of them, so the mapping lives
// here once and both the list filter and the DTO read it (gap 36 / A3).
const (
	UserItemProcessing = "processing"
	UserItemPending    = "pending"
	UserItemDone       = "done"
	UserItemArchived   = "archived"
)

// userStates maps one user state to the internal statuses it covers.
var userStates = map[string][]string{
	UserItemProcessing: {ItemQueued, ItemVerifying, ItemRetryWait},
	UserItemPending:    {ItemBlocked, ItemFailed, ItemEditing},
	UserItemDone:       {ItemReady, ItemConfirmed, ItemSubmitted},
	UserItemArchived:   {ItemArchived},
}

// IsUserItemState reports whether s is one of the four user-facing states.
func IsUserItemState(s string) bool {
	_, ok := userStates[s]
	return ok
}

// UserStateOf maps an internal item status to its user-facing state. An unknown
// status is reported as pending: it is something a human has to look at, and
// silently labelling it done would hide it from the workbench.
func UserStateOf(status string) string {
	for state, statuses := range userStates {
		for _, s := range statuses {
			if s == status {
				return state
			}
		}
	}
	return UserItemPending
}

// InternalStatusesOf returns the internal statuses behind a user state, in a
// stable order, or nil for an unknown state.
func InternalStatusesOf(state string) []string {
	return userStates[state]
}

// UserItemStates lists the four states for validation error messages.
func UserItemStates() []string {
	return []string{UserItemProcessing, UserItemPending, UserItemDone, UserItemArchived}
}

// UserStatus values.
const (
	UserActive   = "active"
	UserDisabled = "disabled"
)

// Authority values.
const (
	AuthorityCobuilder = "cobuilder"
	AuthorityBasic     = "basic"
)

// RegisteredVia values.
const (
	ViaInvite = "invite"
	ViaPublic = "public"
)

// Task source values.
const (
	SourcePage = "page"
	SourceXlsx = "xlsx"
)

// AuthorityBasis values (02 §5.1 — no "unknown" state, B3).
const (
	BasisModel     = "model"
	BasisWhitelist = "whitelist"
	BasisDefault   = "default"
)

// Evidence runtime states (02 §5.1). The first two are what the worker writes at
// parse time; the rest come from the extension's three-layer probe, which had no
// way to report them (Q21 / A13).
const (
	PageUnchecked    = "unchecked"
	HitNA            = "n/a"
	PageOpening      = "opening"
	PageOK           = "ok"
	PageError        = "error"
	PageErrorCustom  = "error_custom"
	PageRedirectHome = "redirect_home"
	PageDownload     = "download"
	PageLoginNeeded  = "login_required"
	// `unchecked` is accepted from a client too: the probe denies a link without
	// having opened it (bridge refusal), and saying "we did not look" is more
	// honest than inventing `error`.

	HitAll     = "all"
	HitPartial = "partial"
	HitNone    = "none"
)

var pageStates = map[string]bool{
	PageUnchecked: true, PageOpening: true, PageOK: true, PageError: true,
	PageErrorCustom: true, PageRedirectHome: true, PageDownload: true, PageLoginNeeded: true,
}

var hitResults = map[string]bool{HitNA: true, HitAll: true, HitPartial: true, HitNone: true}

// IsPageState reports whether s is a documented evidence.page_state.
func IsPageState(s string) bool { return pageStates[s] }

// IsHitResult reports whether s is a documented evidence.hit_result.
func IsHitResult(s string) bool { return hitResults[s] }

// ProbeResults is the per-content_id report a client sends (06 §3.3,
// `probe.report`). Empty fields mean "the probe did not determine this".
type ProbeResult struct {
	ContentID string
	PageState string
	HitResult string
}

// RigorsFor returns the allowed rigors for an authority level.
func RigorsFor(authority string, liteAllowed bool) []string {
	if liteAllowed {
		return []string{RigorFull, RigorNorm, RigorLite}
	}
	return []string{RigorFull, RigorNorm}
}
