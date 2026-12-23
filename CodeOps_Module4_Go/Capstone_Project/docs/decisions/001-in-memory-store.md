# ADR 001 — In-memory stores for Module 4

Status: Accepted for the coursework capstone.

The supplied project has in-memory examples and the Day 71 design explicitly expects PostgreSQL to replace stores in Module 5. Store interfaces accept context and return domain types/errors so the persistence change stays behind the boundary. Data loss on process restart is an explicit limitation, not a production guarantee. The refresh-token registry is also in memory, so one-time rotation does not provide durable revocation across restarts.
