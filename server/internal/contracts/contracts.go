// Package contracts loads the hand-written conformance fixtures. They are the
// single source of truth for both automated tests and Apifox import files
// (12 §1).
package contracts

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Contract is one fixture file (12 §3).
type Contract struct {
	ID       string          `json:"id"`
	Doc      string          `json:"doc"`
	Notes    string          `json:"notes"`
	Status   string          `json:"status"` // "" (active) or "pending"
	Request  json.RawMessage `json:"request"`
	Fixtures json.RawMessage `json:"fixtures"`
	Expected json.RawMessage `json:"expected"`
	Group    string          `json:"-"` // directory name: rest/ws/errors/parse/...
	Raw      json.RawMessage `json:"-"` // the whole file, for group-specific fields
}

// Request is the HTTP request shape.
type Request struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    json.RawMessage   `json:"body"`
	Type    string            `json:"type"` // "ws" for WebSocket fixtures
	Send    json.RawMessage   `json:"send"`
}

// Expected is the response expectation. Placeholders such as "<uuid>" match by
// type/format rather than value (12 §3.2).
type Expected struct {
	Status     any             `json:"status"`
	Body       json.RawMessage `json:"body"`
	Assertions []string        `json:"assertions"`
}

// LoadAll reads every *.json under dir, recursively.
func LoadAll(dir string) ([]Contract, error) {
	var out []Contract
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		c, err := load(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) > 1 {
			c.Group = parts[0]
		}
		out = append(out, *c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if err := checkUniqueIDs(out); err != nil {
		return nil, err
	}
	return out, nil
}

func load(path string) (*Contract, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Contract
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.Raw = json.RawMessage(b)
	if c.ID == "" {
		return nil, fmt.Errorf("%s: missing id", path)
	}
	if c.Doc == "" {
		return nil, fmt.Errorf("%s: missing doc", path)
	}
	return &c, nil
}

func checkUniqueIDs(cs []Contract) error {
	seen := map[string]string{}
	for _, c := range cs {
		if prev, ok := seen[c.ID]; ok {
			return fmt.Errorf("duplicate contract id %q (%s and another)", c.ID, prev)
		}
		seen[c.ID] = c.ID
	}
	return nil
}

// ParseRequest decodes the request block.
func (c *Contract) ParseRequest() (*Request, error) {
	if len(c.Request) == 0 {
		return nil, fmt.Errorf("%s: missing request", c.ID)
	}
	var r Request
	if err := json.Unmarshal(c.Request, &r); err != nil {
		return nil, fmt.Errorf("%s: request: %w", c.ID, err)
	}
	return &r, nil
}

// ParseExpected decodes the expected block.
func (c *Contract) ParseExpected() (*Expected, error) {
	var e Expected
	if err := json.Unmarshal(c.Expected, &e); err != nil {
		return nil, fmt.Errorf("%s: expected: %w", c.ID, err)
	}
	return &e, nil
}

// IsPending reports whether the fixture is deliberately not yet implemented.
func (c *Contract) IsPending() bool { return c.Status == "pending" }

// Decode unmarshals the whole fixture into a group-specific shape. Tests read
// their expectations from this rather than inlining values (12 §6).
func (c *Contract) Decode(v any) error {
	if len(c.Raw) == 0 {
		return fmt.Errorf("%s: raw fixture unavailable", c.ID)
	}
	if err := json.Unmarshal(c.Raw, v); err != nil {
		return fmt.Errorf("%s: %w", c.ID, err)
	}
	return nil
}

// Dir returns the absolute path to the contract directory. It is derived from
// this source file so callers work regardless of the test's working directory.
func Dir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "testdata/contracts"
	}
	return filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(file))), "testdata", "contracts")
}
