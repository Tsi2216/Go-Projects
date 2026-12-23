# Capstone demonstration — Addis Eats API

## Before the demonstration

1. Open the `Capstone_Project` directory.
2. Set a local demo secret: `JWT_SECRET` must be at least 32 characters.
3. Run `make verify` and keep the terminal output available.
4. Start the service with `go run ./cmd/api`.

## Ten-minute walkthrough

**Minute 0–1: What the service does**

Introduce Addis Eats as a small food-ordering API. Explain the three roles: customer, restaurant and courier.

**Minute 1–2: Project structure**

Show `cmd/api` for HTTP setup and `internal/` for authentication, menu, order and background-job packages. Mention that the current stores are in memory.

**Minute 2–4: Customer flow**

Use `requests.http` or the Postman collection to log in as the customer, browse dishes and place an order. Point out that the server calculates the order totals.

**Minute 4–6: Order lifecycle and access rules**

Show the order being read by its owner and explain role/ownership checks. Demonstrate legal status transitions with restaurant and courier accounts.

**Minute 6–7: Validation and errors**

Show one invalid request and explain the response envelope and validation feedback.

**Minute 7–8: Background work**

Show the bounded worker pool and scheduler tests in `internal/jobs`. Explain how cancellation and shutdown are handled.

**Minute 8–9: Verification**

Run `make verify`. Explain what the tests cover and distinguish automated tests from a full production security or load assessment.

**Minute 9–10: Limitations and next steps**

Be clear that persistence is in memory, the stream endpoint is a one-shot SSE snapshot, malware scanning is not configured, and external AI classification is not integrated. Describe database persistence and production hardening as next steps.
