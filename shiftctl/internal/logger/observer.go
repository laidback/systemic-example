package logger

import (
	"log/slog"
	"time"

	"github.com/laidback/shiftctl/internal/pipeline"
)

// SlogObserver implements pipeline.Observer by logging lifecycle events
// via a structured slog.Logger.
type SlogObserver struct {
	Log *slog.Logger
}

var _ pipeline.Observer = (*SlogObserver)(nil)

func (o *SlogObserver) TaskStarted(name string) {
	o.Log.Info("task started", "task", name)
}

func (o *SlogObserver) TaskCompleted(name string, d time.Duration) {
	o.Log.Info("task completed", "task", name, "duration_ms", d.Milliseconds())
}

func (o *SlogObserver) TaskFailed(name string, d time.Duration, err error) {
	o.Log.Error("task failed", "task", name, "duration_ms", d.Milliseconds(), "error", err)
}

func (o *SlogObserver) RollbackStarted(name string) {
	o.Log.Warn("rollback started", "task", name)
}

func (o *SlogObserver) RollbackCompleted(name string, err error) {
	if err != nil {
		o.Log.Error("rollback failed", "task", name, "error", err)
	} else {
		o.Log.Info("rollback completed", "task", name)
	}
}
