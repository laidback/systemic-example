# syntax=docker/dockerfile:1
# ─────────────────────────────────────────────────────────────
# laidback-system — global system image
#
# Dual purpose:
#   1. REFERENCE IMAGE  — golden-path bootstrap of the full laidback developer
#      environment on Ubuntu (mirrors install.sh, docs/PROFILES.md §4).
#   2. BUILDER IMAGE    — usable as a FROM base or --from source in downstream
#      Dockerfiles that need shiftctl or the full toolchain pre-installed.
#
# Three build stages:
#   shiftctl-builder  — compiles the shiftctl Go binary (golang:1.21-alpine)
#   mcp-builder       — installs MCP server Node.js deps   (node:22-alpine)
#   laidback-dev      — golden-path Ubuntu runtime; copies artifacts from
#                       both builder stages before running install.sh
#
# Build:
#   docker build -t laidback-dev .
#
# Run (interactive dev shell):
#   docker run --rm -it \
#     -v /var/run/docker.sock:/var/run/docker.sock \
#     -v ~/.kube:/home/laidback/.kube:ro \
#     -v ~/.gitconfig:/home/laidback/.gitconfig:ro \
#     -v ~/.laidback/secrets:/home/laidback/.laidback/secrets:ro \
#     -v $(pwd):/workspace/github.com/laidback/laidback-system \
#     laidback-dev
#
# Use as builder in another Dockerfile:
#   COPY --from=ghcr.io/laidback/laidback-dev:latest \
#        /home/laidback/.local/bin/shiftctl /usr/local/bin/shiftctl
# ─────────────────────────────────────────────────────────────

# Global build args (must be before first FROM to be usable in FROM instructions)
ARG UBUNTU_VERSION=24.04

# ── Stage 1: build shiftctl Go binary ─────────────────────────────────────
FROM golang:1.25-alpine AS shiftctl-builder
WORKDIR /src
COPY shiftctl/go.mod shiftctl/go.sum ./
RUN go mod download
COPY shiftctl/ .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/shiftctl ./cmd/shiftctl

# ── Stage 2: pre-install MCP Node.js dependencies ─────────────────────────
FROM node:22-alpine AS mcp-builder
WORKDIR /app
COPY shiftmcp/package.json shiftmcp/package-lock.json ./
RUN npm ci --omit=dev

# ── Stage 3: golden-path laidback-dev runtime ──────────────────────────────
FROM ubuntu:${UBUNTU_VERSION} AS laidback-dev

ARG USERNAME=laidback
ARG UID=1000
ARG GID=1000
# LAIDBACK_PROFILE for container-runtime execution contexts (dev|oci|ci).
# Override at build time: docker build --build-arg LAIDBACK_PROFILE=ci .
ARG LAIDBACK_PROFILE=dev

# OCI image annotations (https://github.com/opencontainers/image-spec)
LABEL org.opencontainers.image.title="laidback-dev" \
      org.opencontainers.image.description="Golden-path laidback system — reference and builder image" \
      org.opencontainers.image.source="https://github.com/laidback/laidback-system" \
      org.opencontainers.image.licenses="MIT"

