package rewrite

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/model"
)

// fakeClient returns a canned response or error.
type fakeClient struct {
	text string
	err  error
}

func (f fakeClient) Complete(context.Context, *model.Request) (*model.Response, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &model.Response{Text: f.text, Provider: "fake"}, nil
}
func (f fakeClient) Name() string     { return "fake" }
func (f fakeClient) Model() string    { return "fake" }
func (f fakeClient) Protocol() string { return "fake" }

func newWith(client model.Client) *Rewriter {
	return New(model.NewRouter(client, nil))
}

func TestPolishReturnsModelText(t *testing.T) {
	r := newWith(fakeClient{text: "该公司成立于二〇〇一年。"})
	got := r.Polish(context.Background(), "公司 2001 年成立。")
	if got != "该公司成立于二〇〇一年。" {
		t.Errorf("Polish = %q", got)
	}
}

func TestPolishFallsBackToOriginalOnError(t *testing.T) {
	r := newWith(fakeClient{err: errors.New("boom")})
	const in = "用户自己写的说明。"
	if got := r.Polish(context.Background(), in); got != in {
		t.Errorf("Polish = %q, want the original text", got)
	}
}

func TestPolishFallsBackWhenOutputIsTooShort(t *testing.T) {
	// A model that hallucinates a one-word answer must not replace the text.
	r := newWith(fakeClient{text: "好"})
	const in = "这是一段很长的查证说明，包含了多个事实与来源，不应该被一个字的输出替换掉。"
	if got := r.Polish(context.Background(), in); got != in {
		t.Errorf("Polish replaced a long text with %q", got)
	}
}

func TestPolishStripsCodeFence(t *testing.T) {
	r := newWith(fakeClient{text: "```\n润色后的说明文本内容。\n```"})
	got := r.Polish(context.Background(), "原始说明文本内容。")
	if strings.Contains(got, "```") {
		t.Errorf("Polish left a code fence: %q", got)
	}
	if got != "润色后的说明文本内容。" {
		t.Errorf("Polish = %q", got)
	}
}

func TestPolishPassesThroughEmptyText(t *testing.T) {
	r := newWith(fakeClient{text: "should not be used"})
	if got := r.Polish(context.Background(), "   "); got != "   " {
		t.Errorf("Polish = %q, want the input unchanged", got)
	}
}

func TestPolishDisabledWithoutRouter(t *testing.T) {
	r := New(nil)
	if r.Enabled {
		t.Error("Enabled = true with a nil router")
	}
	const in = "原样返回。"
	if got := r.Polish(context.Background(), in); got != in {
		t.Errorf("Polish = %q, want %q", got, in)
	}
}

func TestNilRewriterIsSafe(t *testing.T) {
	var r *Rewriter
	if got := r.Polish(context.Background(), "x"); got != "x" {
		t.Errorf("nil rewriter = %q", got)
	}
}

func TestPolishUsesFallbackChannel(t *testing.T) {
	// Primary fails with a transport error → the router switches to fallback.
	primary := &transportFail{}
	fallback := fakeClient{text: "备用通道的润色结果，长度足够通过长度校验。"}
	r := New(model.NewRouter(primary, fallback))
	got := r.Polish(context.Background(), "原始文本，需要在备用通道上被润色，长度也要足够。")
	if !strings.Contains(got, "备用通道") {
		t.Errorf("Polish did not use the fallback: %q", got)
	}
}

type transportFail struct{}

func (transportFail) Complete(context.Context, *model.Request) (*model.Response, error) {
	return nil, &model.TransportError{Code: "E_TIMEOUT"}
}
func (transportFail) Name() string     { return "primary" }
func (transportFail) Model() string    { return "primary" }
func (transportFail) Protocol() string { return "primary" }
