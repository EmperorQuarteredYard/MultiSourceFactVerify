// Package prompt assembles the system prompt from editable blocks.
// Authority: manual/design/07 §1–2, §6.
package prompt

import (
	"fmt"
	"strings"
)

// Blocks are the editable prompt sections.
type Blocks struct {
	Role        string
	Workflow    string
	Budget      string
	FormatFull  string
	FormatNorm  string
	FormatLite  string
	Constraints string
	Blacklist   []string
	Authority   string
}

// Build returns the system prompt for a rigor, injecting the current blacklist
// and the concrete budget numbers.
func Build(b *Blocks, rigor string, maxSearch, maxFetch int) string {
	var sb strings.Builder
	section := func(title, body string) {
		body = strings.TrimSpace(body)
		if body == "" {
			return
		}
		sb.WriteString("## ")
		sb.WriteString(title)
		sb.WriteString("\n\n")
		sb.WriteString(body)
		sb.WriteString("\n\n")
	}

	section("角色", b.Role)
	section("工作流程", b.Workflow)
	section("检索预算", fmt.Sprintf("%s\n\n本次核查可用：`search` 至多 %d 次，`fetch` 至多 %d 次。达到上限后工具会返回错误描述，此时必须基于已有证据收敛结论。", b.Budget, maxSearch, maxFetch))
	section("权威性判定", b.Authority)

	switch rigor {
	case "lite":
		section("输出格式", b.FormatLite)
	case "norm":
		section("输出格式", b.FormatNorm)
	default:
		section("输出格式", b.FormatFull)
	}

	if len(b.Blacklist) > 0 {
		section("禁用域名", "以下域名不得作为证据链接：\n"+strings.Join(b.Blacklist, "、"))
	}
	section("强制约束", b.Constraints)
	return strings.TrimSpace(sb.String())
}

// Tool definitions exposed to the model (08 §2–3).
func SearchToolDef() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{
				"type":        "string",
				"description": "检索查询串，1–128 字符",
			},
		},
		"required": []string{"query"},
	}
}

func FetchToolDef() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"url": map[string]any{
				"type":        "string",
				"description": "要抓取正文的网页地址（http/https）",
			},
		},
		"required": []string{"url"},
	}
}
