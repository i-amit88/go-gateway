package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newPersistentTestManager(t *testing.T) (*MemorySessionManager, *JSONFileStorage) {
	t.Helper()
	storage := NewJSONFileStorage(
		filepath.Join(t.TempDir(), "data", "sessions.json"),
	)

	manager, err := NewPersistentSessionManager(
		context.Background(),
		storage,
	)
	if err != nil {
		t.Fatalf("create persistent manager: %v", err)
	}

	return manager, storage
}

func TestPersistentManagerSavesCreatedSession(t *testing.T) {
	manager, storage := newPersistentTestManager(t)
	workingDir := t.TempDir()

	created, err := manager.Create(context.Background(), workingDir)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	saved, err := storage.Load(context.Background())
	if err != nil {
		t.Fatalf("load saved sessions: %v", err)
	}

	if len(saved) != 1 {
		t.Fatalf("expected one saved session, got %d", len(saved))
	}
	if saved[0].ID != created.ID {
		t.Fatalf("expected saved ID %q, got %q", created.ID, saved[0].ID)
	}
}

func TestPersistentManagerSavesDeletedSession(t *testing.T) {
	manager, storage := newPersistentTestManager(t)
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	if err := manager.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("delete session: %v", err)
	}

	saved, err := storage.Load(context.Background())
	if err != nil {
		t.Fatalf("load saved sessions: %v", err)
	}
	if len(saved) != 0 {
		t.Fatalf("expected no saved sessions, got %d", len(saved))
	}
}

func TestPersistentManagerDeletedSessionStaysDeletedAfterRestart(t *testing.T) {
	storage := NewJSONFileStorage(filepath.Join(t.TempDir(), "sessions.json"))
	manager, err := NewPersistentSessionManager(context.Background(), storage)
	if err != nil {
		t.Fatalf("create manager: %v", err)
	}
	created, err := manager.Create(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := manager.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("delete session: %v", err)
	}

	restarted, err := NewPersistentSessionManager(context.Background(), storage)
	if err != nil {
		t.Fatalf("restart manager: %v", err)
	}
	if _, err := restarted.Get(context.Background(), created.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("deleted session after restart error = %v, want ErrSessionNotFound", err)
	}
}

func TestPersistentManagerLoadsSessionsAfterRestart(t *testing.T) {
	storage := NewJSONFileStorage(
		filepath.Join(t.TempDir(), "sessions.json"),
	)
	firstManager, err := NewPersistentSessionManager(
		context.Background(),
		storage,
	)
	if err != nil {
		t.Fatalf("create first manager: %v", err)
	}

	workingDir := t.TempDir()
	created, err := firstManager.Create(context.Background(), workingDir)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	secondManager, err := NewPersistentSessionManager(
		context.Background(),
		storage,
	)
	if err != nil {
		t.Fatalf("create second manager: %v", err)
	}

	loaded, err := secondManager.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("get recovered session: %v", err)
	}
	if loaded.WorkingDir != workingDir {
		t.Fatalf("expected working directory %q, got %q", workingDir, loaded.WorkingDir)
	}
}

func TestPersistentManagerRejectsStoredWorkingDirectoryOutsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	storage := NewJSONFileStorage(filepath.Join(t.TempDir(), "sessions.json"))
	if err := storage.Save(context.Background(), []Session{{
		ID: "legacy-outside", Status: SessionCreated, WorkingDir: outside,
	}}); err != nil {
		t.Fatalf("save session fixture: %v", err)
	}
	if _, err := NewPersistentSessionManager(context.Background(), storage, workspace); !errors.Is(err, ErrInvalidWorkingDir) {
		t.Fatalf("startup error = %v, want invalid stored working directory", err)
	}
}

func TestPersistentManagerFailsToStartWithCorruptStorage(t *testing.T) {
	storage := NewJSONFileStorage(
		filepath.Join(t.TempDir(), "sessions.json"),
	)

	if err := storage.Save(context.Background(), nil); err != nil {
		t.Fatalf("write initial storage: %v", err)
	}

	// The file must be corrupted before startup recovery is attempted.
	if err := os.WriteFile(storage.path, []byte("{invalid"), 0600); err != nil {
		t.Fatalf("corrupt storage: %v", err)
	}

	_, err := NewPersistentSessionManager(context.Background(), storage)
	if err == nil {
		t.Fatal("expected corrupt storage to fail manager startup")
	}
	if errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected context cancellation error: %v", err)
	}
}
