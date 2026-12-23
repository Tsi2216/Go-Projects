# Day 68 — Concurrency and Background Jobs

This exercise implements a bounded worker pool and a scheduler with cancellation and graceful shutdown. The package tests cover worker execution, queue behavior, scheduler lifecycle and cancellation.

Run:
```bash
go test -race ./...
```

The implementation is also included in the integrated capstone under `internal/jobs/`.
