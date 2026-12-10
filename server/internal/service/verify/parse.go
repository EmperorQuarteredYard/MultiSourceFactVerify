package verify

import (
	"encoding/json"
	"fmt"
	"strings"

	"msfv/internal/domain/enum"
	"msfv/internal/domain/explain"
	"msfv/internal/dto"
	"msfv/internal/msvcErrors"
	"msfv/internal/utils"
)

// DomainRule 是解析阶段的域名规则（black 丢弃 / white 提升权威）。
type DomainRule struct {
	Domain string
	Kind   string
}

// ParsedEvidence 是解析后的证据项。
type ParsedEvidence struct {
	FactSeq        int
	Seq            int
	ContentID      string
	Link           string
	URLNorm        string
	URLHash        string
	Domain         string
	Argument       string
	RawKeyText     []string
	Authority      bool
	AuthorityBasis string
}

// Parsed 是一次解析的产物。
type Parsed struct {
	AdoptionStatus     string
	RewrittenClaim     string
	Body               dto.ResultBody
	Evidences          []ParsedEvidence
	Explanation        string
	Defects            []string
	DroppedByBlacklist int
}

// 质量缺陷标记（07 §2.6 / 02 §9.5）。
const (
	DefectMissingRawKeyText = "missing_raw_key_text"
	DefectMissingAuthority  = "missing_authority"
	DefectBlacklist         = "dropped_by_blacklist"
	DefectEvidenceCount     = "evidence_count_out_of_range"
)

type modelEvidence struct {
	Link       string          `json:"link"`
	Argument   string          `json:"argument"`
	RawKeyText json.RawMessage `json:"raw_key_text"`
	Authority  *bool           `json:"authority"`
}

type modelNote struct {
	Head    string          `json:"head"`
	Content []modelEvidence `json:"content"`
	Tail    string          `json:"tail"`
}

type modelSubFact struct {
	FactPoint        string     `json:"fact_point"`
	VerificationNote *modelNote `json:"verification_note"`
}

type modelOutput struct {
	AdoptionStatus string `json:"adoption_status"`
	RewrittenClaim string `json:"rewritten_claim"`
	Illusion       *struct {
		Head    string         `json:"head"`
		Content []modelSubFact `json:"content"`
		Tail    string         `json:"tail"`
	} `json:"illusion"`
	Head    string          `json:"head"`
	Content []modelEvidence `json:"content"`
	Tail    string          `json:"tail"`
}

// Parse 把模型输出解析为内部结构；结构非法返回 E_PARSE_FAILED，质量缺陷记入 Defects。
func Parse(raw, rigor, taskText string, rules []DomainRule) (*Parsed, error) {
	text := stripFence(strings.TrimSpace(raw))
	var out modelOutput
	dec := json.NewDecoder(strings.NewReader(text))
	if err := dec.Decode(&out); err != nil {
		return nil, msvcErrors.Wrap(msvcErrors.EParseFailed, err, "")
	}
	status := enum.AdoptionFromChinese(out.AdoptionStatus)
	if status == "" {
		if out.AdoptionStatus == "" {
			return nil, msvcErrors.New(msvcErrors.EEmptyStatus)
		}
		return nil, msvcErrors.New(msvcErrors.EParseFailed).WithMessage("非法采纳情况：" + out.AdoptionStatus)
	}
	rewritten := strings.TrimSpace(out.RewrittenClaim)
	if status == enum.Rewrite && rewritten == "" {
		return nil, msvcErrors.New(msvcErrors.EParseFailed).WithMessage("改写缺少 rewritten_claim")
	}
	if status != enum.Rewrite {
		rewritten = ""
	}

	p := &Parsed{AdoptionStatus: status, RewrittenClaim: rewritten}
	needKeys := rigor == enum.RigorFull

	if out.Illusion != nil && len(out.Illusion.Content) > 0 {
		p.Body.Head = out.Illusion.Head
		p.Body.Tail = out.Illusion.Tail
		for i, sf := range out.Illusion.Content {
			note := sf.VerificationNote
			if note == nil {
				note = &modelNote{}
			}
			sub := dto.ResultSubFact{FactPoint: sf.FactPoint, Head: note.Head, Tail: note.Tail}
			for _, ev := range note.Content {
				pe, defect, ok := buildEvidence(i+1, ev, needKeys, rules)
				if !ok {
					continue
				}
				if defect == DefectBlacklist {
					p.DroppedByBlacklist++
					continue
				}
				if defect != "" {
					p.Defects = append(p.Defects, defect)
				}
				sub.Evidences = append(sub.Evidences, dto.ResultEvidence{
					Link: pe.Link, Argument: pe.Argument, RawKeyText: pe.RawKeyText, Authority: pe.Authority,
				})
				p.Evidences = append(p.Evidences, pe)
			}
			p.Body.SubFacts = append(p.Body.SubFacts, sub)
		}
	} else if len(out.Content) > 0 {
		// lite / 扁平结构：归一化为单子事实点（02 §9.5）。
		sub := dto.ResultSubFact{FactPoint: taskText, Head: out.Head, Tail: out.Tail}
		p.Body.Head = out.Head
		p.Body.Tail = out.Tail
		for _, ev := range out.Content {
			pe, defect, ok := buildEvidence(1, ev, needKeys, rules)
			if !ok {
				continue
			}
			if defect == DefectBlacklist {
				p.DroppedByBlacklist++
				continue
			}
			if defect != "" {
				p.Defects = append(p.Defects, defect)
			}
			sub.Evidences = append(sub.Evidences, dto.ResultEvidence{
				Link: pe.Link, Argument: pe.Argument, RawKeyText: pe.RawKeyText, Authority: pe.Authority,
			})
			p.Evidences = append(p.Evidences, pe)
		}
		p.Body.SubFacts = []dto.ResultSubFact{sub}
	} else {
		return nil, msvcErrors.New(msvcErrors.EParseFailed).WithMessage("缺少证据结构")
	}

	p.Defects = append(p.Defects, countDefect(p.Body)...)
	p.Explanation = buildExplanation(p.Body)
	return p, nil
}

