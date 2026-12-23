# ADR 002 — Integer santim and server-calculated totals

Status: Accepted.

Prices and fees use integer santim to avoid floating-point rounding. Each order item snapshots its unit price. The server calculates subtotal, delivery fee, service fee and total; the request body never supplies a total.
