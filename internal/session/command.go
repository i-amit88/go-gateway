// models
package session

import "context"

type CommandRequest struct {
	Command   string   `json:"command"`
	Args      []string `json:"args,omitempty"`
	Arguments string   `json:"arguments,omitempty"`
	Agent     string   `json:"agent,omitempty"`
	Model     string   `json:"model,omitempty"`
	Variant   string   `json:"variant,omitempty"`
	Parts     []any    `json:"parts,omitempty"`
}

type CommandResult struct {
	Output          string `json:"output"`
	ExitCode        int    `json:"exit_code"`
	OutputTruncated bool   `json:"output_truncated,omitempty"`
}

type CommandExecutor interface {
	Execute(
		ctx context.Context,
		workingDir string,
		command string,
		args []string,
	) (CommandResult, error)
}
