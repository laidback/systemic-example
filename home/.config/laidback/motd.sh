#!/usr/bin/env bash
# shellcheck shell=bash

# Show a concise session banner once per interactive shell.
if [[ $- != *i* ]]; then
  return
fi

if [[ -n "${LAIDBACK_MOTD_SHOWN:-}" ]]; then
  return
fi
export LAIDBACK_MOTD_SHOWN=1

_laidback_motd_cmd() {
  command -v "$1" >/dev/null 2>&1
}

_laidback_motd_print() {
  local now host kernel uptime_short load_avg mem_used mem_total shell_name
  local tool_count repo_branch repo_sha repo_dirty shiftctl_version gh_state

  now="$(date '+%Y-%m-%d %H:%M:%S %Z' 2>/dev/null || echo unknown)"
  host="$(hostname 2>/dev/null || echo unknown)"
  kernel="$(uname -sr 2>/dev/null || echo unknown)"
  shell_name="$(basename "${SHELL:-unknown}" 2>/dev/null || echo unknown)"

  if _laidback_motd_cmd uptime; then
    uptime_short="$(uptime -p 2>/dev/null | sed 's/^up //')"
    load_avg="$(cut -d ' ' -f1-3 /proc/loadavg 2>/dev/null || true)"
    if [[ -z "$load_avg" ]]; then
      load_avg="$(uptime 2>/dev/null | awk -F'load average: ' '{print $2}')"
    fi
  else
    uptime_short="n/a"
    load_avg="n/a"
  fi

  if _laidback_motd_cmd free; then
    mem_used="$(free -h 2>/dev/null | awk '/^Mem:/ {print $3}')"
    mem_total="$(free -h 2>/dev/null | awk '/^Mem:/ {print $2}')"
  else
    mem_used="n/a"
    mem_total="n/a"
  fi

  tool_count="$(find "$HOME/.local/share/mise/installs" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | wc -l | tr -d '[:space:]')"
  [[ -n "$tool_count" ]] || tool_count="0"

  repo_branch="n/a"
  repo_sha="n/a"
  repo_dirty="n/a"
  if [[ -d "${LAIDBACK_SYSTEM:-}/.git" ]]; then
    repo_branch="$(git -C "$LAIDBACK_SYSTEM" rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)"
    repo_sha="$(git -C "$LAIDBACK_SYSTEM" rev-parse --short HEAD 2>/dev/null || echo unknown)"
    repo_dirty="$(git -C "$LAIDBACK_SYSTEM" status --porcelain 2>/dev/null | wc -l | tr -d '[:space:]')"
  fi

  if _laidback_motd_cmd shiftctl; then
    shiftctl_version="$(shiftctl --version 2>/dev/null || echo unknown)"
  else
    shiftctl_version="not found"
  fi

  if _laidback_motd_cmd gh; then
    if gh auth status -h github.com >/dev/null 2>&1; then
      gh_state="authenticated"
    else
      gh_state="not authenticated"
    fi
  else
    gh_state="gh not found"
  fi

  printf '\n'
  printf '%s\n' 'laidback-system interactive environment'
  printf '%s\n' '--------------------------------------'
  printf 'time:           %s\n' "$now"
  printf 'host:           %s\n' "$host"
  printf 'kernel:         %s\n' "$kernel"
  printf 'shell:          %s\n' "$shell_name"
  printf 'uptime:         %s\n' "${uptime_short:-n/a}"
  printf 'load avg:       %s\n' "${load_avg:-n/a}"
  printf 'memory:         %s / %s\n' "${mem_used:-n/a}" "${mem_total:-n/a}"
  printf '\n'
  printf 'workspace:      %s\n' "${LAIDBACK_WORKSPACE:-unset}"
  printf 'system:         %s\n' "${LAIDBACK_SYSTEM:-unset}"
  printf 'repos:          %s\n' "${REPOS:-unset}"
  printf 'mise tools:     %s installed\n' "$tool_count"
  printf 'shiftctl:       %s\n' "$shiftctl_version"
  printf '\n'
  printf 'laidback-system repo:\n'
  printf '  branch:       %s\n' "$repo_branch"
  printf '  commit:       %s\n' "$repo_sha"
  printf '  dirty files:  %s\n' "$repo_dirty"
  printf '\n'
  printf 'github auth:    %s\n' "$gh_state"
  if [[ "$gh_state" == "gh not found" ]]; then
    printf 'next step:      mise install gh && mise use gh\n'
  elif [[ "$gh_state" != "authenticated" ]]; then
    printf 'next step:      gh auth login\n'
  fi
  if [[ -z "${GITHUB_TOKEN:-}" ]]; then
    printf 'tip:            export GITHUB_TOKEN=<token> for higher GitHub API limits\n'
  fi
  printf 'commands:       shiftctl status | shiftctl setup workspace | mise list\n'
  printf '\n'
}

_laidback_motd_print
unset -f _laidback_motd_cmd _laidback_motd_print
