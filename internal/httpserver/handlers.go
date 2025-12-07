// Package httpserver provides HTTP handlers and routing for the Juno REST API.
// It exposes endpoints for submitting Scala code and retrieving job status.
package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/ThatScalaGuy/juno/internal/id"
	"github.com/ThatScalaGuy/juno/internal/jobs"
	"github.com/ThatScalaGuy/juno/internal/logging"
)

const (
	// nanoidLength is the expected length of nanoid-generated IDs.
	nanoidLength = 21
	// maxStderrResponseSize is the maximum size of stderr in API responses (10KB).
	maxStderrResponseSize = 10 * 1024
	// defaultJobsLimit is the default limit for job list queries.
	defaultJobsLimit = 100
	// maxJobsLimit is the maximum allowed limit for job list queries.
	maxJobsLimit = 1000
)

// nanoidPattern matches the nanoid alphabet: A-Za-z0-9_-
var nanoidPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func isValidJobID(id string) bool {
	if len(id) != nanoidLength {
		return false
	}
	return nanoidPattern.MatchString(id)
}

type Handlers struct {
	manager     *jobs.Manager
	maxCodeSize int64
	logger      logging.Logger
}

func NewHandlers(manager *jobs.Manager, maxCodeSize int64, logger logging.Logger) *Handlers {
	if maxCodeSize <= 0 {
		maxCodeSize = 100 * 1024 // fallback to 100KB default
	}
	if logger == nil {
		logger = logging.NewStdLogger(log.Default())
	}
	return &Handlers{manager: manager, maxCodeSize: maxCodeSize, logger: logger}
}

type SubmitResponse struct {
	ID string `json:"id"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func (h *Handlers) PostRoot(w http.ResponseWriter, r *http.Request) {
	ctx := h.bindRequestContext(w, r)

	if r.Method != http.MethodPost {
		h.writeError(ctx, w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	contentType := r.Header.Get("Content-Type")
	if contentType == "" || !strings.HasPrefix(strings.ToLower(contentType), "text/plain") {
		h.writeError(ctx, w, http.StatusUnsupportedMediaType, "content type must be text/plain")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxCodeSize)

	code, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			limitKB := float64(h.maxCodeSize) / 1024.0
			h.writeError(ctx, w, http.StatusRequestEntityTooLarge, fmt.Sprintf("code size exceeds %.0fKB limit", limitKB))
			return
		}
		h.writeError(ctx, w, http.StatusBadRequest, "failed to read request body")
		return
	}

	if len(strings.TrimSpace(string(code))) == 0 {
		h.writeError(ctx, w, http.StatusBadRequest, "code cannot be empty")
		return
	}

	kind := jobs.KindSource // default
	modeHeader := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Scala-Mode")))
	switch modeHeader {
	case "", "source":
		kind = jobs.KindSource
	case "script":
		kind = jobs.KindScript
	default:
		h.writeError(ctx, w, http.StatusBadRequest, "invalid X-Scala-Mode header: must be 'source' or 'script'")
		return
	}

	jobID, err := h.manager.Submit(ctx, string(code), kind)
	if err != nil {
		h.writeError(ctx, w, http.StatusInternalServerError, "failed to submit job")
		return
	}

	h.logger.Infof(ctx, "submitted job id=%s kind=%s size_bytes=%d", jobID, kind, len(code))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(SubmitResponse{ID: jobID})
}

func (h *Handlers) GetJob(w http.ResponseWriter, r *http.Request) {
	ctx := h.bindRequestContext(w, r)

	if r.Method != http.MethodGet {
		h.writeError(ctx, w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		h.writeError(ctx, w, http.StatusBadRequest, "job ID required")
		return
	}

	if !isValidJobID(path) {
		h.writeError(ctx, w, http.StatusBadRequest, "invalid job ID format")
		return
	}

	job, ok := h.manager.GetJob(ctx, path)
	if !ok {
		h.writeError(ctx, w, http.StatusNotFound, "job not found")
		return
	}

	h.logger.Infof(ctx, "job lookup id=%s status=%s", job.ID, job.Status)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(toJobResponseWithTruncation(job))
}

type JobsListResponse struct {
	Jobs      []JobResponse `json:"jobs"`
	Total     int           `json:"total"`
	Truncated bool          `json:"truncated"`
}

func (h *Handlers) GetJobs(w http.ResponseWriter, r *http.Request) {
	ctx := h.bindRequestContext(w, r)

	if r.Method != http.MethodGet {
		h.writeError(ctx, w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	limit := defaultJobsLimit
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		parsedLimit, err := strconv.Atoi(limitStr)
		if err != nil || parsedLimit < 1 {
			h.writeError(ctx, w, http.StatusBadRequest, "invalid limit parameter")
			return
		}
		limit = parsedLimit
		if limit > maxJobsLimit {
			limit = maxJobsLimit
		}
	}

	jobsList := h.manager.ListJobs(ctx)
	total := len(jobsList)
	truncated := false

	if len(jobsList) > limit {
		jobsList = jobsList[:limit]
		truncated = true
	}

	h.logger.Infof(ctx, "jobs list total=%d returned=%d truncated=%t", total, len(jobsList), truncated)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(JobsListResponse{
		Jobs:      toJobResponsesWithTruncation(jobsList),
		Total:     total,
		Truncated: truncated,
	})
}

func (h *Handlers) bindRequestContext(w http.ResponseWriter, r *http.Request) context.Context {
	ctx := r.Context()
	reqID := r.Header.Get("X-Request-ID")
	if reqID == "" {
		reqID = id.New()
	}
	ctx = logging.WithRequestID(ctx, reqID)
	w.Header().Set("X-Request-ID", reqID)
	return ctx
}

func (h *Handlers) writeError(ctx context.Context, w http.ResponseWriter, status int, message string) {
	if status >= http.StatusInternalServerError {
		h.logger.Errorf(ctx, "handler error status=%d message=%s", status, message)
	} else {
		h.logger.Infof(ctx, "handler response status=%d message=%s", status, message)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(ErrorResponse{Error: message})
}
