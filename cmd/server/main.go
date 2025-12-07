package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThatScalaGuy/juno/internal/auth"
	"github.com/ThatScalaGuy/juno/internal/httpserver"
	"github.com/ThatScalaGuy/juno/internal/jobs"
	"github.com/ThatScalaGuy/juno/internal/logging"
	"github.com/ThatScalaGuy/juno/internal/process"
	"github.com/ThatScalaGuy/juno/internal/storage"
)

const (
	// DefaultPort is the default HTTP server port.
	DefaultPort = "8080"
	// DefaultJobTimeout is the maximum execution time for a job (30 minutes).
	DefaultJobTimeout = 30 * time.Minute
	// DefaultMaxCodeSize is the maximum size of Scala code to accept (100 KB).
	DefaultMaxCodeSize = 100 * 1024
	// DefaultMaxOutputSize is the maximum size of stdout/stderr to capture (10 MB).
	DefaultMaxOutputSize = 10 * 1024 * 1024
	// DefaultCleanupInterval is how often to prune old jobs.
	DefaultCleanupInterval = 5 * time.Minute
	// DefaultJobRetention is how long to keep terminal jobs.
	DefaultJobRetention = time.Hour
	// DefaultMaxConcurrent is the default maximum number of concurrent jobs.
	DefaultMaxConcurrent = 10
	// DefaultRateLimitPerSecond is the default rate limit per token (requests per second).
	DefaultRateLimitPerSecond = 1.0
	// DefaultRateLimitBurst is the default burst size for rate limiting.
	DefaultRateLimitBurst = 5
)

// Config holds the server configuration values.
type Config struct {
	// Port is the HTTP server port.
	Port string
	// JobTimeout is the maximum execution time for a job.
	JobTimeout time.Duration
	// MaxCodeSize is the maximum size of Scala code to accept in bytes.
	MaxCodeSize int64
	// MaxOutputSize is the maximum size of stdout/stderr to capture in bytes.
	MaxOutputSize int
	// CleanupInterval is how often to prune old jobs.
	CleanupInterval time.Duration
	// JobRetention is how long to keep terminal jobs.
	JobRetention time.Duration
	// MaxConcurrent is the maximum number of concurrent job executions.
	MaxConcurrent int
	// AuthTokens is the list of valid API tokens. Empty means auth is disabled.
	AuthTokens []string
	// RateLimitPerSecond is the rate limit per token (requests per second).
	RateLimitPerSecond float64
	// RateLimitBurst is the burst size for rate limiting per token.
	RateLimitBurst int
}

func LoadConfigFromEnv() (*Config, error) {
	cfg := &Config{
		Port:               DefaultPort,
		JobTimeout:         DefaultJobTimeout,
		MaxCodeSize:        DefaultMaxCodeSize,
		MaxOutputSize:      DefaultMaxOutputSize,
		CleanupInterval:    DefaultCleanupInterval,
		JobRetention:       DefaultJobRetention,
		MaxConcurrent:      DefaultMaxConcurrent,
		AuthTokens:         nil,
		RateLimitPerSecond: DefaultRateLimitPerSecond,
		RateLimitBurst:     DefaultRateLimitBurst,
	}

	if port := os.Getenv("PORT"); port != "" {
		cfg.Port = port
	}

	if val := os.Getenv("JOB_TIMEOUT"); val != "" {
		dur, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid JOB_TIMEOUT %q: %w", val, err)
		}
		if dur <= 0 {
			return nil, errors.New("JOB_TIMEOUT must be positive")
		}
		cfg.JobTimeout = dur
	}

	if val := os.Getenv("MAX_CODE_SIZE_BYTES"); val != "" {
		n, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_CODE_SIZE_BYTES %q: %w", val, err)
		}
		if n <= 0 {
			return nil, errors.New("MAX_CODE_SIZE_BYTES must be positive")
		}
		cfg.MaxCodeSize = n
	}

	if val := os.Getenv("MAX_OUTPUT_SIZE_BYTES"); val != "" {
		n, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_OUTPUT_SIZE_BYTES %q: %w", val, err)
		}
		if n <= 0 {
			return nil, errors.New("MAX_OUTPUT_SIZE_BYTES must be positive")
		}
		cfg.MaxOutputSize = int(n)
	}

	if val := os.Getenv("CLEANUP_INTERVAL"); val != "" {
		dur, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid CLEANUP_INTERVAL %q: %w", val, err)
		}
		if dur <= 0 {
			return nil, errors.New("CLEANUP_INTERVAL must be positive")
		}
		cfg.CleanupInterval = dur
	}

	if val := os.Getenv("JOB_RETENTION"); val != "" {
		dur, err := time.ParseDuration(val)
		if err != nil {
			return nil, fmt.Errorf("invalid JOB_RETENTION %q: %w", val, err)
		}
		if dur <= 0 {
			return nil, errors.New("JOB_RETENTION must be positive")
		}
		cfg.JobRetention = dur
	}

	if val := os.Getenv("MAX_CONCURRENT_JOBS"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_CONCURRENT_JOBS %q: %w", val, err)
		}
		if n <= 0 {
			return nil, errors.New("MAX_CONCURRENT_JOBS must be positive")
		}
		cfg.MaxConcurrent = n
	}
	
	if val := os.Getenv("AUTH_TOKENS"); val != "" {
		parts := strings.Split(val, ",")
		tokens := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				tokens = append(tokens, p)
			}
		}
		if len(tokens) > 0 {
			cfg.AuthTokens = tokens
		}
	}

	if val := os.Getenv("RATE_LIMIT_PER_SECOND"); val != "" {
		n, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid RATE_LIMIT_PER_SECOND %q: %w", val, err)
		}
		if n <= 0 {
			return nil, errors.New("RATE_LIMIT_PER_SECOND must be positive")
		}
		cfg.RateLimitPerSecond = n
	}

	if val := os.Getenv("RATE_LIMIT_BURST"); val != "" {
		n, err := strconv.Atoi(val)
		if err != nil {
			return nil, fmt.Errorf("invalid RATE_LIMIT_BURST %q: %w", val, err)
		}
		if n <= 0 {
			return nil, errors.New("RATE_LIMIT_BURST must be positive")
		}
		cfg.RateLimitBurst = n
	}

	return cfg, nil
}

func main() {
	cfg, err := LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	appLogger := logging.NewStdLogger(log.Default())

	store := storage.NewMemoryStore()
	runner := process.NewRunner(cfg.MaxOutputSize, appLogger)
	manager := jobs.NewManager(store, runner, cfg.JobTimeout, cfg.MaxConcurrent, appLogger)

	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())
	defer cleanupCancel()
	manager.StartCleanup(cleanupCtx, cfg.JobRetention, cfg.CleanupInterval)

	authManager := auth.NewManager(cfg.AuthTokens, cfg.RateLimitPerSecond, cfg.RateLimitBurst)
	if authManager != nil {
		log.Printf("Auth enabled with %d token(s), rate limit: %.2f req/s, burst: %d",
			len(cfg.AuthTokens), cfg.RateLimitPerSecond, cfg.RateLimitBurst)
	} else {
		log.Println("Auth disabled (no AUTH_TOKENS configured)")
	}

	router := httpserver.NewRouter(manager, cfg.MaxCodeSize, authManager, appLogger)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadTimeout:       30 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("Starting Juno server on port %s", cfg.Port)
		log.Printf("POST / - Submit Scala code for execution")
		log.Printf("GET /{id} - Get job status and output")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	cleanupCancel()

	log.Println("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown error: %v", err)
	}

	fmt.Println("Server stopped")
}
