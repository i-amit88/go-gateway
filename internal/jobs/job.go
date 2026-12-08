package jobs

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"example.com/go-gateway/internal/session"
	"github.com/google/uuid"
)

var ErrJobNotFound = errors.New("job not found")

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// depicts a job
type Job struct {
	ID             string                 `json:"id"`
	Status         Status                 `json:"status"`
	Directory      string                 `json:"directory"`
	Command        string                 `json:"command"`
	Args           []string               `json:"args"`
	CreatedAt      time.Time              `json:"created_at"`
	Result         *session.CommandResult `json:"result,omitempty"`
	Error          string                 `json:"error,omitempty"`
	StartedAt      *time.Time             `json:"started_at,omitempty"`
	FinishedAt     *time.Time             `json:"finished_at,omitempty"`
	IdempotencyKey string                 `json:"idempotency_key,omitempty"`
}

type Manager struct {
	// The read-write mutex allows concurrent reads and protects writes.
	mu            sync.RWMutex
	jobs          map[string]Job
	storage       Storage
	workspaceRoot string
}

func NewManager(storage Storage, workspaceRoot ...string) (*Manager, error) {
	root := ""
	if len(workspaceRoot) > 0 {
		root = workspaceRoot[0]
	}
	manager := &Manager{
		jobs:          make(map[string]Job),
		storage:       storage,
		workspaceRoot: root,
	}

	if storage == nil {
		return manager, nil
	}

	savedJobs, err := storage.Load()
	if err != nil {
		return nil, err
	}
	for _, job := range savedJobs {
		if root != "" {
			if err := session.ValidateWorkingDirWithin(job.Directory, root); err != nil {
				return nil, fmt.Errorf("stored job %q has invalid working directory: %w", job.ID, err)
			}
		}
		manager.jobs[job.ID] = job
	}
	return manager, nil
}

func (m *Manager) Submit(
	directory string,
	command string,
	args []string,
	idempotencyKey string,
) (Job, bool, error) {
	if m.workspaceRoot != "" {
		if err := session.ValidateWorkingDirWithin(directory, m.workspaceRoot); err != nil {
			return Job{}, false, err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if idempotencyKey != "" {
		for _, existing := range m.jobs {
			if existing.IdempotencyKey == idempotencyKey {
				existing.Args = append([]string(nil), existing.Args...)
				return existing, false, nil
			}
		}
	}

	job := Job{
		ID:             uuid.NewString(),
		Status:         StatusQueued,
		Directory:      directory,
		Command:        command,
		Args:           append([]string(nil), args...),
		IdempotencyKey: idempotencyKey,
		CreatedAt:      time.Now().UTC(),
	}

	m.jobs[job.ID] = job
	if err := m.saveLocked(); err != nil {
		delete(m.jobs, job.ID)
		return Job{}, false, err
	}

	job.Args = append([]string(nil), job.Args...)
	return job, true, nil
}

func (m *Manager) Get(id string) (Job, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	job, ok := m.jobs[id]
	if !ok {
		return Job{}, ErrJobNotFound
	}

	// Return an independent copy so the caller cannot mutate the stored args.
	job.Args = append([]string(nil), job.Args...)
	return job, nil
}

func (m *Manager) Update(
	id string,
	status Status,
	result *session.CommandResult,
	jobError string,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, ok := m.jobs[id]
	if !ok {
		return ErrJobNotFound
	}
	previous := job

	now := time.Now().UTC()
	job.Status = status
	job.Result = result
	job.Error = jobError
	if status == StatusRunning {
		job.StartedAt = &now
	}
	if status == StatusSucceeded || status == StatusFailed {
		job.FinishedAt = &now
	}
	m.jobs[id] = job
	if err := m.saveLocked(); err != nil {
		m.jobs[id] = previous
		return err
	}
	return nil
}

func (m *Manager) saveLocked() error {
	if m.storage == nil {
		return nil
	}

	snapshot := make([]Job, 0, len(m.jobs))
	for _, job := range m.jobs {
		job.Args = append([]string(nil), job.Args...)
		snapshot = append(snapshot, job)
	}
	return m.storage.Save(snapshot)
}

func (m *Manager) Recover() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	previousJobs := make(map[string]Job, len(m.jobs))
	for id, job := range m.jobs {
		previousJobs[id] = job
	}

	now := time.Now().UTC()
	queuedIDs := make([]string, 0)
	for id, job := range m.jobs {
		switch job.Status {
		case StatusQueued:
			queuedIDs = append(queuedIDs, id)
		case StatusRunning:
			job.Status = StatusFailed
			job.Error = "job interrupted by gateway restart"
			job.FinishedAt = &now
			m.jobs[id] = job
		}
	}

	if err := m.saveLocked(); err != nil {
		m.jobs = previousJobs
		return nil, err
	}

	return queuedIDs, nil

}
