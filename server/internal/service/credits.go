package service

import (
	"context"
	"math"
	"strconv"
	"time"

	"msfv/internal/domain/pricing"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
)

// 低额度级别。
const (
	LowNone     = "none"
	LowWarn     = "warn"
	LowCritical = "critical"
)

// Balance 返回余额、低额度级别与阈值（计算全部在服务端，04 §6.1）。
func (s *Service) Balance(ctx context.Context, actor Actor) (dto.BalanceResponse, error) {
	u, err := s.Repo.Users().ByID(ctx, actor.UserID)
	if err != nil {
		return dto.BalanceResponse{}, msvcErrors.New(msvcErrors.EUnauthorized)
	}
	out := dto.BalanceResponse{
		Balance:                 u.CreditBalance,
		LowLevel:                LowNone,
		EstimatedRemainingTasks: pricing.EstimatedTasks(u.CreditBalance, u.DefaultRigor),
		ComputedAt:              s.now(),
	}
	if !u.LowCreditAlertEnabled {
		return out, nil
	}
	warn := int64(50)
	if u.LowCreditWarnAbsolute != nil {
		warn = int64(*u.LowCreditWarnAbsolute)
	} else if avg, err := s.Repo.Billing().DailyConsumeAvg(ctx, u.ID, 30); err == nil && avg > 0 {
		if v := int64(math.Ceil(avg * 3)); v > warn {
			warn = v
		}
	}
	out.Thresholds.Warn = &warn
	if critical, ok, err := s.Repo.Billing().CriticalRemainingValue(ctx, u.ID); err == nil && ok {
		out.Thresholds.CriticalEstimated = &critical
		if u.CreditBalance < critical {
			out.LowLevel = LowCritical
			return out, nil
		}
	}
	if u.CreditBalance < warn {
		out.LowLevel = LowWarn
	}
	return out, nil
}

// Ledger 返回积分流水。
func (s *Service) Ledger(ctx context.Context, actor Actor, cursor int64, limit int, types []string, from, to *time.Time) (dto.Page[dto.LedgerItem], error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	for _, t := range types {
		switch t {
		case "recharge", "consume", "grant", "refund":
		default:
			return dto.Page[dto.LedgerItem]{}, msvcErrors.New(msvcErrors.EValidation).WithField("type", "未知的流水类型")
		}
	}
	rows, err := s.Repo.Billing().Ledger(ctx, actor.UserID, cursor, limit+1, repository.LedgerFilter{Types: types, From: from, To: to})
	if err != nil {
		return dto.Page[dto.LedgerItem]{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		v := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		next = &v
	}
	items := make([]dto.LedgerItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.LedgerItem{
			ID: r.ID, Type: r.Type, Delta: r.Delta, BalanceAfter: r.BalanceAfter,
			RefType: r.RefType, RefID: r.RefID, BatchID: r.BatchID, Rigor: r.Rigor,
			CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return dto.NewPage(items, next, nil), nil
}

// Consume 返回消费明细与筛选范围合计。
func (s *Service) Consume(ctx context.Context, actor Actor, cursor int64, limit int, keyID, batchID string, from, to *time.Time) (dto.ConsumePage, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	f := repository.ConsumeFilter{BatchID: batchID, From: from, To: to}
	if keyID != "" {
		row, err := s.Repo.APIKeys().ByPublicID(ctx, actor.UserID, keyID)
		if err != nil {
			return dto.ConsumePage{}, msvcErrors.New(msvcErrors.ENotFound)
		}
		id := row.ID
		f.APIKeyID = &id
	}
	rows, err := s.Repo.Billing().Consume(ctx, actor.UserID, cursor, limit+1, f)
	if err != nil {
		return dto.ConsumePage{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	units, count, err := s.Repo.Billing().ConsumeSummary(ctx, actor.UserID, f)
	if err != nil {
		return dto.ConsumePage{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		v := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		next = &v
	}
	items := make([]dto.ConsumeItem, 0, len(rows))
	for _, r := range rows {
		var keyPID *string
		if r.APIKeyID != nil {
			if k, err := s.Repo.APIKeys().ByID(ctx, *r.APIKeyID); err == nil {
				pid := k.PublicID
				keyPID = &pid
			}
		}
		items = append(items, dto.ConsumeItem{
			ID: r.ID, TaskID: r.TaskID, BatchID: r.BatchID, FactID: r.FactID,
			Rigor: r.Rigor, Units: r.Units, Attempt: r.Attempt, APIKeyID: keyPID,
			CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return dto.ConsumePage{Items: items, NextCursor: next, Summary: dto.ConsumeSummary{Units: units, AnnotationTasks: count}}, nil
}

// Recharge 是占位接口：支付通道未接入。
func (s *Service) Recharge(_ context.Context, _ Actor, amount int, _ string) error {
	switch amount {
	case 10, 30, 100, 300:
		return msvcErrors.New(msvcErrors.EPaymentUnavailable)
	default:
		return msvcErrors.New(msvcErrors.EValidation).WithField("amount_yuan", "必须为 10 / 30 / 100 / 300")
	}
}

// Order 查询充值订单；当前没有订单表记录时返回 E_NOT_FOUND。
func (s *Service) Order(ctx context.Context, actor Actor, orderID string) (dto.OrderResponse, error) {
	var o repository.Order
	if err := s.Repo.DB.WithContext(ctx).Where("public_id = ? AND user_id = ?", orderID, actor.UserID).First(&o).Error; err != nil {
		return dto.OrderResponse{}, msvcErrors.New(msvcErrors.ENotFound)
	}
	return dto.OrderResponse{
		OrderID: o.PublicID, Status: o.Status, AmountYuan: o.AmountYuan,
		Credits: o.Credits, PaidAt: o.PaidAt,
	}, nil
}
