# GoTask

GoTask is a single-process text job queue written in Go. Submit text, inspect a job by ID, or watch a pool of goroutines work through the queue in the embedded dashboard. The application uses the Go standard library and vanilla JavaScript. No database, package installation or frontend build is required.

## Start

Use Go 1.27.3 or a compatible newer toolchain as specified in go.mod.

```sh
git clone https://github.com/varunigabv2025/concurrent-job-processor.git
cd concurrent-job-processor
go run .
```

Open http://127.0.0.1:8080/ and submit a job. Press Ctrl+C to stop.
In GitHub Codespaces open **Code → Codespaces**, select your workspace, run `go run .` at the repository root, then open port 8080 from **Ports**. Keep it private. Use the terminal inside Codespaces for the curl examples.

For a visible backlog, run `go run . -workers 2 -queue 8 -retries 2 -delay 2s -grace 20s` and submit several jobs quickly. Set `-delay 0` to remove demo latency.

| Flag | Default | Meaning |
|---|---|---|
| -addr | 0.0.0.0:8080 | Overrides PORT and the default bind address |
| -workers | 3 | Concurrent workers, 1–128 |
| -queue | 64 | Waiting slots, 1–10000 |
| -retries | 2 | Extra attempts after the first, 0–10 |
| -delay | 350ms | Artificial latency per attempt, 0–1m |
| -grace | 15s | Positive shutdown budget shared by HTTP and workers |

## Deploy on Render

Create a Go Web Service from the main branch at the repository root.

- Build command: `go build -o app .`
- Start command: `./app`
- Health check path: `/health`

GoTask listens on all interfaces at `0.0.0.0:$PORT`. An unset or empty PORT defaults to 8080. Omit `-addr` on Render so the assigned port takes effect. Other flags still work. Check `/health` for HTTP 200 and open `/` for the dashboard.

For local-only access use `go run . -addr 127.0.0.1:8080`. Public deployments expose all job data without authentication. Use sample text only.

## Architecture

```mermaid
flowchart TD
  UI[Dashboard or curl] --> API[HTTP handlers]
  API -->|Submit| P[Pool admission lock]
  P -->|Save Pending| S[(In-memory job map)]
  P --> Q[Buffered channel]
  Q --> A[Worker 1]
  Q --> B[Worker 2 to N]
  A --> T[Transform and retry locally]
  B --> T
  T -->|Processing and terminal updates| S
  API -->|Read snapshots| S
  API -->|Activity| P
```

- **Goroutines and channels** — A fixed number of workers range over one buffered queue. Every accepted value is consumed by one worker. A full queue rejects new submissions immediately.
- **Mutex** — A pool mutex serializes ID generation, queue admission, channel closure and worker activity updates. An independent RWMutex protects the map. Sorting and processing happen outside the store lock.
- **Retries** — Jobs move from Pending to Processing, then Completed or Failed. The same worker retries without filling the queue. A retry increments the retry count when the next attempt starts. A success clears the prior error. With the default settings, fail_first 1 succeeds on attempt two and 3 fails permanently. The transformations themselves are deterministic.
- **Context and WaitGroup** — SIGINT or SIGTERM stops HTTP admission first. Closing the queue lets workers drain buffered jobs. The WaitGroup joins all workers. When the shared deadline expires, cancellation interrupts delays and workers mark unfinished jobs Failed, including queued jobs that never attempted work. Final bookkeeping can extend slightly beyond the deadline.

## JSON API

| Method | Path | Success | Response |
|---|---|---|---|
| POST | /jobs | 202 | Pending job snapshot and Location header |
| GET | /jobs | 200 | Newest-first array of jobs |
| GET | /jobs/{id} | 200 | Current job or 404 |
| GET | /workers | 200 | Array of worker IDs, active job IDs and finished counts |
| GET | /health | 200 | Process liveness |
| GET | /stats | 200 | Status totals, retries and maximum attempts |

```sh
base=http://127.0.0.1:8080
curl -i "$base/jobs" -H 'Content-Type: application/json' \
  -d '{"type":"uppercase","payload":"Go task","fail_first":1}'
curl "$base/jobs/J000001"
curl "$base/jobs"
curl "$base/workers"
curl "$base/health"
curl "$base/stats"
```

Use the ID returned by POST. Allowed types are `uppercase`, `lowercase`, `word_count` (whitespace-separated tokens returned as text) and `reverse` (Unicode code points). Send one JSON object, at most 32 KiB. Payload must be nonblank and at most 4096 bytes. Optional `fail_first` is an integer from zero to the configured maximum attempts.

Illustrative GET response after the retry succeeds:

```json
{"type":"uppercase","payload":"Go task","fail_first":1,"id":"J000001","status":"Completed","attempts":2,"retries":1,"result":"GO TASK","error":"","created_at":"2026-12-13T08:00:00Z","completed_at":"2026-12-13T08:00:00.7Z"}
```

The POST snapshot has zero attempts and retries, empty result and error, and null completed_at. Both terminal states set completed_at. Example stats:

```json
{"Pending":0,"Processing":0,"Completed":1,"Failed":0,"total":1,"retries":1,"max_attempts":3}
```

An idle worker looks like `{"id":1,"job_id":"","finished":1}`. Health returns `{"status":"ok"}`.
Errors use `{"error":"job not found"}` or another descriptive message. Codes include 400 invalid input, 404 missing job or route, 405 wrong method, 413 oversized body, 415 wrong content type, 429 full queue (Retry-After: 1), and 503 pool closed.

## Files

| Path | Purpose |
|---|---|
| main.go | Flags, embedded dashboard, server and signals |
| models/job.go | API input and job lifecycle data |
| store/ | Concurrent storage and snapshot tests |
| worker/ | Pool, transformations and lifecycle tests |
| api/ | REST handlers and HTTP tests |
| web/ | HTML, CSS and JavaScript |
| scripts/smoke.sh | Live HTTP checks on port 18081 |
| docs/code-explanation.md | [Study guide and viva questions](docs/code-explanation.md) |

## Validation

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go build ./...
bash scripts/smoke.sh
```

The race detector needs a supported platform with cgo and a C compiler. The smoke script needs Bash, curl, grep and a free port 18081. For a browser check, submit reverse with input abc and Fail first 1. Verify cba and one retry. Choose Always fail and verify Failed with two retries under defaults. Resize the browser and check that the history scrolls horizontally. Stop the server to verify the offline warning.

## Limitations

Jobs and process-local sequential IDs reset on restart. The queue is bounded but retained history grows without eviction. List and stats read the full history. Dashboard requests poll independently every second, so counters can briefly differ from rows and fast jobs may finish between polls. Reversal does not preserve multi-code-point grapheme clusters. There is no authentication, persistence, distributed scheduling or rate limiting. Use private access and non-sensitive sample text.
