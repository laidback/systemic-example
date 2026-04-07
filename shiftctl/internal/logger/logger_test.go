package logger

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestParseLevelDefaults(t *testing.T) {
	tests := []struct {
		input string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"info", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"fatal", slog.Level(slog.LevelError + 4)},
		{"DEBUG", slog.LevelDebug},
		{"unknown", slog.LevelInfo},
		{"", slog.LevelInfo},
	}
	for _, tt := range tests {
		if got := ParseLevel(tt.input); got != tt.want {
			t.Errorf("ParseLevel(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestRedaction(t *testing.T) {
	var buf bytes.Buffer
	h := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: redactAttr,
	})
	l := slog.New(h)

	l.Info("test", "github_token", "ghp_secret123", "name", "alice")

	out := buf.String()
	if strings.Contains(out, "ghp_secret123") {
		t.Fatalf("expected token to be redacted, got: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in output, got: %s", out)
	}
	if !strings.Contains(out, "alice") {
		t.Fatalf("expected non-secret value preserved, got: %s", out)
	}
}

func TestContextRoundTrip(t *testing.T) {
	l := slog.Default()
	ctx := WithContext(context.Background(), l)
	got := FromContext(ctx)
	if got != l {
		t.Fatal("FromContext did not return the stored logger")
	}
}

func TestFromContextFallback(t *testing.T) {
	got := FromContext(context.Background())
	if got == nil {
		t.Fatal("FromContext returned nil for empty context")
	}
}
