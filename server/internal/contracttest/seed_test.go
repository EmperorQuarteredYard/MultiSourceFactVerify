package contracttest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"gorm.io/datatypes"

	"msfv/internal/domain/enum"
	"msfv/internal/dto"
	"msfv/internal/repository"
	"msfv/internal/service"
	"msfv/internal/utils"
)

// applySeed 落独立声明的种子数据。
func applySeed(repo *repository.Repository, s *Seed) error {
	ctx := context.Background()
	for key, val := range s.SystemConfig {
		raw, err := json.Marshal(val)
		if err != nil {
			return err
		}
		if err := repo.DB.WithContext(ctx).Exec(
			`INSERT INTO system_config(key, value_json) VALUES (?, ?)
			 ON CONFLICT (key) DO UPDATE SET value_json = EXCLUDED.value_json, updated_at = now()`,
			key, datatypes.JSON(raw)).Error; err != nil {
			return err
		}
	}
	for _, inv := range s.InviteCodes {
		status := inv.Status
		if status == "" {
			status = "active"
		}
		maxUses := inv.MaxUses
		if maxUses == 0 {
			maxUses = 1
		}
		row := &repository.InviteCode{
			Code: inv.Code, Status: status, MaxUses: maxUses,
			ExpiresAt: inv.ExpiresAt, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Where("code = ?", inv.Code).
			FirstOrCreate(row, &repository.InviteCode{Code: inv.Code}).Error; err != nil {
			return err
		}
	}
	for _, su := range s.Users {
		authority := su.Authority
		if authority == "" {
			authority = enum.AuthorityBasic
		}
		role := su.Role
		if role == "" {
			role = enum.RoleUser
		}
		rigor := su.DefaultRigor
		if rigor == "" {
			rigor = enum.RigorFull
		}
		hash, err := service.HashPassword(su.Password)
		if err != nil {
			return err
		}
		now := utils.RealClock{}.Now()
		u := &repository.User{
			PublicID: utils.PublicID("u", 6), Email: su.Email, PasswordHash: hash,
			Authority: authority, Role: role, Status: enum.StatusActive,
			CreditBalance: su.Credits, RegisteredVia: enum.RegisteredViaPublic,
			DefaultRigor: rigor, LowCreditAlertEnabled: true, CreatedAt: now, UpdatedAt: now,
		}
		if err := repo.DB.WithContext(ctx).Where("email = ?", su.Email).FirstOrCreate(u).Error; err != nil {
			return err
		}
	}
	for _, qt := range s.Quotas {
		provider := qt.Provider
		if provider == "" {
			provider = "opencode-go"
		}
		model := qt.Model
		if model == "" {
			model = "deepseek-v4.1-flash"
		}
		status := qt.Status
		if status == "" {
			status = "ok"
		}
		row := &repository.ProviderQuotaSnapshot{
			Provider: provider, Model: model, WindowKind: qt.WindowKind, Percent: qt.Percent,
			Status: status, ResetsAt: qt.ResetsAt, Source: "api",
			CheckedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	for _, pr := range s.Prompts {
		status := pr.Status
		if status == "" {
			status = "draft"
		}
		raw, err := json.Marshal(pr.Blocks)
		if err != nil {
			return err
		}
		row := &repository.PromptVersion{
			Version: pr.Version, Status: status, BlocksJSON: datatypes.JSON(raw),
			GrayRatio: pr.GrayRatio, Note: pr.Note, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	for _, r := range s.DomainRules {
		kind := r.Kind
		if kind == "" {
			kind = "observe"
		}
		source := r.Source
		if source == "" {
			source = "stat"
		}
		status := r.Status
		if status == "" {
			status = "pending"
		}
		row := &repository.DomainRule{
			Domain: r.Domain, Kind: kind, Source: source, Status: status,
			SampleCount: r.SampleCount, UnrelatedRatio: r.UnrelatedRatio,
			UpdatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Where("domain = ?", r.Domain).FirstOrCreate(row).Error; err != nil {
			return err
		}
	}
	for _, r := range s.RiskEvents {
		row := &repository.SignupRiskEvent{
			EmailDomain: r.EmailDomain, Result: r.Result, Reason: r.Reason,
			CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	for _, lg := range s.CreditLedger {
		var user repository.User
		if err := repo.DB.WithContext(ctx).Where("email = ?", lg.Email).First(&user).Error; err != nil {
			return err
		}
		row := &repository.CreditLedger{
			UserID: user.ID, Type: lg.Type, Delta: lg.Delta, BalanceAfter: lg.BalanceAfter,
			RefType: lg.RefType, RefID: lg.RefID, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}

func ptrString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// applySeedResults 给已存在的标注任务挂一条当前版本结果与证据。
func applySeedResults(repo *repository.Repository, s *Seed) error {
	ctx := context.Background()
	for _, ak := range s.APIKeys {
		var user repository.User
		if err := repo.DB.WithContext(ctx).Where("email = ?", ak.Email).First(&user).Error; err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(ak.Key))
		row := &repository.APIKey{
			UserID: user.ID, PublicID: utils.PublicID("k", 6), KeyPrefix: ak.Key[:12],
			KeyHash: hex.EncodeToString(sum[:]), Status: "active", CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.APIKeys().Create(ctx, row); err != nil {
			return err
		}
	}
	for _, ru := range s.RetryUsage {
		var user repository.User
		if err := repo.DB.WithContext(ctx).Where("email = ?", ru.Email).First(&user).Error; err != nil {
			return err
		}
		if err := repo.RetryQuotas().SeedUsed(ctx, user.ID, utils.RealClock{}.Now(), ru.UsedCount); err != nil {
			return err
		}
	}

	for _, sr := range s.Results {
		var user repository.User
		if err := repo.DB.WithContext(ctx).Where("email = ?", sr.Email).First(&user).Error; err != nil {
			return err
		}
		var task repository.AnnotationTask
		if err := repo.DB.WithContext(ctx).
			Where("owner_id = ? AND batch_id = ? AND fact_id = ? AND deleted_at IS NULL", user.ID, sr.BatchID, sr.FactID).
			First(&task).Error; err != nil {
			return err
		}
		body := dto.ResultBody{Head: "", Tail: ""}
		sf := dto.ResultSubFact{FactPoint: task.TaskText}
		var evidences []repository.EvidenceLink
		for i, ev := range sr.Evidences {
			keys, _ := json.Marshal(ev.RawKeyText)
			norm, err := utils.NormalizeURL(ev.Link)
			if err != nil {
				norm = ev.Link
			}
			fb := ev.Feedback
			if fb == "" {
				fb = enum.FeedbackUnreviewed
			}
			src := ev.Source
			if src == "" {
				src = enum.SourceModel
			}
			evidences = append(evidences, repository.EvidenceLink{
				FactPointSeq: 1, ContentSeq: i + 1,
				ContentID: "ct_1_" + fmt.Sprintf("%02d", i+1),
				URL:       ev.Link, URLHash: utils.URLHash(norm), URLNorm: norm, Domain: utils.DomainOf(ev.Link),
				Argument: ev.Argument, RawKeyTextJSON: datatypes.JSON(keys), Authority: ev.Authority,
				AuthorityBasis: "model", Feedback: fb, FeedbackSource: src,
				PageState: "unchecked", HitResult: "n/a",
			})
			sf.Evidences = append(sf.Evidences, dto.ResultEvidence{
				Link: ev.Link, Argument: ev.Argument, RawKeyText: ev.RawKeyText, Authority: ev.Authority,
			})
		}
		body.SubFacts = []dto.ResultSubFact{sf}
		raw, _ := json.Marshal(body)
		status := sr.Status
		if status == "" {
			status = "confirm_queued"
		}
		result := &repository.VerifyResult{
			AnnotationTaskID: task.ID, Attempt: sr.Attempt, PublicID: utils.PublicID("av", 8),
			Source: "model", StatusSnapshot: status, AdoptionStatus: &sr.AdoptionStatus,
			RewrittenClaim: sr.RewrittenClaim, BodyJSON: datatypes.JSON(raw),
			ExplanationRaw: sr.Explanation, Explanation: sr.Explanation, ExplanationSource: "model",
			PromptVersion: "pv_test", Rigor: "full", Provider: "test", Model: "test",
			Version: 1, CreatedAt: utils.RealClock{}.Now(),
			TTFTMs: sr.TTFTMs, TTAFTMs: sr.TTAFTMs, TokensPerSec: sr.TokensPerSec, DurationMs: sr.DurationMs,
			RawResponse: sr.RawResponse, SearchCalls: sr.SearchCalls, FetchCalls: sr.FetchCalls,
			TokensTotal: sr.TokensTotal,
		}
		if err := repo.DB.WithContext(ctx).Create(result).Error; err != nil {
			return err
		}
		for i := range evidences {
			evidences[i].ResultID = result.ID
		}
		if len(evidences) > 0 {
			if err := repo.DB.WithContext(ctx).Create(&evidences).Error; err != nil {
				return err
			}
		}
		if sr.Attempt == 0 {
			if err := repo.DB.WithContext(ctx).Model(&repository.AnnotationTask{}).Where("id = ?", task.ID).
				Updates(map[string]any{"stage": enum.StageForStatus(status), "status": status,
					"manual_retry_count": sr.ManualRetries}).Error; err != nil {
				return err
			}
		}
	}
	for _, cr := range s.ConsumeRows {
		var user repository.User
		if err := repo.DB.WithContext(ctx).Where("email = ?", cr.Email).First(&user).Error; err != nil {
			return err
		}
		var task repository.AnnotationTask
		if err := repo.DB.WithContext(ctx).
			Where("owner_id = ? AND batch_id = ? AND fact_id = ? AND deleted_at IS NULL", user.ID, cr.BatchID, cr.FactID).
			First(&task).Error; err != nil {
			return err
		}
		rigor := cr.Rigor
		if rigor == "" {
			rigor = enum.RigorFull
		}
		row := &repository.ConsumeRecord{
			UserID: user.ID, BatchID: cr.BatchID, AnnotationTaskID: task.ID,
			Attempt: cr.Attempt, Rigor: rigor, Units: cr.Units, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	findTask := func(batchID, factID string) (repository.AnnotationTask, error) {
		var task repository.AnnotationTask
		err := repo.DB.WithContext(ctx).
			Where("batch_id = ? AND fact_id = ? AND deleted_at IS NULL", batchID, factID).
			First(&task).Error
		return task, err
	}
	for _, tc := range s.ToolCalls {
		task, err := findTask(tc.BatchID, tc.FactID)
		if err != nil {
			return err
		}
		row := &repository.ToolCallLog{
			AnnotationTaskID: &task.ID, UserID: &task.OwnerID, Kind: tc.Kind, Target: tc.Target,
			Domain: tc.Domain, FromCache: tc.FromCache, ResultCount: tc.ResultCount,
			CharsOut: tc.CharsOut, LatencyMs: tc.LatencyMs, RAGLevel: ptrString(tc.RAGLevel),
			ErrorCode: ptrString(tc.ErrorCode), CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	for _, mc := range s.ModelCalls {
		task, err := findTask(mc.BatchID, mc.FactID)
		if err != nil {
			return err
		}
		protocol := mc.Protocol
		if protocol == "" {
			protocol = "anthropic"
		}
		serverVersion := mc.ServerVersion
		if serverVersion == "" {
			serverVersion = "v0.1.0-test"
		}
		row := &repository.ModelCallLog{
			TraceID: "tr_seed", AnnotationTaskID: &task.ID, TurnIndex: mc.TurnIndex,
			Provider: mc.Provider, Model: mc.Model, Protocol: protocol,
			PromptVersion: mc.PromptVersion, ServerVersion: serverVersion, StatusCode: 200,
			TTFTMs: mc.TTFTMs, TTAFTMs: mc.TTAFTMs, TokensPerSec: mc.TokensPerSec,
			LatencyMs: mc.LatencyMs, TokensIn: mc.TokensIn, TokensCached: mc.TokensCached,
			TokensOut: mc.TokensOut, ErrorCode: ptrString(mc.ErrorCode),
			ResponseDigest: mc.ResponseDigest, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	for _, cl := range s.CostLogs {
		task, err := findTask(cl.BatchID, cl.FactID)
		if err != nil {
			return err
		}
		row := &repository.TaskCostLog{
			AnnotationTaskID: task.ID, Attempt: 0, PromptVersion: cl.PromptVersion,
			Provider: cl.Provider, Model: cl.Model, ToolCostMicros: cl.ToolCostMicros,
			ModelCostMicros: cl.ModelCostMicros, TokensIn: cl.TokensIn, TokensOut: cl.TokensOut,
			EstCostMicros: cl.ToolCostMicros + cl.ModelCostMicros, CreatedAt: utils.RealClock{}.Now(),
		}
		if err := repo.DB.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}
