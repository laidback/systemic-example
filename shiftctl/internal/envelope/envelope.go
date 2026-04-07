// Package envelope implements the Contract Spec v1 §3 result envelope.
//
// Every shiftctl command MUST emit a machine-readable result envelope on exit.
// By default the envelope is written to stderr; with --json-output it is written
// to stdout as the last line.
package envelope

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Status values as defined in Contract Spec v1 §3.1.
const (
	StatusChanged   = "changed"
	StatusUnchanged = "unchanged"
	StatusFailed    = "failed"
)

// Envelope is the result envelope emitted by every shiftctl command.
type Envelope struct {
	Status        string  `json:"status"`
	Operation     string  `json:"operation"`
	ChangedCount  int     `json:"changed_count"`
	WarningsCount int     `json:"warnings_count"`
	ErrorCode     *string `json:"error_code"`
	DurationMs    *int64  `json:"duration_ms,omitempty"`
}

// Options controls how the envelope is built and where it is written.
type Options struct {
	// Operation is the sub-command path, e.g. "status" or "workspace status".
	Operation string
	// Status is one of StatusChanged, StatusUnchanged, StatusFailed.
	Status string
	// ChangedCount is the number of resources mutated; 0 for read-only commands.
	ChangedCount int
	// WarningsCount is the number of non-fatal warnings emitted.
	WarningsCount int
	// ErrorCode is a short error token when status is failed; empty means null.
	ErrorCode string
	// DurationMs is the wall-clock duration of the command in milliseconds.
	// When non-nil, included in the envelope as "duration_ms".
	DurationMs *int64
	// JSONOutput writes the envelope to stdout instead of stderr.
	JSONOutput bool
}

// Emit builds and writes the result envelope.
// It returns the envelope for callers that need to inspect it.
func Emit(opts Options) Envelope {
	var errCode *string
	if opts.ErrorCode != "" {
		errCode = &opts.ErrorCode
	}

	env := Envelope{
		Status:        opts.Status,
		Operation:     opts.Operation,
		ChangedCount:  opts.ChangedCount,
		WarningsCount: opts.WarningsCount,
		ErrorCode:     errCode,
		DurationMs:    opts.DurationMs,
	}

	var w io.Writer = os.Stderr
	if opts.JSONOutput {
		w = os.Stdout
	}

	data, err := json.Marshal(env)
	if err != nil {
		// Fallback: write a minimal error envelope to the same writer — must not panic.
		marshalErrorCode := "marshal_error"
		fallbackEnv := Envelope{
			Status:        StatusFailed,
			Operation:     opts.Operation,
			ChangedCount:  0,
			WarningsCount: 0,
			ErrorCode:     &marshalErrorCode,
		}
		fmt.Fprintf(w, `{"status":"failed","operation":%q,"changed_count":0,"warnings_count":0,"error_code":"marshal_error"}`+"\n", opts.Operation)
		return fallbackEnv
	}

	fmt.Fprintln(w, string(data))

	return env
}
