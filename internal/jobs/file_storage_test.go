package jobs

import (
	"context"
	"errors"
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

func TestManagerRecoversQueuedAndInterruptedJobs(t *testing.T) {
	storage := NewJSONFileStorage(filepath.Join(t.TempDir(), "jobs.json"))
	manager, err := NewManager(storage)
	if err != nil {
		t.Fatal(err)
	}
	queued, _, err := manager.Submit("/workspace", "echo", []string{"queued"}, "queued-key")
	if err != nil {
		t.Fatal(err)
	}
	running, _, err := manager.Submit("/workspace", "echo", []string{"running"}, "running-key")
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Update(running.ID, StatusRunning, nil, ""); err != nil {
		t.Fatal(err)
	}

	restarted, err := NewManager(storage)
	if err != nil {
		t.Fatal(err)
	}
	queuedIDs, err := restarted.Recover()
	if err != nil {
		t.Fatalf("Recover returned error: %v", err)
	}
	if len(queuedIDs) != 1 || queuedIDs[0] != queued.ID {
		t.Fatalf("recovered queued IDs = %#v, want [%q]", queuedIDs, queued.ID)
	}
	executed := make(chan session.CommandResult, 1)
	worker := NewWorker(restarted, &recordingExecutor{
		called: executed,
		result: session.CommandResult{Output: "resumed", ExitCode: 0},
	}, len(queuedIDs)+1)
	if err := worker.EnqueueRecovered(queuedIDs); err != nil {
		t.Fatalf("EnqueueRecovered returned error: %v", err)
	}
	workerContext, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(workerContext)
	}()
	waitForStatus(t, restarted, queued.ID, StatusSucceeded)
	stopWorker()
	<-workerDone
	select {
	case <-executed:
	default:
		t.Fatal("recovered queued job was not executed")
	}
	interrupted, err := restarted.Get(running.ID)
	if err != nil {
		t.Fatal(err)
	}
	if interrupted.Status != StatusFailed || interrupted.Error != "job interrupted by gateway restart" || interrupted.FinishedAt == nil {
		t.Fatalf("interrupted job recovery = %#v", interrupted)
	}

	loadedAgain, err := NewManager(storage)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := loadedAgain.Get(running.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Status != StatusFailed || persisted.FinishedAt == nil {
		t.Fatalf("recovered failure was not persisted: %#v", persisted)
	}
}

func TestManagerRejectsStoredJobOutsideConfiguredWorkspace(t *testing.T) {
	workspace := t.TempDir()
	storage := NewJSONFileStorage(filepath.Join(t.TempDir(), "jobs.json"))
	if err := storage.Save([]Job{{ID: "outside", Directory: t.TempDir(), Status: StatusQueued}}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(storage, workspace); !errors.Is(err, session.ErrInvalidWorkingDir) {
		t.Fatalf("startup error = %v, want invalid stored working directory", err)
	}
}
