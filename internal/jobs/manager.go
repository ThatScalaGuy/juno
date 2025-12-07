// Package jobs provides job lifecycle management for Scala code execution.
// It handles job creation, execution, status tracking, and cleanup of
// completed jobs.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/ThatScalaGuy/juno/internal/id"
	"github.com/ThatScalaGuy/juno/internal/logging"
)

type Manager struct {
	store         Store
	runner        Runner
	timeout       time.Duration
	logger        logging.Logger
	maxConcurrent int
	sem           chan struct{}
}

// DefaultMaxConcurrent is the default maximum number of concurrent job executions.
const DefaultMaxConcurrent = 10

func NewManager(store Store, runner Runner, timeout time.Duration, maxConcurrent int, logger logging.Logger) *Manager {
	if logger == nil {
		logger = logging.NewStdLogger(log.Default())
	}
	if maxConcurrent <= 0 {
		maxConcurrent = DefaultMaxConcurrent
	}
	return &Manager{
		store:         store,
		runner:        runner,
		timeout:       timeout,
		logger:        logger,
		maxConcurrent: maxConcurrent,
		sem:           make(chan struct{}, maxConcurrent),
	}
}

func (m *Manager) Submit(ctx context.Context, code string, kind JobKind) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	if logging.RequestID(ctx) == "" {
		ctx = logging.WithRequestID(ctx, id.New())
	}

	if kind == "" {
		kind = KindSource
	}

	jobID := id.New()
	now := time.Now()

	job := &Job{
		ID:        jobID,
		Kind:      kind,
		Status:    StatusRunning,
		StartedAt: now,
	}

	if err := m.store.Create(job); err != nil {
		return "", fmt.Errorf("create job %s: %w", jobID, err)
	}

	execCtx := logging.Detach(ctx)
	go m.execute(execCtx, jobID, code, kind)

	m.logger.Infof(ctx, "job created id=%s kind=%s", jobID, kind)

	return jobID, nil
}

func (m *Manager) GetJob(ctx context.Context, jobID string) (*Job, bool) {
	m.logger.Infof(ctx, "get job id=%s", jobID)
	return m.store.Get(jobID)
}

func (m *Manager) ListJobs(ctx context.Context) []*Job {
	m.logger.Infof(ctx, "list jobs")
	return m.store.List()
}

func (m *Manager) execute(ctx context.Context, jobID, code string, kind JobKind) {
	// Acquire semaphore to limit concurrent executions
	m.sem <- struct{}{}
	defer func() { <-m.sem }()

	ctx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	start := time.Now()

	result := m.runner.Run(ctx, code, string(kind))

	now := time.Now()
	job, ok := m.store.Get(jobID)
	if !ok {
		m.logger.Errorf(ctx, "job missing during update id=%s", jobID)
		return // Job was deleted
	}

	job.Stdout = result.Stdout
	job.Stderr = result.Stderr
	job.ExitCode = &result.ExitCode
	job.CompletedAt = &now
	job.Truncated = result.Truncated

	if errors.Is(result.Err, context.DeadlineExceeded) {
		job.Status = StatusTimeout
		job.Error = fmt.Sprintf("execution exceeded %s time limit", m.timeout)
	} else if result.Err != nil {
		job.Status = StatusFailed
		job.Error = result.Err.Error()
	} else if result.ExitCode != 0 {
		job.Status = StatusFailed
	} else {
		job.Status = StatusSucceeded
	}

	m.store.Update(job)
	m.logger.Infof(ctx, "job completed id=%s status=%s duration=%s exit=%d truncated=%t", jobID, job.Status, time.Since(start).Round(time.Millisecond), result.ExitCode, result.Truncated)
}

func (m *Manager) StartCleanup(ctx context.Context, retention, interval time.Duration) {
	if retention <= 0 || interval <= 0 {
		m.logger.Infof(ctx, "cleanup disabled retention=%s interval=%s", retention, interval)
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				m.logger.Infof(logging.Detach(ctx), "cleanup stopped: %v", ctx.Err())
				return
			case <-ticker.C:
				tickCtx := logging.WithRequestID(logging.Detach(ctx), id.New())
				m.runCleanup(tickCtx, retention)
			}
		}
	}()
}

func (m *Manager) runCleanup(ctx context.Context, retention time.Duration) {
	jobs := m.store.List()
	now := time.Now()
	deleted := 0

	for _, job := range jobs {
		if !isTerminal(job.Status) {
			continue
		}

		completedAt := job.CompletedAt
		if completedAt == nil {
			t := job.StartedAt
			completedAt = &t
		}
		if completedAt.IsZero() {
			continue
		}

		if now.Sub(*completedAt) >= retention {
			m.store.Delete(job.ID)
			deleted++
		}
	}

	m.logger.Infof(ctx, "cleanup tick checked=%d deleted=%d retention=%s", len(jobs), deleted, retention)
}

func isTerminal(status JobStatus) bool {
	return status == StatusSucceeded || status == StatusFailed || status == StatusTimeout
}
