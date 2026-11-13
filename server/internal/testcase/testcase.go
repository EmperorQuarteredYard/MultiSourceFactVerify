// Package testcase loads JSON test fixtures (ADR-043). It is the single entry
// point for tests that read expectations or request data from JSON: the caller
// defines the schema, this package decodes into it and substitutes runtime
// identifiers.
//
// Two kinds of placeholder exist and they never overlap (12 §3.2):
//
//	$NAME$   runtime identifier, replaced here by Bind from the caller's Vars.
//	<name>   response format assertion, owned by contracts/match. Bind ignores it.
//
// The package holds no business field names on purpose: schemas live beside the
// tests that use them.
package testcase

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// IdentifierPattern matches a runtime identifier such as $BASE_URL$. It is
// deliberately disjoint from the "<name>" format placeholders.
var IdentifierPattern = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)\$`)

// Vars maps an identifier name (without the dollar signs) to its value.
type Vars map[string]string

// Case is one loaded fixture: its name (for error messages) and its target.
type Case struct {
	// Name is the fixture's path, slash-separated and relative to the LoadDir
	// root when one was used.
	Name string

	target any
}

// Load reads one JSON fixture into out, which must be a non-nil struct pointer.
func Load(path string, out any) (*Case, error) {
	if err := checkTarget(out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Case{Name: filepath.ToSlash(path), target: out}, nil
}

// LoadDir reads every *.json under dir in filename order. fn returns the decode
// target (a struct pointer) or nil to skip the file. Errors from fn stop the
// walk; the file name is available on the Case it receives.
func LoadDir(dir string, fn func(*Case) (any, error)) error {
	paths, err := collectJSON(dir)
	if err != nil {
		return err
	}
	for _, path := range paths {
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		target, err := fn(&Case{Name: filepath.ToSlash(rel)})
		if err != nil {
			return err
		}
		if target == nil {
			continue
		}
		if err := checkTarget(target); err != nil {
			return fmt.Errorf("%s: %w", filepath.ToSlash(rel), err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, target); err != nil {
			return fmt.Errorf("%s: %w", filepath.ToSlash(rel), err)
		}
	}
	return nil
}

func collectJSON(dir string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".json") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

func checkTarget(out any) error {
	if out == nil {
		return fmt.Errorf("target must be a non-nil pointer, got nil")
	}
	v := reflect.ValueOf(out)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("target must be a non-nil pointer, got %T", out)
	}
	return nil
}

// Bind replaces $NAME$ identifiers in the loaded fixture and reports the file
// name in errors.
func (c *Case) Bind(vars Vars) error {
	if c == nil || c.target == nil {
		return fmt.Errorf("testcase: nothing loaded")
	}
	if err := Bind(c.target, vars); err != nil {
		var unknown *UnknownIdentifierError
		if errors.As(err, &unknown) && unknown.File == "" {
			unknown.File = c.Name
		}
		return err
	}
	return nil
}

// Bind replaces $NAME$ identifiers in an arbitrary decoded value: a pointer, a
// map, or a slice. It never touches "<name>" format placeholders.
//
// An identifier missing from vars is an error, not a pass-through: a typo would
// otherwise reach the server as a literal path.
func Bind(v any, vars Vars) error {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return fmt.Errorf("target is nil")
	}
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return fmt.Errorf("target must be a non-nil pointer, got %T", v)
		}
		return bindValue(rv.Elem(), vars, "", newVisit())
	}
	// Maps and slices wrap a settable header even when the caller passed them by
	// value, so bindValue can rebind them in place.
	if rv.Kind() != reflect.Map && rv.Kind() != reflect.Slice {
		return fmt.Errorf("target must be a pointer, map, or slice, got %T", v)
	}
	return bindValue(rv, vars, "", newVisit())
}

// UnknownIdentifierError reports a $NAME$ that the caller's Vars did not cover.
type UnknownIdentifierError struct {
	Name string // identifier without the dollar signs
	Path string // JSON path of the field that held it
	File string // fixture file, when known
}

func (e *UnknownIdentifierError) Error() string {
	at := e.Path
	if at == "" {
		at = "(root)"
	}
	if e.File != "" {
		return fmt.Sprintf("%s:%s: unknown identifier $%s$", e.File, at, e.Name)
	}
	return fmt.Sprintf("%s: unknown identifier $%s$", at, e.Name)
}

// visit guards against cycles in pointer graphs.
type visit map[uintptr]bool

func newVisit() visit { return visit{} }

func bindValue(v reflect.Value, vars Vars, path string, seen visit) error {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		if seen[v.Pointer()] {
			return nil
		}
		seen[v.Pointer()] = true
		return bindValue(v.Elem(), vars, path, seen)
	case reflect.Interface:
		if v.IsNil() || !v.CanSet() {
			return nil
		}
		// The dynamic value of an interface is not addressable, so rebind a
		// copy and set it back.
		inner := v.Elem()
		next := reflect.New(inner.Type()).Elem()
		next.Set(inner)
		if err := bindValue(next, vars, path, seen); err != nil {
			return err
		}
		v.Set(next)
		return nil
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			name := jsonName(v.Type().Field(i))
			if name == "" || !field.CanSet() {
				continue
			}
			if err := bindValue(field, vars, join(path, name), seen); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		// Maps are reference types: SetMapIndex mutates the caller's map even
		// when the reflect.Value itself is not settable.
		if v.IsNil() || v.Type().Key().Kind() != reflect.String {
			return nil
		}
		elemType := v.Type().Elem()
		iter := v.MapRange()
		for iter.Next() {
			val := reflect.New(elemType).Elem()
			val.Set(iter.Value())
			if err := bindValue(val, vars, join(path, iter.Key().String()), seen); err != nil {
				return err
			}
			v.SetMapIndex(iter.Key(), val)
		}
		return nil
	case reflect.Slice:
		if v.IsNil() {
			return nil
		}
		// []byte (json.RawMessage) is opaque data, not text to rewrite.
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return nil
		}
		for i := 0; i < v.Len(); i++ {
			if err := bindValue(v.Index(i), vars, fmt.Sprintf("%s[%d]", path, i), seen); err != nil {
				return err
			}
		}
		return nil
	case reflect.String:
		if !v.CanSet() {
			return nil
		}
		out, err := substitute(v.String(), vars, path)
		if err != nil {
			return err
		}
		v.SetString(out)
		return nil
	default:
		return nil
	}
}

// jsonName returns the field's JSON name, or "" when the field is not part of
// the document (unexported or tagged "-").
func jsonName(f reflect.StructField) string {
	if f.PkgPath != "" { // unexported
		return ""
	}
	tag := f.Tag.Get("json")
	if tag == "-" {
		return ""
	}
	if tag == "" {
		return f.Name
	}
	name := strings.Split(tag, ",")[0]
	if name == "" {
		return f.Name
	}
	return name
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func substitute(s string, vars Vars, path string) (string, error) {
	if !strings.Contains(s, "$") {
		return s, nil
	}
	var firstErr error
	out := IdentifierPattern.ReplaceAllStringFunc(s, func(m string) string {
		name := IdentifierPattern.FindStringSubmatch(m)[1]
		val, ok := vars[name]
		if !ok {
			if firstErr == nil {
				firstErr = &UnknownIdentifierError{Name: name, Path: path}
			}
			return m
		}
		return val
	})
	return out, firstErr
}
