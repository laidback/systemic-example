package pipeline

import (
	"context"
	"time"
)

// Task is the atomic unit in the workflow pipeline.
type Task interface {
	Name() string
	Run(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// Observer receives lifecycle events during pipeline execution.
// Implementations must be safe for sequential calls (not concurrent).
type Observer interface {
	TaskStarted(taskName string)
	TaskCompleted(taskName string, duration time.Duration)
	TaskFailed(taskName string, duration time.Duration, err error)
	RollbackStarted(taskName string)
	RollbackCompleted(taskName string, err error)
}

// noopObserver is the default observer with zero overhead.
type noopObserver struct{}

func (noopObserver) TaskStarted(string)                              {}
func (noopObserver) TaskCompleted(string, time.Duration)             {}
func (noopObserver) TaskFailed(string, time.Duration, error)         {}
func (noopObserver) RollbackStarted(string)                          {}
func (noopObserver) RollbackCompleted(string, error)                 {}

// Option configures pipeline execution.
type Option func(*options)

type options struct {
	observer Observer
}

// WithObserver sets an observer for pipeline lifecycle events.
func WithObserver(o Observer) Option {
	return func(opts *options) {
		opts.observer = o
	}
}

// Result captures pipeline execution outcome for envelope mapping.
// ExecutedCount is the number of tasks that ran to completion (not the number of
// resources mutated — callers decide whether execution implies a mutation).
type Result struct {
	ExecutedCount int
	WarningsCount int
	FailedTask    string
	RollbackError bool
	Duration      time.Duration
	TaskDurations map[string]time.Duration
}

// Execute runs tasks sequentially and rolls back completed tasks in reverse order on failure.
func Execute(ctx context.Context, tasks []Task, opts ...Option) Result {
	cfg := options{observer: noopObserver{}}
	for _, opt := range opts {
		opt(&cfg)
	}
	obs := cfg.observer

	result := Result{TaskDurations: make(map[string]time.Duration, len(tasks))}
	executed := make([]Task, 0, len(tasks))
	pipelineStart := time.Now()

	for _, task := range tasks {
		name := task.Name()
		obs.TaskStarted(name)
		taskStart := time.Now()

		if err := task.Run(ctx); err != nil {
			d := time.Since(taskStart)
			result.TaskDurations[name] = d
			obs.TaskFailed(name, d, err)
			result.FailedTask = name

			for i := len(executed) - 1; i >= 0; i-- {
				rbName := executed[i].Name()
				obs.RollbackStarted(rbName)
				if rbErr := executed[i].Rollback(ctx); rbErr != nil {
					result.RollbackError = true
					result.WarningsCount++
					obs.RollbackCompleted(rbName, rbErr)
				} else {
					obs.RollbackCompleted(rbName, nil)
				}
			}
			result.Duration = time.Since(pipelineStart)
			return result
		}

		d := time.Since(taskStart)
		result.TaskDurations[name] = d
		obs.TaskCompleted(name, d)
		executed = append(executed, task)
		result.ExecutedCount++
	}

	result.Duration = time.Since(pipelineStart)
	return result
}
