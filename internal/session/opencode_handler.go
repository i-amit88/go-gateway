package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxOpenCodeRequestBody = 1 << 20

type OpenCodeRunner interface {
	Run(ctx context.Context, workingDir string, title string, request CommandRequest) ([]byte, error)
}

type OpenCodeHandler struct {
	client  OpenCodeRunner
	timeout time.Duration
}

func NewOpenCodeHandler(client OpenCodeRunner, timeout time.Duration) *OpenCodeHandler {
	return &OpenCodeHandler{client: client, timeout: timeout}
}

func (h *OpenCodeHandler) Command(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxOpenCodeRequestBody))
	if err != nil {
		http.Error(w, "invalid or oversized request body", http.StatusBadRequest)
		return
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var workingDir string
	if err := json.Unmarshal(fields["directory"], &workingDir); err != nil || strings.TrimSpace(workingDir) == "" {
		http.Error(w, "directory is required", http.StatusBadRequest)
		return
	}
	if err := ValidateWorkingDir(workingDir); err != nil {
		http.Error(w, "invalid working directory", http.StatusBadRequest)
		return
	}

	var title string
	if rawTitle, ok := fields["title"]; ok {
		if err := json.Unmarshal(rawTitle, &title); err != nil {
			http.Error(w, "title must be a string", http.StatusBadRequest)
			return
		}
	}
	delete(fields, "directory")
	delete(fields, "title")
	delete(fields, "sessionID")
	commandBody, err := json.Marshal(fields)
	if err != nil {
		http.Error(w, "invalid command body", http.StatusBadRequest)
		return
	}
	var command CommandRequest
	if err := json.Unmarshal(commandBody, &command); err != nil || command.Command == "" {
		http.Error(w, "command is required", http.StatusBadRequest)
		return
	}
	if title == "" {
		title = fmt.Sprintf("%s @ %s", command.Command, time.Now().UTC().Format(time.RFC3339Nano))
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	result, err := h.client.Run(ctx, workingDir, title, command)
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			status = http.StatusGatewayTimeout
		}
		http.Error(w, "OpenCode command failed", status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result)
}
