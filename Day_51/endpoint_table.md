# Addis Eats API Endpoint Table

| Method | Path | Purpose | Expected success |
|---|---|---|---|
| GET | /health | Health check | 200 |
| GET | /menu | List dishes | 200 |
| GET | /menu/{id} | Get one dish | 200 |
| POST | /orders | Create an order | 201 |
| GET | /orders/{id} | Get an order | 200 |
| PATCH | /orders/{id} | Update order status | 200 |
