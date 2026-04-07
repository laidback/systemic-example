# Profiles — Execution Profile Model

> **Related**: [Contract Spec v1](CONTRACT_SPEC_v1.md)
>
> This document describes how `install.sh` and `shiftctl` select and enforce the active execution
> profile, and how tool config files layer on top of the base config.

---

## Table of Contents

1. [Overview](#1-overview)
2. [Profile Selection](#2-profile-selection)
3. [Dev Profile](#3-dev-profile)
4. [Mise Environment Config](#4-mise-environment-config)
5. [Overriding the Profile](#5-overriding-the-profile)

---

## 1. Overview

Laidback-System has **one active profile: `dev`**. It is the default and is always selected unless
`LAIDBACK_PROFILE` is explicitly set to `"dev"`.

Additional profiles (e.g. `ci`, `oci`) are **reserved for future extension**. They are not active
and will be introduced by adding a `mise.{ENV}.toml` file and corresponding profile validation
when the need arises. Setting `LAIDBACK_PROFILE` to any value other than `"dev"` is an error.

### 1.1 Mise environment config

`LAIDBACK_PROFILE` and `MISE_ENV` are independent mechanisms:

- **`LAIDBACK_PROFILE`** — controls `install.sh` and `shiftctl` behaviour. Only `"dev"` is active.
- **`MISE_ENV`** — controls which `mise.{ENV}.toml` overlay is loaded. This is a mise-level concept
  and does not affect the shiftctl profile.

| Context | `LAIDBACK_PROFILE` | `MISE_ENV` | Tool config loaded |
| ------- | ------------------ | ---------- | ------------------ |
| WSL / macOS dev workstation | `dev` (default) | *unset* | `mise.toml` only |
| laidback-dev container (runtime) | `dev` (default) | `docker` | `mise.toml` + `mise.docker.toml` |
| GitHub Actions CI | `dev` (default) | `ci` | `mise.toml` + `mise.ci.toml` |

Mise config file priority (highest wins): `mise.{ENV}.local.toml` > `mise.local.toml` > `mise.{ENV}.toml` > `mise.toml`

---

## 2. Profile Selection

### 2.1 Resolution

`LAIDBACK_PROFILE` defaults to `"dev"` if unset. If set, it must be `"dev"` — any other value is
rejected immediately with exit code 1.

```bash
# Default (unset → dev)
./install.sh

# Explicit dev profile (same behaviour)
LAIDBACK_PROFILE=dev ./install.sh
```

### 2.2 Profile validation

`install.sh` and `shiftctl` both validate `LAIDBACK_PROFILE` on startup. The error format differs slightly between the two:

```
# install.sh (value printed without quotes)
✗ invalid LAIDBACK_PROFILE: xyz (only "dev" is active; ci/oci reserved for future use)

# shiftctl (value printed with %q quoting)
invalid LAIDBACK_PROFILE "xyz": must be "dev" (other profiles are reserved for future use)
```

### 2.3 Future profiles

Future profiles will be added by:

1. Adding a `mise.{ENV}.toml` file (e.g. `mise.ci.toml` already exists for MISE_ENV=ci).
2. Extending the validation case in `install.sh` and `shiftctl/internal/profile/profile.go`.
3. Documenting the new profile in this file.

No other code changes are needed to add a new profile.

---

## 3. Dev Profile

### 3.1 When it is active

- `LAIDBACK_PROFILE` is unset (default), **or**
- `LAIDBACK_PROFILE=dev` is set explicitly.

### 3.2 Behaviour

- **Tool versions**: `mise.toml` is used. Tools MAY use `"latest"` for convenience.
- **Interactive prompts**: Enabled in `install.sh` when running on a TTY.
- **Security gates**: Warnings are printed for trust events but execution continues.
- **Checksum verification**: Recommended but not enforced; failure is a warning.

### 3.3 Typical flow

```
install.sh
  ├─ LAIDBACK_PROFILE defaults to "dev"
  ├─ install core tools (latest allowed)
  ├─ run mise install (mise.toml; or + mise.docker.toml when MISE_ENV=docker)
  └─ hand off to shiftctl bootstrap
```

---

## 4. Mise Environment Config

The `MISE_ENV` variable controls tool version pinning independently of the shiftctl profile.

| File | When loaded | Purpose |
| ---- | ----------- | ------- |
| `mise.toml` | Always | Base tools, dev-convenience `"latest"` pins |
| `mise.docker.toml` | `MISE_ENV=docker` | Pinned versions for reproducible container image |
| `mise.ci.toml` | `MISE_ENV=ci` | Pinned versions for reproducible CI runs |

The laidback-dev Dockerfile sets `MISE_ENV=docker` automatically. GitHub Actions CI sets
`MISE_ENV=ci` via the workflow global `env:` block. Developer workstations use only `mise.toml`.

---

## 5. Overriding the Profile

```bash
# Normal bootstrap (defaults to dev)
./install.sh

# Explicit (same behaviour)
LAIDBACK_PROFILE=dev ./install.sh

# Inside the laidback-dev container (MISE_ENV=docker is set by the Dockerfile)
docker run laidback-dev:latest shiftctl status
```

### 5.1 Docker build

The Dockerfile does not accept `--build-arg LAIDBACK_PROFILE` — the profile defaults to `"dev"` and
`MISE_ENV=docker` handles tool pinning at build time.

```bash
# Build the image (MISE_ENV=docker is auto-set; LAIDBACK_PROFILE defaults to dev)
docker build -t laidback-dev .

# Run interactively
docker run -it laidback-dev:latest
```

### 5.2 GitHub Actions

`MISE_ENV=ci` ensures pinned tool versions in CI. `LAIDBACK_PROFILE` is left at its default (`dev`)
— no explicit override is needed:

```yaml
env:
  MISE_ENV: ci
steps:
  - uses: actions/checkout@<pin>
  - run: ./install.sh
```

