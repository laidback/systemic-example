// shiftctl — Laidback control-plane CLI (Go/Cobra rewrite, ADR-002).
//
// Install: /usr/local/bin/shiftctl
// Module:  github.com/laidback/shiftctl
//
// Contract references:
//   - Result envelope:   docs/CONTRACT_SPEC_v1.md §3
//   - Exit codes:        docs/CONTRACT_SPEC_v1.md §7
//   - Profile contract:  docs/PROFILES.md §2
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/laidback/shiftctl/internal/envelope"
	"github.com/laidback/shiftctl/internal/logger"
	"github.com/laidback/shiftctl/internal/profile"
	statuspkg "github.com/laidback/shiftctl/internal/status"
	"github.com/laidback/shiftctl/internal/tui"
	"github.com/spf13/cobra"
)

const version = "0.1.0"

// validLogLevels matches the Contract Spec v1 and prior bin/shiftctl behaviour.
var validLogLevels = map[string]bool{
	"debug": true,
	"info":  true,
	"warn":  true,
	"error": true,
	"fatal": true,
}

// globalFlags holds the persistent flags shared across all commands.
type globalFlags struct {
	logLevel   string
	jsonOutput bool
}

func main() {
	gf := &globalFlags{}
	cobra.EnableCommandSorting = false

	rootCmd := &cobra.Command{
		Use:     "shiftctl",
		Short:   "Laidback control-plane CLI",
		Version: version,
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
		// Silence default error/usage on RunE failures so we can emit the
		// result envelope before the process exits.
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if !validLogLevels[gf.logLevel] {
				return fmt.Errorf("invalid log level %q: must be one of debug|info|warn|error|fatal", gf.logLevel)
			}
			log := logger.New(gf.logLevel, gf.jsonOutput)
			cmd.SetContext(logger.WithContext(cmd.Context(), log))
			return nil
		},
	}

	defaultLogLevel := os.Getenv("LAIDBACK_LOG_LEVEL")
	if defaultLogLevel == "" {
		defaultLogLevel = "info"
	}

	rootCmd.PersistentFlags().StringVar(&gf.logLevel, "log-level", defaultLogLevel,
		"log level (debug|info|warn|error|fatal)")
	rootCmd.PersistentFlags().BoolVar(&gf.jsonOutput, "json-output", false,
		"write result envelope to stdout instead of stderr")

	rootCmd.AddCommand(
		newStatusCmd(gf),
		newWorkspaceCmd(gf),
		newBootstrapCmd(gf),
	)

	// ExecuteC returns the command that was (attempted to be) run, enabling us
	// to derive the operation name for the error envelope even when Cobra fails
	// before RunE is reached (unknown command, invalid flags, bad log level, etc.).
	cmd, err := rootCmd.ExecuteC()
	if err != nil {
		op := "unknown"
		if cmd != nil {
			// CommandPath() returns e.g. "shiftctl" or "shiftctl workspace status".
			// Strip the binary name (and optional trailing space) to get the bare
			// operation string; root-command errors resolve to "".
			op = strings.TrimPrefix(strings.TrimPrefix(cmd.CommandPath(), "shiftctl"), " ")
		}
		envelope.Emit(envelope.Options{
			Operation:  op,
			Status:     envelope.StatusFailed,
			ErrorCode:  "argument_error",
			JSONOutput: gf.jsonOutput,
		})
		fmt.Fprintln(os.Stderr, "shiftctl:", err)
		os.Exit(1)
	}
}

// --- status command -----------------------------------------------------------

