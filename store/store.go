package store

import (
	"sort"
	"sync"

	"github.com/varunigabv2025/concurrent-job-processor/models"
)

// Jobs are stored by value. A published completion time is never mutated.
type Store struct {
	mu   sync.RWMutex
	jobs map[string]models.Job
}

func New() *Store {
	return &Store{jobs: make(map[string]models.Job)}
}

func (s *Store) Save(j models.Job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[j.ID] = j
}

func (s *Store) Get(id string) (models.Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	return j, ok
}

func (s *Store) All() []models.Job {
	s.mu.RLock()
	out := make([]models.Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j)
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, k int) bool {
		return out[i].CreatedAt.After(out[k].CreatedAt)
	})
	return out
}
