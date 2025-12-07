// Package logging provides a minimal logging interface with request ID propagation.
// It supports context-aware logging to trace requests across components.
package logging

import (
	"context"
	"log"
)

type ctxKey string

const requestIDKey ctxKey = "request-id"

type Logger interface {
	Infof(ctx context.Context, format string, args ...any)
	Errorf(ctx context.Context, format string, args ...any)
}

type StdLogger struct {
	base *log.Logger
}

func NewStdLogger(base *log.Logger) *StdLogger {
	if base == nil {
		base = log.Default()
	}
	return &StdLogger{base: base}
}

func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

func Detach(ctx context.Context) context.Context {
	rid := RequestID(ctx)
	if rid == "" {
		return context.Background()
	}
	return WithRequestID(context.Background(), rid)
}

func prefix(format string, reqID string) string {
	if reqID == "" {
		return format
	}
	return "[req=" + reqID + "] " + format
}

func (l *StdLogger) Infof(ctx context.Context, format string, args ...any) {
	l.base.Printf(prefix(format, RequestID(ctx)), args...)
}

func (l *StdLogger) Errorf(ctx context.Context, format string, args ...any) {
	l.base.Printf(prefix(format, RequestID(ctx)), args...)
}
