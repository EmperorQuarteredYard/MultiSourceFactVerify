package utils

import "time"

// Clock 是可注入时钟（08 §2.1：单元测试不依赖真实时间）。
type Clock interface {
	Now() time.Time
}

// RealClock 是生产时钟。
type RealClock struct{}

// Now 返回当前 UTC 时间。
func (RealClock) Now() time.Time { return time.Now().UTC() }

// FakeClock 是测试时钟。
type FakeClock struct{ T time.Time }

// Now 返回被设定的时间。
func (f *FakeClock) Now() time.Time { return f.T }
