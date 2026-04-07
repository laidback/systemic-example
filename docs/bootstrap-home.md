# Bootstrap Home — Minimal Dotfiles Repository

> **Related**: [Bootstrap System](bootstrap.md), [Profiles](PROFILES.md)
>
> This document describes the minimal dotfiles repository that applies the bootstrap mechanics
> defined in [bootstrap.md](bootstrap.md) with the fewest additional files needed to function
> immediately after `install.sh` completes. A different agent can use this as a recipe to create
> a working dotfiles repository from scratch.

---

## Table of Contents

1. [What This Is](#1-what-this-is)
2. [Core Variables](#2-core-variables)
3. [Repository Layout](#3-repository-layout)
4. [File-by-File Reference](#4-file-by-file-reference)
5. [Shell Setup — .zshrc and .bashrc](#5-shell-setup--zshrc-and-bashrc)
6. [mise Configuration](#6-mise-configuration)
7. [Tool Config Stubs](#7-tool-config-stubs)
8. [MOTD — Startup Banner](#8-motd--startup-banner)
9. [Secrets Layout](#9-secrets-layout)
10. [Integration with shiftctl](#10-integration-with-shiftctl)
11. [Bootstrap Flow After install.sh](#11-bootstrap-flow-after-installsh)
12. [What to Keep Out](#12-what-to-keep-out)

---

## 1. What This Is

The dotfiles repository is the **home layer** of the laidback system. It contains the shell config,
tool defaults, and workspace wiring that make a machine immediately productive after `install.sh`
runs.

It is deliberately thin. It does **not** contain:
- Secrets or credentials.
- Machine-specific overrides (those go in `~/.zshrc.local` and `mise.local.toml`, which are
  git-ignored).
- Application state or caches.

The dotfiles are typically hosted at the same repository as the system itself (the `home/` directory
in `laidback-system`) or in a separate repository cloned alongside it.

### How install.sh uses dotfiles

`install.sh` symlinks or copies each dotfile from `$LAIDBACK_SYSTEM/home/` into `~` and
`~/.config/`. After the handoff to `shiftctl bootstrap`, every new shell will source the installed
dotfiles and have the correct workspace variables, mise activation, and prompt.

---

## 2. Core Variables

These are the three variables that tie the entire system together. They must be set consistently
across shell config, mise config, and any tooling that references the workspace or the system
repository.

| Variable | Default value | Purpose |
|----------|---------------|---------|
| `LAIDBACK_HOME` | `$HOME/.laidback` | User's private laidback data: secrets, age keys, local config. Never version-controlled. |
| `LAIDBACK_WORKSPACE` | `$HOME/workspace` | Root of all cloned repositories. All workspace paths are relative to this. |
| `LAIDBACK_SYSTEM` | `$LAIDBACK_WORKSPACE/github.com/laidback/laidback-system` | Absolute path to the laidback-system checkout. Dotfiles are sourced from here. |

### Why these three?

```
$HOME/
├── .laidback/          ← LAIDBACK_HOME  (private, secrets, git-ignored entirely)
│   ├── secrets/
│   │   └── age/        ← age encryption keys for sops
│   └── ...
└── workspace/          ← LAIDBACK_WORKSPACE  (all repos)
    └── github.com/
        └── laidback/
            └── laidback-system/  ← LAIDBACK_SYSTEM  (this repo, dotfiles live here)
```

- `LAIDBACK_HOME` is outside the workspace so it is never accidentally committed.
- `LAIDBACK_WORKSPACE` is a predictable root that any tool can navigate from.
- `LAIDBACK_SYSTEM` gives `shiftctl`, the MOTD, and the dotfiles a stable self-reference.

### Setting them

Both `.zshrc` and `.bashrc` apply these defaults if the variables are not already set:

```bash
export LAIDBACK_WORKSPACE="${LAIDBACK_WORKSPACE:-$HOME/workspace}"
export LAIDBACK_SYSTEM="${LAIDBACK_SYSTEM:-$LAIDBACK_WORKSPACE/github.com/laidback/laidback-system}"
```

`LAIDBACK_HOME` is created by `install.sh` and does not need to be exported in dotfiles unless a
shell function needs it (e.g. `ocx` reads `$LAIDBACK_HOME/secrets`).

---

## 3. Repository Layout

Minimal dotfiles repository (as a standalone repo, or the `home/` directory in laidback-system):

```
home/
├── .zshrc                          # Zsh config: env, oh-my-zsh, aliases, prompt
├── .bashrc                         # Bash config: env baseline, mise activation
├── .miserc.toml                    # mise early-init: trusted config paths
├── .vimrc                          # Vim config (optional but committed)
├── .wslconfig                      # WSL2 resource limits (Windows only)
├── .config/
│   ├── laidback/
│   │   └── motd.sh                 # Session banner (sourced last by .zshrc/.bashrc)
│   ├── mise/
│   │   └── config.toml             # Global mise settings + pinned fallback tool versions
│   ├── starship.toml               # Starship prompt config
│   └── gh/
│       ├── config.yml              # gh CLI settings (no tokens)
│       └── hosts.yml.example       # Template: copy to hosts.yml after gh auth login
```

Everything else (`~/.kube`, `~/.aws`, `~/.ssh`, `~/.laidback`) is either machine-specific or
secret-bearing and must not be committed.

---

## 4. File-by-File Reference

### 4.1 Required files

| File | Role | Commit? |
|------|------|---------|
| `.zshrc` | Primary shell config for all interactive sessions | ✅ Yes |
| `.bashrc` | Bash fallback; sourced by install.sh and CI before zsh is installed | ✅ Yes |
| `.miserc.toml` | mise early-init: trusted paths so mise doesn't prompt in new checkouts | ✅ Yes |
| `.config/laidback/motd.sh` | Session MOTD; shows workspace, shiftctl version, git state | ✅ Yes |
| `.config/mise/config.toml` | Global mise settings; pinned fallback tool versions for containers | ✅ Yes |

### 4.2 Recommended files

| File | Role | Commit? |
|------|------|---------|
| `.vimrc` | Vim defaults; useful even on servers | ✅ Yes |
| `.config/starship.toml` | Starship prompt (installed by mise); shows git, k8s, AWS, MISE_ENV | ✅ Yes |
| `.config/gh/config.yml` | gh CLI settings (protocol, pager, aliases); no tokens | ✅ Yes |
| `.config/gh/hosts.yml.example` | Template for post-auth hosts.yml; documents the expected shape | ✅ Yes |
| `.wslconfig` | WSL2 VM resource limits; harmless on native Linux | ✅ Yes |

### 4.3 Never commit

| Path | Why |
|------|-----|
| `~/.laidback/` | Contains age private keys, sops-encrypted secrets, and active.env |
| `~/.config/gh/hosts.yml` | Contains OAuth tokens after `gh auth login` |
| `~/.aws/credentials` | AWS access keys |
| `~/.ssh/` | SSH private keys |
| `mise.local.toml` | Personal token overrides (`GITHUB_TOKEN`, `GITLAB_TOKEN`) |
| `~/.zshrc.local` | Machine-specific shell overrides |
| `~/.bashrc.local` | Machine-specific bash overrides |
| `~/.kube/` (config files) | Cluster credentials; mount read-only in containers |

---

## 5. Shell Setup — .zshrc and .bashrc

### 5.1 Minimal .zshrc

The minimal `.zshrc` has five responsibilities, in order:

```
1. Locale and terminal settings
2. Core PATH setup (.local/bin, go, krew)
3. Core laidback variables (LAIDBACK_WORKSPACE, LAIDBACK_SYSTEM)
4. mise activation
5. MOTD (sourced last so it can reference everything above)
```

**The three non-negotiable blocks:**

```zsh
# 1 — Core laidback variables
export LAIDBACK_WORKSPACE="${LAIDBACK_WORKSPACE:-$HOME/workspace}"
export LAIDBACK_SYSTEM="${LAIDBACK_SYSTEM:-$LAIDBACK_WORKSPACE/github.com/laidback/laidback-system}"

# 2 — mise activation (search well-known paths so it works before PATH is fully set)
for _mise_bin in "$HOME/.local/bin/mise" /opt/homebrew/bin/mise /usr/local/bin/mise; do
  if [[ -x "$_mise_bin" ]]; then
    eval "$($_mise_bin activate zsh 2>/dev/null || true)"
    break
  fi
done

# 3 — MOTD (once per interactive session)
[ -f ~/.config/laidback/motd.sh ] && source ~/.config/laidback/motd.sh
```

### 5.2 Shell escape hatches

Always provide local override files and source them last:

```zsh
# Machine-specific overrides (git-ignored)
[ -f ~/.zshrc.local ] && source ~/.zshrc.local
```

This lets developers add machine-specific proxy settings, company-internal aliases, or token
exports without touching the committed dotfiles.

### 5.3 .bashrc role

`.bashrc` is kept minimal on purpose. It provides the same three non-negotiable blocks as `.zshrc`
but without oh-my-zsh, vi-mode, or shell-specific plugins. It is used by:
- `install.sh` (which runs under bash)
- Any script or CI step that sources shell config before zsh is installed
- Server environments without zsh

---

## 6. mise Configuration

### 6.1 .miserc.toml (early-init)

This file is loaded before any project `mise.toml` is discovered. Its only job is to trust the
standard workspace paths so mise does not prompt for confirmation in new clones or containers:

```toml
[settings]
trusted_config_paths = [
  "/workspace",                              # Docker container workspace root
  "~/workspace/github.com/laidback",        # Standard dev workstation layout
  "~/repos/github.com/laidback",            # Alternative repos root
]
```

Add any additional paths used by your team (e.g. `~/repos/git.yourcompany.com`).

### 6.2 .config/mise/config.toml (global settings)

This is the **global** mise config that applies outside any project directory. Its two jobs:

1. **`activate_aggressive = true`** — ensures mise-managed tools are on `PATH` for all child
   processes, not just interactive shells. Especially important inside Docker containers where
   the shell may not be interactive.

2. **Pinned fallback tool versions** — provides a stable set of versions for tools that are used
   globally (not project-specific). These are used by the MOTD, `shiftctl`, and `install.sh` when
   no project `mise.toml` is in scope.

```toml
[settings]
activate_aggressive = true
trusted_config_paths = [
  "/workspace",
  "~/workspace/github.com/laidback",
]

[tools]
# Pin to specific versions — avoids GitHub API calls on every shell start.
# These are global fallbacks; project mise.toml takes precedence inside repos.
node     = "24.14.1"
jq       = "1.8.1"
gh       = "2.89.0"
kubectl  = "1.35.3"
starship = "1.24.2"
zoxide   = "0.9.9"
age      = "1.3.1"
sops     = "3.12.2"
```

> **Keep this file pinned.** Do not use `"latest"` in the global config. Floating versions cause
> mise to make GitHub API calls on every shell activation, which is slow and fails in restricted
> networks.

### 6.3 mise.local.toml (user secrets, git-ignored)

Each developer creates this from the provided example:

```bash
cp mise.local.toml.example mise.local.toml
# then edit to add GITHUB_TOKEN, GITLAB_TOKEN, etc.
```

`mise.local.toml` is the preferred way to inject tokens because mise redacts them from logs
(see `redactions = [...]` in `mise.toml`).

---

## 7. Tool Config Stubs

### 7.1 gh CLI — .config/gh/config.yml

Commit the non-secret settings only:

```yaml
version: 1
git_protocol: https
prompt: enabled
aliases:
    co: pr checkout
```

### 7.2 gh CLI — .config/gh/hosts.yml.example

Commit a template that documents the expected shape without any tokens:

```yaml
# Copy to ~/.config/gh/hosts.yml after: gh auth login
github.com:
    users: {}
    git_protocol: https
    oauth_token: ""
    user: ""
```

The actual `~/.config/gh/hosts.yml` (populated by `gh auth login`) must never be committed.

### 7.3 Starship prompt — .config/starship.toml

The committed starship config should show at minimum:
- Current directory (truncated to repo root)
- Git branch and status
- `MISE_ENV` value (so the developer can see which tool profile is active)
- Container context (distinguishes container vs. host shell)
- Kubernetes context and namespace (for cloud-native work)

```toml
[env_var.MISE_ENV]
symbol = ''
format = '[$symbol$env_value]($style) '
style = 'dimmed green'

[container]
format = '[$symbol]($style) '
symbol = '⬡'
style = 'red dimmed'
```

---

## 8. MOTD — Startup Banner

The MOTD (`~/.config/laidback/motd.sh`) is sourced once per interactive session. It provides
immediate orientation: what machine, what workspace, what shiftctl version, git state of the system
repo, and GitHub auth status.

### 8.1 Minimal MOTD

```bash
#!/usr/bin/env bash
# Guard: only run once per interactive shell
[[ $- != *i* ]] && return
[[ -n "${LAIDBACK_MOTD_SHOWN:-}" ]] && return
export LAIDBACK_MOTD_SHOWN=1

printf '\n'
printf 'laidback: %s\n' "${LAIDBACK_SYSTEM:-unset}"
printf 'workspace: %s\n' "${LAIDBACK_WORKSPACE:-unset}"
printf 'shiftctl: %s\n' "$(shiftctl --version 2>/dev/null || echo 'not found')"
printf '\n'
```

### 8.2 What the MOTD should show

A good MOTD shows exactly what state the environment is in:

| Field | Source | Purpose |
|-------|--------|---------|
| `workspace` | `$LAIDBACK_WORKSPACE` | Quick orientation: which root is active |
| `system` | `$LAIDBACK_SYSTEM` | Which checkout is in use |
| `shiftctl version` | `shiftctl --version` | Confirms binary is installed and working |
| `system branch/commit` | `git -C $LAIDBACK_SYSTEM rev-parse ...` | Is the system up to date? |
| `github auth` | `gh auth status` | Prompts user if authentication is stale |
| `mise tools` | `find $HOME/.local/share/mise/installs ...` | Count of installed tools |

### 8.3 Guard pattern

Always guard the MOTD with:
```bash
[[ $- != *i* ]] && return           # only in interactive shells
[[ -n "${LAIDBACK_MOTD_SHOWN:-}" ]] && return  # only once per session
export LAIDBACK_MOTD_SHOWN=1
```

Without the idempotency guard, the MOTD will print on every `source ~/.zshrc`, which is annoying
and slow.

---

## 9. Secrets Layout

The `~/.laidback/` directory is the **private home** for the laidback system. It is created by
`install.sh` with mode `700` and never committed.

```
~/.laidback/
├── secrets/
│   ├── age/
│   │   └── keys.txt          ← age private key (generated once, backed up externally)
│   └── *.sops.env            ← sops-encrypted secret profiles (per-environment)
└── ...                       ← other private config
```

### 9.1 age key setup

```bash
# Generate a new age key (one-time, backup immediately)
age-keygen -o ~/.laidback/secrets/age/keys.txt
chmod 600 ~/.laidback/secrets/age/keys.txt

# Extract the public key for encrypting new secrets
grep public ~/.laidback/secrets/age/keys.txt | cut -d: -f2 | tr -d ' '
```

mise auto-discovers the age key via `sops.age_key_file = "~/.laidback/secrets/age/keys.txt"` in
`mise.toml`, enabling automatic sops decryption without additional configuration.

### 9.2 mise.toml sops bridge

```toml
# mise.toml
[settings]
sops.age_key_file = "~/.laidback/secrets/age/keys.txt"
sops.strict = false   # don't fail if key is missing (dev machines may not have it yet)
```

This means `.secrets.json` (sops-encrypted) in the repo root is automatically decrypted by mise
when the age key is present, and silently skipped when it is not.

---

## 10. Integration with shiftctl

After `install.sh` runs and the dotfiles are in place, `shiftctl` is the primary interface:

| Command | What it does |
|---------|-------------|
| `shiftctl status` | Reports environment health (workspace, tools, git state) |
| `shiftctl status --json-output` | Machine-readable result envelope; used by CI and MCP |
| `shiftctl bootstrap` | Re-runs the self-bootstrap pipeline (idempotent) |
| `shiftctl create service` | TUI or pipeline mode to create a new service repository |

### 10.1 LAIDBACK_SYSTEM in shiftctl

`shiftctl` reads `$LAIDBACK_SYSTEM` at startup to locate workflow files (`.lobster`), profiles, and
workspace config. If the variable is unset, shiftctl falls back to searching relative to the binary.
The dotfiles ensure it is always set correctly:

```bash
export LAIDBACK_SYSTEM="${LAIDBACK_SYSTEM:-$HOME/workspace/github.com/laidback/laidback-system}"
```

### 10.2 MCP server integration

The MCP server (`shiftmcp/server.js`) inherits `SHIFTCTL_BIN` from the environment. After
`install.sh` places the binary at `$HOME/.local/bin/shiftctl`, the VS Code MCP server starts
automatically when VS Code opens the workspace — no additional configuration needed.

`.vscode/mcp.json` references the server via `${workspaceFolder}/shiftmcp/server.js`, so both the
IDE and mcporter see the same server path regardless of which machine or container is running.

---

## 11. Bootstrap Flow After install.sh

This is the exact sequence from a clean machine to a working dotfiles environment:

```
install.sh
  │
  ├─ 1. Creates ~/.laidback/ with mode 700
  ├─ 2. Clones laidback-system to $LAIDBACK_SYSTEM (or fast-forward pulls)
  ├─ 3. Installs mise → provisioned Go, Node.js, and tool chain
  ├─ 4. Builds shiftctl binary → ~/.local/bin/shiftctl
  └─ 5. exec: shiftctl bootstrap
              │
              └─ 6. Links dotfiles from $LAIDBACK_SYSTEM/home/ → ~/
                       ├─ ~/.zshrc           (→ home/.zshrc)
                       ├─ ~/.bashrc          (→ home/.bashrc)
                       ├─ ~/.miserc.toml     (→ home/.miserc.toml)
                       ├─ ~/.vimrc           (→ home/.vimrc)
                       └─ ~/.config/         (→ home/.config/)
                     7. Sets login shell to zsh
                     8. Emits result envelope: {"status":"changed"} on first run,
                        {"status":"unchanged"} on re-run
```

After step 8, open a new shell. The MOTD will appear, confirming the workspace is ready.

---

## 12. What to Keep Out

A minimal dotfiles repository stays small by refusing to accumulate machine-specific state:

| Keep out | Alternative |
|----------|-------------|
| Tokens and API keys | `mise.local.toml` (git-ignored), `~/.laidback/secrets/*.sops.env` |
| Work VPN / proxy settings | `~/.zshrc.local` (git-ignored) |
| Machine hostname or IP | `~/.zshrc.local` |
| Company-internal aliases | `~/.zshrc.local` |
| IDE project files | `.gitignore` or per-IDE config |
| Generated or compiled files | `.gitignore` |
| `~/.kube/config` | Mount read-only in containers; keep on each machine |
| `~/.ssh/` | Use ssh-agent; never commit private keys |

### The test: can you `git clone` this repo on a colleague's machine and run `install.sh`?

If the answer is yes and no secrets or machine-specific values leak, the dotfiles repository is
the right size.
