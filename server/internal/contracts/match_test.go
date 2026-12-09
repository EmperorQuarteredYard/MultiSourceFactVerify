package contracts

import "testing"

func TestMatchFormats(t *testing.T) {
	cases := []struct {
		name     string
		expected any
		actual   any
		wantErr  bool
	}{
		{"uuid 匹配", "<uuid>", "3f2504e0-4f89-41d3-9a0c-0305e82c3301", false},
		{"uuid 不匹配", "<uuid>", "not-a-uuid", true},
		{"iso8601", "<iso8601>", "2026-11-15T02:11:00Z", false},
		{"iso8601 非法", "<iso8601>", "2026-11-15 02:11", true},
		{"整数", "<number>", float64(42), false},
		{"小数非整数", "<int>", float64(4.5), true},
		{"对象子集", map[string]any{"code": "OK"}, map[string]any{"code": "OK", "extra": 1}, false},
		{"缺字段", map[string]any{"code": "OK", "data": nil}, map[string]any{"code": "OK"}, true},
		{"数组同长", []any{"a", "<string>"}, []any{"a", "b"}, false},
		{"数组长度不符", []any{"a"}, []any{"a", "b"}, true},
		{"内嵌占位符", "tr_<string>", "tr_9f3c2a", false},
		{"未知占位符", "<mystery>", "x", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Match("$", c.expected, c.actual)
			if c.wantErr && err == nil {
				t.Fatal("期望失败但通过了")
			}
			if !c.wantErr && err != nil {
				t.Fatalf("意外失败: %v", err)
			}
		})
	}
}
