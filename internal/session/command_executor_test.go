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
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := executor.Execute(ctx, t.TempDir(), "sleep", []string{"3"})
		done <- err
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("command did not stop after cancellation")
	}
}

func TestOSCommandExecutorStopsWhenContextDeadlineExpires(t *testing.T) {
	executor := NewOSCommandExecutor([]string{"sleep"})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := executor.Execute(ctx, t.TempDir(), "sleep", []string{"1"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline exceeded, got %v", err)
	}
}

func TestOSCommandExecutorReturnsNonzeroExitCodeWithoutLosingOutput(t *testing.T) {
	executor := NewOSCommandExecutor([]string{"sh"})
	result, err := executor.Execute(context.Background(), t.TempDir(), "sh", []string{"-c", "printf failure; exit 7"})
	if err != nil {
		t.Fatalf("nonzero command returned execution error: %v", err)
	}
	if result.ExitCode != 7 || result.Output != "failure" {
		t.Fatalf("result = %#v, want exit code 7 and output failure", result)
	}
}

func TestOSCommandExecutorReturnsLaunchError(t *testing.T) {
	executor := NewOSCommandExecutor([]string{"command-that-does-not-exist-go-gateway-test"})
	_, err := executor.Execute(context.Background(), t.TempDir(), "command-that-does-not-exist-go-gateway-test", nil)
	if err == nil {
		t.Fatal("expected an executable launch error")
	}
}

func TestOSCommandExecutorBoundsCapturedOutput(t *testing.T) {
	const outputLimit = 128
	executor := NewOSCommandExecutorWithOutputLimit([]string{"head"}, outputLimit)
	result, err := executor.Execute(context.Background(), t.TempDir(), "head", []string{"-c", "4096", "/dev/zero"})
	if err != nil {
		t.Fatalf("run output fixture: %v", err)
	}
	if len(result.Output) != outputLimit || !result.OutputTruncated {
		t.Fatalf("captured output bytes=%d truncated=%t, want %d and true", len(result.Output), result.OutputTruncated, outputLimit)
	}
}

func TestLearningCommandExecutorRejectsUnsafeOperationsAndArguments(t *testing.T) {
	executor := NewLearningCommandExecutor()
	for _, input := range []struct {
		command string
		args    []string
	}{
		{command: "go", args: []string{"run", "main.go"}},
		{command: "git", args: []string{"push", "origin", "main"}},
		{command: "echo", args: []string{"-n", "secret"}},
	} {
		if _, err := executor.Execute(context.Background(), t.TempDir(), input.command, input.args); !errors.Is(err, ErrCommandNotAllowed) {
			t.Errorf("%s %v error = %v, want ErrCommandNotAllowed", input.command, input.args, err)
		}
	}
	result, err := executor.Execute(context.Background(), t.TempDir(), "echo", []string{"fixture"})
	if err != nil || result.Output != "fixture\n" {
		t.Fatalf("allowed fixture echo result=%#v error=%v", result, err)
	}
}
