package jobs

import (
	"errors"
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
	ID         string                 `json:"id"`
	Status     Status                 `json:"status"`
	Directory  string                 `json:"directory"`
	Command    string                 `json:"command"`
	Args       []string               `json:"args"`
	CreatedAt  time.Time              `json:"created_at"`
	Result     *session.CommandResult `json:"result,omitempty"`
	Error      string                 `json:"error,omitempty"`
	StartedAt  *time.Time             `json:"started_at,omitempty"`
	FinishedAt *time.Time             `json:"finished_at,omitempty"`
}

type Manager struct {
	// The read-write mutex allows concurrent reads and protects writes.
	mu   sync.RWMutex
	jobs map[string]Job
}

func NewManager() *Manager {
	return &Manager{
		jobs: make(map[string]Job),
	}
}

func (m *Manager) Submit(directory string, command string, args []string) Job {
	job := Job{
		ID:        uuid.NewString(),
		Status:    StatusQueued,
		Directory: directory,
		Command:   command,
		Args:      append([]string(nil), args...),
		CreatedAt: time.Now().UTC(),
	}

	m.mu.Lock()
	m.jobs[job.ID] = job
	m.mu.Unlock()
	job.Args = append([]string(nil), job.Args...)
	return job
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
	return nil
}
