# Addis Eats Backend — Day 71 Design

## 1. Scope

Addis Eats is a small food-ordering API for Addis Ababa. Customers browse a menu and place orders; restaurants manage dishes and prepare orders; couriers complete delivery. The design prioritises correct order totals, ownership, legal state transitions and a service that can be started and stopped predictably.

**Must:** public health and dish catalogue; demo login and token verification; customer order creation; role-scoped order listing and reading; legal order status changes; consistent validation and error responses; request logging and rate limiting; bounded background jobs; graceful shutdown.

**Should:** dish image upload; complaint submission and background classification; scheduled cleanup; OpenAPI and repeatable verification.

**Will not:** payment collection (the capstone models money but does not charge it); production identity management; external AI provider integration; durable PostgreSQL/outbox; distributed stream fan-out; malware scanning; multi-tenant scheduling locks. These require infrastructure or later module work not present in the supplied project.

## 2. Users and order transition table

Roles are `customer`, `restaurant`, and `courier`. A customer owns an order; the restaurant identified by `restaurant_id` prepares it; a courier is attached at pickup in this implementation.

| From | To | Customer | Restaurant | Courier |
|---|---|---:|---:|---:|
| pending | accepted | — | Allow | — |
| pending | cancelled (customer cancellation) | Allow | — | — |
| pending | cancelled (restaurant rejection) | — | Allow | — |
| accepted | preparing | — | Allow | — |
| preparing | on_the_way | — | — | Allow |
| on_the_way | delivered | — | — | Allow |
| delivered / cancelled | any state | Reject | Reject | Reject |

A well-formed but illegal transition returns 422. A caller who cannot see an order receives 404, so the API does not disclose whether another user's order exists.

## 3. Endpoint contract

The endpoint table is in `README.md` and the machine-readable contract is `docs/openapi.json`. Every endpoint has an access level and purpose. The two central writes are specified below.

### POST /v1/orders

Auth: customer. Request: `{ "area": "Bole", "items": [{ "dish_id": "d2", "quantity": 2 }] }`. The phone/user identity comes from the token; clients cannot submit a total or unit price. The server loads current dish prices, snapshots them on each order item, computes subtotal and fees, then returns 201 with `{ "data": order }` and a `Location` header. Failures: 400 malformed/unknown JSON; 401 missing or invalid token; 403 wrong role; 422 invalid area, empty items, invalid quantity, unavailable/unknown dish, or mixed restaurants; 429 rate limit; 500 store failure.

### PATCH /v1/orders/{id}

Auth: customer/restaurant/courier, subject to ownership and transition rules. Request: `{ "status": "cancelled" }`. The caller cannot set owner, courier, restaurant, price or total fields. Success returns 200 `{ "data": updatedOrder }`. Failures: 400 malformed JSON; 401 unauthenticated; 404 missing or not visible; 422 illegal state transition; 429 rate limit; 500 store failure. A successful update queues a best-effort notification; notification failure does not reverse the order update.

Status matrix: 200 read/update success; 201 created; 400 malformed request; 401 no identity; 403 wrong role; 404 absent or not yours; 422 valid JSON that violates validation/domain rules; 429 rate limit; 500 unexpected storage/server failure.

## 4. Data model and invariants

`User` has id, phone, role and password hash in a future persistent store. `Dish` has id, restaurant owner, name, integer `price_santim`, fasting/availability flags and optional image metadata. `Order` has user, optional courier, restaurant, area, state, fee components, total and timestamps. `OrderItem` is owned by its order and snapshots `unit_santim`. `Complaint` belongs to an order and user.

| Invariant | Enforcing layer | Violation |
|---|---|---|
| Order has at least one item | HTTP validation | 422 |
| Quantity is 1–20 | HTTP validation | 422 |
| Money is integer santim and non-negative | Domain construction / validation | 422 or compile-time type boundary |
| Total equals subtotal + delivery + service | Domain construction | Total is computed, not accepted |
| Each order uses one restaurant's dishes | Order validation | 422 |
| Only visible owner/role can read an order | Policy in transport | Concealed 404 |
| State changes follow transition table | `internal/order` | 422 |
| Dish writes are restricted to owning restaurant | Policy in transport | Concealed 404 |
| Order item prices remain historical snapshots | Order construction | Stored `unit_santim` |

The strongest structural invariant is that the API never accepts a client-supplied total: it computes the total from integer components.

## 5. Architecture and one traced request

Layers: transport/policy in `cmd/api`; domain types and transitions in `internal`; stores behind narrow boundaries; external services (local file storage, notifications and background jobs) behind service packages. Internal packages do not import `cmd/api`.

`POST /v1/orders` trace: (1) request ID and security middleware; (2) rate limiter; (3) bearer token verification; (4) role check for customer; (5) strict JSON decode; (6) validate area and item count; (7) load each dish and validate availability/restaurant; (8) snapshot prices and compute fees/total; (9) store order; (10) set `Location`; (11) best-effort background notification where applicable; (12) write the standard success envelope and request log.

## 6. Non-functional requirements and build plan

| Property | Target | Check |
|---|---|---|
| Local read latency | Under 50 ms in a quiet local run | API response-time measurement |
| Throughput sanity | 200 requests / 20 concurrent / no 5xx | `make load` |
| Race safety | No reported races in covered tests | `go test -race ./...` |
| Recovery | Panic in a job does not kill worker | `internal/jobs` tests |
| Shutdown | Exit within 20 seconds | `make shutdown` |
| Security baseline | Static audit passes; ownership and role tests pass | `make verify` and API tests |

Day 72: core resources, role-scoped list and transition table; done when `make verify` passes. Day 73: auth, security, uploads and complaint background job; done when API smoke tests and audit pass. Day 74: OpenAPI, README, decision records and demo rehearsal; done when a clean checkout can run from this README. Day 75: freeze, rehearse and review; no feature work.
