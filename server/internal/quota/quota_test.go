package quota

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const sampleUsage = `{"usage":{
  "rolling":{"status":"ok","percent":4,"resetsAt":"2026-10-22T16:27:38.287Z"},
  "weekly":{"status":"ok","percent":12,"resetsAt":"2026-10-27T00:00:00.000Z"},
  "monthly":{"status":"ok","percent":31,"resetsAt":"2026-11-13T06:06:01.287Z"}}}`

func TestParseUsage(t *testing.T) {
	u, err := ParseUsage([]byte(sampleUsage))
	if err != nil {
		t.Fatalf("ParseUsage: %v", err)
	}
	if u.Monthly.Percent != 31 || u.Weekly.Percent != 12 || u.Rolling.Percent != 4 {
		t.Fatalf("unexpected percents: %+v", u)
	}
}

func TestParseUsageToleratesMissingWindows(t *testing.T) {
	u, err := ParseUsage([]byte(`{"usage":{"monthly":{"status":"rate-limited","percent":100}}}`))
	if err != nil {
		t.Fatalf("ParseUsage: %v", err)
	}
	if got := u.Worst(); got.Percent != 100 || got.Status != "rate-limited" {
		t.Fatalf("worst = %+v, want monthly 100", got)
	}
}

func TestParseUsageRejectsGarbage(t *testing.T) {
	for _, body := range []string{
		`not json`,
		`{}`,
		`{"usage":null}`,
		`{"usage":{"monthly":{"percent":140}}}`,
		`{"usage":{"monthly":{"percent":-1}}}`,
	} {
		if _, err := ParseUsage([]byte(body)); err == nil {
			t.Errorf("ParseUsage(%q) accepted invalid input", body)
		}
	}
}

// TestWorstPicksTightestWindow: any window near the cap blocks requests, so the
// summary must be the maximum (04 §9.2).
func TestWorstPicksTightestWindow(t *testing.T) {
	u := Usage{
		Rolling: Window{Percent: 10},
		Weekly:  Window{Percent: 96},
		Monthly: Window{Percent: 40},
	}
	if got := u.Worst(); got.Percent != 96 {
		t.Fatalf("Worst().Percent = %d, want 96", got.Percent)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		percent int
		want    Level
	}{
		{0, LevelOK},
		{69, LevelOK},
		{70, LevelWarn},
		{84, LevelWarn},
		{85, LevelCritical},
		{95, LevelCritical},
		{96, LevelExceeded},
		{100, LevelExceeded},
	}
	for _, c := range cases {
		if got := Classify(c.percent, 0.70, 0.85); got != c.want {
			t.Errorf("Classify(%d) = %s, want %s", c.percent, got, c.want)
		}
	}
}

func TestClientFetchUsesBearerAndParses(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/usage" {
			t.Errorf("path = %q, want /usage", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleUsage))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "sk-test"}
	u, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	// /usage authenticates with Bearer (unlike /messages, which needs x-api-key).
	if gotAuth != "Bearer sk-test" {
		t.Errorf("Authorization = %q, want Bearer", gotAuth)
	}
	if u.Monthly.Percent != 31 {
		t.Errorf("monthly percent = %d, want 31", u.Monthly.Percent)
	}
}

func TestClientFetchReportsStatusErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	if _, err := (&Client{BaseURL: srv.URL, APIKey: "k"}).Fetch(context.Background()); err == nil {
		t.Fatal("expected an error for HTTP 503")
	}
}

func TestBuildSnapshotPicksWorstWindow(t *testing.T) {
	u := Usage{
		Rolling: Window{Status: "ok", Percent: 5, ResetsAt: "2026-10-22T16:27:38.287Z"},
		Weekly:  Window{Status: "ok", Percent: 50},
		Monthly: Window{Status: "ok", Percent: 90, ResetsAt: "2026-11-13T06:06:01.287Z"},
	}
	now := time.Date(2026, 10, 23, 0, 0, 0, 0, time.UTC)
	snap := BuildSnapshot("opencode", "deepseek-v4-flash", u, []byte(`{}`), now)
	if snap.WindowKind != "monthly" || snap.Percent != 90 {
		t.Fatalf("snapshot = %+v, want monthly 90", snap)
	}
	if snap.ResetsAt == nil || snap.ResetsAt.Year() != 2026 {
		t.Errorf("resets_at not parsed: %v", snap.ResetsAt)
	}
	if snap.Source != "api" {
		t.Errorf("source = %q, want api", snap.Source)
	}
}
