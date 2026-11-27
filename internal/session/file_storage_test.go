package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestJSONFileStorageSavesAndLoadsSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	storage := NewJSONFileStorage(path)

	createdAt := time.Date(2026, time.November, 27, 10, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Minute)
	expected := []Session{
		{
			ID:         "session-1",
			Status:     SessionCreated,
			WorkingDir: "/tmp/project",
			CreatedAt:  createdAt,
			UpdatedAt:  updatedAt,
		},
	}

	if err := storage.Save(context.Background(), expected); err != nil {
		t.Fatalf("save returned unexpected error: %v", err)
	}

	loaded, err := storage.Load(context.Background())
	if err != nil {
		t.Fatalf("load returned unexpected error: %v", err)
	}

	if !reflect.DeepEqual(loaded, expected) {
		t.Fatalf("loaded sessions differ\nexpected: %#v\nactual:   %#v", expected, loaded)
	}
}

func TestJSONFileStorageReturnsEmptyForMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	storage := NewJSONFileStorage(path)

	loaded, err := storage.Load(context.Background())
	if err != nil {
		t.Fatalf("expected missing file to be allowed, got %v", err)
	}

	if len(loaded) != 0 {
		t.Fatalf("expected empty sessions, got %d", len(loaded))
	}
}

func TestJSONFileStorageRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	if err := os.WriteFile(path, []byte("{invalid"), 0600); err != nil {
		t.Fatalf("write invalid JSON: %v", err)
	}

	storage := NewJSONFileStorage(path)
	if _, err := storage.Load(context.Background()); !errors.Is(err, ErrCorruptStorage) {
		t.Fatalf("expected ErrCorruptStorage, got %v", err)
	}
}

func TestJSONFileStorageCanceledSavePreservesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	storage := NewJSONFileStorage(path)

	initial := []Session{{ID: "initial", Status: SessionCreated}}
	if err := storage.Save(context.Background(), initial); err != nil {
		t.Fatalf("save initial sessions: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	updated := []Session{{ID: "updated", Status: SessionCreated}}
	if err := storage.Save(ctx, updated); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	loaded, err := storage.Load(context.Background())
	if err != nil {
		t.Fatalf("load existing sessions: %v", err)
	}
	if !reflect.DeepEqual(loaded, initial) {
		t.Fatalf("expected original file to remain, got %#v", loaded)
	}
}

func TestJSONFileStorageLeavesNoTemporaryFileAfterSave(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "sessions.json")
	storage := NewJSONFileStorage(path)

	if err := storage.Save(context.Background(), nil); err != nil {
		t.Fatalf("save sessions: %v", err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read storage directory: %v", err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".tmp" {
			t.Fatalf("temporary file was not cleaned up: %q", entry.Name())
		}
	}
}

func TestJSONFileStorageReturnsContextCancellation(t *testing.T) {
	storage := NewJSONFileStorage(
		filepath.Join(t.TempDir(), "sessions.json"),
	)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := storage.Save(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from save, got %v", err)
	}

	if _, err := storage.Load(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from load, got %v", err)
	}
}
