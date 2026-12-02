package jobs

import (
	"context"
	"errors"

	"example.com/go-gateway/internal/session"
)

var ErrQueueFull = errors.New("job queue is full")

type Worker struct {
	manager  *Manager
	executor session.CommandExecutor
	queue    chan string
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
	for {
		select {
		case <-ctx.Done():
			return
		case jobID := <-w.queue:
			w.runJob(ctx, jobID)
		}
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
