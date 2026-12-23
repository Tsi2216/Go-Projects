package jobs

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

type Scheduler struct {
	pool *Pool
	log  *slog.Logger
	done chan struct{}
	wg   sync.WaitGroup
	once sync.Once
}

func NewScheduler(pool *Pool, logger *slog.Logger) *Scheduler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{pool: pool, log: logger, done: make(chan struct{})}
}
func (s *Scheduler) Every(d time.Duration, name string, fn func(context.Context) error) {
	if d <= 0 || fn == nil {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		jitter := time.Duration(rand.Int64N(int64(d/4 + 1)))
		timer := time.NewTimer(jitter)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-s.done:
			return
		}
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := s.pool.Submit(Job{Name: name, Run: fn}); err != nil {
					s.log.Warn("scheduled job not queued", "job", name, "error", err)
				}
			case <-s.done:
				return
			}
		}
	}()
}
func (s *Scheduler) Stop() { s.once.Do(func() { close(s.done) }); s.wg.Wait() }
