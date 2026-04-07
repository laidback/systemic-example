package status

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const commandTimeout = 5 * time.Second

type PathStatus struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

type WorkspaceGroup struct {
	Name     string `json:"name"`
	Repos    int    `json:"repos"`
}

type WorkspaceForge struct {
	Name   string           `json:"name"`
	Groups []WorkspaceGroup `json:"groups"`
	Repos  int              `json:"repos"`
}

type WorkspaceStatus struct {
	Path   string           `json:"path"`
	Exists bool             `json:"exists"`
	Forges []WorkspaceForge `json:"forges,omitempty"`
	Repos  int              `json:"repos,omitempty"`
}

type RepoStatus struct {
	Path       string `json:"path"`
	Exists     bool   `json:"exists"`
	Branch     string `json:"branch,omitempty"`
	Dirty      bool   `json:"dirty,omitempty"`
	StatusLine string `json:"status_line,omitempty"`
}

type EnvVarStatus struct {
	Present bool    `json:"present"`
	Value   *string `json:"value"`
}

type ToolStatus struct {
	Present bool              `json:"present"`
	Status  string            `json:"status"`
	Version string            `json:"version,omitempty"`
	Detail  string            `json:"detail,omitempty"`
	Context map[string]string `json:"context,omitempty"`
}

type AuthStatus struct {
	Env   map[string]EnvVarStatus `json:"env"`
	Tools map[string]ToolStatus   `json:"tools"`
}

type Report struct {
	Profile           string                `json:"profile"`
	ShiftctlVersion   string                `json:"shiftctl_version,omitempty"`
	LaidbackHome      PathStatus            `json:"laidback_home"`
	LaidbackSecrets   PathStatus            `json:"laidback_secrets"`
	LaidbackWorkspace WorkspaceStatus       `json:"laidback_workspace"`
	LaidbackSystem    RepoStatus            `json:"laidback_system"`
	LaidbackAuth      AuthStatus            `json:"laidback_auth"`
	ToolsShort        map[string]ToolStatus `json:"tools_short"`
}

type commandResult struct {
	stdout string
	stderr string
	err    error
}

type CommandResultForTest = commandResult

var lookupPath = exec.LookPath
var runExternal = realRunExternal

func LookupPathForTest() func(string) (string, error) { return lookupPath }
func SetLookupPathForTest(fn func(string) (string, error)) { lookupPath = fn }
func RunExternalForTest() func(string, ...string) commandResult { return runExternal }
func SetRunExternalForTest(fn func(string, ...string) commandResult) { runExternal = fn }

func Collect(profile, shiftctlVersion, laidbackHome, laidbackSystem, laidbackWorkspace string) Report {
	laidbackSecrets := filepath.Join(laidbackHome, "secrets")

	report := Report{
		Profile:           profile,
		ShiftctlVersion:   shiftctlVersion,
		LaidbackHome:      PathStatus{Path: laidbackHome, Exists: pathExists(laidbackHome)},
		LaidbackSecrets:   PathStatus{Path: laidbackSecrets, Exists: pathExists(laidbackSecrets)},
		LaidbackWorkspace: collectWorkspaceStatus(laidbackWorkspace),
		LaidbackSystem:    collectRepoStatus(laidbackSystem),
		LaidbackAuth: AuthStatus{
			Env: map[string]EnvVarStatus{},
			Tools: map[string]ToolStatus{
				"gh":      collectGHStatus(),
				"glab":    collectGlabStatus(),
				"aws":     collectAWSStatus(),
				"jira":    collectJiraStatus(),
				"kubectl": collectKubectlStatus(),
			},
		},
		ToolsShort: map[string]ToolStatus{
			"shiftctl":  collectToolShort("shiftctl", "version"),
			"gh":        collectToolShort("gh", "--version"),
			"glab":      collectToolShort("glab", "--version"),
			"jira":      {Present: true, Status: "ok", Version: jiraVersion()},
			"aws":       collectToolShort("aws", "--version"),
			"kubectl":   collectToolShort("kubectl", "version", "--client=true"),
			"docker":    collectToolShort("docker", "--version"),
			"mcporter":  collectToolShort("mcporter", "--version"),
		},
	}

	for _, envKey := range trackedEnvVars() {
		report.LaidbackAuth.Env[envKey] = redactEnv(os.Getenv(envKey))
	}

	return report
}

