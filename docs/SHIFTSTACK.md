# SHIFTSTACK

## Purpose

SHIFTSTACK documents the full Laidback setup across local control plane, agent runtime, GitOps and IaC repositories, and the systemshift.coach business layer.

This document is architecture-facing and operationally focused.

## Layer Map

```text
Tier 1: laidback-system
  - local bootstrap, control-plane CLI, workflow engine foundation

Tier 2: laidback-agents
  - OpenClaw runtime, agent workspaces, channel and memory behavior

Tier 0-3: Infrastructure and delivery repos
  - gitops-bootstrap (Tier 0 infra)
  - gitops-platform (Tier 1 platform baseline)
  - gitops-workloads (Tier 2 shared workloads)
  - platform-apps (Tier 3 applications)

Business layer: systemshift-coach
  - coaching-facing product and CoachBot domain context
```

## Control Plane Definition

shiftctl is the local development control plane and workflow engine entry for developers and AI clients.

Execution surfaces:

1. Interactive CLI for developer workflows.
2. JSON mode for unattended automation and CI.
3. MCP tools for VS Code Copilot and OpenClaw — live via `shiftmcp/server.js` and
   `.vscode/mcp.json`. MCPorter provides a structured invocation runtime abstraction.

Control-plane ownership:

- shiftctl path: /usr/local/bin/shiftctl
- workspace governance: LAIDBACK_WORKSPACE
- persisted base config: ~/.laidback/laidback.config.json

## Runtime and Configuration Homes

```text
~/.laidback
  - persisted control-plane config
  - secrets root

~/.openclaw
  - OpenClaw runtime config, agent workspace links, runtime secrets

~/.paperclip (optional)
  - optional local runtime for MCP/tooling workflows
```

Policy:

- Non-destructive install behavior by default.
- Existing workspace/config is preserved unless --force is explicitly passed.

## Golden Path Workflow Model

The core golden-path concept is minimal input expanded into full patch artifacts.

Pipeline pattern:

1. Collect minimal inputs from CLI, JSON input, or MCP call.
2. Validate with schema contracts (AJV/Zod by component).
3. Expand through templates (gomplate) into concrete payloads/manifests.
4. Apply repository patching and submit controlled mutations.
5. Emit structured results via result-envelope and workflow response contracts.

Customization model:

- Templates are the extension point.
- Workflow behavior remains stable while output detail can be adapted by template changes.

## Repository Operations Model

shiftctl manages local repositories and workspace state:

- ensure repository exists locally
- clone/update repositories under LAIDBACK_WORKSPACE policy
- prepare or patch local working trees before remote operations

Remote interfaces may include:

- gh
- glab
- jira-cli
- curl-based service/API calls

Guardrails are mandatory before mutating actions.

## Integrations

### OpenClaw

- Agent runtime and channel orchestration.
- MCP consumer surface for workflow operations.

### Telegram

- Primary active transport for agent communication flows.

### Ollama (optional, current no-op placeholder)

- Reserved optional local inference pathway.
- Not a required dependency for base control-plane operation.

### Paperclip (optional)

- Optional MCP/tooling runtime enhancement for structured server/tool invocation.
- Can improve safety through schema-aware calls and consistent connection handling.
- Does not replace shiftctl policy ownership.

### MCPorter

MCPorter is the recommended MCP invocation runtime abstraction for VS Code, OpenClaw, and
shiftctl-related MCP servers. It provides typed, schema-aware calls and consistent connection
handling.

Recommended usage:

1. Keep shiftctl as policy and guardrail authority.
2. Use MCPorter for structured MCP tool calls (safer than ad-hoc shell invocation).
3. Keep identity/secrets management inside control-plane contracts.

MCPorter is used in CI E2E lane smoke tests to verify the MCP surface independently of the CLI.

## Guardrails

All tools and workflows MUST have guardrails:

1. Preflight checks (tool presence, auth context, workspace validity).
2. Policy checks (path boundaries, operation eligibility, profile constraints).
3. Non-destructive defaults (explicit --force for overwrite paths).
4. Secret-safe output (redaction and no token leakage).
5. Structured status and result envelopes for observability and CI parsing.

## General Status Contract

General status should cover:

- gh auth status
- glab auth status
- AWS context/profile status
- jira-cli auth/context status
- kube context/namespace/cluster reachability

Status should be available in human-readable and JSON forms.

## Full Stack Flow (Condensed)

1. Bootstrap local machine via laidback-system.
2. Initialize workspace and managed repositories through shiftctl.
3. Configure and run laidback-agents runtime (OpenClaw).
4. Execute golden-path workflows to modify GitOps/IaC/app repositories.
5. Reconcile through GitOps tiers to runtime clusters.
6. Apply business-facing agent workflows for systemshift.coach domain operations.

## References

- README.md
- ARCHITECTURE.md
- docs/CONTRACT_SPEC_v1.md
- docs/PROFILES.md
- shiftctl/README.md