func buildEvidence(factSeq int, ev modelEvidence, needKeys bool, rules []DomainRule) (ParsedEvidence, string, bool) {
	link := strings.TrimSpace(ev.Link)
	if link == "" {
		return ParsedEvidence{}, "", false
	}
	norm, err := utils.NormalizeURL(link)
	if err != nil {
		return ParsedEvidence{}, "", false
	}
	domain := utils.DomainOf(norm)
	pe := ParsedEvidence{
		FactSeq: factSeq, Link: link, URLNorm: norm, URLHash: utils.URLHash(norm), Domain: domain,
		Argument: ev.Argument, AuthorityBasis: "model",
	}
	if len(ev.RawKeyText) > 0 {
		_ = json.Unmarshal(ev.RawKeyText, &pe.RawKeyText)
	}
	defect := ""
	if ev.Authority == nil {
		pe.Authority = false
		pe.AuthorityBasis = "default"
		defect = DefectMissingAuthority
	} else {
		pe.Authority = *ev.Authority
	}
	if needKeys && len(pe.RawKeyText) == 0 && defect == "" {
		defect = DefectMissingRawKeyText
	}
	if needKeys && len(pe.RawKeyText) == 0 && defect == DefectMissingAuthority {
		pe.RawKeyText = []string{}
	}
	for _, r := range rules {
		if !strings.EqualFold(r.Domain, domain) {
			continue
		}
		switch r.Kind {
		case "black":
			return pe, DefectBlacklist, true
		case "white":
			pe.Authority = true
			pe.AuthorityBasis = "whitelist"
		}
	}
	return pe, defect, true
}

func countDefect(body dto.ResultBody) []string {
	authoritative, total := 0, 0
	for _, sf := range body.SubFacts {
		for _, ev := range sf.Evidences {
			total++
			if ev.Authority {
				authoritative++
			}
		}
	}
	if total == 0 {
		return []string{DefectEvidenceCount}
	}
	if authoritative == 0 && total < 2 {
		return []string{DefectEvidenceCount}
	}
	if authoritative > 0 && total < 1 {
		return []string{DefectEvidenceCount}
	}
	return nil
}

func buildExplanation(body dto.ResultBody) string {
	b := explain.Body{Head: body.Head, Tail: body.Tail}
	for _, sf := range body.SubFacts {
		item := explain.SubFact{FactPoint: sf.FactPoint, Head: sf.Head, Tail: sf.Tail}
		for _, ev := range sf.Evidences {
			item.Evidences = append(item.Evidences, explain.Evidence{Argument: ev.Argument})
		}
		b.SubFacts = append(b.SubFacts, item)
	}
	return explain.Build(b)
}

func stripFence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimPrefix(s, "json")
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// AssignContentIDs 在证据过滤完成后分配 ct_<fact>_<seq> 与命中状态。
func AssignContentIDs(p *Parsed, rigor string) {
	byFact := map[int]int{}
	for i := range p.Evidences {
		p.Evidences[i].Seq = byFact[p.Evidences[i].FactSeq] + 1
		byFact[p.Evidences[i].FactSeq] = p.Evidences[i].Seq
		p.Evidences[i].ContentID = fmt.Sprintf("ct_%d_%02d", p.Evidences[i].FactSeq, p.Evidences[i].Seq)
		if rigor != enum.RigorFull {
			// norm / lite 固定 n/a（D20）
			continue
		}
	}
}
