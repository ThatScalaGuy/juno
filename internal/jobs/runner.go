package jobs

import (
	"context"

	"github.com/ThatScalaGuy/juno/internal/process"
)

type Runner interface {
	Run(ctx context.Context, code string, kind string) process.Result
}
