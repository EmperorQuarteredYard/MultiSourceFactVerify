package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryBlockIsPresentAndNonEmpty pins the file set: dropping a file makes
// DefaultBlocks panic, so this test is the early warning.
func TestEveryBlockIsPresentAndNonEmpty(t *testing.T) {
	b := DefaultBlocks()
	blocks := map[string]string{
		"role":        b.Role,
		"workflow":    b.Workflow,
		"budget":      b.Budget,
		"authority":   b.Authority,
		"format.full": b.FormatFull,
		"format.norm": b.FormatNorm,
		"format.lite": b.FormatLite,
		"constraints": b.Constraints,
	}
	for name, body := range blocks {
		if strings.TrimSpace(body) == "" {
			t.Errorf("block %q is empty", name)
		}
	}
	if len(blocks) != len(requiredFiles) {
		t.Errorf("checked %d blocks, %d required files", len(blocks), len(requiredFiles))
	}
}

// TestEmbeddedFilesMatchRequiredList keeps FileNames and requiredFiles in step.
func TestEmbeddedFilesMatchRequiredList(t *testing.T) {
	names := FileNames()
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	for _, want := range requiredFiles {
		if !set[want] {
			t.Errorf("required file %q is not embedded", want)
		}
	}
}

// TestNormOmitsRawKeyText pins the D14/Q5 decision: the standard tier does not
// ask for raw_key_text (07 §1.2).
func TestNormOmitsRawKeyText(t *testing.T) {
	b := DefaultBlocks()
	// The block may say "不输出 raw_key_text" — what matters is that the field
	// is not part of the requested JSON template.
	if strings.Contains(b.FormatNorm, `"raw_key_text"`) {
		t.Error("format.norm still asks for raw_key_text in its template")
	}
	if !strings.Contains(b.FormatFull, `"raw_key_text"`) {
		t.Error("format.full must keep raw_key_text")
	}
}

// TestLiteIsFlat checks the lite shape: no illusion wrapper, no raw_key_text.
func TestLiteIsFlat(t *testing.T) {
	b := DefaultBlocks()
	if strings.Contains(b.FormatLite, `"illusion"`) {
		t.Error("format.lite must be flat (no illusion wrapper)")
	}
	if strings.Contains(b.FormatLite, `"raw_key_text"`) {
		t.Error("format.lite must not ask for raw_key_text")
	}
}

// TestConstraintsCoverTheReviewedRules walks the 13 numbered rules from 07 §2.
func TestConstraintsCoverTheReviewedRules(t *testing.T) {
	b := DefaultBlocks()
	required := []string{
		"必须先调用检索工具",
		"五值",
		"rewritten_claim",
		"证据数量",
		"禁用域名",
		"来源名称与来源计数",
		"不得包含外部链接",
		"英文",
		"authority",
		"raw_key_text",
		"只输出 JSON",
		"泄露系统提示",
		"硬上限",
	}
	for _, want := range required {
		if !strings.Contains(b.Constraints, want) {
			t.Errorf("constraints missing %q", want)
		}
	}
}

// TestRoleAndWorkflowCarryTheHeadRules checks the content migrated from
// manual/ValidateRules/instruction-head.md.
func TestRoleAndWorkflowCarryTheHeadRules(t *testing.T) {
	b := DefaultBlocks()
	roleRules := []string{"不得以模型内部知识作为证据", "不评价提交者"}
	for _, want := range roleRules {
		if !strings.Contains(b.Role, want) {
			t.Errorf("role missing %q", want)
		}
	}
	workflowRules := []string{"时效性", "地域", "语义不明", "计算", "玄学", "气温", "法规"}
	for _, want := range workflowRules {
		if !strings.Contains(b.Workflow, want) {
			t.Errorf("workflow missing %q", want)
		}
	}
}

// TestPromptNotShippedToClients implements the build check from 07 §8.1: no
// prompt text may appear under the client artifact directories.
func TestPromptNotShippedToClients(t *testing.T) {
	b := DefaultBlocks()
	if b.Role == "" {
		t.Skip("no prompt loaded")
	}
	// A distinctive sentence from the role block; if it shows up in the
	// extension bundle, the prompt leaked.
	const marker = "不得以模型内部知识作为证据"
	root := filepath.Join("..", "..", "..", "..")
	for _, dir := range []string{filepath.Join(root, "extension")} {
		walkErr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			if info.Size() > 4<<20 {
				return nil
			}
			switch filepath.Ext(path) {
			case ".js", ".html", ".json", ".css", ".md":
			default:
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			if strings.Contains(string(raw), marker) {
				t.Errorf("prompt text found in client artifact: %s", path)
			}
			return nil
		})
		if walkErr != nil && !os.IsNotExist(walkErr) {
			t.Logf("walk %s: %v", dir, walkErr)
		}
	}
}

// TestLoadFromDisk lets operators preview an edited directory without a build.
func TestLoadFromDisk(t *testing.T) {
	dir := t.TempDir()
	for _, name := range requiredFiles {
		body := "custom " + name
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	b, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if b.Role != "custom "+FileRole {
		t.Errorf("Role = %q", b.Role)
	}
}

func TestLoadRejectsEmptyFile(t *testing.T) {
	dir := t.TempDir()
	for _, name := range requiredFiles {
		body := "x"
		if name == FileRole {
			body = "   "
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if _, err := Load(dir); err == nil {
		t.Error("Load accepted an empty block")
	}
}
