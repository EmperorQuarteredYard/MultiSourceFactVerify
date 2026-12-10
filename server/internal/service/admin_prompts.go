package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"gorm.io/datatypes"

	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/service/verify"
)

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// AdminPromptVersions 列出提示词版本。
func (s *Service) AdminPromptVersions(ctx context.Context, actor Actor, status string, cursor int64, limit int) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.Repo.Admin().PromptVersions(ctx, status, cursor, limit+1)
	if err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	next := int64(0)
	if len(rows) > limit {
		rows = rows[:limit]
		next = rows[len(rows)-1].ID
	}
	items := make([]dto.PromptVersionView, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.PromptVersionView{
			ID: r.ID, Version: r.Version, Status: r.Status, GrayRatio: r.GrayRatio,
			Note: r.Note, CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return map[string]any{"items": items, "next_cursor": cursorOrNil(next), "total": nil}, nil
}

// AdminCreatePrompt 新建草稿版本。
func (s *Service) AdminCreatePrompt(ctx context.Context, actor Actor, in dto.CreatePromptRequest) (dto.PromptVersionView, error) {
	if err := s.requireAdmin(actor); err != nil {
		return dto.PromptVersionView{}, err
	}
	raw, err := json.Marshal(in.Blocks)
	if err != nil {
		return dto.PromptVersionView{}, msvcErrors.New(msvcErrors.EValidation).WithField("blocks", "必须是 JSON 对象")
	}
	prefix := "pv_" + s.now().Format("20060102") + "_"
	n, _ := s.Repo.Admin().CountPromptsToday(ctx, prefix)
	row := &repository.PromptVersion{
		Version: prefix + fmt.Sprint(n+1), Status: "draft", BlocksJSON: datatypes.JSON(raw),
		Note: in.Note, CreatedBy: &actor.UserID, CreatedAt: s.now(),
	}
	if err := s.Repo.DB.WithContext(ctx).Create(row).Error; err != nil {
		return dto.PromptVersionView{}, msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return dto.PromptVersionView{ID: row.ID, Version: row.Version, Status: row.Status, Note: row.Note, CreatedAt: row.CreatedAt.UTC()}, nil
}

// AdminUpdatePrompt 编辑草稿 / 灰度版本。
func (s *Service) AdminUpdatePrompt(ctx context.Context, actor Actor, id int64, in dto.UpdatePromptRequest) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	row, err := s.Repo.Admin().PromptByID(ctx, id)
	if err != nil {
		return msvcErrors.New(msvcErrors.ENotFound)
	}
	if row.Status != "draft" && row.Status != "gray" {
		return msvcErrors.New(msvcErrors.EConflict).WithMessage("只能编辑 draft / gray 版本")
	}
	fields := map[string]any{}
	if in.Blocks != nil {
		raw, _ := json.Marshal(in.Blocks)
		fields["blocks_json"] = datatypes.JSON(raw)
	}
	if in.Note != nil {
		fields["note"] = *in.Note
	}
	if in.GrayRatio != nil {
		fields["gray_ratio"] = *in.GrayRatio
	}
	if len(fields) == 0 {
		return msvcErrors.New(msvcErrors.EValidation).WithField("body", "至少提供一个字段")
	}
	return s.Repo.Admin().UpdatePrompt(ctx, id, fields)
}

// AdminActivatePrompt 激活版本。
func (s *Service) AdminActivatePrompt(ctx context.Context, actor Actor, id int64) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	if _, err := s.Repo.Admin().PromptByID(ctx, id); err != nil {
		return msvcErrors.New(msvcErrors.ENotFound)
	}
	if err := s.Repo.Admin().ActivatePrompt(ctx, id); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	_ = s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "prompt_activate",
		Target: fmt.Sprintf("prompt:%d", id), CreatedAt: s.now(),
	})
	return nil
}

// AdminRollbackPrompt 回滚到最近一个 archived 版本。
func (s *Service) AdminRollbackPrompt(ctx context.Context, actor Actor, id int64) error {
	if err := s.requireAdmin(actor); err != nil {
		return err
	}
	rows, err := s.Repo.Admin().PromptVersions(ctx, "archived", 0, 1)
	if err != nil || len(rows) == 0 {
		return msvcErrors.New(msvcErrors.EConflict).WithMessage("没有可回滚的版本")
	}
	if err := s.Repo.Admin().ActivatePrompt(ctx, rows[0].ID); err != nil {
		return msvcErrors.Wrap(msvcErrors.EInternal, err, "")
	}
	return s.Repo.AddAudit(ctx, &repository.AuditLog{
		ActorType: "admin", ActorID: actor.PublicID, Action: "prompt_rollback",
		Target: fmt.Sprintf("prompt:%d", rows[0].ID), CreatedAt: s.now(),
	})
}

// AdminPreviewPrompt 只做装配与摘要，不真实调用模型（部分实现）。
func (s *Service) AdminPreviewPrompt(ctx context.Context, actor Actor, id int64, taskText, rigor string) (map[string]any, error) {
	if err := s.requireAdmin(actor); err != nil {
		return nil, err
	}
	row, err := s.Repo.Admin().PromptByID(ctx, id)
	if err != nil {
		return nil, msvcErrors.New(msvcErrors.ENotFound)
	}
	var blocks map[string]any
	_ = json.Unmarshal(row.BlocksJSON, &blocks)
	set := &verify.PromptSet{Version: row.Version, Blocks: verify.Blocks{
		Role: str(blocks["role"]), Workflow: str(blocks["workflow"]), Budget: str(blocks["budget"]),
		FormatFull: str(blocks["format.full"]), FormatNorm: str(blocks["format.norm"]),
		FormatLite: str(blocks["format.lite"]), Constraints: str(blocks["constraints"]),
		Language: str(blocks["language"]), Authority: str(blocks["authority"]),
	}}
	assembled := verify.Assemble(set, rigor, nil)
	sum := sha256.Sum256([]byte(assembled + "\n" + taskText))
	return map[string]any{
		"assembled_prompt_digest": hex.EncodeToString(sum[:]),
		"model_output_preview":    "",
		"parse_ok":                false,
		"parse_errors":            []string{"预览未调用模型（当前构建未接入）"},
	}, nil
}
