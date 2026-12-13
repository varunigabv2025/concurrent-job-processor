# GoTask - Concurrent Job Processing System

GoTask is a job processing system built using Go to explore concurrency. Instead of processing tasks one at a time, it uses a pool of workers to handle multiple jobs concurrently.

[Live Demo](https://concurrent-job-processor-3ic4.onrender.com)

## How it works

When a user submits a job, it enters a buffered channel. An available worker picks it up, processes it and updates its status. If a job fails, the worker retries it up to the configured limit.

The dashboard supports uppercase, lowercase, word count and reverse operations. These simple tasks are used to demonstrate how concurrent job processing works.

## Go concepts used

- Goroutines to run multiple workers concurrently.
- Buffered channels to queue jobs.
- Mutex and RWMutex to protect shared data.
- WaitGroup and context to manage graceful shutdown.
- REST APIs to submit jobs and track their progress.

The frontend uses HTML, CSS and JavaScript to display job statuses, worker activity and retry counts.

## Run locally

Use Go 1.27.3 or a compatible newer toolchain.

```sh
git clone https://github.com/varunigabv2025/concurrent-job-processor.git
cd concurrent-job-processor
go run .
```

Open http://localhost:8080 in your browser.

To see multiple workers in action, run:

```sh
go run . -workers 3 -queue 20 -retries 2 -delay 3s
```

Submit several jobs quickly to observe the queue and worker activity. Use the failure simulation option to test automatic retries.

## API endpoints

| Method | Endpoint | Purpose |
| --- | --- | --- |
| POST | `/jobs` | Submit a job |
| GET | `/jobs` | List jobs |
| GET | `/jobs/{id}` | Get job details |
| GET | `/workers` | View worker activity |
| GET | `/stats` | View job statistics |
| GET | `/health` | Check server health |

## Testing

```sh
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

## Deployment

The application is hosted on Render as a Go web service.

- Build command: `go build -o app .`
- Start command: `./app`
- Health check: `/health`

The server listens on `0.0.0.0` and reads the `PORT` environment variable, defaulting to 8080 when unset.

Jobs are stored in memory, so job history is lost when the server restarts. The free Render instance may take some time to start after inactivity. The dashboard has no authentication, so use non-sensitive sample text only.

[Code explanation and study notes](docs/code-explanation.md)
