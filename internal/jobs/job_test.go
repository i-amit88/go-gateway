package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"example.com/go-gateway/internal/session"
)

type recordingExecutor struct {
	result session.CommandResult
	err    error
	called chan session.CommandResult
}

func (e *recordingExecutor) Execute(ctx context.Context, dir string, command string, args []string) (session.CommandResult, error) {
	if e.called != nil {
		e.called <- session.CommandResult{Output: fmt.Sprintf("%s:%s:%s", dir, command, args[0])}
	}
	if e.err != nil {
		return session.CommandResult{}, e.err
	}
	return e.result, nil
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	manager, err := NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func TestManagerSubmitAndGet(t *testing.T) {
	manager := newTestManager(t)
	args := []string{"hello"}
	job, _, err := manager.Submit(t.TempDir(), "echo", args, "")
	if err != nil {
		t.Fatal(err)
	}

	if job.ID == "" {
		t.Fatal("Submit returned an empty job ID")
	}
	if job.Status != StatusQueued {
		t.Fatalf("status = %q, want %q", job.Status, StatusQueued)
	}
	if job.Command != "echo" || len(job.Args) != 1 || job.Args[0] != "hello" {
		t.Fatalf("unexpected submitted job: %#v", job)
	}

	args[0] = "changed outside manager"
	job.Args[0] = "changed in returned job"

	got, err := manager.Get(job.ID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.Args[0] != "hello" {
		t.Fatalf("stored args changed through caller slice: %q", got.Args[0])
	}
	got.Args[0] = "changed in fetched job"

	again, err := manager.Get(job.ID)
	if err != nil {
		t.Fatalf("second Get returned error: %v", err)
	}
	if again.Args[0] != "hello" {
		t.Fatalf("stored args changed through fetched job: %q", again.Args[0])
	}
}

func TestManagerConfinesJobsToWorkspace(t *testing.T) {
	workspace := t.TempDir()
	inside := t.TempDir()
	manager, err := NewManager(nil, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := manager.Submit(inside, "echo", []string{"hello"}, ""); !errors.Is(err, session.ErrInvalidWorkingDir) {
		t.Fatalf("outside workspace error = %v, want ErrInvalidWorkingDir", err)
	}
	if _, _, err := manager.Submit(workspace, "echo", []string{"hello"}, ""); err != nil {
		t.Fatalf("workspace root rejected: %v", err)
	}
}

func TestWorkerRunsJobAndUpdatesStatus(t *testing.T) {
	manager := newTestManager(t)
	executor := &recordingExecutor{
		result: session.CommandResult{Output: "done", ExitCode: 0},
	}
	worker := NewWorker(manager, executor, 1)
	job, _, err := manager.Submit(t.TempDir(), "echo", []string{"hello"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Enqueue(job.ID); err != nil {
		t.Fatalf("Enqueue returned error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(ctx)
	}()
	waitForStatus(t, manager, job.ID, StatusSucceeded)
	cancel()
	<-workerDone

	got, err := manager.Get(job.ID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.Result == nil || got.Result.Output != "done" || got.FinishedAt == nil || got.StartedAt == nil {
		t.Fatalf("job missing result or timestamps: %#v", got)
	}
}

func TestWorkerRecordsExecutionFailure(t *testing.T) {
	manager := newTestManager(t)
	worker := NewWorker(manager, &recordingExecutor{err: errors.New("command failed")}, 1)
	job, _, err := manager.Submit(t.TempDir(), "bad-command", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Enqueue(job.ID); err != nil {
		t.Fatalf("Enqueue returned error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(ctx)
	}()
	waitForStatus(t, manager, job.ID, StatusFailed)
	cancel()
	<-workerDone

	got, err := manager.Get(job.ID)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if got.Error != "command failed" || got.FinishedAt == nil {
		t.Fatalf("job failure details = %#v", got)
	}
}

func TestWorkerEnqueueReportsFullQueue(t *testing.T) {
	worker := NewWorker(newTestManager(t), &recordingExecutor{}, 1)
	if err := worker.Enqueue("first"); err != nil {
		t.Fatalf("first Enqueue returned error: %v", err)
	}
	if err := worker.Enqueue("second"); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("second Enqueue error = %v, want ErrQueueFull", err)
	}
}

func TestWorkerDrainsAcceptedJobsBeforeWaitReturns(t *testing.T) {
	manager := newTestManager(t)
	executed := make(chan session.CommandResult, 1)
	executor := &recordingExecutor{
		called: executed,
		result: session.CommandResult{Output: "completed", ExitCode: 0},
	}
	worker := NewWorker(manager, executor, 1)
	job, _, err := manager.Submit(t.TempDir(), "echo", []string{"hello"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Enqueue(job.ID); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go worker.Run(ctx)
	cancel()

	waitContext, stopWaiting := context.WithTimeout(context.Background(), time.Second)
	defer stopWaiting()
	if err := worker.Wait(waitContext); err != nil {
		t.Fatalf("Wait returned error: %v", err)
	}
	select {
	case <-executed:
	default:
		t.Fatal("worker returned before draining the accepted job")
	}
	finished, err := manager.Get(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != StatusSucceeded {
		t.Fatalf("job status after worker drain = %q, want succeeded", finished.Status)
	}
}

func TestWorkerWaitHonorsContextDeadline(t *testing.T) {
	worker := NewWorker(newTestManager(t), &recordingExecutor{}, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := worker.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait error = %v, want deadline exceeded", err)
	}
}

func waitForStatus(t *testing.T, manager *Manager, id string, want Status) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		job, err := manager.Get(id)
		if err == nil && job.Status == want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	job, err := manager.Get(id)
	t.Fatalf("job did not reach status %q before timeout, job=%#v err=%v", want, job, err)
}

func TestManagerGetUnknownJob(t *testing.T) {
	_, err := newTestManager(t).Get("missing")
	if !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("Get error = %v, want ErrJobNotFound", err)
	}
}

func TestManagerSubmitUsesIdempotencyKey(t *testing.T) {
	manager := newTestManager(t)
	first, created, err := manager.Submit("/workspace", "echo", []string{"one"}, "request-1")
	if err != nil || !created {
		t.Fatalf("first Submit = (%#v, %t, %v), want created job", first, created, err)
	}

	retry, created, err := manager.Submit("/other", "git", []string{"different"}, "request-1")
	if err != nil {
		t.Fatalf("retry Submit returned error: %v", err)
	}
	if created {
		t.Fatal("retry created a second job")
	}
	if retry.ID != first.ID {
		t.Fatalf("retry ID = %q, want original ID %q", retry.ID, first.ID)
	}

	other, created, err := manager.Submit("/workspace", "echo", []string{"one"}, "request-2")
	if err != nil || !created {
		t.Fatalf("different key Submit = (%#v, %t, %v), want new job", other, created, err)
	}
	if other.ID == first.ID {
		t.Fatal("different idempotency keys returned the same job ID")
	}
}

func TestManagerConcurrentSubmitWithSameIdempotencyKeyCreatesOneJob(t *testing.T) {
	manager := newTestManager(t)
	const submissions = 32
	jobIDs := make(chan string, submissions)
	var wait sync.WaitGroup
	for range submissions {
		wait.Add(1)
		go func() {
			defer wait.Done()
			job, _, err := manager.Submit("/workspace", "echo", []string{"hello"}, "same-key")
			if err != nil {
				jobIDs <- "error: " + err.Error()
				return
			}
			jobIDs <- job.ID
		}()
	}
	wait.Wait()
	close(jobIDs)

	var firstID string
	for id := range jobIDs {
		if len(id) >= 7 && id[:7] == "error: " {
			t.Fatal(id)
		}
		if firstID == "" {
			firstID = id
		} else if id != firstID {
			t.Fatalf("concurrent submission returned job IDs %q and %q", firstID, id)
		}
	}
	manager.mu.RLock()
	jobCount := len(manager.jobs)
	manager.mu.RUnlock()
	if jobCount != 1 {
		t.Fatalf("manager stored %d jobs, want 1", jobCount)
	}
}

func TestManagerSupportsConcurrentSubmitAndGet(t *testing.T) {
	manager := newTestManager(t)
	const count = 40
	var wait sync.WaitGroup
	errorsFound := make(chan error, count)

	for range count {
		wait.Add(1)
		go func() {
			defer wait.Done()
			job, _, err := manager.Submit(t.TempDir(), "echo", []string{"hello"}, "")
			if err != nil {
				errorsFound <- err
				return
			}
			if _, err := manager.Get(job.ID); err != nil {
				errorsFound <- err
			}
		}()
	}

	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Errorf("Get after concurrent Submit failed: %v", err)
	}
}