func WriteJSON(w io.Writer, report Report) error {
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func WriteHuman(w io.Writer, report Report) {
	f := func(format string, args ...any) { fmt.Fprintf(w, format, args...) }

	// Home & secrets
	f("Home\n")
	f("  %-12s %s  %s\n", "home:", report.LaidbackHome.Path, statusIcon(yesNo(report.LaidbackHome.Exists)))
	f("  %-12s %s  %s\n", "secrets:", report.LaidbackSecrets.Path, statusIcon(yesNo(report.LaidbackSecrets.Exists)))
	f("\n")

	// Workspace
	f("Workspace\n")
	f("  %-12s %s  %s", "workspace:", report.LaidbackWorkspace.Path, statusIcon(yesNo(report.LaidbackWorkspace.Exists)))
	if report.LaidbackWorkspace.Exists {
		if report.LaidbackWorkspace.Repos > 0 {
			f("  %d repos", report.LaidbackWorkspace.Repos)
		}
		f("\n")
		for _, forge := range report.LaidbackWorkspace.Forges {
			f("  %-12s %d repos", forge.Name, forge.Repos)
			if len(forge.Groups) > 0 {
				f("  (%d groups", len(forge.Groups))
				for _, g := range forge.Groups {
					f("  %s:%d", g.Name, g.Repos)
				}
				f(")")
			}
			f("\n")
		}
	} else {
		f("\n")
	}
	f("\n")

	// System
	f("System  (profile: %s", report.Profile)
	if report.ShiftctlVersion != "" {
		f("  shiftctl %s", report.ShiftctlVersion)
	}
	f(")\n")
	f("  %-12s %s  %s", "system:", report.LaidbackSystem.Path, statusIcon(yesNo(report.LaidbackSystem.Exists)))
	if report.LaidbackSystem.Exists {
		gitState := "clean"
		if report.LaidbackSystem.Dirty {
			gitState = "dirty"
		}
		f("  %s  %s", emptyFallback(report.LaidbackSystem.Branch, "?"), gitState)
	}
	f("\n\n")

	// Auth env — show present ones, summarize missing
	var presentEnv, missingEnv []string
	for _, k := range trackedEnvVars() {
		if report.LaidbackAuth.Env[k].Present {
			presentEnv = append(presentEnv, k)
		} else {
			missingEnv = append(missingEnv, k)
		}
	}
	f("Env\n")
	for _, k := range presentEnv {
		f("  ✓  %s\n", k)
	}
	switch len(missingEnv) {
	case 0:
		// all set
	case len(trackedEnvVars()):
		f("  -  (no auth tokens set)\n")
	default:
		f("  -  %d token(s) not set\n", len(missingEnv))
	}
	f("\n")

	// Connections (auth-checked tools)
	f("Auth\n")
	for _, name := range []string{"gh", "glab", "aws", "jira", "kubectl"} {
		tool := report.LaidbackAuth.Tools[name]
		icon := statusIcon(tool.Status)
		ver := shortVersion(tool.Version)
		f("  %s  %-8s", icon, name)
		if !tool.Present {
			f("  missing\n")
			continue
		}
		if ver != "" {
			f("  %-10s", ver)
		}
		if tool.Status == "ok" {
			if d := shortDetail(tool.Detail); d != "" {
				f("  %s", d)
			}
		} else {
			f("  (%s)", tool.Status)
		}
		f("\n")
	}
	f("\n")

	// Tools (short)
	f("Tools\n")
	for _, name := range []string{"shiftctl", "docker", "mcporter", "gh", "glab", "jira", "aws", "kubectl"} {
		tool := report.ToolsShort[name]
		icon := statusIcon(tool.Status)
		ver := shortVersion(tool.Version)
		f("  %s  %-10s", icon, name)
		if ver != "" {
			f("  %s", ver)
		}
		f("\n")
	}
}

func collectRepoStatus(path string) RepoStatus {
	status := RepoStatus{Path: path, Exists: pathExists(path)}
	if !status.Exists || !pathExists(filepath.Join(path, ".git")) {
		return status
	}

	branch := runExternal("git", "-C", path, "rev-parse", "--abbrev-ref", "HEAD")
	if branch.err == nil {
		status.Branch = strings.TrimSpace(branch.stdout)
	}

	gitStatus := runExternal("git", "-C", path, "status", "--short")
	if gitStatus.err == nil {
		trimmed := strings.TrimSpace(gitStatus.stdout)
		status.Dirty = trimmed != ""
		if status.Dirty {
			status.StatusLine = firstLine(trimmed)
		}
	}

	return status
}

func collectWorkspaceStatus(path string) WorkspaceStatus {
	ws := WorkspaceStatus{Path: path, Exists: pathExists(path)}
	if !ws.Exists {
		return ws
	}
	// Walk workspace/forge/group/repo hierarchy (depth 3)
	forges, err := os.ReadDir(path)
	if err != nil {
		return ws
	}
	for _, fe := range forges {
		if !fe.IsDir() {
			continue
		}
		forgePath := filepath.Join(path, fe.Name())
		groupEntries, err := os.ReadDir(forgePath)
		if err != nil {
			continue
		}
		forge := WorkspaceForge{Name: fe.Name()}
		for _, ge := range groupEntries {
			if !ge.IsDir() {
				continue
			}
			groupPath := filepath.Join(forgePath, ge.Name())
			// Check if this level IS a repo itself
			if pathExists(filepath.Join(groupPath, ".git")) {
				forge.Repos++
				ws.Repos++
				continue
			}
			// Otherwise treat as group, count repos inside
			repoEntries, err := os.ReadDir(groupPath)
			if err != nil {
				continue
			}
			group := WorkspaceGroup{Name: ge.Name()}
			for _, re := range repoEntries {
				if !re.IsDir() {
					continue
				}
				repoPath := filepath.Join(groupPath, re.Name())
				if pathExists(filepath.Join(repoPath, ".git")) {
					group.Repos++
					forge.Repos++
					ws.Repos++
				}
			}
			if group.Repos > 0 {
				forge.Groups = append(forge.Groups, group)
			}
		}
		if forge.Repos > 0 {
			ws.Forges = append(ws.Forges, forge)
		}
	}
	return ws
}

func collectGHStatus() ToolStatus {
	version := toolVersion("gh", "--version")
	if _, err := lookupPath("gh"); err != nil {
		return ToolStatus{Present: false, Status: "missing"}
	}
	res := runExternal("gh", "auth", "status")
	combined := normalizeCombinedOutput(res)
	if res.err != nil {
		return ToolStatus{Present: true, Status: classifyAuthFailure(combined), Version: version, Detail: firstLine(combined)}
	}
	ctx := map[string]string{}
	line := firstMatchingLine(combined, "Logged in to")
	if line != "" {
		ctx["summary"] = line
	}
	return ToolStatus{Present: true, Status: "ok", Version: version, Detail: firstLine(combined), Context: emptyMapNil(ctx)}
}

func collectGlabStatus() ToolStatus {
	version := toolVersion("glab", "--version")
	if _, err := lookupPath("glab"); err != nil {
		return ToolStatus{Present: false, Status: "missing"}
	}
	res := runExternal("glab", "auth", "status")
	combined := normalizeCombinedOutput(res)
	if res.err != nil {
		return ToolStatus{Present: true, Status: classifyAuthFailure(combined), Version: version, Detail: firstLine(combined)}
	}
	return ToolStatus{Present: true, Status: "ok", Version: version, Detail: firstLine(combined)}
}

func collectAWSStatus() ToolStatus {
	version := toolVersion("aws", "--version")
	if _, err := lookupPath("aws"); err != nil {
		return ToolStatus{Present: false, Status: "missing"}
	}
	res := runExternal("aws", "sts", "get-caller-identity", "--output", "json")
	combined := normalizeCombinedOutput(res)
	if res.err != nil {
		// Fallback: try localstack profile
		resLS := runExternal("aws", "sts", "get-caller-identity", "--profile", "localstack", "--output", "json")
		if resLS.err == nil {
			res = resLS
			combined = normalizeCombinedOutput(res)
		} else {
			return ToolStatus{Present: true, Status: classifyAuthFailure(combined), Version: version, Detail: firstLine(combined)}
		}
	}
	ctx := map[string]string{"profile": "localstack"}
	var payload map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.stdout)), &payload); err == nil {
		delete(ctx, "profile")
		if account, ok := payload["Account"].(string); ok && account != "" {
			ctx["account"] = account
		}
		if arn, ok := payload["Arn"].(string); ok && arn != "" {
			ctx["arn"] = arn
		}
	}
	return ToolStatus{Present: true, Status: "ok", Version: version, Detail: firstLine(combined), Context: emptyMapNil(ctx)}
}

