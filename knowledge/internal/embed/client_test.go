package embed

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmbedParsesVector(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("认证头错误: %q", r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `{"data":[{"embedding":[0.1,0.2,0.3]}]}`)
	}))
	defer srv.Close()
	c := New(srv.URL, "k", "m", 3)
	vec, err := c.Embed(context.Background(), "x")
	if err != nil || len(vec) != 3 {
		t.Fatalf("Embed = %v, %v", vec, err)
	}
}

func TestEmbedDimensionMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"embedding":[0.1,0.2]}]}`)
	}))
	defer srv.Close()
	if _, err := New(srv.URL, "k", "m", 3).Embed(context.Background(), "x"); err == nil {
		t.Fatal("维度不一致应报错")
	}
}

func TestEmbedDisabled(t *testing.T) {
	if _, err := New("", "", "", 1024).Embed(context.Background(), "x"); err == nil {
		t.Fatal("未配置时应报错")
	}
}
