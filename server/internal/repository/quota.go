package repository

import "context"

// ProviderQuotas 返回每个窗口最近一条额度快照。
func (r *Repository) ProviderQuotas(ctx context.Context) ([]ProviderQuotaSnapshot, error) {
	var out []ProviderQuotaSnapshot
	err := r.DB.WithContext(ctx).Raw(`
SELECT DISTINCT ON (window_kind) * FROM provider_quota_snapshots
ORDER BY window_kind, id DESC`).Scan(&out).Error
	return out, err
}
