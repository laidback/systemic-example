package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/laidback/shiftctl/internal/envelope"
	"github.com/laidback/shiftctl/internal/logger"
	"github.com/laidback/shiftctl/internal/profile"
	"github.com/spf13/cobra"
)

type selfBootstrapFlags struct {
	RepoURL string
	Force   bool
}

func newBootstrapCmd(gf *globalFlags) *cobra.Command {
	flags := &selfBootstrapFlags{}

	cmd := &cobra.Command{
		Use:   "bootstrap",
		Short: "Bootstrap or refresh laidback-system checkout",
		Long: `Bootstrap laidback-system checkout under LAIDBACK_SYSTEM.

Behavior mirrors the install bootstrap-self phase with non-destructive defaults:
- existing git checkout: verify and fast-forward pull
- missing checkout: clone repository
- non-git path: fail unless --force is provided`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runBootstrap(cmd, gf, flags)
		},
	}

	cmd.Flags().StringVar(&flags.RepoURL, "repo-url", "https://github.com/laidback/laidback-system", "repository URL used when cloning")
	cmd.Flags().BoolVar(&flags.Force, "force", false, "allow replacement when LAIDBACK_SYSTEM exists but is not a git checkout")

	return cmd
}

func runBootstrap(cmd *cobra.Command, gf *globalFlags, flags *selfBootstrapFlags) error {
	start := time.Now()
	log := logger.FromContext(cmd.Context())
	laidbackSystem := resolvedLaidbackSystem()
	prof, err := profile.Resolve()
	if err != nil {
		envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "invalid_profile", JSONOutput: gf.jsonOutput})
		return err
	}
	_ = prof

	repoURL := strings.TrimSpace(flags.RepoURL)
	if repoURL == "" {
		repoURL = "https://github.com/laidback/laidback-system"
	}
	log.Info("bootstrap starting", "target", laidbackSystem, "repo_url", repoURL)

	changed := 0
	warnings := 0

	if isGitRepo(laidbackSystem) {
		log.Info("existing checkout detected")
		if err := runCmd(laidbackSystem, "git", "rev-parse", "--is-inside-work-tree"); err != nil {
			envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "invalid_checkout", JSONOutput: gf.jsonOutput})
			return fmt.Errorf("existing checkout is invalid: %w", err)
		}

		beforeRef, err := cmdOutput(laidbackSystem, "git", "rev-parse", "HEAD")
		if err != nil {
			envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "git_error", JSONOutput: gf.jsonOutput})
			return fmt.Errorf("read current HEAD: %w", err)
		}
		log.Debug("current HEAD", "ref", beforeRef)

		if err := runCmd(laidbackSystem, "git", "pull", "--ff-only", "--quiet"); err != nil {
			warnings++
			log.Warn("git pull failed, continuing unchanged", "error", err)
			envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusUnchanged, WarningsCount: warnings, JSONOutput: gf.jsonOutput})
			return nil
		}

		afterRef, err := cmdOutput(laidbackSystem, "git", "rev-parse", "HEAD")
		if err != nil {
			warnings++
			log.Warn("unable to read HEAD after pull", "error", err)
		} else if beforeRef != afterRef {
			log.Debug("updated HEAD", "before", beforeRef, "after", afterRef)
			changed++
		}
	} else {
		if pathExists(laidbackSystem) {
			if !flags.Force {
				envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "path_conflict", JSONOutput: gf.jsonOutput})
				return fmt.Errorf("path exists but is not a git checkout: %s (use --force to replace)", laidbackSystem)
			}
			if err := os.RemoveAll(laidbackSystem); err != nil {
				envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "path_conflict", JSONOutput: gf.jsonOutput})
				return fmt.Errorf("remove existing path: %w", err)
			}
			log.Debug("removed existing non-git path", "path", laidbackSystem)
			changed++
		}

		if err := os.MkdirAll(filepath.Dir(laidbackSystem), 0o755); err != nil {
			envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "filesystem_error", JSONOutput: gf.jsonOutput})
			return fmt.Errorf("prepare parent directory: %w", err)
		}

		log.Info("cloning repository", "url", repoURL, "target", laidbackSystem)

		if err := runCmd("", "git", "clone", "--depth=1", repoURL, laidbackSystem); err != nil {
			envelope.Emit(envelope.Options{Operation: "bootstrap", Status: envelope.StatusFailed, ErrorCode: "git_error", JSONOutput: gf.jsonOutput})
			return fmt.Errorf("clone repository: %w", err)
		}
		changed++
	}

	if err := runCmd("", "git", "config", "--global", "--add", "safe.directory", laidbackSystem); err != nil {
		warnings++
		log.Warn("failed to add safe.directory", "error", err)
	}

	status := envelope.StatusUnchanged
	if changed > 0 {
		status = envelope.StatusChanged
	}
	log.Info("bootstrap complete", "status", status, "changed", changed, "warnings", warnings)
	ms := time.Since(start).Milliseconds()
	envelope.Emit(envelope.Options{
		Operation:     "bootstrap",
		Status:        status,
		ChangedCount:  changed,
		WarningsCount: warnings,
		DurationMs:    &ms,
		JSONOutput:    gf.jsonOutput,
	})
	return nil
}

func isGitRepo(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(path, ".git"))
	if err != nil {
		return false
	}
	return st.IsDir()
}

func runCmd(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run()
}

func cmdOutput(dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