var jiraVersionRe = regexp.MustCompile(`Version="(\d+\.\d+\.\d+)"`)

func jiraVersion() string {
	raw := toolVersion("jira", "version")
	if m := jiraVersionRe.FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	return shortVersion(raw)
}

func collectJiraStatus() ToolStatus {
	version := jiraVersion()
	if _, err := lookupPath("jira"); err != nil {
		return ToolStatus{Present: false, Status: "missing"}
	}
	res := runExternal("jira", "me")
	combined := normalizeCombinedOutput(res)
	if res.err != nil {
		return ToolStatus{Present: true, Status: classifyAuthFailure(combined), Version: version, Detail: firstLine(combined)}
	}
	return ToolStatus{Present: true, Status: "ok", Version: version, Detail: firstLine(combined)}
}

func collectKubectlStatus() ToolStatus {
	version := toolVersion("kubectl", "version", "--client=true")
	if _, err := lookupPath("kubectl"); err != nil {
		return ToolStatus{Present: false, Status: "missing"}
	}
	// Resolve kubeconfig: use current context, fall back to ~/.kube/kind
	kubeconfigArg := ""
	contextRes := runExternal("kubectl", "config", "current-context")
	if contextRes.err != nil {
		homeDir, _ := os.UserHomeDir()
		kindKubeconfig := filepath.Join(homeDir, ".kube", "kind")
		if pathExists(kindKubeconfig) {
			kubeconfigArg = "--kubeconfig=" + kindKubeconfig
			contextRes = runExternal("kubectl", kubeconfigArg, "config", "current-context")
		}
		if contextRes.err != nil {
			return ToolStatus{Present: true, Status: classifyAuthFailure(normalizeCombinedOutput(contextRes)), Version: version, Detail: firstLine(normalizeCombinedOutput(contextRes))}
		}
	}
	kubectl := func(args ...string) commandResult {
		if kubeconfigArg != "" {
			return runExternal("kubectl", append([]string{kubeconfigArg}, args...)...)
		}
		return runExternal("kubectl", args...)
	}
	ctx := map[string]string{}
	ctx["current_context"] = strings.TrimSpace(contextRes.stdout)
	clusterRes := kubectl("config", "view", "--minify", "-o", "jsonpath={.clusters[0].name}")
	if clusterRes.err == nil && strings.TrimSpace(clusterRes.stdout) != "" {
		ctx["cluster"] = strings.TrimSpace(clusterRes.stdout)
	}
	namespaceRes := kubectl("config", "view", "--minify", "-o", "jsonpath={..namespace}")
	if namespaceRes.err == nil && strings.TrimSpace(namespaceRes.stdout) != "" {
		ctx["namespace"] = strings.TrimSpace(namespaceRes.stdout)
	}
	reachabilityRes := kubectl("cluster-info")
	if reachabilityRes.err != nil {
		return ToolStatus{Present: true, Status: "degraded", Version: version, Detail: firstLine(normalizeCombinedOutput(reachabilityRes)), Context: emptyMapNil(ctx)}
	}
	return ToolStatus{Present: true, Status: "ok", Version: version, Detail: firstLine(normalizeCombinedOutput(reachabilityRes)), Context: emptyMapNil(ctx)}
}

