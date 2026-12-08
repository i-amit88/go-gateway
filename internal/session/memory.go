package session

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

var ErrSessionNotFound = errors.New("session not found")

type MemorySessionManager struct {
	mu            sync.RWMutex
	persistMu     sync.Mutex
	sessions      map[string]Session
	storage       SessionStorage
	workspaceRoot string
}

// for testing purposes when storage is not required
func NewMemorySessionManager(workspaceRoot ...string) *MemorySessionManager {
	root := ""
	if len(workspaceRoot) > 0 {
		root = workspaceRoot[0]
	}
	return &MemorySessionManager{
		sessions:      make(map[string]Session),
		workspaceRoot: root,
	}
}

func NewPersistentSessionManager(ctx context.Context, storage SessionStorage, workspaceRoot ...string) (*MemorySessionManager, error) {
	savedSessions, err := storage.Load(ctx)

	if err != nil {
		return nil, err
	}

	root := ""
	if len(workspaceRoot) > 0 {
		root = workspaceRoot[0]
	}
	sessions := make(map[string]Session)
	for _, session := range savedSessions {
		if root != "" {
			if err := ValidateWorkingDirWithin(session.WorkingDir, root); err != nil {
				return nil, fmt.Errorf("stored session %q has invalid working directory: %w", session.ID, err)
			}
		}
		sessions[session.ID] = session
	}

	return &MemorySessionManager{
		sessions:      sessions,
		storage:       storage,
		workspaceRoot: root,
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
	var directoryErr error
	if m.workspaceRoot != "" {
		directoryErr = ValidateWorkingDirWithin(workingDir, m.workspaceRoot)
	} else {
		directoryErr = ValidateWorkingDir(workingDir)
	}
	if directoryErr != nil {
		return nil, directoryErr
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
	snapshot := m.snapshotLocked()
	m.mu.Unlock()
	snapshot = append(snapshot, session)

	if err := m.persist(ctx, snapshot); err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.sessions[session.ID] = session
	m.mu.Unlock()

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

	_, exists := m.sessions[id]
	if !exists {
		m.mu.Unlock()
		return ErrSessionNotFound
	}

	snapshot := make([]Session, 0, len(m.sessions)-1)
	for currentID, currentSession := range m.sessions {
		if currentID != id {
			snapshot = append(snapshot, currentSession)
		}
	}
	m.mu.Unlock()

	if err := m.persist(ctx, snapshot); err != nil {
		return err
	}

	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()

	return nil
}
