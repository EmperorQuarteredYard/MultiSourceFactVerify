package parse

import (
	"encoding/json"
	"strings"
)

// repairJSON attempts to fix the structural defects real models actually emit.
// It is an attempt, not a bypass: every candidate must pass json.Valid before
// it is accepted, and the caller still runs all structural rules afterwards.
//
// Defects covered (both observed on the 2026-10-23 sample replay):
//
//  1. a closing brace missing *before a comma*, so two array elements run
//     together — `{"content":[{"a":1},{"a":2}]` with the section's `}` gone;
//  2. a truncated tail — open containers with no closers at all.
//
// The first is handled by trying one `}` insertion before each comma, from the
// last comma backwards, keeping the first candidate that parses. That is
// deliberately simple and verifiable; a hand-written JSON state machine proved
// too easy to get subtly wrong.
func repairJSON(s string) (string, bool) {
	if json.Valid([]byte(s)) {
		return s, true
	}
	if fixed, ok := insertMissingCloserBeforeComma(s); ok {
		return fixed, true
	}
	if fixed, ok := balanceBrackets(s); ok && json.Valid([]byte(fixed)) {
		return fixed, true
	}
	if fixed, ok := dropTrailingCommas(s); ok && json.Valid([]byte(fixed)) {
		return fixed, true
	}
	if fixed, ok := balanceBrackets(s); ok {
		if again, ok2 := dropTrailingCommas(fixed); ok2 && json.Valid([]byte(again)) {
			return again, true
		}
	}
	return s, false
}

// insertMissingCloserBeforeComma tries inserting one '}' before each comma,
// latest first, and keeps the first result that parses.
func insertMissingCloserBeforeComma(s string) (string, bool) {
	var commas []int
	inString, escaped := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case ',':
			commas = append(commas, i)
		}
	}
	for i := len(commas) - 1; i >= 0; i-- {
		p := commas[i]
		candidate := s[:p] + "}" + s[p:]
		if json.Valid([]byte(candidate)) {
			return candidate, true
		}
	}
	return s, false
}

// balanceBrackets appends the closing characters implied by the open stack,
// ignoring brackets inside string literals. It refuses when the text has an
// unmatched *closing* character, because that means something else is wrong.
func balanceBrackets(s string) (string, bool) {
	var stack []byte
	inString, escaped := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			stack = append(stack, c)
		case '}', ']':
			if len(stack) == 0 {
				return s, false // unmatched closer: do not guess
			}
			open := stack[len(stack)-1]
			if (c == '}' && open != '{') || (c == ']' && open != '[') {
				return s, false // mismatched nesting: not a simple truncation
			}
			stack = stack[:len(stack)-1]
		}
	}
	if inString {
		return s, false // unterminated string: appending closers would not help
	}
	if len(stack) == 0 {
		return s, false
	}
	var b strings.Builder
	b.WriteString(s)
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == '{' {
			b.WriteByte('}')
		} else {
			b.WriteByte(']')
		}
	}
	return b.String(), true
}

// dropTrailingCommas removes commas that sit directly before a closing
// brace/bracket (outside strings).
func dropTrailingCommas(s string) (string, bool) {
	var b strings.Builder
	b.Grow(len(s))
	inString, escaped := false, false
	changed := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			b.WriteByte(c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
			b.WriteByte(c)
		case ',':
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				changed = true
				continue
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), changed
}
