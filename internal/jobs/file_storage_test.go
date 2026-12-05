package jobs

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"example.com/go-gateway/internal/session"
)

func TestJSONFileStorageSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "jobs.json")
	storage := NewJSONFileStorage(path)
	created := time.Now().UTC().Truncate(time.Second)
	want := []Job{{
		ID: "job-1", Status: StatusQueued, Directory: "/workspace", Command: "echo",
		Args: []string{"hello"}, CreatedAt: created,
		Result: &session.CommandResult{Output: "done", ExitCode: 0},
	}}
	if err := storage.Save(want); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
	got, err := storage.Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded jobs = %#v, want %#v", got, want)
	}
}

func TestJSONFileStorageLoadMissingFile(t *testing.T) {
	storage := NewJSONFileStorage(filepath.Join(t.TempDir(), "missing.json"))
	got, err := storage.Load()
	if err != nil {
		t.Fatalf("Load missing file returned error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("loaded %d jobs from missing file, want none", len(got))
	}
}

func TestJSONFileStorageRejectsCorruptJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewJSONFileStorage(path).Load(); err == nil {
		t.Fatal("Load corrupt JSON returned no error")
	}
}

func TestManagerPersistsSubmitAndUpdateAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	storage := NewJSONFileStorage(path)
	manager, err := NewManager(storage)
	if err != nil {
		t.Fatalf("NewManager returned error: %v", err)
	}
	job, _, err := manager.Submit("/workspace", "echo", []string{"hello"}, "")
	if err != nil {
		t.Fatalf("Submit returned error: %v", err)
	}
	result := session.CommandResult{Output: "hello\n", ExitCode: 0}
	if err := manager.Update(job.ID, StatusSucceeded, &result, ""); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}

	restarted, err := NewManager(storage)
	if err != nil {
		t.Fatalf("restarting manager returned error: %v", err)
	}
	got, err := restarted.Get(job.ID)
	if err != nil {
		t.Fatalf("Get after restart returned error: %v", err)
	}
	if got.Status != StatusSucceeded || got.Result == nil || got.Result.Output != result.Output {
		t.Fatalf("restored job = %#v, want succeeded result", got)
	}
}

func TestManagerRestoresIdempotencyKeyAfterRestart(t *testing.T) {
	storage := NewJSONFileStorage(filepath.Join(t.TempDir(), "jobs.json"))
	manager, err := NewManager(storage)
	if err != nil {
		t.Fatal(err)
	}
	first, created, err := manager.Submit("/workspace", "echo", []string{"hello"}, "stable-key")
	if err != nil || !created {
		t.Fatalf("Submit = (%#v, %t, %v), want created job", first, created, err)
	}

	restarted, err := NewManager(storage)
	if err != nil {
		t.Fatal(err)
	}
	retry, created, err := restarted.Submit("/workspace", "echo", []string{"hello"}, "stable-key")
	if err != nil {
		t.Fatalf("retry after restart returned error: %v", err)
	}
	if created || retry.ID != first.ID {
		t.Fatalf("retry after restart = (%#v, %t), want original job %q", retry, created, first.ID)
	}
}
