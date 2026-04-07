package pipeline_test

import (
	"context"
	"errors"
	"testing"

	"github.com/laidback/shiftctl/internal/pipeline"
)

// stubTask is a configurable test double for pipeline.Task.
type stubTask struct {
	name        string
	runErr      error
	rollbackErr error
	ran         bool
	rolledBack  bool
}

func (s *stubTask) Name() string { return s.name }
func (s *stubTask) Run(_ context.Context) error {
	s.ran = true
	return s.runErr
}
func (s *stubTask) Rollback(_ context.Context) error {
	s.rolledBack = true
	return s.rollbackErr
}

func TestExecute_AllSucceed(t *testing.T) {
	tasks := []*stubTask{
		{name: "a"},
		{name: "b"},
		{name: "c"},
	}
	ifaces := make([]pipeline.Task, len(tasks))
	for i, task := range tasks {
		ifaces[i] = task
	}

	result := pipeline.Execute(context.Background(), ifaces)

	if result.FailedTask != "" {
		t.Errorf("expected no failed task, got %q", result.FailedTask)
	}
	if result.ExecutedCount != 3 {
		t.Errorf("expected ExecutedCount=3, got %d", result.ExecutedCount)
	}
	if result.RollbackError {
		t.Error("expected RollbackError=false")
	}
	for _, task := range tasks {
		if !task.ran {
			t.Errorf("task %q was not run", task.name)
		}
		if task.rolledBack {
			t.Errorf("task %q was unexpectedly rolled back", task.name)
		}
	}
}

func TestExecute_FailedTaskTriggersRollback(t *testing.T) {
	taskA := &stubTask{name: "a"}
	taskB := &stubTask{name: "b"}
	taskC := &stubTask{name: "c", runErr: errors.New("c failed")}

	ifaces := []pipeline.Task{taskA, taskB, taskC}
	result := pipeline.Execute(context.Background(), ifaces)

	if result.FailedTask != "c" {
		t.Errorf("expected FailedTask=\"c\", got %q", result.FailedTask)
	}
	if result.ExecutedCount != 2 {
		t.Errorf("expected ExecutedCount=2 (tasks a and b ran before failure), got %d", result.ExecutedCount)
	}
	if result.RollbackError {
		t.Error("expected RollbackError=false (no rollback errors)")
	}
	// a and b should have been rolled back; c should not
	if !taskA.rolledBack {
		t.Error("task a should have been rolled back")
	}
	if !taskB.rolledBack {
		t.Error("task b should have been rolled back")
	}
	if taskC.rolledBack {
		t.Error("task c should not have been rolled back (it failed during Run)")
	}
}

func TestExecute_RollbackError(t *testing.T) {
	taskA := &stubTask{name: "a", rollbackErr: errors.New("rollback failed")}
	taskB := &stubTask{name: "b", runErr: errors.New("b failed")}

	ifaces := []pipeline.Task{taskA, taskB}
	result := pipeline.Execute(context.Background(), ifaces)

	if result.FailedTask != "b" {
		t.Errorf("expected FailedTask=\"b\", got %q", result.FailedTask)
	}
	if !result.RollbackError {
		t.Error("expected RollbackError=true when rollback fails")
	}
	if result.WarningsCount != 1 {
		t.Errorf("expected WarningsCount=1 for rollback error, got %d", result.WarningsCount)
	}
}

func TestExecute_EmptyPipeline(t *testing.T) {
	result := pipeline.Execute(context.Background(), nil)

	if result.FailedTask != "" {
		t.Errorf("expected no failed task for empty pipeline, got %q", result.FailedTask)
	}
	if result.ExecutedCount != 0 {
		t.Errorf("expected ExecutedCount=0 for empty pipeline, got %d", result.ExecutedCount)
	}
}

func TestExecute_FirstTaskFails(t *testing.T) {
	taskA := &stubTask{name: "a", runErr: errors.New("a failed")}

	ifaces := []pipeline.Task{taskA}
	result := pipeline.Execute(context.Background(), ifaces)

	if result.FailedTask != "a" {
		t.Errorf("expected FailedTask=\"a\", got %q", result.FailedTask)
	}
	if result.ExecutedCount != 0 {
		t.Errorf("expected ExecutedCount=0 when first task fails, got %d", result.ExecutedCount)
	}
	if taskA.rolledBack {
		t.Error("failed task itself should not be rolled back")
	}
}
