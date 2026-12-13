package store

import (
	"strconv"
	"sync"
	"testing"

	"github.com/varunigabv2025/concurrent-job-processor/models"
)

func TestConcurrentSnapshots(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := strconv.Itoa(i)
			s.Save(models.Job{ID: id})
			s.All()
			if j, ok := s.Get(id); !ok || j.ID != id {
				t.Error(id)
			}
		}()
	}
	wg.Wait()
	if len(s.All()) != 50 {
		t.Fatal("lost updates")
	}
}
