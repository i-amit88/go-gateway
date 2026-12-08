package session

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type failingStorage struct {
	err error
}

func (s *failingStorage) Save(ctx context.Context, sessions []Session) error {
	return s.err
}

func (s *failingStorage) Load(ctx context.Context) ([]Session, error) {
	return []Session{}, nil
}

func TestPersistentManagerRollsBackCreateWhenSaveFails(t *testing.T) {
	storageError := errors.New("storage unavailable")
	manager, err := NewPersistentSessionManager(
		context.Background(),
		&failingStorage{err: storageError},
	)
	if err != nil {
		t.Fatalf("create manager: %v", err)
	}

	created, err := manager.Create(context.Background(), t.TempDir())
	if !errors.Is(err, storageError) {
		t.Fatalf("expected storage error, got %v", err)
	}
	if created != nil {
		t.Fatalf("expected no created session, got %#v", created)
	}
}

type switchableStorage struct {
	mu       sync.Mutex
	sessions []Session
	fail     bool
}

type delayedFailureStorage struct {
	started chan string
	finish  chan struct{}
}

func (s *delayedFailureStorage) Load(context.Context) ([]Session, error) {
	return nil, nil
}

func (s *delayedFailureStorage) Save(_ context.Context, sessions []Session) error {
	if len(sessions) > 0 {
		s.started <- sessions[0].ID
	}
	<-s.finish
	return errors.New("simulated save failure")
}

func (s *switchableStorage) Save(_ context.Context, sessions []Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("simulated disk failure")
	}
	s.sessions = append([]Session(nil), sessions...)
	return nil
}

func (s *switchableStorage) Load(context.Context) ([]Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Session(nil), s.sessions...), nil
}

func (s *switchableStorage) setFailure(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fail
}

func TestPersistentManagerKeepsCommittedStateWhenSaveFails(t *testing.T) {
	storage := &switchableStorage{}
	manager, err := NewPersistentSessionManager(context.Background(), storage)
	if err != nil {
		t.Fatalf("create manager: %v", err)
	}
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create initial session: %v", err)
	}

	storage.setFailure(true)
	if err := manager.Delete(context.Background(), created.ID); err == nil {
		t.Fatal("delete succeeded despite simulated storage failure")
	}
	loaded, err := manager.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("committed session unavailable after failed delete: %v", err)
	}
	if loaded.ID != created.ID {
		t.Fatalf("loaded session ID = %q, want %q", loaded.ID, created.ID)
	}
}

func TestPersistentManagerDoesNotExposeCreateBeforeStorageCommit(t *testing.T) {
	storage := &delayedFailureStorage{started: make(chan string, 1), finish: make(chan struct{})}
	manager, err := NewPersistentSessionManager(context.Background(), storage)
	if err != nil {
		t.Fatalf("create manager: %v", err)
	}
	createDone := make(chan error, 1)
	workingDir := t.TempDir()
	go func() {
		_, createErr := manager.Create(context.Background(), workingDir)
		createDone <- createErr
	}()

	var candidateID string
	select {
	case candidateID = <-storage.started:
	case <-time.After(time.Second):
		t.Fatal("storage save did not start")
	}
	if _, err := manager.Get(context.Background(), candidateID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("uncommitted create is visible: error = %v", err)
	}
	close(storage.finish)
	if err := <-createDone; err == nil {
		t.Fatal("create succeeded despite simulated save failure")
	}
	if _, err := manager.Get(context.Background(), candidateID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("failed create remained visible: error = %v", err)
	}
}