func collectToolShort(name string, args ...string) ToolStatus {
	if _, err := lookupPath(name); err != nil {
		return ToolStatus{Present: false, Status: "missing"}
	}
	version := toolVersion(name, args...)
	status := "ok"
	if version == "" {
		status = "present"
	}
	return ToolStatus{Present: true, Status: status, Version: version}
}

func toolVersion(name string, args ...string) string {
	if _, err := lookupPath(name); err != nil {
		return ""
	}
	res := runExternal(name, args...)
	if res.err != nil {
		return ""
	}
	return firstLine(normalizeCombinedOutput(res))
}

func trackedEnvVars() []string {
	return []string{
		"GITHUB_TOKEN",
		"GH_TOKEN",
		"GITLAB_TOKEN",
		"GITLAB_PERSONAL_ACCESS_TOKEN",
		"AWS_PROFILE",
		"AWS_REGION",
		"AWS_DEFAULT_REGION",
		"AWS_ACCESS_KEY_ID",
		"AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN",
		"JIRA_API_TOKEN",
		"JIRA_TOKEN",
		"JIRA_USER",
		"JIRA_URL",
		"KUBECONFIG",
	}
}

func redactEnv(value string) EnvVarStatus {
	if value == "" {
		return EnvVarStatus{Present: false, Value: nil}
	}
	redacted := "<redacted>"
	return EnvVarStatus{Present: true, Value: &redacted}
}

