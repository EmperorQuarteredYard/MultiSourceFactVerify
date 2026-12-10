// Package contracts 实现契约样本的期望值匹配。
// expected 中 <name> 只校验格式，不参与运行期替换（08 §3.2）。
package contracts

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var placeholder = regexp.MustCompile(`<([a-z0-9_]+)>`)

var formats = map[string]string{
	"uuid":    `[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`,
	"iso8601": `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z`,
	"date":    `\d{4}-\d{2}-\d{2}`,
	"number":  `-?\d+(?:\.\d+)?`,
	"int":     `-?\d+`,
	"bool":    `true|false`,
	"string":  `(?s).*`,
	"any":     `(?s).*`,
	"email":   `[^@\s]+@[^@\s]+`,
}

// Match 校验 actual 是否满足 expected。
// 对象按「expected 的键必须存在」匹配，允许 actual 多出字段（向前兼容，06/README §7）。
func Match(path string, expected, actual any) error {
	switch exp := expected.(type) {
	case nil:
		if actual != nil {
			return fmt.Errorf("%s: 期望 null，得到 %v", path, actual)
		}
		return nil
	case string:
		return matchString(path, exp, actual)
	case bool:
		b, ok := actual.(bool)
		if !ok || b != exp {
			return fmt.Errorf("%s: 期望 %v，得到 %v", path, exp, actual)
		}
		return nil
	case float64, int, int64, jsonNumber:
		e, err := toFloat(exp)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		a, err := toFloat(actual)
		if err != nil || e != a {
			return fmt.Errorf("%s: 期望 %v，得到 %v", path, exp, actual)
		}
		return nil
	case map[string]any:
		m, ok := actual.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: 期望对象，得到 %T", path, actual)
		}
		keys := make([]string, 0, len(exp))
		for k := range exp {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v, exists := m[k]
			if !exists {
				return fmt.Errorf("%s.%s: 缺失字段", path, k)
			}
			if err := Match(path+"."+k, exp[k], v); err != nil {
				return err
			}
		}
		return nil
	case []any:
		arr, ok := actual.([]any)
		if !ok {
			return fmt.Errorf("%s: 期望数组，得到 %T", path, actual)
		}
		if len(arr) != len(exp) {
			return fmt.Errorf("%s: 数组长度 %d，期望 %d", path, len(arr), len(exp))
		}
		for i := range exp {
			if err := Match(fmt.Sprintf("%s[%d]", path, i), exp[i], arr[i]); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("%s: 不支持的期望类型 %T", path, expected)
	}
}

type jsonNumber string

func matchString(path, exp string, actual any) error {
	// 纯占位符且 actual 为布尔时，允许 <bool> 匹配。
	if exp == "<bool>" {
		if _, ok := actual.(bool); ok {
			return nil
		}
	}
	// 纯占位符且 actual 为数字时，允许 <number> / <int> 匹配。
	if exp == "<number>" || exp == "<int>" {
		if _, err := toFloat(actual); err == nil {
			if exp == "<int>" {
				f, _ := toFloat(actual)
				if f != float64(int64(f)) {
					return fmt.Errorf("%s: 期望整数，得到 %v", path, actual)
				}
			}
			return nil
		}
	}
	s, ok := actual.(string)
	if !ok {
		return fmt.Errorf("%s: 期望字符串，得到 %T", path, actual)
	}
	if !strings.Contains(exp, "<") {
		if s != exp {
			return fmt.Errorf("%s: 期望 %q，得到 %q", path, exp, s)
		}
		return nil
	}
	pattern, err := compile(exp)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if !pattern.MatchString(s) {
		return fmt.Errorf("%s: %q 不匹配 %q", path, s, exp)
	}
	return nil
}

func compile(exp string) (*regexp.Regexp, error) {
	var bad string
	body := placeholder.ReplaceAllStringFunc(exp, func(m string) string {
		name := m[1 : len(m)-1]
		f, ok := formats[name]
		if !ok {
			if bad == "" {
				bad = name
			}
			return m
		}
		return "(?:" + f + ")"
	})
	if bad != "" {
		return nil, fmt.Errorf("未知占位符 <%s>", bad)
	}
	return regexp.Compile("^" + body + "$")
}

func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case jsonNumber:
		return 0, fmt.Errorf("非法数字 %s", string(n))
	default:
		return 0, fmt.Errorf("不是数字: %T", v)
	}
}
