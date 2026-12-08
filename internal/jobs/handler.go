package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/go-gateway/internal/session"
)

type Handler struct {
	manager       *Manager
	worker        *Worker
	workspaceRoot string
}

func NewHandler(manager *Manager, worker *Worker, workspaceRoot ...string) *Handler {
	root := ""
	if len(workspaceRoot) > 0 {
		root = workspaceRoot[0]
	}
	return &Handler{manager: manager, worker: worker, workspaceRoot: root}
}

func (h *Handler) Submit(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Directory string   `json:"directory"`
		Command   string   `json:"command"`
		Args      []string `json:"args"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var directoryErr error
	if h.workspaceRoot != "" {
		directoryErr = session.ValidateWorkingDirWithin(request.Directory, h.workspaceRoot)
	} else {
		directoryErr = session.ValidateWorkingDir(request.Directory)
	}
	if directoryErr != nil {
		http.Error(w, "invalid working directory", http.StatusBadRequest)
		return
	}
	if request.Command == "" {
		http.Error(w, "command is required", http.StatusBadRequest)
		return
	}
	job, created, err := h.manager.Submit(
		request.Directory,
		request.Command,
		request.Args,
		r.Header.Get("Idempotency-Key"),
	)
	if err != nil {
		http.Error(w, "could not save job", http.StatusInternalServerError)
		return
	}
	if created {
		if err := h.worker.Enqueue(job.ID); err != nil {
			_ = h.manager.Update(job.ID, StatusFailed, nil, err.Error())

			if errors.Is(err, ErrQueueFull) {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "job queue is full", http.StatusTooManyRequests)
				return
			}

			http.Error(w, "could not enqueue job", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(job)
}

func (h *Handler) Run(ctx context.Context) {
	h.worker.Run(ctx)
}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	job, err := h.manager.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			http.Error(w, "job not found", http.StatusNotFound)
			return
		}
		http.Error(w, "could not get job", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(job)
}
