package jobs

import (
	"context"
	"errors"
	"sync"

	"example.com/go-gateway/internal/session"
)

var ErrQueueFull = errors.New("job queue is full")

type Worker struct {
	manager  *Manager
	executor session.CommandExecutor
	queue    chan string
	started  chan struct{}
	stopped  chan struct{}
	start    sync.Once
}

func NewWorker(
	manager *Manager,
	executor session.CommandExecutor,
	queueSize int,
) *Worker {
	if queueSize < 1 {
		queueSize = 1
	}

	return &Worker{
		manager:  manager,
		executor: executor,
		queue:    make(chan string, queueSize),
		started:  make(chan struct{}),
		stopped:  make(chan struct{}),
	}
}

func (w *Worker) Enqueue(jobID string) error {
	select {
	case w.queue <- jobID:
		return nil
	default:
		return ErrQueueFull
	}
}
func (w *Worker) Run(ctx context.Context) {
	w.start.Do(func() { close(w.started) })
	defer close(w.stopped)

	for {
		select {
		case jobID := <-w.queue:
			w.runJob(ctx, jobID)
		case <-ctx.Done():
			for {
				select {
				case jobID := <-w.queue:
					w.runJob(context.Background(), jobID)
				default:
					return
				}
			}
		}
	}
}

func (w *Worker) EnqueueRecovered(jobIDs []string) error {
	for _, id := range jobIDs {
		if err := w.Enqueue(id); err != nil {
			return err
		}
	}
	return nil
}

func (w *Worker) Wait(ctx context.Context) error {
	select {
	case <-w.started:
	case <-ctx.Done():
		return ctx.Err()
	}

	select {
	case <-w.stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Worker) runJob(ctx context.Context, jobID string) {
	job, err := w.manager.Get(jobID)
	if err != nil {
		return
	}

	if err := w.manager.Update(jobID, StatusRunning, nil, ""); err != nil {
		return
	}

	result, err := w.executor.Execute(
		ctx,
		job.Directory,
		job.Command,
		job.Args,
	)
	if err != nil {
		_ = w.manager.Update(jobID, StatusFailed, nil, err.Error())
		return
	}

	_ = w.manager.Update(jobID, StatusSucceeded, &result, "")
}
