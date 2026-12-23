# Verification results

Executed in the generated project folder on 19 December 2026.

| Check | Result |
|---|---|
| `go build ./...` | Passed |
| `go test -race ./...` | Passed |
| `go vet ./...` | Passed |
| `make verify` | Passed; 11 static audit checks passed |
| OpenAPI JSON parse | Passed |
| Postman collection JSON parse | Passed |
| `make api-test` against a running server | Passed; health, login, dish list, order create and order read |
| `make load` | Passed; 200 requests, 20 concurrent; 115 HTTP 200 and 85 HTTP 429; zero 5xx |
| `make shutdown` | Passed; graceful exit within the 20-second budget (reported 0 seconds at whole-second resolution) |

The load result is expected: the per-process limiter allows a bounded number of requests and responds with 429 under the burst. The Postman collection is included and its JSON was validated, but Newman was not run in this environment. The smoke scripts and Go tests are not a replacement for the instructor's complete Day 75 assessment suite.
