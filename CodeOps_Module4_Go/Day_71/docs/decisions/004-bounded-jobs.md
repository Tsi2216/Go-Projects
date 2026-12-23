# ADR 004 — Bounded worker pool and best-effort notifications

Status: Accepted for non-critical notifications.

Background jobs use a bounded channel queue and fixed worker count. Queue saturation is visible as an error instead of spawning unlimited goroutines or slowing request handlers. A notification may be dropped if the queue is full; durable work belongs in a transactional outbox in Module 5.
