package envelope_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"testing"

	"github.com/laidback/shiftctl/internal/envelope"
)

// captureWriter redirects an *os.File to a buffer for test assertions.
func captureFile(t *testing.T, f **os.File) (*bytes.Buffer, func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	orig := *f
	*f = w
	buf := &bytes.Buffer{}
	done := make(chan struct{})
	go func() {
		io.Copy(buf, r) //nolint:errcheck
		close(done)
	}()
	return buf, func() {
		w.Close()
		<-done
		r.Close()
		*f = orig
	}
}

func TestEmit_WritesToStderr_ByDefault(t *testing.T) {
	buf, restore := captureFile(t, &os.Stderr)

	envelope.Emit(envelope.Options{
		Operation: "test op",
		Status:    envelope.StatusUnchanged,
	})

	restore()
	if !bytes.Contains(buf.Bytes(), []byte(`"status":"unchanged"`)) {
		t.Errorf("stderr should contain status:unchanged, got: %s", buf.String())
	}
}

func TestEmit_WritesToStdout_WhenJSONOutput(t *testing.T) {
	buf, restore := captureFile(t, &os.Stdout)

	envelope.Emit(envelope.Options{
		Operation:  "test op",
		Status:     envelope.StatusChanged,
		JSONOutput: true,
	})

	restore()
	if !bytes.Contains(buf.Bytes(), []byte(`"status":"changed"`)) {
		t.Errorf("stdout should contain status:changed, got: %s", buf.String())
	}
}

func TestEmit_ErrorCode_NullWhenEmpty(t *testing.T) {
	_, restore := captureFile(t, &os.Stderr)

	env := envelope.Emit(envelope.Options{
		Operation: "op",
		Status:    envelope.StatusUnchanged,
		ErrorCode: "",
	})

	restore()

	if env.ErrorCode != nil {
		t.Errorf("ErrorCode should be nil when empty, got %v", *env.ErrorCode)
	}
}

func TestEmit_ErrorCode_SetWhenProvided(t *testing.T) {
	_, restore := captureFile(t, &os.Stderr)

	env := envelope.Emit(envelope.Options{
		Operation: "op",
		Status:    envelope.StatusFailed,
		ErrorCode: "validation_error",
	})

	restore()

	if env.ErrorCode == nil || *env.ErrorCode != "validation_error" {
		t.Errorf("ErrorCode should be \"validation_error\", got %v", env.ErrorCode)
	}
}

func TestEmit_AllFields_Present(t *testing.T) {
	buf, restore := captureFile(t, &os.Stderr)

	envelope.Emit(envelope.Options{
		Operation:     "workspace status",
		Status:        envelope.StatusChanged,
		ChangedCount:  3,
		WarningsCount: 1,
		ErrorCode:     "",
	})

	restore()

	var got map[string]any
	line := bytes.TrimRight(buf.Bytes(), "\n")
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatalf("envelope not valid JSON: %v (got: %s)", err, line)
	}
	for _, field := range []string{"status", "operation", "changed_count", "warnings_count", "error_code"} {
		if _, ok := got[field]; !ok {
			t.Errorf("envelope missing field %q", field)
		}
	}
	if got["operation"] != "workspace status" {
		t.Errorf("operation mismatch: %v", got["operation"])
	}
	if got["changed_count"] != float64(3) {
		t.Errorf("changed_count mismatch: %v", got["changed_count"])
	}
}
