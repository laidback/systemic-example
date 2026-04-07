package status

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollect_RedactsEnvVarsAndHandlesMissingTools(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "secret-token")
	t.Setenv("AWS_PROFILE", "dev-profile")

	origLookup := lookupPath
	origRun := runExternal
	t.Cleanup(func() {
		lookupPath = origLookup
		runExternal = origRun
	})

	lookupPath = func(name string) (string, error) {
		switch name {
		case "gh":
			return "/usr/bin/gh", nil
		case "kubectl":
			return "", errors.New("missing")
		default:
			return "", errors.New("missing")
		}
	}
	runExternal = func(name string, args ...string) commandResult {
		if name == "gh" && len(args) > 0 && args[0] == "--version" {
			return commandResult{stdout: "gh version 2.89.0"}
		}
		if name == "gh" {
			return commandResult{stderr: "github.com\n  ✓ Logged in to github.com account laidback"}
		}
		return commandResult{err: errors.New("unexpected")}
	}

	tempDir := t.TempDir()
	report := Collect("dev", "0.0.0-test", filepath.Join(tempDir, ".laidback"), filepath.Join(tempDir, "system"), filepath.Join(tempDir, "workspace"))

	if !report.LaidbackAuth.Env["GITHUB_TOKEN"].Present {
		t.Fatalf("expected GITHUB_TOKEN to be marked present")
	}
	if got := derefOr(report.LaidbackAuth.Env["GITHUB_TOKEN"].Value, ""); got != "<redacted>" {
		t.Fatalf("expected redacted env value, got %q", got)
	}
	if report.LaidbackAuth.Tools["gh"].Status != "ok" {
		t.Fatalf("expected gh status ok, got %q", report.LaidbackAuth.Tools["gh"].Status)
	}
	if report.LaidbackAuth.Tools["kubectl"].Status != "missing" {
		t.Fatalf("expected kubectl missing, got %q", report.LaidbackAuth.Tools["kubectl"].Status)
	}
	if report.ToolsShort["gh"].Version == "" {
		t.Fatalf("expected gh version in tools short")
	}
}

func TestCollect_HandlesPartialAuthFailure(t *testing.T) {
	origLookup := lookupPath
	origRun := runExternal
	t.Cleanup(func() {
		lookupPath = origLookup
		runExternal = origRun
	})

	lookupPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	runExternal = func(name string, args ...string) commandResult {
		switch name {
		case "gh":
			if len(args) > 0 && args[0] == "--version" {
				return commandResult{stdout: "gh version 2.89.0"}
			}
			return commandResult{stderr: "not logged into any GitHub hosts", err: errors.New("exit 1")}
		case "glab":
			if len(args) > 0 && args[0] == "--version" {
				return commandResult{stdout: "glab 1.91.0"}
			}
			return commandResult{stdout: "Authenticated as laidback"}
		case "aws":
			return commandResult{stderr: "unable to locate credentials", err: errors.New("exit 1")}
		case "jira":
			return commandResult{stderr: "not authenticated", err: errors.New("exit 1")}
		case "kubectl":
			return commandResult{stderr: "current-context is not set", err: errors.New("exit 1")}
		default:
			return commandResult{}
		}
	}

	report := Collect("dev", "0.0.0-test", "/tmp/home", "/tmp/system", "/tmp/workspace")
	if report.LaidbackAuth.Tools["gh"].Status != "unauthenticated" {
		t.Fatalf("expected gh unauthenticated, got %q", report.LaidbackAuth.Tools["gh"].Status)
	}
	if report.LaidbackAuth.Tools["glab"].Status != "ok" {
		t.Fatalf("expected glab ok, got %q", report.LaidbackAuth.Tools["glab"].Status)
	}
	if report.LaidbackAuth.Tools["aws"].Status != "unauthenticated" {
		t.Fatalf("expected aws unauthenticated, got %q", report.LaidbackAuth.Tools["aws"].Status)
	}
}

func TestWriteHumanAndJSON(t *testing.T) {
	report := Report{
		Profile:           "dev",
		LaidbackSystem:    RepoStatus{Path: "/tmp/system", Exists: true, Branch: "master", Dirty: true, StatusLine: " M README.md"},
		LaidbackWorkspace: WorkspaceStatus{Path: "/tmp/workspace", Exists: true, Repos: 3},
		LaidbackHome:      PathStatus{Path: "/tmp/home", Exists: true},
		LaidbackSecrets:   PathStatus{Path: "/tmp/home/secrets", Exists: false},
		LaidbackAuth: AuthStatus{
			Env:   map[string]EnvVarStatus{"GITHUB_TOKEN": {Present: true, Value: stringPtr("<redacted>")}},
			Tools: map[string]ToolStatus{"gh": {Present: true, Status: "ok", Detail: "logged in"}},
		},
		ToolsShort: map[string]ToolStatus{"shiftctl": {Present: true, Status: "ok", Version: "v0.1.0"}},
	}

	var human bytes.Buffer
	WriteHuman(&human, report)
	if !strings.Contains(human.String(), "Home") {
		t.Fatalf("expected human output section, got %q", human.String())
	}

	var jsonBuf bytes.Buffer
	if err := WriteJSON(&jsonBuf, report); err != nil {
		t.Fatalf("WriteJSON returned error: %v", err)
	}
	if !strings.Contains(jsonBuf.String(), "\"laidback_auth\"") {
		t.Fatalf("expected JSON output to contain report fields, got %q", jsonBuf.String())
	}
	if !strings.HasSuffix(jsonBuf.String(), "\n") {
		t.Fatalf("expected JSON output to end with newline")
	}
}

func stringPtr(value string) *string {
	return &value
}