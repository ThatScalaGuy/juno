// Package process provides functionality for executing Scala code via scala-cli.
// It handles process creation, output capture with size limits, and execution
// timeout management.
package process

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/ThatScalaGuy/juno/internal/logging"
)

const (
	// DefaultMaxOutputSize is the maximum size of stdout/stderr to capture (10 MB).
	DefaultMaxOutputSize = 10 * 1024 * 1024
	// DefaultCommand is the default command to run Scala code.
	DefaultCommand = "scala-cli"
)

var (
	// DefaultArgs are the default arguments for the scala-cli command.
	DefaultArgs = []string{"run", "."}
)

// Result holds the output of a scala-cli execution.
type Result struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	Truncated bool
	Err       error
}

// RunnerConfig holds configuration for the process Runner.
type RunnerConfig struct {
	// Command is the executable to run (default: "scala-cli").
	Command string
	// Args are the arguments to pass to the command (default: ["run", "."]).
	Args []string
	// MaxOutputSize is the maximum size of stdout/stderr to capture in bytes.
	MaxOutputSize int
}

// Runner executes Scala code via scala-cli.
type Runner struct {
	command       string
	args          []string
	maxOutputSize int
	logger        logging.Logger
}

func NewRunner(maxOutputSize int, logger logging.Logger) *Runner {
	return NewRunnerWithConfig(RunnerConfig{
		MaxOutputSize: maxOutputSize,
	}, logger)
}

func NewRunnerWithConfig(cfg RunnerConfig, logger logging.Logger) *Runner {
	if cfg.Command == "" {
		cfg.Command = DefaultCommand
	}
	if len(cfg.Args) == 0 {
		cfg.Args = DefaultArgs
	}
	if cfg.MaxOutputSize <= 0 {
		cfg.MaxOutputSize = DefaultMaxOutputSize
	}
	if logger == nil {
		logger = logging.NewStdLogger(nil)
	}
	return &Runner{
		command:       cfg.Command,
		args:          cfg.Args,
		maxOutputSize: cfg.MaxOutputSize,
		logger:        logger,
	}
}

// allowedEnvVars is the whitelist of environment variables passed to scala-cli.
var allowedEnvVars = []string{
	"HOME",
	"PATH",
	"JAVA_HOME",
	"COURSIER_CACHE",
	"CS_CACHE",
	"USER",
	"LANG",
	"LC_ALL",
}

func filteredEnv() []string {
	var env []string
	for _, key := range allowedEnvVars {
		if val := os.Getenv(key); val != "" {
			env = append(env, key+"="+val)
		}
	}
	return env
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (lb *limitedBuffer) Write(p []byte) (n int, err error) {
	remaining := lb.limit - lb.buf.Len()
	if remaining <= 0 {
		lb.truncated = true
		return len(p), nil // Discard but report success
	}
	if len(p) > remaining {
		lb.truncated = true
		p = p[:remaining]
	}
	return lb.buf.Write(p)
}

func (lb *limitedBuffer) String() string {
	return lb.buf.String()
}

func (r *Runner) Run(ctx context.Context, code string, kind string) Result {
	start := time.Now()
	r.logger.Infof(ctx, "scala-cli run start kind=%s max_output_bytes=%d", kind, r.maxOutputSize)

	// Create temp directory for the Scala file
	tmpDir, err := os.MkdirTemp("", "juno-scala-*")
	if err != nil {
		r.logger.Errorf(ctx, "failed to create temp dir: %v", err)
		return Result{Err: err}
	}
	defer os.RemoveAll(tmpDir)

	filename := "main.scala"
	if kind == "script" {
		filename = "main.sc"
	}

	// Write the Scala code to a file
	scalaFile := filepath.Join(tmpDir, filename)
	if err := os.WriteFile(scalaFile, []byte(code), 0644); err != nil {
		r.logger.Errorf(ctx, "failed to write scala file: %v", err)
		return Result{Err: err}
	}

	cmd := exec.CommandContext(ctx, r.command, r.args...)
	cmd.Dir = tmpDir
	cmd.Env = filteredEnv()

	stdoutBuf := &limitedBuffer{limit: r.maxOutputSize}
	stderrBuf := &limitedBuffer{limit: r.maxOutputSize}

	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	err = cmd.Run()

	result := Result{
		Stdout:    stdoutBuf.String(),
		Stderr:    stderrBuf.String(),
		Truncated: stdoutBuf.truncated || stderrBuf.truncated,
	}

	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Err = context.DeadlineExceeded
			result.ExitCode = -1
		} else if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.Err = err
			result.ExitCode = -1
		}
	} else {
		result.ExitCode = 0
	}

	r.logger.Infof(ctx, "scala-cli run end duration=%s exit=%d truncated=%t err=%v", time.Since(start).Round(time.Millisecond), result.ExitCode, result.Truncated, result.Err)
	return result
}

var _ io.Writer = (*limitedBuffer)(nil)
