// Package budget 是单条标注任务的资源预算（B10 / 02 §9.3）。
// search ≤ 3、fetch ≤ 12、正文 8000 字符、累计 token ≤ 32768。
package budget

import "errors"

// Class 是预算计数口径。
type Class string

const (
	ClassSearch Class = "search"
	ClassFetch  Class = "fetch"
	ClassOther  Class = "other"
)

// 默认上限（B10 冻结值）。
const (
	DefaultMaxSearch = 3
	DefaultMaxFetch  = 12
	DefaultMaxChars  = 8000
	DefaultMaxTokens = 32768
)

// ErrExhausted 表示该类预算已触顶。
var ErrExhausted = errors.New("budget: exhausted")

// Budget 是单条任务（同一版本）的累计预算。
type Budget struct {
	MaxSearch int
	MaxFetch  int
	MaxTokens int

	Search int
	Fetch  int
	Tokens int
}

// New 按默认值构造预算。
func New() *Budget {
	return &Budget{MaxSearch: DefaultMaxSearch, MaxFetch: DefaultMaxFetch, MaxTokens: DefaultMaxTokens}
}

// Remaining 返回该类剩余次数（other 返回 -1 表示不限）。
func (b *Budget) Remaining(c Class) int {
	switch c {
	case ClassSearch:
		return b.MaxSearch - b.Search
	case ClassFetch:
		return b.MaxFetch - b.Fetch
	default:
		return -1
	}
}

// Allow 判断是否还能调用该类工具。
func (b *Budget) Allow(c Class) bool {
	switch c {
	case ClassSearch:
		return b.Search < b.MaxSearch
	case ClassFetch:
		return b.Fetch < b.MaxFetch
	default:
		return true
	}
}

// Charge 记录一次调用。
func (b *Budget) Charge(c Class) {
	switch c {
	case ClassSearch:
		b.Search++
	case ClassFetch:
		b.Fetch++
	}
}

// ChargeTokens 累加 token，超限返回 ErrExhausted。
func (b *Budget) ChargeTokens(n int) error {
	b.Tokens += n
	if b.Tokens > b.MaxTokens {
		return ErrExhausted
	}
	return nil
}

// ExhaustedMessage 是触顶时回给模型的结构化提示（不是异常）。
func ExhaustedMessage(c Class) string {
	switch c {
	case ClassSearch:
		return "已达检索次数上限，请基于已有证据收敛结论"
	case ClassFetch:
		return "已达抓取次数上限，请基于已有证据收敛结论"
	default:
		return "已达资源上限，请基于已有证据收敛结论"
	}
}
