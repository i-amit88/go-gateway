package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
)

var ErrCommandNotAllowed = errors.New("command not allowed")

type OSCommandExecutor struct {
	allowedCommands map[string]struct{}
	argumentRules   map[string]func([]string) bool
	maxOutputBytes  int
}

const defaultCommandOutputLimit = 64 << 10

// this func will set the allowed commands
func NewOSCommandExecutor(allowedCommands []string) *OSCommandExecutor {
	allowed := make(map[string]struct{})
	for _, command := range allowedCommands {
		allowed[command] = struct{}{}
	}

	return &OSCommandExecutor{
		allowedCommands: allowed,
		maxOutputBytes:  defaultCommandOutputLimit,
	}
}

// NewOSCommandExecutorWithOutputLimit creates an allowlisted executor whose
// combined stdout/stderr capture cannot exceed maxOutputBytes.
func NewOSCommandExecutorWithOutputLimit(allowedCommands []string, maxOutputBytes int) *OSCommandExecutor {
	executor := NewOSCommandExecutor(allowedCommands)
	if maxOutputBytes > 0 {
		executor.maxOutputBytes = maxOutputBytes
	}
	return executor
}

// NewLearningCommandExecutor exposes a small, read-only command set for the
// trusted CODE_DIRECTORY fixture used by this learning gateway.
func NewLearningCommandExecutor() *OSCommandExecutor {
	executor := NewOSCommandExecutorWithOutputLimit([]string{"echo", "go", "git"}, defaultCommandOutputLimit)
	executor.argumentRules = map[string]func([]string) bool{
		"echo": func(args []string) bool {
			if len(args) == 0 || len(args) > 16 {
				return false
			}
			for _, arg := range args {
				if len(arg) > 1024 || strings.HasPrefix(arg, "-") {
					return false
				}
			}
			return true
		},
		"go": func(args []string) bool {
			return len(args) == 1 && args[0] == "version"
		},
		"git": func(args []string) bool {
			return (len(args) == 2 && args[0] == "status" && args[1] == "--short") ||
				(len(args) == 3 && args[0] == "rev-parse" && args[1] == "--short" && args[2] == "HEAD")
		},
	}
	return executor
}

// now execute command func
func (e *OSCommandExecutor) Execute(
	ctx context.Context,
	workingDir string,
	command string,
	args []string,
) (CommandResult, error) {
	if _, allowed := e.allowedCommands[command]; !allowed {
		return CommandResult{}, ErrCommandNotAllowed
	}
	if validateArgs, restricted := e.argumentRules[command]; restricted && !validateArgs(args) {
		return CommandResult{}, ErrCommandNotAllowed
	}

	cmd := exec.CommandContext(
		ctx,
		command,
		args...,
	)

	cmd.Dir = workingDir
	output := &boundedOutput{limit: e.maxOutputBytes}
	cmd.Stdout = output
	cmd.Stderr = output
	err := cmd.Run()
	result := CommandResult{
		Output:          output.String(),
		ExitCode:        0,
		OutputTruncated: output.Truncated(),
	}
	if err == nil {
		return result, nil
	}

	if ctx.Err() != nil {
		return result, ctx.Err()
	}

	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		result.ExitCode = exitError.ExitCode()
		return result, nil
	}

	return result, err
}

type boundedOutput struct {
	mu        sync.Mutex
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedOutput) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		if len(data) > remaining {
			_, _ = b.buffer.Write(data[:remaining])
		} else {
			_, _ = b.buffer.Write(data)
		}
	}
	if len(data) > remaining {
		b.truncated = true
	}
	return len(data), nil
}

func (b *boundedOutput) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func (b *boundedOutput) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}

var _ io.Writer = (*boundedOutput)(nil)
