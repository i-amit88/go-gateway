package session

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// this is the handler which will get any implementation like memory from main gateway code
type SessionHandler struct {
	manager        SessionManager
	executor       CommandExecutor
	commandTimeout time.Duration
}

func NewSessionHandler(
	manager SessionManager,
	executor CommandExecutor,
	commandTimeout time.Duration,
) *SessionHandler {
	return &SessionHandler{
		manager:        manager,
		executor:       executor,
		commandTimeout: commandTimeout,
	}
}

func (h *SessionHandler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	var request struct {
		WorkingDir string `json:"working_dir"`
	}

	decoder := json.NewDecoder(r.Body)

	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if request.WorkingDir == "" {
		http.Error(w, "working_dir is required", http.StatusBadRequest)
		return
	}

	created, err := h.manager.Create(
		r.Context(),
		request.WorkingDir,
	)
	if err != nil {
		if errors.Is(err, ErrInvalidWorkingDir) {
			http.Error(w, "invalid working directory", http.StatusBadRequest)
			return
		}

		http.Error(w, "could not create session", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(created)
}

func (h *SessionHandler) Get(
	w http.ResponseWriter,
	r *http.Request,
) {
	id := r.PathValue("id")

	found, err := h.manager.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}

		http.Error(w, "could not get session", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(found)
}

func (h *SessionHandler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {
	id := r.PathValue("id")

	err := h.manager.Delete(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}

		http.Error(w, "could not delete session", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *SessionHandler) Command(
	w http.ResponseWriter,
	r *http.Request,
) {
	sessionID := r.PathValue("id")

	currentSession, err := h.manager.Get(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}

		http.Error(w, "could not get session", http.StatusInternalServerError)
		return
	}

	var request CommandRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if request.Command == "" {
		http.Error(w, "command is required", http.StatusBadRequest)
		return
	}

	commandContext, cancel := context.WithTimeout(
		r.Context(),
		h.commandTimeout,
	)
	defer cancel()

	result, err := h.executor.Execute(
		commandContext,
		currentSession.WorkingDir,
		request.Command,
		request.Args,
	)
	if err != nil {
		if errors.Is(err, ErrCommandNotAllowed) {
			http.Error(w, "command not allowed", http.StatusForbidden)
			return
		}

		if errors.Is(err, ErrConcurrencyLimit) {
			http.Error(
				w,
				"too many commands running",
				http.StatusTooManyRequests,
			)
			return
		}

		if errors.Is(err, context.DeadlineExceeded) ||
			errors.Is(err, context.Canceled) {
			http.Error(w, "command timeout", http.StatusGatewayTimeout)
			return
		}

		http.Error(w, "could not execute command", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
