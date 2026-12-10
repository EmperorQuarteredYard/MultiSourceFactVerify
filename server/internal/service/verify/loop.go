package verify

import (
	"context"
	"encoding/json"
	"time"

	"msfv/internal/LLM"
	"msfv/internal/agentTool"
	"msfv/internal/domain/budget"
	"msfv/internal/msvcErrors"
)

// CallRecord 是一轮流式请求的归因记录（由 service 落 model_call_logs）。
type CallRecord struct {
	TaskID     int64
	TurnIndex  int
	Provider   string
	Protocol   string
	Model      string
	StatusCode int
	Metrics    LLM.Metrics
	ErrorCode  string
	Digest     string
}

// CallLogger 记录模型调用；为 nil 时不记录。
type CallLogger interface {
	LogModelCall(ctx context.Context, rec CallRecord)
}

// Loop 是单条标注任务的流式 Agent loop（02 §9.2）。
type Loop struct {
	Router   *LLM.Router
	Tools    *agentTool.Registry
	Model    string
	Prompt   *PromptSet
	MaxTurns int
	Logger   CallLogger
	Timeout  time.Duration
}

// LoopInput 是一次核验的输入。
type LoopInput struct {
	TaskID    int64
	Text      string
	Rigor     string
	Blacklist []string
	Budget    *budget.Budget
	SessionID string
}

// LoopOutput 是 loop 的产物与指标。
type LoopOutput struct {
	Content         string
	Provider        string
	Protocol        string
	Model           string
	Turns           int
	Usage           LLM.Usage
	TTFTMs          *int
	TTAFTMs         *int
	TokensPerSec    float64
	DurationMs      int
	SearchCalls     int
	FetchCalls      int
	BudgetExhausted bool
}

// Run 执行 loop，直到模型给出终态内容或预算 / 轮次耗尽。
func (l *Loop) Run(ctx context.Context, in LoopInput) (LoopOutput, error) {
	if l.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, l.Timeout)
		defer cancel()
	}
	out := LoopOutput{Model: l.Model}
	maxTurns := l.MaxTurns
	if maxTurns <= 0 {
		maxTurns = 8
	}
	system := Assemble(l.Prompt, in.Rigor, in.Blacklist)
	messages := []LLM.Message{{Role: "user", Content: in.Text}}
	tools := l.Tools.Schemas()
	start := time.Now()

	for turn := 0; turn < maxTurns; turn++ {
		req := LLM.Request{System: system, Messages: messages, Tools: tools, MaxTokens: 4096, SessionID: in.SessionID}
		resp, client, err := l.Router.Stream(ctx, req, turn)
		out.Turns = turn + 1
		if client != nil {
			out.Provider, out.Protocol = client.Name(), client.Protocol()
		}
		if err != nil {
			l.log(ctx, in.TaskID, turn, out.Provider, out.Protocol, resp, err)
			return out, err
		}
		l.log(ctx, in.TaskID, turn, out.Provider, out.Protocol, resp, nil)
		out.Usage.In += resp.Metrics.Tokens.In
		out.Usage.Cached += resp.Metrics.Tokens.Cached
		out.Usage.Out += resp.Metrics.Tokens.Out
		if turn == 0 && resp.Metrics.TTFTMs != nil {
			out.TTFTMs = resp.Metrics.TTFTMs
		}
		if resp.Metrics.TTAFTMs != nil {
			out.TTAFTMs = resp.Metrics.TTAFTMs
		}
		if resp.Metrics.TokensPerSec > 0 {
			out.TokensPerSec = resp.Metrics.TokensPerSec
		}
		if in.Budget != nil {
			if err := in.Budget.ChargeTokens(resp.Metrics.Tokens.In + resp.Metrics.Tokens.Out); err != nil {
				out.BudgetExhausted = true
				return out, msvcErrors.New(msvcErrors.EBudgetExhausted)
			}
		}
		messages = append(messages, LLM.Message{Role: "assistant", Content: resp.Content, ToolCalls: resp.ToolCalls})
		if len(resp.ToolCalls) == 0 {
			out.Content = resp.Content
			out.DurationMs = int(time.Since(start).Milliseconds())
			if in.Budget != nil {
				out.SearchCalls, out.FetchCalls = in.Budget.Search, in.Budget.Fetch
			}
			return out, nil
		}
		for _, call := range resp.ToolCalls {
			res, err := l.Tools.Invoke(ctx, call.Name, call.Arguments, in.Budget)
			if err != nil {
				return out, err
			}
			messages = append(messages, LLM.Message{Role: "tool", ToolCallID: call.ID, Content: res.Content})
		}
	}
	out.BudgetExhausted = true
	return out, msvcErrors.New(msvcErrors.EBudgetExhausted).WithMessage("轮次耗尽")
}

func (l *Loop) log(ctx context.Context, taskID int64, turn int, provider, protocol string, resp LLM.Response, err error) {
	if l.Logger == nil {
		return
	}
	rec := CallRecord{TaskID: taskID, TurnIndex: turn, Provider: provider, Protocol: protocol, Model: l.Model,
		StatusCode: 200, Metrics: resp.Metrics, Digest: resp.RawDigest}
	if err != nil {
		rec.StatusCode = 500
		if e, ok := msvcErrors.As(err); ok {
			rec.ErrorCode = string(e.Code)
		} else {
			rec.ErrorCode = string(msvcErrors.EInternal)
		}
	}
	l.Logger.LogModelCall(ctx, rec)
}

// RawJSON 便捷判断：把模型输出原样交给解析层。
func RawJSON(s string) json.RawMessage { return json.RawMessage(s) }
