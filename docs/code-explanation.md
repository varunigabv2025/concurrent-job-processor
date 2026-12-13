# GoTask study guide

## Trace a single submission

1. **main.go** reads flags, validates settings, constructs a pool and mounts API and embedded files. The HTTP server runs in a goroutine so main can wait for a signal or a listener failure. A buffered error channel lets the listener return during shutdown.
2. **models/job.go** defines a string status and a Request embedded in Job. Embedding keeps the JSON flat. A pointer to the completion time represents null until a job finishes. The initial response is a copy and remains Pending even if processing starts immediately.
3. **api/handler.go** matches HTTP methods and paths. The POST handler limits body size before decoding, rejects unknown keys and checks for trailing JSON. It converts pool errors to HTTP codes. GET handlers serialize snapshots. Stats are derived from jobs to avoid another set of mutable counters.
4. **worker/pool.go** validates the operation, input and failure budget. Submit holds the same lock used by Shutdown. While the lock is held no other sender can take the last slot or close the channel. Receivers can only free capacity. Saving Pending first prevents a fast worker from having its result overwritten by admission.
5. **store/store.go** maps IDs to job values. Save takes an exclusive lock. Get and All take read locks. All copies values before releasing the lock and sorting. Completion timestamps are treated as immutable. Workers never hold the store lock while sleeping or transforming text.
6. **worker/pool.go** starts one goroutine per worker, recording the active job before processing. Each attempt publishes Processing, waits for the demo delay or cancellation, then simulates a failure or transforms text. The worker writes a terminal snapshot, clears its activity and increments finished. A single worker owns each accepted job until it finishes.
7. **web/index.html** supplies the form, counters, activity panel and table. **web/style.css** changes the grid for small screens. **web/app.js** fetches three snapshots in parallel, submits JSON and rebuilds the table using textContent so submitted markup stays text. A generation counter prevents stale polls from overwriting a newer refresh. The failure selector respects max_attempts.
8. **main.go and worker/pool.go** share a shutdown budget. HTTP stops accepting connections before the pool closes. A cancelled worker still consumes remaining queued values to publish failure records. Each worker defers Done. Shutdown waits for all workers before returning.

## Tests to study

- **store/store_test.go** overlaps reads and writes and checks for missing keys.
- **worker/pool_test.go** checks transforms, Unicode, retry counts, concurrent producers, immediate cancellation, queue limits and concurrent shutdown. A long artificial delay makes the first worker observable without waiting a minute.
- **api/handler_test.go** uses httptest recorders with the real pool and drains it before checking terminal state.
- **scripts/smoke.sh** builds a temporary binary and checks HTTP responses, assets, a real retry and SIGTERM. It does not execute JavaScript.

## Viva questions

**Why return 202?** The server has accepted work. The client must read the job later to learn the outcome.

**What limits parallel work?** The worker count. Queue capacity limits waiting jobs separately. Four workers and eight buffered slots allow up to twelve active or waiting jobs.

**Does FIFO imply completion order?** No. Workers receive queued values in order, but retries and scheduling change when they finish.

**Why protect a map if channels are safe?** The channel synchronizes delivery. Concurrent API readers and workers access a separate map that requires its own synchronization.

**Why not send a failed job back into the queue?** All workers could block on a full queue while nobody receives. Local bounded retries avoid that deadlock, at the cost of occupying a worker longer.

**How many attempts do two retries allow?** Three. The first attempt is not a retry.

**What prevents a send on a closed channel?** Submit and Shutdown use the same lock. Shutdown sets closed before closing and every sender checks it inside the lock.

**Why register workers before launching them?** Wait must see the full worker count. Each goroutine decrements it exactly once on exit.

**What happens if the deadline expires?** The internal context wakes waiting workers. They mark interrupted or queued jobs Failed. A never-started job can have zero attempts.

**Why use runes?** Reversing UTF-8 bytes can corrupt characters. Runes preserve code points, though combined characters may still separate.

**Does a clean race run prove correctness?** No. The detector only observes paths and schedules exercised during that run.

**How would you support restarts?** Persist requests and transitions, use durable unique IDs, and define recovery and idempotency rules for work interrupted mid-attempt.
