package service

import (
	"context"
	"testing"
)

// TestNewWithoutQueueDoesNotPanic covers the defect where the API process passed
// a nil queue and the first submit dereferenced it (nil interface panic).
func TestNewWithoutQueueDoesNotPanic(t *testing.T) {
	s := New(nil, nil, nil, nil)
	if s.Queue == nil {
		t.Fatal("New() left Queue nil")
	}
	if err := s.Queue.Push(context.Background(), 42); err != nil {
		t.Fatalf("nil-queue fallback returned an error: %v", err)
	}
}
