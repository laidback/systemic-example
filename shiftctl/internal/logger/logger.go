// Package logger provides structured logging via log/slog with secret
// redaction and context propagation for the shiftctl CLI.
//
// All log output is written to stderr to keep stdout clean for
// result envelopes, JSON reports, and MCP protocol traffic.
package logger

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

type ctxKey struct{}

// secretPatterns are substrings that trigger value redaction in log attributes.
// Mirrors the patterns in shiftmcp/logger.js for parity.
var secretPatterns = []string{
	"token", "secret", "password", "credential", "api_key", "apikey",
	"auth", "bearer", "private_key", "access_key",
}

// ParseLevel converts a level string to slog.Level.
// Accepted values: debug, info, warn, error, fatal.
// Fatal maps to slog.LevelError + 4 (above Error).
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "fatal":
		return slog.Level(slog.LevelError + 4)
	default:
		return slog.LevelInfo
	}
}

// New creates a leveled slog.Logger that writes to stderr.
// When jsonMode is true, output is JSON (for machine/MCP surfaces);
// otherwise it uses the human-readable text handler.
func New(level string, jsonMode bool) *slog.Logger {
	lvl := ParseLevel(level)
	opts := &slog.HandlerOptions{
		Level:       lvl,
		ReplaceAttr: redactAttr,
	}

	var handler slog.Handler
	if jsonMode {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	} else {
		handler = slog.NewTextHandler(os.Stderr, opts)
	}

	return slog.New(handler)
}

// redactAttr replaces values of attributes whose keys match secret patterns.
func redactAttr(_ []string, a slog.Attr) slog.Attr {
	key := strings.ToLower(a.Key)
	for _, pat := range secretPatterns {
		if strings.Contains(key, pat) {
			a.Value = slog.StringValue("[REDACTED]")
			return a
		}
	}
	return a
}

// WithContext stores the logger in the context.
func WithContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromContext extracts the logger from the context.
// Returns slog.Default() if no logger was stored.
func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}
