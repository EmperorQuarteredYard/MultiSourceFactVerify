// Package prompt — the default editable block contents (07 §1.1). These live
// only in the backend image; no client artifact may contain them (07 §8.1).
//
// The defaults are read from the markdown files under server/prompts/ and
// embedded into the binary, so a deployment carries exactly the text that was
// reviewed, and editing the files is enough to change the default (D13). The
// database prompt_versions table can override them at runtime.
package prompt

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
)

//go:embed blocks/*.md
var files embed.FS

// File names, one per editable block (07 §1.1).
const (
	FileRole        = "role.md"
	FileWorkflow    = "workflow.md"
	FileBudget      = "budget.md"
	FileAuthority   = "authority.md"
	FileFormatFull  = "format.full.md"
	FileFormatNorm  = "format.norm.md"
	FileFormatLite  = "format.lite.md"
	FileConstraints = "constraints.md"
)

// requiredFiles are the blocks every deployment must ship.
var requiredFiles = []string{
	FileRole, FileWorkflow, FileBudget, FileAuthority,
	FileFormatFull, FileFormatNorm, FileFormatLite, FileConstraints,
}

// DefaultBlocks returns the built-in prompt blocks read from the embedded
// markdown files. A missing or empty file is a build-time defect, so the
// function panics rather than starting with a half-empty prompt.
func DefaultBlocks() *Blocks {
	b, err := Load("")
	if err != nil {
		panic(fmt.Sprintf("prompt: %v", err))
	}
	return b
}

// Load reads the blocks from dir. An empty dir uses the embedded defaults;
// otherwise the files are read from disk, which lets operators preview an edit
// without rebuilding.
func Load(dir string) (*Blocks, error) {
	read := readEmbedded
	if dir != "" {
		read = func(name string) (string, error) {
			raw, err := os.ReadFile(dir + string(os.PathSeparator) + name)
			if err != nil {
				return "", err
			}
			return string(raw), nil
		}
	}

	texts := make(map[string]string, len(requiredFiles))
	for _, name := range requiredFiles {
		body, err := read(name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		if strings.TrimSpace(body) == "" {
			return nil, fmt.Errorf("%s is empty", name)
		}
		texts[name] = strings.TrimSpace(body)
	}

	return &Blocks{
		Role:        texts[FileRole],
		Workflow:    texts[FileWorkflow],
		Budget:      texts[FileBudget],
		Authority:   texts[FileAuthority],
		FormatFull:  texts[FileFormatFull],
		FormatNorm:  texts[FileFormatNorm],
		FormatLite:  texts[FileFormatLite],
		Constraints: texts[FileConstraints],
		Blacklist:   loadBlacklist(),
	}, nil
}

func readEmbedded(name string) (string, error) {
	raw, err := fs.ReadFile(files, "blocks/"+name)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// FileNames lists the embedded block files, sorted. Used by tests and by the
// admin preview to show what will be assembled.
func FileNames() []string {
	entries, err := fs.Glob(files, "blocks/*.md")
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, strings.TrimPrefix(e, "blocks/"))
	}
	sort.Strings(out)
	return out
}

// loadBlacklist reads extra domains from the environment (comma separated),
// complementing the domain_rules table. Kept minimal for MVP.
func loadBlacklist() []string {
	v := os.Getenv("PROMPT_BLACKLIST_DOMAINS")
	if v == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