func newStatusCmd(gf *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "System status (read-only)",
		Long: `Show system status.

Emits a Contract Spec v1 result envelope (§3) to stderr (or stdout with
--json-output). This is a read-only command; it always returns status=unchanged.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(cmd, gf)
		},
	}
}

func runStatus(cmd *cobra.Command, gf *globalFlags) error {
	start := time.Now()
	log := logger.FromContext(cmd.Context())
	prof, err := profile.Resolve()
	if err != nil {
		envelope.Emit(envelope.Options{
			Operation:  "status",
			Status:     envelope.StatusFailed,
			ErrorCode:  "invalid_profile",
			JSONOutput: gf.jsonOutput,
		})
		return err
	}

	laidbackHome := resolvedLaidbackHome()
	laidbackWorkspace := resolvedLaidbackWorkspace()
	laidbackSystem := resolvedLaidbackSystem()
	report := statuspkg.Collect(prof, version, laidbackHome, laidbackSystem, laidbackWorkspace)
	log.Debug("status collected", "profile", prof)

	if gf.jsonOutput {
		if err := statuspkg.WriteJSON(os.Stdout, report); err != nil {
			envelope.Emit(envelope.Options{
				Operation:  "status",
				Status:     envelope.StatusFailed,
				ErrorCode:  "json_report_error",
				JSONOutput: gf.jsonOutput,
			})
			return err
		}
	} else {
		tui.WriteStatus(os.Stderr, report)
	}

	// Result envelope — read-only commands always return unchanged (§4.3).
	ms := time.Since(start).Milliseconds()
	envelope.Emit(envelope.Options{
		Operation:  "status",
		Status:     envelope.StatusUnchanged,
		DurationMs: &ms,
		JSONOutput: gf.jsonOutput,
	})
	return nil
}

// --- workspace command --------------------------------------------------------

func newWorkspaceCmd(gf *globalFlags) *cobra.Command {
	workspaceCmd := &cobra.Command{
		Use:   "workspace",
		Short: "Workspace commands",
	}
	workspaceCmd.AddCommand(newWorkspaceStatusCmd(gf))
	return workspaceCmd
}

func newWorkspaceStatusCmd(gf *globalFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show workspace config and file status (read-only)",
		Long: `Show workspace configuration paths and file status.

Emits a Contract Spec v1 result envelope (§3). This is a read-only command;
it always returns status=unchanged.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runWorkspaceStatus(cmd, gf)
		},
	}
}

func runWorkspaceStatus(cmd *cobra.Command, gf *globalFlags) error {
	start := time.Now()
	log := logger.FromContext(cmd.Context())
	prof, err := profile.Resolve()
	if err != nil {
		envelope.Emit(envelope.Options{
			Operation:  "workspace status",
			Status:     envelope.StatusFailed,
			ErrorCode:  "invalid_profile",
			JSONOutput: gf.jsonOutput,
		})
		return err
	}

	laidbackHome := resolvedLaidbackHome()
	laidbackSystem := resolvedLaidbackSystem()
	laidbackWorkspace := resolvedLaidbackWorkspace()
	laidbackSecrets := filepath.Join(laidbackHome, "secrets")

	log.Debug("workspace status", "profile", prof, "home", laidbackHome)

	// Human-readable status lines — to stdout when --json-output (so envelope
	// remains the last stdout line per Contract Spec v1 §3.2), otherwise stderr.
	out := io.Writer(os.Stderr)
	if gf.jsonOutput {
		out = os.Stdout
	}
	fmt.Fprintf(out, "profile:             %s\n", prof)
	fmt.Fprintf(out, "LAIDBACK_HOME:       %s  [exists: %v]\n",
		laidbackHome, pathExists(laidbackHome))
	fmt.Fprintf(out, "LAIDBACK_SYSTEM:     %s  [exists: %v]\n",
		laidbackSystem, pathExists(laidbackSystem))
	fmt.Fprintf(out, "LAIDBACK_WORKSPACE:  %s  [exists: %v]\n",
		laidbackWorkspace, pathExists(laidbackWorkspace))
	fmt.Fprintf(out, "secrets:             %s  [exists: %v]\n",
		laidbackSecrets, pathExists(laidbackSecrets))

	// Result envelope — read-only commands always return unchanged (§4.3).
	ms := time.Since(start).Milliseconds()
	envelope.Emit(envelope.Options{
		Operation:  "workspace status",
		Status:     envelope.StatusUnchanged,
		DurationMs: &ms,
		JSONOutput: gf.jsonOutput,
	})
	return nil
}

// --- path helpers -------------------------------------------------------------

func resolvedLaidbackHome() string {
	if v := os.Getenv("LAIDBACK_HOME"); v != "" {
		return v
	}
	return filepath.Join(homeDir(), ".laidback")
}

func resolvedLaidbackWorkspace() string {
	if v := os.Getenv("LAIDBACK_WORKSPACE"); v != "" {
		return v
	}
	return filepath.Join(homeDir(), "workspace")
}

func resolvedLaidbackSystem() string {
	if v := os.Getenv("LAIDBACK_SYSTEM"); v != "" {
		return v
	}
	ws := resolvedLaidbackWorkspace()
	return filepath.Join(ws, "github.com/laidback/laidback-system")
}

func homeDir() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	return "/root"
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}


