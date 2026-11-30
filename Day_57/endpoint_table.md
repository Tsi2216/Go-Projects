| Method | Path | Purpose | Success | Failures |
|---|---|---|---|---|
| GET | /v1/dishes | Paged dishes | 200 | 400 |
| GET | /v1/dishes/{id} | One dish | 200 | 404 |
| POST | /v1/orders | Create order | 201 | 400, 422 |
| GET | /v1/orders/{id} | One order | 200 | 404 |
| PATCH | /v1/orders/{id} | Update status | 200 | 400, 404, 409 |
| GET | /health | Health | 200 | - |
