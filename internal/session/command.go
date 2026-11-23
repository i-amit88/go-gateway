// models
package session

import "context"

type CommandRequest struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type CommandResult struct {
	Output   string `json:"output"`
	ExitCode int    `json:"exit_code"`
}

type CommandExecutor interface {
	Execute(
		ctx context.Context,
		workingDir string,
		command string,
		args []string,
	) (CommandResult, error)
}