# Env contract for laidback-system.
# LAIDBACK_PROFILE is captured from the build-time ARG so install.sh and
# shiftctl can read it as a runtime ENV variable inside the container.
ENV DEBIAN_FRONTEND=noninteractive \
    TZ=UTC \
    HOME=/home/${USERNAME} \
    USER=${USERNAME} \
    LAIDBACK_WORKSPACE=/workspace \
    LAIDBACK_SYSTEM=/workspace/github.com/laidback/laidback-system \
    LAIDBACK_HOME=/home/${USERNAME}/.laidback \
    LAIDBACK_PROFILE=${LAIDBACK_PROFILE} \
    MACHINE_PROFILE=container \
    SHELL=/usr/bin/zsh \
    LANG=en_US.UTF-8 \
    LANGUAGE=en_US.UTF-8 \
    LC_ALL=en_US.UTF-8

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# Install absolute minimal prerequisites for install.sh to run:
# - curl (needed to fetch mise)
# - git (needed to clone/validate repos)
# - sudo (install.sh uses sudo for system packages)
# - ca-certificates (TLS verification)
# - build-essential (some tools need C compiler)
RUN apt-get update -qq && apt-get install -y --no-install-recommends \
    curl \
    git \
    sudo \
    ca-certificates \
    build-essential \
    locales \
  && locale-gen en_US.UTF-8 \
  && update-locale LANG=en_US.UTF-8 \
  && rm -rf /var/lib/apt/lists/*

# Create non-root user with no-password sudo
# (install.sh will use sudo for system-level steps)
RUN userdel --remove ubuntu 2>/dev/null || true \
  && groupdel ubuntu 2>/dev/null || true \
  && groupadd --force --gid ${GID} ${USERNAME} \
  && useradd \
    --uid ${UID} \
    --gid ${GID} \
    --shell /bin/bash \
    --create-home ${USERNAME} \
  && echo "${USERNAME} ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/${USERNAME} \
  && chmod 0440 /etc/sudoers.d/${USERNAME} \
  && mkdir -p /workspace \
  && chown ${UID}:${GID} /workspace

# ── mise: explicit setup (https://mise.jdx.dev/docker.html) ──
# Set mise paths BEFORE install so both the binary install and
# `mise install` see deterministic, cacheable directories.
ENV MISE_DATA_DIR="/home/${USERNAME}/.local/share/mise"
ENV MISE_CONFIG_DIR="/home/${USERNAME}/.config/mise"
ENV MISE_CACHE_DIR="/home/${USERNAME}/.cache/mise"
ENV MISE_INSTALL_PATH="/home/${USERNAME}/.local/bin/mise"
ENV MISE_ENV=docker
# shiftctl binary path — pre-built in stage 1 and placed here before install.sh runs.
ENV SHIFTCTL_BIN="/home/${USERNAME}/.local/bin/shiftctl"
ENV PATH="/home/${USERNAME}/.local/share/mise/shims:/home/${USERNAME}/.local/bin:${PATH}"

# Install mise with the canonical installer so Docker matches local bootstrap behavior.
RUN mkdir -p /home/${USERNAME}/.local/bin \
  && curl -fsSL https://mise.run | sh \
  && chown -R ${UID}:${GID} /home/${USERNAME}/.local

# Switch to non-root user
USER ${USERNAME}
WORKDIR /home/${USERNAME}

# Copy entire laidback-system into container where LAIDBACK_SYSTEM points
COPY --chown=${UID}:${GID} . /workspace/github.com/laidback/laidback-system

# Pre-install the shiftctl binary from the builder stage.
# install.sh detects the existing binary at SHIFTCTL_BIN and skips the Go
# build phase (bootstrap_shiftctl_go idempotency check).
COPY --from=shiftctl-builder --chown=${UID}:${GID} \
  /out/shiftctl /home/${USERNAME}/.local/bin/shiftctl
RUN chmod 0755 /home/${USERNAME}/.local/bin/shiftctl

# Pre-install MCP server Node.js dependencies from the mcp-builder stage.
# These are placed at the exact path the MCP server expects so the server
# can start without a separate npm install step inside the container.
COPY --from=mcp-builder --chown=${UID}:${GID} \
  /app/node_modules ${LAIDBACK_SYSTEM}/shiftmcp/node_modules

# Run install.sh to bootstrap tools + dotfiles.
# mise is already on PATH; install.sh detects it and skips re-install.
# shiftctl is already at SHIFTCTL_BIN; install.sh detects it and skips Go build.
# Cache mise's installation artifacts so rebuilds are faster.
RUN --mount=type=cache,target=/home/${USERNAME}/.cache/mise,uid=${UID},gid=${GID} \
  --mount=type=secret,id=github_token,required=false \
  sudo apt-get update -qq \
  && GITHUB_TOKEN="$(cat /run/secrets/github_token 2>/dev/null || true)" \
    bash /workspace/github.com/laidback/laidback-system/install.sh

# Optional runtime token pass-through for higher GitHub API limits.
# Set with: docker run -e GITHUB_TOKEN=... laidback-dev

# Default entrypoint: zsh (set by install.sh via dotfiles)
WORKDIR /workspace
ENTRYPOINT ["/usr/bin/zsh", "-l", "-i"]
