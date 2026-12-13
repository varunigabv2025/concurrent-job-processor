package worker

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/varunigabv2025/concurrent-job-processor/models"
)

func pool(t *testing.T, n, capacity int, delay time.Duration) *Pool {
	t.Helper()
	p, err := New(n, capacity, 2, delay)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		p.Shutdown(ctx)
	})
	return p
}

func TestProcessing(t *testing.T) {
	p := pool(t, 3, 10, 0)
	for i, c := range []struct {
		kind, input, want string
		fail              int
	}{
		{"uppercase", "hello", "HELLO", 0},
		{"lowercase", "GO", "go", 1},
		{"word_count", "a  b\nc", "3", 2},
		{"reverse", "a界🙂", "🙂界a", 0},
		{"uppercase", "oops", "", 3},
	} {
		j, err := p.Submit(models.Request{Type: c.kind, Payload: c.input, FailFirst: c.fail})
		if err != nil || j.Status != models.Pending || j.CompletedAt != nil {
			t.Fatal(j, err)
		}
		id := j.ID
		t.Cleanup(func() {
			// The pool is drained before the test returns.
			got, ok := p.Get(id)
			if !ok || got.Result != c.want || got.CompletedAt == nil || got.CompletedAt.Before(got.CreatedAt) {
				t.Errorf("case %d: %+v", i, got)
			}
			if c.fail == 3 {
				if got.Status != models.Failed || got.Error == "" || got.Attempts != 3 || got.Retries != 2 {
					t.Error(got)
				}
			} else if got.Status != models.Completed || got.Error != "" || got.Retries != c.fail || got.Attempts != c.fail+1 {
				t.Error(got)
			}
		})
	}
	if err := p.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentSubmission(t *testing.T) {
	p := pool(t, 4, 100, 0)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j, err := p.Submit(models.Request{Type: "uppercase", Payload: fmt.Sprint(i)})
			if err != nil {
				t.Error(err)
			}
			p.All()
			p.Workers()
			p.Get(j.ID)
		}()
	}
	wg.Wait()
	p.Shutdown(context.Background())
	jobs := p.All()
	if len(jobs) != 100 {
		t.Fatal(len(jobs))
	}
	for _, j := range jobs {
		if j.Status != models.Completed || j.Result != j.Payload || j.Attempts != 1 {
			t.Error(j)
		}
	}
}

func TestDeadlineAndCapacity(t *testing.T) {
	p := pool(t, 1, 1, time.Minute)
	r := models.Request{Type: "reverse", Payload: "a"}
	first, err := p.Submit(r)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(3 * time.Second)
	for {
		j, _ := p.Get(first.ID)
		if j.Status == models.Processing {
			break
		}
		if time.Now().After(until) {
			t.Fatal("worker did not start")
		}
		time.Sleep(time.Millisecond)
	}
	second, err := p.Submit(r)
	if err != nil || second.Status != models.Pending || p.Workers()[0].JobID != first.ID {
		t.Fatal(second, err)
	}
	if _, err := p.Submit(r); err != ErrFull {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p.Shutdown(ctx) != context.Canceled {
		t.Fatal("expected cancellation")
	}
	if _, err := p.Submit(r); err != ErrClosed {
		t.Fatal(err)
	}
	for _, j := range p.All() {
		if j.Status != models.Failed || j.Error == "" || j.CompletedAt == nil {
			t.Error(j)
		}
	}
}

func TestSubmitDuringShutdown(t *testing.T) {
	p := pool(t, 2, 50, time.Millisecond)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := p.Submit(models.Request{Type: "reverse", Payload: "ok"})
			if err != nil && err != ErrClosed {
				t.Error(err)
			}
		}()
	}
	p.Shutdown(context.Background())
	wg.Wait()
	for _, j := range p.All() {
		if j.Status != models.Completed {
			t.Error(j)
		}
	}
}
