// Package testcase 统一加载契约/用例 JSON 并替换运行期标识符。
//
// 两种占位符分工固定（docs/design/08 §3.2）：
//   - $NAME$ 出现在 request / fixtures，由 Bind 替换成真实值；
//   - <name> 出现在 expected，由 contracts.Match 只校验格式。
package testcase

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
)

var placeholder = regexp.MustCompile(`\$([A-Z][A-Z0-9_]*)\$`)

// Load 读取 JSON 文件到调用方给的结构体指针。
func Load(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("testcase: 读取 %s 失败: %w", path, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("testcase: 解析 %s 失败: %w", path, err)
	}
	return nil
}

// Bind 递归替换 v 中的 $NAME$；未知标识符直接报错（不做「原样保留」）。
func Bind(vars map[string]string, v any) error {
	return bindValue(reflect.ValueOf(v), vars)
}

func bindValue(rv reflect.Value, vars map[string]string) error {
	if !rv.IsValid() {
		return nil
	}
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil
		}
		return bindValue(rv.Elem(), vars)
	case reflect.Interface:
		if rv.IsNil() {
			return nil
		}
		// interface 里装的是值类型时 Elem() 不可寻址，必须整体替换。
		if rv.Elem().Kind() == reflect.String && rv.CanSet() {
			s, err := replaceAll(rv.Elem().String(), vars)
			if err != nil {
				return err
			}
			rv.Set(reflect.ValueOf(s))
			return nil
		}
		return bindValue(rv.Elem(), vars)
	case reflect.String:
		if !rv.CanSet() {
			return nil
		}
		s, err := replaceAll(rv.String(), vars)
		if err != nil {
			return err
		}
		rv.SetString(s)
		return nil
	case reflect.Struct:
		for i := 0; i < rv.NumField(); i++ {
			if err := bindValue(rv.Field(i), vars); err != nil {
				return err
			}
		}
		return nil
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if err := bindValue(rv.Index(i), vars); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		for _, k := range rv.MapKeys() {
			val := rv.MapIndex(k)
			cp := reflect.New(val.Type()).Elem()
			cp.Set(val)
			if err := bindValue(cp, vars); err != nil {
				return err
			}
			rv.SetMapIndex(k, cp)
		}
		return nil
	default:
		return nil
	}
}

func replaceAll(s string, vars map[string]string) (string, error) {
	var firstErr error
	out := placeholder.ReplaceAllStringFunc(s, func(m string) string {
		name := m[1 : len(m)-1]
		val, ok := vars[name]
		if !ok {
			if firstErr == nil {
				firstErr = fmt.Errorf("testcase: 未知标识符 %s", m)
			}
			return m
		}
		return val
	})
	return out, firstErr
}
