package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestQueueIsBoundedAndPanicIsIsolated(t *testing.T) {
	p := New(1, 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	started := make(chan struct{})
	release := make(chan struct{})
	if err := p.Submit(Job{Name: "blocking", Run: func(context.Context) error { close(started); <-release; return nil }}); err != nil {
		t.Fatal(err)
	}
	<-started
	if err := p.Submit(Job{Name: "queued", Run: func(context.Context) error { return nil }}); err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(Job{Name: "overflow", Run: func(context.Context) error { return nil }}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("expected queue full, got %v", err)
	}
	close(release)
	deadline := time.Now().Add(time.Second)
	for p.Depth() > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	var ran atomic.Bool
	if err := p.Submit(Job{Name: "panic", Run: func(context.Context) error { panic("test") }}); err != nil {
		t.Fatal(err)
	}
	if err := p.Submit(Job{Name: "after-panic", Run: func(context.Context) error { ran.Store(true); return nil }}); err != nil {
		t.Fatal(err)
	}
	p.CloseAndWait()
	if !ran.Load() {
		t.Fatal("worker did not survive panic or run following job")
	}
	_ = time.Second
}
