package session

import (
	"context"
	"errors"
	"testing"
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
