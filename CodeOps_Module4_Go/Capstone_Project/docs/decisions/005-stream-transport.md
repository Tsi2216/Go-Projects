# ADR 005 — One-shot SSE snapshot instead of WebSocket hub

Status: Deferred / implementation compromise.

Day 71 describes a WebSocket order stream and Day 70 identifies the original hub as process-local. The provided source archive did not contain a WebSocket dependency or hub. To avoid silently claiming a WebSocket implementation, this capstone exposes a one-shot SSE snapshot and documents that live subscriptions and multi-instance fan-out remain unfinished.
