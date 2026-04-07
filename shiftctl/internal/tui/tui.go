// Package tui provides styled terminal output for interactive surfaces
// using lipgloss styling. Non-TTY, NO_COLOR, and TERM=dumb are handled
// via lipgloss's built-in degradation — no manual checks needed.
package tui

import (
	"os"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
)

// Icons used in status displays.
const (
	IconOK   = "✓"
	IconFail = "✗"
	IconWarn = "~"
	IconDash = "-"
)

// IsInteractive returns true when stderr is a TTY and the user has not
// forced non-interactive mode via NO_COLOR or TERM=dumb.
func IsInteractive() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	return term.IsTerminal(os.Stderr.Fd())
}

// Styles for status rendering.
var (
	HeaderStyle = lipgloss.NewStyle().Bold(true).MarginBottom(0)
	OKStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))   // green
	FailStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))   // red
	WarnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))   // yellow
	DimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))   // gray
	BoldStyle   = lipgloss.NewStyle().Bold(true)
)

// StatusIcon returns a styled icon for a given status string.
func StatusIcon(status string) string {
	switch status {
	case "ok", "yes":
		return OKStyle.Render(IconOK)
	case "missing", "no", "failed":
		return FailStyle.Render(IconFail)
	case "warn", "warning":
		return WarnStyle.Render(IconWarn)
	default:
		return DimStyle.Render(IconDash)
	}
}
