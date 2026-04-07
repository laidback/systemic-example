package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/laidback/shiftctl/internal/logger"
	statuspkg "github.com/laidback/shiftctl/internal/status"
	"github.com/spf13/cobra"
)

func captureOutputFile(t *testing.T, target **os.File) (*bytes.Buffer, func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	orig := *target
	*target = w
	buf := &bytes.Buffer{}
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(buf, r)
		close(done)
	}()
	return buf, func() {
		_ = w.Close()
		<-done
		_ = r.Close()
		*target = orig
	}
}

func TestRunStatusJSONOutputEmitsReportAndEnvelope(t *testing.T) {
	stdoutBuf, restoreStdout := captureOutputFile(t, &os.Stdout)
	stderrBuf, restoreStderr := captureOutputFile(t, &os.Stderr)

	t.Setenv("LAIDBACK_HOME", t.TempDir())
	t.Setenv("LAIDBACK_SYSTEM", t.TempDir())
	t.Setenv("LAIDBACK_WORKSPACE", t.TempDir())

	origLookup := statuspkg.LookupPathForTest()
	origRun := statuspkg.RunExternalForTest()
	t.Cleanup(func() {
		statuspkg.SetLookupPathForTest(origLookup)
		statuspkg.SetRunExternalForTest(origRun)
	})
	statuspkg.SetLookupPathForTest(func(string) (string, error) { return "", os.ErrNotExist })
	statuspkg.SetRunExternalForTest(func(string, ...string) statuspkg.CommandResultForTest { return statuspkg.CommandResultForTest{} })

	gf := &globalFlags{jsonOutput: true, logLevel: "info"}
	// Create a minimal cobra.Command with logger context for runStatus.
	cmd := &cobra.Command{}
	ctx := logger.WithContext(context.Background(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	cmd.SetContext(ctx)
	if err := runStatus(cmd, gf); err != nil {
		restoreStdout()
		restoreStderr()
		t.Fatalf("runStatus returned error: %v", err)
	}

	restoreStdout()
	restoreStderr()

	stdout := stdoutBuf.String()
	if !bytes.Contains([]byte(stdout), []byte(`"laidback_auth"`)) {
		t.Fatalf("expected JSON report in stdout, got %q", stdout)
	}
	if !bytes.Contains([]byte(stdout), []byte(`"operation":"status"`)) {
		t.Fatalf("expected envelope in stdout, got %q", stdout)
	}
	if stderrBuf.Len() != 0 {
		t.Fatalf("expected no stderr when json-output enabled, got %q", stderrBuf.String())
	}
}