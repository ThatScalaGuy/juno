package httpserver

import (
	"strings"
	"time"

	"github.com/ThatScalaGuy/juno/internal/jobs"
)

// JobResponse is the API response representation of a job.
type JobResponse struct {
	ID          string         `json:"id"`
	Kind        jobs.JobKind   `json:"kind"`
	Status      jobs.JobStatus `json:"status"`
	StdoutLines []string       `json:"stdoutLines"`
	StderrLines []string       `json:"stderrLines,omitempty"`
	ExitCode    *int           `json:"exitCode,omitempty"`
	StartedAt   time.Time      `json:"startedAt"`
	CompletedAt *time.Time     `json:"completedAt,omitempty"`
	Error       string         `json:"error,omitempty"`
	Truncated   bool           `json:"truncated,omitempty"`
}

func splitLines(s string) []string {
	if s == "" {
		return []string{}
	}

	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func ToJobResponse(job *jobs.Job) JobResponse {
	return JobResponse{
		ID:          job.ID,
		Kind:        job.Kind,
		Status:      job.Status,
		StdoutLines: splitLines(job.Stdout),
		StderrLines: splitLines(job.Stderr),
		ExitCode:    job.ExitCode,
		StartedAt:   job.StartedAt,
		CompletedAt: job.CompletedAt,
		Error:       job.Error,
		Truncated:   job.Truncated,
	}
}

func ToJobResponses(jobsList []*jobs.Job) []JobResponse {
	responses := make([]JobResponse, len(jobsList))
	for i, job := range jobsList {
		responses[i] = ToJobResponse(job)
	}
	return responses
}

func toJobResponseWithTruncation(job *jobs.Job) JobResponse {
	stderr := job.Stderr
	if len(stderr) > maxStderrResponseSize {
		stderr = stderr[:maxStderrResponseSize]
	}
	return JobResponse{
		ID:          job.ID,
		Kind:        job.Kind,
		Status:      job.Status,
		StdoutLines: splitLines(job.Stdout),
		StderrLines: splitLines(stderr),
		ExitCode:    job.ExitCode,
		StartedAt:   job.StartedAt,
		CompletedAt: job.CompletedAt,
		Error:       job.Error,
		Truncated:   job.Truncated,
	}
}

func toJobResponsesWithTruncation(jobsList []*jobs.Job) []JobResponse {
	responses := make([]JobResponse, len(jobsList))
	for i, job := range jobsList {
		responses[i] = toJobResponseWithTruncation(job)
	}
	return responses
}
