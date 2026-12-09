// Package explain 实现 explanation 拼装（B5，00 §1.5）。
//
// 输入是核验结果 body：head + 各子事实点（head + evidences + tail）+ tail。
// 拼装只用非 unrelated 的证据；某子事实点因此没有剩余证据时整段省略，并在末尾注明证据不足。
package explain

import "strings"

// Evidence 是拼装所需的证据字段（argument 不下发用户，但进入 explanation）。
type Evidence struct {
	Argument  string
	Unrelated bool
}

// SubFact 是一个子事实点。
type SubFact struct {
	FactPoint string
	Head      string
	Evidences []Evidence
	Tail      string
}

// Body 是核验结果主体。
type Body struct {
	Head     string
	SubFacts []SubFact
	Tail     string
}

const insufficient = "部分子事实点证据不足"

// Build 拼装 explanation。
func Build(b Body) string {
	segments := make([]string, 0, len(b.SubFacts))
	missing := false
	for _, sf := range b.SubFacts {
		args := make([]string, 0, len(sf.Evidences))
		for _, ev := range sf.Evidences {
			if ev.Unrelated {
				continue
			}
			if a := strings.TrimSpace(ev.Argument); a != "" {
				args = append(args, a)
			}
		}
		if len(args) == 0 {
			missing = true
			continue
		}
		body := strings.Join(args, "；")
		head := strings.TrimSpace(sf.Head)
		if head != "" {
			body = head + "：" + body
		}
		if tail := strings.TrimSpace(sf.Tail); tail != "" {
			body = body + " " + tail
		}
		segments = append(segments, body)
	}

	head := strings.TrimSpace(b.Head)
	tail := strings.TrimSpace(b.Tail)
	if missing {
		if tail == "" {
			tail = insufficient
		} else {
			tail = tail + "（" + insufficient + "）"
		}
	}
	if len(b.SubFacts) == 1 && len(segments) == 1 {
		return joinNonEmpty(" ", head, segments[0], tail)
	}
	if len(segments) == 0 {
		return joinNonEmpty(" ", head, tail)
	}
	parts := make([]string, 0, len(segments)+2)
	if head != "" {
		parts = append(parts, head)
	}
	parts = append(parts, segments...)
	if tail != "" {
		parts = append(parts, tail)
	}
	return strings.Join(parts, "\n")
}

func joinNonEmpty(sep string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
