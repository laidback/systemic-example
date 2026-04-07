package tui

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/laidback/shiftctl/internal/status"
)

// WriteStatus renders a styled human-readable status report.
// Falls back gracefully when lipgloss detects no color support.
func WriteStatus(w io.Writer, report status.Report) {
	f := func(format string, args ...any) { fmt.Fprintf(w, format, args...) }

	// --- Paths ---
	f("%s\n", HeaderStyle.Render("Paths"))
	writePathRow(w, "home", report.LaidbackHome.Path, report.LaidbackHome.Exists)
	writePathRow(w, "secrets", report.LaidbackSecrets.Path, report.LaidbackSecrets.Exists)
	writePathRow(w, "workspace", report.LaidbackWorkspace.Path, report.LaidbackWorkspace.Exists)
	if report.LaidbackWorkspace.Exists && report.LaidbackWorkspace.Repos > 0 {
		f("  %s %d repos\n", DimStyle.Render("  └"), report.LaidbackWorkspace.Repos)
		for _, forge := range report.LaidbackWorkspace.Forges {
			groups := make([]string, 0, len(forge.Groups))
			for _, g := range forge.Groups {
				groups = append(groups, fmt.Sprintf("%s:%d", g.Name, g.Repos))
			}
			detail := ""
			if len(groups) > 0 {
				detail = fmt.Sprintf("  (%s)", strings.Join(groups, " "))
			}
			f("  %s %s %d repos%s\n", DimStyle.Render("    "), forge.Name, forge.Repos, detail)
		}
	}
	writePathRow(w, "system", report.LaidbackSystem.Path, report.LaidbackSystem.Exists)
	if report.LaidbackSystem.Exists {
		gitState := OKStyle.Render("clean")
		if report.LaidbackSystem.Dirty {
			gitState = WarnStyle.Render("dirty")
		}
		branch := report.LaidbackSystem.Branch
		if branch == "" {
			branch = "?"
		}
		f("  %s %s  %s\n", DimStyle.Render("  └"), branch, gitState)
	}
	f("\n")

	// --- System ---
	sysLine := fmt.Sprintf("System  profile: %s", BoldStyle.Render(report.Profile))
	if report.ShiftctlVersion != "" {
		sysLine += fmt.Sprintf("  shiftctl %s", DimStyle.Render(report.ShiftctlVersion))
	}
	f("%s\n\n", sysLine)

	// --- Auth ---
	f("%s\n", HeaderStyle.Render("Auth"))
	for _, name := range []string{"gh", "glab", "aws", "jira", "kubectl"} {
		tool := report.LaidbackAuth.Tools[name]
		icon := StatusIcon(tool.Status)
		ver := shortVersion(tool.Version)

		f("  %s  %-8s", icon, name)
		if !tool.Present {
			f("  %s\n", DimStyle.Render("missing"))
			continue
		}
		if ver != "" {
			f("  %-10s", DimStyle.Render(ver))
		}
		if tool.Status == "ok" {
			if d := shortDetail(tool.Detail); d != "" {
				f("  %s", d)
			}
		} else {
			f("  %s", WarnStyle.Render("("+tool.Status+")"))
		}
		f("\n")
	}
	f("\n")

	// --- Env ---
	f("%s\n", HeaderStyle.Render("Env"))
	trackedVars := trackedEnvVars()
	var presentCount, missingCount int
	for _, k := range trackedVars {
		ev := report.LaidbackAuth.Env[k]
		if ev.Present {
			presentCount++
			f("  %s  %s\n", OKStyle.Render(IconOK), k)
		} else {
			missingCount++
		}
	}
	if missingCount > 0 {
		if missingCount == len(trackedVars) {
			f("  %s  %s\n", DimStyle.Render(IconDash), DimStyle.Render("(no auth tokens set)"))
		} else {
			f("  %s  %s\n", DimStyle.Render(IconDash), DimStyle.Render(fmt.Sprintf("%d token(s) not set", missingCount)))
		}
	}
	f("\n")

	// --- Tools ---
	f("%s\n", HeaderStyle.Render("Tools"))
	for _, name := range []string{"shiftctl", "docker", "mcporter", "gh", "glab", "jira", "aws", "kubectl"} {
		tool := report.ToolsShort[name]
		icon := StatusIcon(tool.Status)
		ver := shortVersion(tool.Version)
		f("  %s  %-10s", icon, name)
		if ver != "" {
			f("  %s", DimStyle.Render(ver))
		}
		f("\n")
	}
}

func writePathRow(w io.Writer, label, path string, exists bool) {
	icon := StatusIcon(yesNo(exists))
	dimPath := lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(path)
	fmt.Fprintf(w, "  %s  %-12s %s\n", icon, label+":", dimPath)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func shortVersion(v string) string {
	if v == "" {
		return ""
	}
	// Take first line, trim common prefixes
	line := strings.SplitN(v, "\n", 2)[0]
	line = strings.TrimSpace(line)
	for _, prefix := range []string{"gh version ", "glab version ", "aws-cli/", "docker version ", "Docker version "} {
		line = strings.TrimPrefix(line, prefix)
	}
	// Trim at first space or comma after version number
	for i, c := range line {
		if c == ' ' || c == ',' {
			return line[:i]
		}
	}
	return line
}

func shortDetail(d string) string {
	if d == "" {
		return ""
	}
	line := strings.SplitN(d, "\n", 2)[0]
	return strings.TrimSpace(line)
}

// trackedEnvVars mirrors status.trackedEnvVars() ordering.
func trackedEnvVars() []string {
	return []string{
		"GITHUB_TOKEN",
		"GITLAB_TOKEN",
		"JIRA_API_TOKEN",
		"AWS_ACCESS_KEY_ID",
		"AWS_SECRET_ACCESS_KEY",
	}
}
