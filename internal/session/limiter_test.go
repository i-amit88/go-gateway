package session

import (
	"context"
	"errors"
	"testing"
)

type commandExecutorFunc func(
	ctx context.Context,
	workingDir string,
	command string,
	args []string,
) (CommandResult, error)

func (f commandExecutorFunc) Execute(
	ctx context.Context,
	workingDir string,
	command string,
	args []string,
) (CommandResult, error) {
	return f(ctx, workingDir, command, args)
}

func TestNewSemaphoreLimiterRejectsInvalidLimit(t *testing.T) {
	if _, err := NewSemaphoreLimiter(0); err == nil {
		t.Fatal("expected zero limit to return an error")
	}

	if _, err := NewSemaphoreLimiter(-1); err == nil {
		t.Fatal("expected negative limit to return an error")
	}
}

func TestSemaphoreLimiterRejectsWhenFull(t *testing.T) {
	limiter, err := NewSemaphoreLimiter(1)
	if err != nil {
		t.Fatal(err)
	}

	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	defer release()

	_, err = limiter.Acquire(context.Background())
	if !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("expected ErrConcurrencyLimit, got %v", err)
	}
}

func TestSemaphoreLimiterAllowsAcquireAfterRelease(t *testing.T) {
	limiter, err := NewSemaphoreLimiter(1)
	if err != nil {
		t.Fatal(err)
	}

	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()

	secondRelease, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("expected slot after release, got %v", err)
	}
	secondRelease()
}

func TestSemaphoreLimiterReleaseIsSafeToCallMoreThanOnce(t *testing.T) {
	limiter, err := NewSemaphoreLimiter(1)
	if err != nil {
		t.Fatal(err)
	}

	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	release()
	release()

	secondRelease, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("expected slot after release, got %v", err)
	}
	secondRelease()
}

func TestSemaphoreLimiterRespectsCanceledContext(t *testing.T) {
	limiter, err := NewSemaphoreLimiter(1)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = limiter.Acquire(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestLimitedCommandExecutorReturnsLimitError(t *testing.T) {
	limiter, err := NewSemaphoreLimiter(1)
	if err != nil {
		t.Fatal(err)
	}

	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	executor := NewLimitedCommandExecutor(
		commandExecutorFunc(func(
			ctx context.Context,
			workingDir string,
			command string,
			args []string,
		) (CommandResult, error) {
			return CommandResult{}, nil
		}),
		limiter,
	)

	_, err = executor.Execute(
		context.Background(),
		t.TempDir(),
		"echo",
		nil,
	)
	if !errors.Is(err, ErrConcurrencyLimit) {
		t.Fatalf("expected ErrConcurrencyLimit, got %v", err)
	}
}

func TestLimitedCommandExecutorReleasesAfterExecutionError(t *testing.T) {
	limiter, err := NewSemaphoreLimiter(1)
	if err != nil {
		t.Fatal(err)
	}

	executor := NewLimitedCommandExecutor(
		commandExecutorFunc(func(
			ctx context.Context,
			workingDir string,
			command string,
			args []string,
		) (CommandResult, error) {
			return CommandResult{}, errors.New("command failed")
		}),
		limiter,
	)

	_, err = executor.Execute(
		context.Background(),
		t.TempDir(),
		"echo",
		nil,
	)
	if err == nil {
		t.Fatal("expected command execution error")
	}

	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("expected slot to be released after error, got %v", err)
	}
	release()
}

func TestLimitedCommandExecutorReleasesSlotAfterSuccessAndCancellation(t *testing.T) {
	tests := []struct {
		name    string
		cancel  bool
		wantErr bool
	}{
		{name: "success"},
		{name: "canceled during execution", cancel: true, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			limiter, err := NewSemaphoreLimiter(1)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			executor := NewLimitedCommandExecutor(commandExecutorFunc(func(ctx context.Context, _ string, _ string, _ []string) (CommandResult, error) {
				if test.cancel {
					cancel()
					return CommandResult{}, ctx.Err()
				}
				return CommandResult{Output: "ok"}, nil
			}), limiter)
			_, err = executor.Execute(ctx, t.TempDir(), "echo", nil)
			if (err != nil) != test.wantErr {
				t.Fatalf("Execute error = %v, wantErr %t", err, test.wantErr)
			}
			release, err := limiter.Acquire(context.Background())
			if err != nil {
				t.Fatalf("limiter slot remained occupied after %s: %v", test.name, err)
			}
			release()
		})
	}
}
