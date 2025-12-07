package jobs

import "time"

// JobStatus represents the current state of a job.
type JobStatus string

const (
	// StatusPending indicates the job is queued but not yet started.
	StatusPending JobStatus = "pending"
	// StatusRunning indicates the job is currently executing.
	StatusRunning JobStatus = "running"
	// StatusSucceeded indicates the job completed successfully with exit code 0.
	StatusSucceeded JobStatus = "succeeded"
	// StatusFailed indicates the job completed with a non-zero exit code or error.
	StatusFailed JobStatus = "failed"
	// StatusTimeout indicates the job exceeded its maximum execution time.
	StatusTimeout JobStatus = "timeout"
)

// JobKind represents the type of Scala code being executed.
type JobKind string

const (
	// KindSource indicates standard Scala source code (.scala file).
	KindSource JobKind = "source"
	// KindScript indicates a Scala script (.sc file).
	KindScript JobKind = "script"
)

// Job represents a scala-cli execution job.
type Job struct {
	// ID is the unique identifier for this job.
	ID string `json:"id"`
	// Kind indicates the type of Scala code (source or script).
	Kind JobKind `json:"kind"`
	// Status is the current execution state of the job.
	Status JobStatus `json:"status"`
	// Stdout contains the captured standard output from the execution.
	Stdout string `json:"stdout"`
	// Stderr contains the captured standard error from the execution.
	Stderr string `json:"stderr,omitempty"`
	// ExitCode is the process exit code, nil if not yet completed.
	ExitCode *int `json:"exitCode,omitempty"`
	// StartedAt is the timestamp when job execution began.
	StartedAt time.Time `json:"startedAt"`
	// CompletedAt is the timestamp when job execution finished, nil if still running.
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	// Error contains any error message if the job failed.
	Error string `json:"error,omitempty"`
	// Truncated indicates whether stdout/stderr was truncated due to size limits.
	Truncated bool `json:"truncated,omitempty"`
}
