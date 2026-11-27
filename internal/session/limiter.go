package session

import (
	"context"
	"errors"
	"sync"
)

var ErrConcurrencyLimit = errors.New("concurrency limit reached")

type CommandLimiter interface {
	Acquire(ctx context.Context) (release func(), err error)
}

type SemaphoreLimiter struct {
	slots chan struct{}
}

// this will create the channel
func NewSemaphoreLimiter(limit int) (*SemaphoreLimiter, error) {
	if limit <= 0 {
		return nil, errors.New("limit must be greater than zero")
	}
	return &SemaphoreLimiter{
		slots: make(chan struct{}, limit),
	}, nil
}

// now the acquire function
func (l *SemaphoreLimiter) Acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	select {
	case l.slots <- struct{}{}:
		var once sync.Once

		release := func() {
			once.Do(func() {
				<-l.slots
			})
		}

		return release, nil

	default:
		return nil, ErrConcurrencyLimit
	}
}

type LimitedCommandExecutor struct {
	next    CommandExecutor
	limiter CommandLimiter
}

func NewLimitedCommandExecutor(
	next CommandExecutor,
	limiter CommandLimiter,
) *LimitedCommandExecutor {
	return &LimitedCommandExecutor{
		next:    next,
		limiter: limiter,
	}
}

// this execute will be used now which will eventually call the Command Executor interface Execute method of type OS command executor
// we are using the interface so that we add the place hodler that this will be here with these functions
func (e *LimitedCommandExecutor) Execute(ctx context.Context,
	workingDir string,
	command string,
	args []string) (CommandResult, error) {
	release, err := e.limiter.Acquire(ctx)

	if err != nil {
		return CommandResult{}, err
	}

	defer release()

	return e.next.Execute(
		ctx,
		workingDir,
		command,
		args,
	)
}
