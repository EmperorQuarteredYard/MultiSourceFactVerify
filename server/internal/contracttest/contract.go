// Package contracttest 用 httptest 跑契约样本（docs/design/08 §3）。
// 契约样本是唯一事实来源：期望值只从 JSON 读取，测试里不内联。
package contracttest

// Contract 是契约样本的结构。
type Contract struct {
	ID       string `json:"id"`
	Doc      string `json:"doc"`
	Setup    []Step `json:"setup,omitempty"`
	Request  Step   `json:"request"`
	Expected Expect `json:"expected"`
}

// Step 是一次 HTTP 调用；store 把响应里的 JSON 路径存成运行期变量。
type Step struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body,omitempty"`
	Store   map[string]string `json:"store,omitempty"`
}

// Expect 是期望的状态码与响应体（<name> 只校验格式）。
type Expect struct {
	Status int `json:"status"`
	Body   any `json:"body"`
}
