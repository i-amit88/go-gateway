package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

var ErrSessionNotFound = errors.New("session not found")

type MemorySessionManager struct {
	mu        sync.RWMutex
	persistMu sync.Mutex
	sessions  map[string]Session
	storage   SessionStorage
}

// for testing purposes when storage is not required
func NewMemorySessionManager() *MemorySessionManager {
	return &MemorySessionManager{
		sessions: make(map[string]Session),
	}
}

func NewPersistentSessionManager(ctx context.Context, storage SessionStorage) (*MemorySessionManager, error) {
	savedSessions, err := storage.Load(ctx)

	if err != nil {
		return nil, err
	}

	sessions := make(map[string]Session)
	for _, session := range savedSessions {
		sessions[session.ID] = session
	}

	return &MemorySessionManager{
		sessions: sessions,
		storage:  storage,
	}, nil
}

func (m *MemorySessionManager) snapshotLocked() []Session {
	sessions := make([]Session, 0, len(m.sessions))

	for _, session := range m.sessions {
		sessions = append(sessions, session)
	}

	return sessions
}

func (m *MemorySessionManager) persist(
	ctx context.Context,
	sessions []Session,
) error {
	if m.storage == nil {
		return nil
	}

	return m.storage.Save(ctx, sessions)
}

func (m *MemorySessionManager) Create(ctx context.Context, workingDir string) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ValidateWorkingDir(workingDir); err != nil {
		return nil, err
	}

	m.persistMu.Lock()
	defer m.persistMu.Unlock()

	now := time.Now()
	session := Session{
		ID:         uuid.NewString(),
		Status:     SessionCreated,
		WorkingDir: workingDir,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	m.mu.Lock()
	m.sessions[session.ID] = session
	snapshot := m.snapshotLocked()
	m.mu.Unlock()

	if err := m.persist(ctx, snapshot); err != nil {
		m.mu.Lock()
		delete(m.sessions, session.ID)
		m.mu.Unlock()
		return nil, err
	}

	return &session, nil
}

func (m *MemorySessionManager) Get(ctx context.Context, id string) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	session, exists := m.sessions[id]
	m.mu.RUnlock()

	if !exists {
		return nil, ErrSessionNotFound
	}

	return &session, nil
}

func (m *MemorySessionManager) Delete(
	ctx context.Context,
	id string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.persistMu.Lock()
	defer m.persistMu.Unlock()

	m.mu.Lock()

	session, exists := m.sessions[id]
	if !exists {
		m.mu.Unlock()
		return ErrSessionNotFound
	}

	delete(m.sessions, id)
	snapshot := m.snapshotLocked()

	m.mu.Unlock()

	if err := m.persist(ctx, snapshot); err != nil {
		m.mu.Lock()
		m.sessions[id] = session
		m.mu.Unlock()

		return err
	}

	return nil
}
