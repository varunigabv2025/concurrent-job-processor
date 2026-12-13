package worker

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/varunigabv2025/concurrent-job-processor/models"
	"github.com/varunigabv2025/concurrent-job-processor/store"
)

var (
	ErrFull   = errors.New("queue full, try again later")
	ErrClosed = errors.New("server shutting down")
)

type Activity struct {
	ID       int    `json:"id"`
	JobID    string `json:"job_id"`
	Finished int    `json:"finished"`
}

type Pool struct {
	jobs     *store.Store
	queue    chan models.Job
	attempts int
	delay    time.Duration
	mu       sync.Mutex
	workers  []Activity
	next     uint64
	closed   bool
	wg       sync.WaitGroup
	ctx      context.Context
	cancel   context.CancelFunc
}

func New(workers, capacity, retries int, delay time.Duration) (*Pool, error) {
	if workers < 1 || workers > 128 || capacity < 1 || capacity > 10000 ||
		retries < 0 || retries > 10 || delay < 0 || delay > time.Minute {
		return nil, errors.New("invalid pool settings: check -help for ranges")
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Pool{
		jobs: store.New(), queue: make(chan models.Job, capacity),
		attempts: retries + 1, delay: delay, ctx: ctx, cancel: cancel,
		workers: make([]Activity, workers),
	}
	p.wg.Add(workers)
	for i := range p.workers {
		p.workers[i].ID = i + 1
		go p.run(i)
	}
	return p, nil
}

func (p *Pool) Submit(r models.Request) (models.Job, error) {
	switch r.Type {
	case "uppercase", "lowercase", "word_count", "reverse":
	default:
		return models.Job{}, errors.New("type must be uppercase, lowercase, word_count or reverse")
	}
	if strings.TrimSpace(r.Payload) == "" || len(r.Payload) > 4096 {
		return models.Job{}, errors.New("payload must contain text and be at most 4096 bytes")
	}
	if r.FailFirst < 0 || r.FailFirst > p.attempts {
		return models.Job{}, fmt.Errorf("fail_first must be between 0 and %d", p.attempts)
	}

	// Only submitters and shutdown can send or close, under the same lock.
	// After the capacity check, consumers can only make more space.
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return models.Job{}, ErrClosed
	}
	if len(p.queue) == cap(p.queue) {
		return models.Job{}, ErrFull
	}
	p.next++
	j := models.Job{Request: r, ID: fmt.Sprintf("J%06d", p.next),
		Status: models.Pending, CreatedAt: time.Now().UTC()}
	p.jobs.Save(j)
	p.queue <- j
	return j, nil
}

func (p *Pool) run(i int) {
	defer p.wg.Done()
	for j := range p.queue {
		p.mu.Lock()
		p.workers[i].JobID = j.ID
		p.mu.Unlock()

		p.process(j)

		p.mu.Lock()
		p.workers[i].JobID = ""
		p.workers[i].Finished++
		p.mu.Unlock()
	}
}

func (p *Pool) process(j models.Job) {
	j.Status = models.Processing
	for j.Attempts < p.attempts && p.ctx.Err() == nil {
		j.Attempts++
		j.Retries = j.Attempts - 1
		p.jobs.Save(j)
		select {
		case <-p.ctx.Done():
		case <-time.After(p.delay):
		}
		if p.ctx.Err() != nil {
			break
		}
		if j.Attempts <= j.FailFirst {
			j.Error = fmt.Sprintf("simulated failure on attempt %d", j.Attempts)
			continue
		}
		j.Result = transform(j.Type, j.Payload)
		j.Status, j.Error = models.Completed, ""
		break
	}
	if j.Status != models.Completed {
		j.Status = models.Failed
		if p.ctx.Err() != nil {
			j.Error = "shutdown deadline exceeded"
		}
	}
	now := time.Now().UTC()
	j.CompletedAt = &now
	p.jobs.Save(j)
}

func transform(kind, text string) string {
	switch kind {
	case "uppercase":
		return strings.ToUpper(text)
	case "lowercase":
		return strings.ToLower(text)
	case "word_count":
		return strconv.Itoa(len(strings.Fields(text)))
	default: // Submit already validated the remaining type as reverse.
		r := []rune(text)
		for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
			r[a], r[b] = r[b], r[a]
		}
		return string(r)
	}
}

func (p *Pool) Get(id string) (models.Job, bool) { return p.jobs.Get(id) }
func (p *Pool) All() []models.Job                { return p.jobs.All() }
func (p *Pool) MaxAttempts() int                 { return p.attempts }

func (p *Pool) Workers() []Activity {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Activity(nil), p.workers...)
}

// Closing the channel lets workers drain accepted jobs. On timeout they
// skip remaining work but still publish terminal states before returning.
func (p *Pool) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.queue)
	}
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	defer p.cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		p.cancel()
		<-done
		return ctx.Err()
	}
}