func realRunExternal(name string, args ...string) commandResult {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdoutBuf strings.Builder
	var stderrBuf strings.Builder
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	err := cmd.Run()
	return commandResult{
		stdout: stdoutBuf.String(),
		stderr: stderrBuf.String(),
		err:    err,
	}
}

func normalizeCombinedOutput(res commandResult) string {
	parts := []string{strings.TrimSpace(res.stdout), strings.TrimSpace(res.stderr)}
	joined := strings.TrimSpace(strings.Join(parts, "\n"))
	return strings.TrimSpace(joined)
}

func classifyAuthFailure(output string) string {
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "not logged"), strings.Contains(lower, "not authenticated"), strings.Contains(lower, "unable to locate credentials"), strings.Contains(lower, "token"):
		return "unauthenticated"
	case output == "":
		return "error"
	default:
		return "error"
	}
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func firstMatchingLine(text, needle string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func yesNo(v bool) string {
	if v {
		return "ok"
	}
	return "missing"
}

var semverRe = regexp.MustCompile(`\b(\d+\.\d+\.\d+[^\s,)"\]]*)`)
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func statusIcon(status string) string {
	switch status {
	case "ok", "present":
		return "✓"
	case "unauthenticated", "degraded":
		return "⚠"
	case "error":
		return "✗"
	case "missing":
		return "-"
	default:
		return "?"
	}
}

func shortVersion(version string) string {
	if m := semverRe.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	return version
}

func shortDetail(s string) string {
	s = strings.TrimSpace(ansiRe.ReplaceAllString(s, ""))
	const max = 55
	if len(s) > max {
		return s[:max-3] + "..."
	}
	return s
}

func emptyFallback(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func emptyMapNil(value map[string]string) map[string]string {
	if len(value) == 0 {
		return nil
	}
	return value
}

func derefOr(value *string, fallback string) string {
	if value == nil {
		return fallback
	}
	return *value
}