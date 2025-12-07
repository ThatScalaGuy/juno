// Package storage provides data persistence implementations for job storage.
// Currently includes an in-memory store suitable for single-instance deployments.
package storage

import (
	"sort"
	"sync"

	"github.com/ThatScalaGuy/juno/internal/jobs"
)

// MemoryStore is an in-memory implementation of jobs.Store.
type MemoryStore struct {
	mu   sync.RWMutex
	jobs map[string]*jobs.Job
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		jobs: make(map[string]*jobs.Job),
	}
}

func (s *MemoryStore) Create(job *jobs.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = job
	return nil
}

func (s *MemoryStore) Update(job *jobs.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = job
	return nil
}

func (s *MemoryStore) Get(id string) (*jobs.Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, false
	}
	// Return a copy to avoid race conditions
	copy := *job
	return &copy, true
}

func (s *MemoryStore) List() []*jobs.Job {
	s.mu.RLock()
	defer s.mu.RUnlock()

	jobsCopy := make([]*jobs.Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		copy := *job
		jobsCopy = append(jobsCopy, &copy)
	}

	sort.Slice(jobsCopy, func(i, j int) bool {
		return jobsCopy[i].StartedAt.After(jobsCopy[j].StartedAt)
	})

	return jobsCopy
}

func (s *MemoryStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, id)
}
