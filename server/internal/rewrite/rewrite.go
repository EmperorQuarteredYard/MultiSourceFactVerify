// Package rewrite polishes a user-edited explanation through a non-reasoning
// model call (D8 / Q2).
//
// The decision: rewriting is free (the platform absorbs it — it is a UX
// improvement, not a verification service), it is tried on the main channel
// first, then the fallback, and if both fail the user's own text is returned
// unchanged so saving never fails because of the model.
package rewrite

import (
	"context"
	"strings"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
)

// Rewriter polishes explanation text.
type Rewriter struct {
	router *model.Router
	// Enabled is false when no model channel is configured; Save still works.
	Enabled bool
}

func New(router *model.Router) *Rewriter {
	return &Rewriter{router: router, Enabled: router != nil}
}

// System prompt: the task is purely linguistic. It must not add facts, must not
// shorten the reasoning, and must not mention that it is rewriting.
const systemPrompt = `你是文本润色助手。用户会给你一段事实核查的查证说明，请在不改变事实内容的前提下，把语句改得通顺、连贯、易读。

要求：
1. 不增加、不删除任何事实、数字、来源名称与结论。
2. 不改变采纳情况的判断。
3. 保留原有的分段结构（换行）。
4. 只输出润色后的正文，不要任何解释、前缀或代码块。`

// Polish returns the rewritten text. On any failure it returns the original
// unchanged, so a save is never blocked by the model (Q2).
//
// sessionID is the item's public id (A14 / Q2): the verification call already
// uses it as `x-opencode-session`, and OpenCode rejects a request without that
// header, so rewriting an item must carry the same value or it always falls
// through to the fallback channel. An empty session still works on the plain
// DeepSeek path.
func (r *Rewriter) Polish(ctx context.Context, sessionID, text string) string {
	if r == nil || !r.Enabled {
		return text
	}
	if strings.TrimSpace(text) == "" {
		return text
	}
	resp, err := r.router.Complete(ctx, &model.Request{
		System: systemPrompt,
		Messages: []model.Message{
			{Role: model.RoleUser, Content: text},
		},
		MaxTokens: 2048,
		SessionID: sessionID,
		// No tool definitions: rewriting is a single-shot text task.
	})
	if err != nil || resp == nil {
		return text
	}
	out := strings.TrimSpace(resp.Text)
	out = stripCodeFence(out)
	// A rewrite that loses most of the text is more likely a model failure than
	// a real edit; keep the user's version.
	if len([]rune(out)) < len([]rune(text))/3 {
		return text
	}
	return out
}

func stripCodeFence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	return strings.TrimSpace(s)
}
