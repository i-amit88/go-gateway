package session

import (
	"context"
	"errors"
	"os/exec"
)

var ErrCommandNotAllowed = errors.New("command not allowed")

type OSCommandExecutor struct {
	allowedCommands map[string]struct{}
}

// this func will set the allowed commands
func NewOSCommandExecutor(allowedCommands []string) *OSCommandExecutor {
	allowed := make(map[string]struct{})
	for _, command := range allowedCommands {
		allowed[command] = struct{}{}
	}

	return &OSCommandExecutor{
		allowedCommands: allowed,
	}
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

	cmd := exec.CommandContext(
		ctx,
		command,
		args...,
	)

	cmd.Dir = workingDir
	output, err := cmd.CombinedOutput()
	result := CommandResult{
		Output:   string(output),
		ExitCode: 0,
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
