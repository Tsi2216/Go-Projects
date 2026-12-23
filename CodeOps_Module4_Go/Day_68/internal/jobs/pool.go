package jobs

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

var ErrQueueFull = errors.New("background job queue is full")

type Job struct {
	Name    string
	Run     func(context.Context) error
	Retries int
}
type Pool struct {
	jobs   chan Job
	wg     sync.WaitGroup
	log    *slog.Logger
	mu     sync.Mutex
	closed bool
}

func New(workers, queue int, logger *slog.Logger) *Pool {
	if workers < 1 {
		workers = 1
	}
	if queue < 1 {
		queue = 1
	}
	if logger == nil {
		logger = slog.Default()
	}
	p := &Pool{jobs: make(chan Job, queue), log: logger}
	for i := 0; i < workers; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for j := range p.jobs {
				p.run(j)
			}
		}()
	}
	return p
}
func (p *Pool) Submit(j Job) error {
	if j.Run == nil {
		return errors.New("job function is required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("job pool is closed")
	}
	select {
	case p.jobs <- j:
		return nil
	default:
		return ErrQueueFull
	}
}
func (p *Pool) run(j Job) {
	defer func() {
		if v := recover(); v != nil {
			p.log.Error("background job panic", "job", j.Name, "panic", v)
		}
	}()
	delay := time.Second
	for attempt := 0; attempt <= j.Retries; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := j.Run(ctx)
		cancel()
		if err == nil {
			return
		}
		p.log.Warn("background job failed", "job", j.Name, "attempt", attempt+1, "error", err)
		if attempt < j.Retries {
			time.Sleep(delay + time.Duration(rand.Int64N(int64(delay/2+1))))
			delay *= 2
		}
	}
}
func (p *Pool) CloseAndWait() {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
	p.mu.Unlock()
	p.wg.Wait()
}
func (p *Pool) Depth() int { return len(p.jobs) }
