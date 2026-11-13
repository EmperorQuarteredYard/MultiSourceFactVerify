// Package httpapi — dependency boundaries.
//
// The transport depends on these interfaces, not on the concrete packages
// (ADR-044). They are defined here, on the consumer side, and trimmed to what
// the handlers actually call; *store.DB and *service.Service implement them.
package httpapi

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/service"
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/store"
)

// Middleware adapts an auth wrapper into a gin middleware. requireUser and
// requireAdmin return a wrapped handler; a group needs a plain middleware, and
// the wrapper form is what every routed handler in this package already uses.
func Middleware(wrap func(gin.HandlerFunc) gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		wrap(func(*gin.Context) { c.Next() })(c)
	}
}

// Store is the storage surface the HTTP layer uses. Deleting a method here is a
// handler change; adding one is a storage change. A decorator (cache, read
// replica) can wrap *store.DB without touching handlers.
type Store interface {
	PingContext(ctx context.Context) error

	// Users and keys.
	UserByID(ctx context.Context, id int64) (*store.User, error)
	UserByPublicID(ctx context.Context, publicID string) (*store.User, error)
	UserByEmail(ctx context.Context, email string) (*store.User, error)
	CreateUser(ctx context.Context, u *store.User) error
	UpgradeAuthority(ctx context.Context, userID int64, authority string, now time.Time) error
	CreateAPIKey(ctx context.Context, k *store.APIKey) error
	APIKeyByUserAndPublicID(ctx context.Context, userID int64, publicID string) (*store.APIKey, error)
	ListAPIKeys(ctx context.Context, userID int64) ([]store.APIKey, error)
	DisableAPIKey(ctx context.Context, userID int64, publicID string) error
	DeleteAPIKey(ctx context.Context, userID int64, publicID string) error

	// Invites and signup risk.
	ConsumeInviteCode(ctx context.Context, code string, now time.Time) (bool, int64, error)
	RecordInviteUsage(ctx context.Context, codeID, userID int64) error
	RecordRiskEvent(ctx context.Context, emailDomain, ipHash, result, reason string) error
	CountRiskEventsByIP(ctx context.Context, ipHash string, since time.Time) (int, error)

	// Credits.
	Balance(ctx context.Context, userID int64) (int, error)
	Ledger(ctx context.Context, userID int64, kind string, win store.LedgerWindow, cursor int64, limit int) ([]store.LedgerEntry, error)
	GrantCreditsAndAudit(ctx context.Context, operator, userPublicID string, delta int, reason string) (int, error)

	// Tasks and items.
	GetOrCreateTask(ctx context.Context, t *store.Task) (*store.Task, bool, error)
	TaskByID(ctx context.Context, id int64) (*store.Task, error)
	TaskByPublicID(ctx context.Context, publicID string) (*store.Task, error)
	TaskByExternal(ctx context.Context, userID int64, source, externalID string) (*store.Task, error)
	ListTasks(ctx context.Context, userID int64, cursor int64, limit int) ([]store.Task, error)
	CountItems(ctx context.Context, taskID int64) (*store.TaskCounts, error)
	CountItemsByTask(ctx context.Context, taskID int64) (int, error)
	CountItemsToday(ctx context.Context, taskID int64, dayStart, dayEnd time.Time) (submitted, completed int, err error)
	ItemByID(ctx context.Context, id int64) (*store.Item, error)
	ItemByPublicID(ctx context.Context, publicID string) (*store.Item, error)
	ListItems(ctx context.Context, userID, taskID int64, statuses []string, since *time.Time, cursorRow int, cursorID int64, limit int) ([]store.Item, error)
	ExportRows(ctx context.Context, userID, taskID int64, cursor int, limit int) ([]store.Item, error)
	ListEvidence(ctx context.Context, itemID int64) ([]store.EvidenceRow, error)
	SaveManualOverride(ctx context.Context, id int64, override string) error
	UpdateFeedback(ctx context.Context, itemID int64, contentID, value, reason, operator string) (bool, error)

	// Observation and audit.
	Audit(ctx context.Context, actorType, actorID, action, target, detail string)
	ItemCost(ctx context.Context, itemID int64) (*store.ItemCost, error)
	RecentToolCalls(ctx context.Context, itemPublicID string, kind string, limit int) ([]store.ToolCallRow, error)
	ToolTotals(ctx context.Context, since *time.Time) (store.ToolUsage, error)
	ToolCostSplit(ctx context.Context, since *time.Time) (toolMu, modelMu int64, err error)
	TopToolDomains(ctx context.Context, since *time.Time, limit int) ([]map[string]any, error)
	CacheShiftByDay(ctx context.Context, since time.Time) ([]store.CacheShift, error)

	// Admin console read models.
	AdminListUsers(ctx context.Context, f store.ListUsersFilter) ([]store.AdminUserRow, error)
	AdminListItems(ctx context.Context, f store.ListItemsFilter) ([]store.AdminItemRow, error)
	AdminListAudit(ctx context.Context, f store.ListAuditFilter) ([]store.AuditRow, error)
	DistinctAuditActions(ctx context.Context) ([]string, error)
	AdminBilling(ctx context.Context, todayStart, windowStart time.Time) (*store.BillingSnapshot, error)
	AdminProviders(ctx context.Context, since *time.Time) ([]store.ProviderGroup, error)
	AdminQuota(ctx context.Context, staleAfter time.Duration, now time.Time) ([]store.QuotaSnapshotRow, error)
	AdminPromptVersions(ctx context.Context, limit int) ([]store.PromptVersionRow, error)
	AdminStats(ctx context.Context) (*store.AdminStats, error)
	SetUserRoleAndAudit(ctx context.Context, operator, userPublicID, role string) (string, error)

	// Runtime configuration (05 §2.5 hot update).
	GetConfig(ctx context.Context, key string) (string, error)
	SetConfig(ctx context.Context, key, value string) error
}

// Service is the use-case surface the HTTP layer uses. It is separate from Store
// because these calls mutate state across tables and publish events.
type Service interface {
	RetryItem(ctx context.Context, userID int64, publicItemID string) error
	RecheckItem(ctx context.Context, userID, apiKeyID int64, publicItemID string) (*store.Item, error)
	DeleteItem(ctx context.Context, userID int64, publicItemID string) (*store.Item, error)
	RepublishItem(ctx context.Context, it *store.Item) error
	ResumeTask(ctx context.Context, userID int64, publicTaskID string) (int, error)
	UploadXlsx(ctx context.Context, userID, apiKeyID int64, queryID, rigor string, mapping map[string]string, meta *store.UploadMeta, headersJSON string, rows []service.UploadRow) (*service.UploadResult, error)
}
