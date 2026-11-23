package session

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestOSCommandExecutorRunsAllowedCommand(t *testing.T) {
	executor := NewOSCommandExecutor([]string{"echo"})

	result, err := executor.Execute(
		context.Background(),
		t.TempDir(),
		"echo",
		[]string{"hello"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ExitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", result.ExitCode)
	}
	if result.Output != "hello\n" {
		t.Fatalf("expected output %q, got %q", "hello\n", result.Output)
	}
}

func TestOSCommandExecutorRejectsDisallowedCommand(t *testing.T) {
	executor := NewOSCommandExecutor([]string{"echo"})

	_, err := executor.Execute(
		context.Background(),
		t.TempDir(),
		"rm",
		[]string{"anything"},
	)

	if !errors.Is(err, ErrCommandNotAllowed) {
		t.Fatalf("expected ErrCommandNotAllowed, got %v", err)
	}
}

func TestOSCommandExecutorStopsWhenContextIsCanceled(t *testing.T) {
	executor := NewOSCommandExecutor([]string{"sleep"})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := executor.Execute(
		ctx,
		t.TempDir(),
		"sleep",
		[]string{"1"},
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline exceeded, got %v", err)
	}
}
