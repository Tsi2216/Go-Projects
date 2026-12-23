package jobs

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerStops(t *testing.T) {
	p := New(1, 8, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s := NewScheduler(p, slog.New(slog.NewTextHandler(io.Discard, nil)))
	var count atomic.Int32
	s.Every(5*time.Millisecond, "test", func(context.Context) error { count.Add(1); return nil })
	time.Sleep(30 * time.Millisecond)
	s.Stop()
	before := count.Load()
	time.Sleep(20 * time.Millisecond)
	if count.Load() != before {
		t.Fatal("scheduler submitted work after Stop")
	}
	p.CloseAndWait()
	if before == 0 {
		t.Fatal("scheduled job did not run")
	}
}
