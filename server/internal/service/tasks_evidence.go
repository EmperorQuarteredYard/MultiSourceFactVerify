package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"gorm.io/datatypes"

	"msfv/internal/domain/explain"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/repository"
	"msfv/internal/utils"
)

type newEvidence struct {
	Seq        int
	ContentID  string
	URL        string
	URLNorm    string
	RawKeyText []string
	Authority  bool
}

// planEvidence 把编辑请求解析为「保留的 content_id / 新增证据 / 被删除的证据」。
func planEvidence(in []dto.PatchEvidence, old []repository.EvidenceLink) ([]string, []newEvidence, []repository.EvidenceLink, error) {
	if in == nil {
		kept := make([]string, 0, len(old))
		for _, o := range old {
			kept = append(kept, o.ContentID)
		}
		return kept, nil, nil, nil
	}
	existing := make(map[string]repository.EvidenceLink, len(old))
	for _, o := range old {
		existing[o.ContentID] = o
	}
	keptSet := map[string]bool{}
	var kept []string
	var created []newEvidence
	seq := 0
	for _, item := range in {
		if id := strings.TrimSpace(item.ContentID); id != "" {
			if _, ok := existing[id]; !ok {
				return nil, nil, nil, msvcErrors.New(msvcErrors.EValidation).WithField("evidence_links", "content_id 不存在："+id)
			}
			if !keptSet[id] {
				keptSet[id] = true
				kept = append(kept, id)
			}
			continue
		}
		norm, err := utils.ValidateFetchURL(item.Link)
		if err != nil {
			return nil, nil, nil, msvcErrors.New(msvcErrors.EValidation).WithField("evidence_links", "非法链接："+item.Link)
		}
		seq++
		auth := false
		if item.Authority != nil {
			auth = *item.Authority
		}
		keys := item.RawKeyText
		if keys == nil {
			keys = []string{}
		}
		created = append(created, newEvidence{
			Seq: seq, ContentID: fmt.Sprintf("ct_m_%02d", seq), URL: item.Link,
			URLNorm: norm, RawKeyText: keys, Authority: auth,
		})
	}
	var removed []repository.EvidenceLink
	for _, o := range old {
		if !keptSet[o.ContentID] {
			removed = append(removed, o)
		}
	}
	return kept, created, removed, nil
}

func findEvidence(rows []repository.EvidenceLink, contentID string) repository.EvidenceLink {
	for _, r := range rows {
		if r.ContentID == contentID {
			return r
		}
	}
	return repository.EvidenceLink{ContentID: contentID}
}

// rebuildExplanation 按保留的证据重拼 explanation；新增人工证据没有 argument，只在末尾提示条数。
func rebuildExplanation(body datatypes.JSON, old []repository.EvidenceLink, kept []string, newCount int) string {
	var parsed dto.ResultBody
	if len(body) > 0 {
		_ = json.Unmarshal(body, &parsed)
	}
	keep := map[string]bool{}
	for _, k := range kept {
		keep[k] = true
	}
	byLink := map[string]repository.EvidenceLink{}
	for _, o := range old {
		byLink[o.URL] = o
	}
	b := explain.Body{Head: parsed.Head, Tail: parsed.Tail}
	for _, sf := range parsed.SubFacts {
		item := explain.SubFact{FactPoint: sf.FactPoint, Head: sf.Head, Tail: sf.Tail}
		for _, ev := range sf.Evidences {
			if o, ok := byLink[ev.Link]; ok && !keep[o.ContentID] {
				item.Evidences = append(item.Evidences, explain.Evidence{Unrelated: true})
				continue
			}
			item.Evidences = append(item.Evidences, explain.Evidence{Argument: ev.Argument})
		}
		b.SubFacts = append(b.SubFacts, item)
	}
	out := explain.Build(b)
	if newCount > 0 {
		if out != "" {
			out += "\n"
		}
		out += fmt.Sprintf("另附人工补充证据 %d 条。", newCount)
	}
	return out
}
