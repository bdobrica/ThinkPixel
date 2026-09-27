# ThinkPixel

**Infrastructure for running untrusted AI agents without giving the agent the keys to the kingdom.**

[![Status](https://img.shields.io/badge/status-pre--1.0-orange)](#status)
[![Focus](https://img.shields.io/badge/focus-demo%20%2F%20RC-blueviolet)](#current-goal)
[![Design](https://img.shields.io/badge/design-explicit%20trust%20boundaries-6f42c1)](#design-principles)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

ThinkPixel is a family of independently deployable components for building governed AI-agent systems.

The central idea is simple:

> **Agents are not the authority.**

Authority, long-lived credentials, durable state, policy enforcement, and evidence live outside the agent execution boundary. Agent compute should be disposable. Model access and external side effects should pass through governed infrastructure.

ThinkPixel does **not** prescribe how an agent plans, reasons, or loops. Agent harnesses are replaceable. ThinkPixel owns the infrastructure around them: delegated authority, isolated execution, durable work, model access, tool access, credentials, evidence, and lifecycle.

## Status

ThinkPixel is under active pre-1.0 development.

Individual components range from contract work to release candidates. The complete platform is **not yet presented as a production-qualified integrated system**.

The project is currently focused on producing a narrow, reproducible end-to-end release-candidate path rather than independently completing every repository.

_Status snapshot: 2026-09-27._

## Current goal

The target vertical slice is:

> Give an approved Codex agent a GitHub repository, run it in isolated disposable compute, route model access through ThinkPixelLLMGW, route a governed GitHub operation through ThinkPixelTG, destroy the execution sandbox completely, reconstruct execution on fresh compute, and continue the same durable Session/Workspace under ThinkPixelAG authority.

The demonstration should make these properties visible:

**Agents are untrusted. Authority is external. Credentials are external. Compute is disposable. State is durable. Side effects are governed.**

### Demo / RC progress

| Milestone | What it proves | Status |
|---|---|---|
| **Demo A — runtime is real** | Codex runs through `thinkpixel-agentd` inside Kubernetes Agent Sandbox/Kata; threads, turns, events, completion and interruption work. | **Component proof achieved in AR.** Current Kata evidence uses a loopback model fixture rather than the integrated LLMGW path. |
| **Demo B — state survives compute** | Session and Workspace state survive sandbox destruction and execution continues on replacement compute. | **In progress.** AR Phase 6 is the main runtime work; WS now provides substantial durable Workspace/materialization foundations. |
| **Demo C — governed platform** | AG governs the Run, AR executes it, model access goes through LLMGW, and a GitHub side effect goes through TG. | **Next integration milestone.** |

The immediate focus is therefore no longer simply making Codex run.

It is:

```text
Session
  → Execution
  → durable Workspace / checkpoint
  → sandbox deletion
  → replacement sandbox
  → same logical Session continues
```

followed by:

```text
AG
  → AR
  → Codex / LLMGW
  → TG / GitHub
  → suspend
  → sandbox replacement
  → continuation
```

## Current integration path

```mermaid
flowchart LR
    C[Client / IDE / automation] --> AG[ThinkPixelAG<br/>authority + governance]
    AG -->|governed Run| AR[ThinkPixelAR<br/>agent runtime]

    AR <-->|materialize / persist / reattach| WS[ThinkPixelWS<br/>durable workspace]

    AR -->|model requests| LLMGW[ThinkPixelLLMGW<br/>LLM gateway]
    LLMGW --> MODEL[Model provider]

    AR -->|tool intent| TG[ThinkPixelTG<br/>tool gateway]
    TG <-->|authorize / approve / meter| AG
    TG --> GH[GitHub]

    AR -.->|sandbox destroyed| REPLACE[Fresh compute]
    REPLACE -.->|resume Session + Workspace| AR
```

The first integrated RC may intentionally support only:

- one harness: Codex;
- one sandbox/runtime path;
- one Kubernetes configuration;
- one Workspace/storage strategy;
- one model-provider route through LLMGW;
- one TG connector: GitHub;
- one scripted golden-path scenario.

Broader compatibility belongs to release promotion.

## Platform components

| Component | Role | Current position |
|---|---|---|
| [ThinkPixelAG](https://github.com/bdobrica/ThinkPixelAG) | Agent governance and lifecycle control plane: Run authority, policy decisions, resource envelopes, approvals, revocation, and governance evidence. | `rc` — use as the authority plane for the integrated demo; avoid unrelated expansion. |
| [ThinkPixelAR](https://github.com/bdobrica/ThinkPixelAR) | Agent runtime: durable Sessions, isolated/disposable execution, harness adaptation, recovery, and runtime events. | `implementation` — Codex/Kata runtime proof achieved; durable Session recovery and integrated execution are now the critical path. |
| [ThinkPixelWS](https://github.com/bdobrica/ThinkPixelWS) | Durable roaming Workspaces: persistent work context, immutable generations, materializations, snapshots, forks, and provenance. | `implementation` — durable metadata APIs, materialization state, leases/fencing, Kubernetes storage primitives, and replacement-compute persistence work are underway. |
| [ThinkPixelLLMGW](https://github.com/bdobrica/ThinkPixelLLMGW) | LLM gateway for provider abstraction, model routing, credentials, budgets, accounting, and model-access policy. | `rc` — Chat Completions path available; one real route is required for the integrated demo. |
| [ThinkPixelTG](https://github.com/bdobrica/ThinkPixelTG) | Tool gateway and enforcement point for governed tool calls, downstream credentials, side effects, idempotency, and evidence. | `implementation` — required for one visible governed GitHub operation. |
| [ThinkPixelMP](https://github.com/bdobrica/ThinkPixelMP) | Marketplace and software supply-chain plane for Skills, runtimes, MCP servers, agent bundles, and other immutable artifacts. | `implementation` — deferred from the first demo; immutable artifacts may initially be pinned directly. |
| [ThinkPixelMEM](https://github.com/bdobrica/ThinkPixelMEM) | Long-term agent memory with provenance, temporal revisions, retrieval, correction, and forgetting. | `contract` — intentionally outside the first demo critical path. |
| [ThinkPixelGR](https://github.com/bdobrica/ThinkPixelGR) | Guardrails evaluator for model, tool, retrieval, and ingestion content. | `implementation` — initial deterministic evaluation path exists; integrate when required by a concrete demonstrated flow. |
| [ThinkPixelXP](https://github.com/bdobrica/ThinkPixelXP) | Experimentation and evaluation plane for immutable variants, assignment, exposure/outcome evidence, offline/shadow evaluation, controlled experiments, and statistical analysis. | `implementation` — deferred until stable executions exist to compare. |

### Search / RAG lineage

| Component | Role | Status |
|---|---|---|
| [ThinkPixelSR / ThinkPixelInfra](https://github.com/bdobrica/ThinkPixelInfra) | Search and retrieval/RAG infrastructure. | Existing standalone implementation. Its eventual integration boundary with the agent platform remains intentionally undefined. |

The canonical machine-readable component catalog is [`catalog/components.yaml`](catalog/components.yaml).

Individual component repositories remain the source of truth for detailed implementation status.

## ThinkPixel is not an agent framework

ThinkPixel does not own the agent reasoning loop.

Codex, Claude Code, custom agents, future harnesses, or other orchestration systems should be able to run inside the execution boundary without becoming authoritative for the infrastructure around them.

ThinkPixel is concerned with questions such as:

- Who authorized this agent to run?
- What resources may it consume?
- Which model may it access?
- Which credentials may indirectly be used on its behalf?
- Which external side effects are allowed?
- Where does work survive when compute disappears?
- What evidence proves what happened?
- How can authority be revoked without trusting the agent to cooperate?

Agent implementations should remain replaceable.

## Design principles

### Agent intent is not authority

An agent may request an operation. That does not make the operation authorized.

Policy and enforceable authority belong outside the agent execution environment.

### Credentials stay outside the sandbox

Long-lived model-provider, GitHub, cloud, and enterprise credentials should not need to be handed to arbitrary agent code.

Gateways perform privileged operations on behalf of appropriately authorized workloads.

### Compute is disposable

A sandbox, Pod, VM, harness process, or runtime worker should be destroyable without destroying the logical Session or its durable work.

Replacement is a normal lifecycle operation.

### Durable state has explicit owners

Runtime state, Workspace state, memory, governance state, evidence, and artifact metadata do not silently collapse into one database owned by the agent runtime.

### Side effects are governed

External actions cross an enforcement boundary where identity, authorization, credentials, idempotency, policy, and evidence can be handled explicitly.

### Components remain replaceable

ThinkPixel is decomposed around ownership and trust boundaries rather than around accumulating services.

A component exists because it owns a meaningful boundary.

## Use cases

Concrete applications are documented under [`docs/use-cases/`](docs/use-cases/).

| Use case | Components | Status |
|---|---|---|
| [Hybrid WordPress Search](docs/use-cases/wordpress-hybrid-search.md) | ThinkPixelSR / ThinkPixelInfra | Existing / standalone |

New use cases should be added when there is a concrete problem, end-to-end flow, and implementation or demonstrable path—not merely because a platform component exists.

## Component maturity

ThinkPixel uses a small ecosystem-level maturity vocabulary:

```mermaid
flowchart LR
    DESIGN["design"] --> CONTRACT["contract"]
    CONTRACT --> IMPLEMENTATION["implementation"]
    IMPLEMENTATION --> INTEGRATION["integration"]
    INTEGRATION --> RC["rc"]
    RC --> QUALIFIED["qualified"]
```

These values describe engineering maturity, not importance.

Component maturity and platform integration are intentionally separate: a component may be individually mature while the end-to-end path consuming it remains incomplete.

## Releases and compatibility

ThinkPixel components are independently versioned.

A platform release does not require every repository to share one version. Instead, a platform release should identify a tested combination containing:

- exact component revisions;
- required runtime/artifact revisions;
- the environment in which they were exercised;
- verified end-to-end scenarios;
- known limitations;
- reproduction instructions or evidence.

A release manifest represents a known tested combination, not a claim that arbitrary component versions are mutually compatible.

See [`releases/README.md`](releases/README.md).

## Repository purpose

This repository is the umbrella and metadata repository for the ThinkPixel ecosystem.

Implementation belongs in the individual component repositories.

This repository owns:

- ecosystem architecture and component ownership;
- the machine-readable component catalog;
- cross-component development priorities;
- platform release and compatibility manifests;
- end-to-end integration scenarios;
- use-case documentation;
- platform-level milestones;
- decisions spanning more than one component.

Component-specific APIs, deployment instructions, security details, implementation plans, and issue tracking belong in their respective repositories.

## Repository layout

```text
.
├── catalog/
│   └── components.yaml
├── docs/
│   ├── development/
│   │   ├── README.md
│   │   ├── ALIGNMENT.md
│   │   └── COMPONENT_AGENTS.md
│   └── use-cases/
│       ├── README.md
│       └── wordpress-hybrid-search.md
├── releases/
│   └── README.md
├── AGENTS.md
├── LICENSE
└── README.md
```

## Development

For cross-repository work, start with:

- [`docs/development/ALIGNMENT.md`](docs/development/ALIGNMENT.md) — current platform objective, critical path, and definition of the integrated demo/RC.
- [`docs/development/COMPONENT_AGENTS.md`](docs/development/COMPONENT_AGENTS.md) — shared guidance for coding agents and development harnesses working on ThinkPixel components.
- [`catalog/components.yaml`](catalog/components.yaml) — canonical ecosystem component metadata.
- [`releases/README.md`](releases/README.md) — platform release and compatibility model.

The development rule is intentionally simple:

> **Prefer work that makes the current end-to-end path move over work that makes an isolated repository look complete.**

Once a vertical slice works reproducibly, package it, document it succinctly, pin it, and release it before broadening the architecture.

## Vendor neutrality

ThinkPixel's interfaces and ownership boundaries are intended to remain vendor-neutral.

The first reference integration intentionally uses concrete technologies—including Codex, Kubernetes Agent Sandbox, Kata Containers, and GitHub—because proving one real path is more useful than claiming universal compatibility before it has been exercised.

Additional harnesses, runtimes, model providers, storage systems, and tool integrations should be introduced behind the same boundaries as concrete use cases require them.

## License

This repository is licensed under the [Apache License 2.0](LICENSE).

Individual ThinkPixel repositories carry their own licensing metadata and should be checked independently.
