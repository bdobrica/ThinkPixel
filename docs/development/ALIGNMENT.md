# ThinkPixel Development Alignment

This document defines the **current cross-repository development objective** for ThinkPixel.

It answers one question:

> **What should the platform prove next?**

It controls development priority, not architectural truth.

Accepted ADRs, published contracts, security boundaries, and component ownership remain authoritative within their respective scopes.

For permanent platform context, see the root [`README.md`](../../README.md).

For component metadata, see [`catalog/components.yaml`](../../catalog/components.yaml).

For release and compatibility semantics, see [`releases/README.md`](../../releases/README.md).

---

## To everyone building our products

You have an extraordinary ability.

You can write in an afternoon what would have taken a team of engineers several months.

And that scares the hell out of me.

Because we're going to be tempted to build an extraordinary amount of mediocre software.

We're going to have to develop an extraordinary ability to say **no**.

### 1. Show me what they'd hate going back to

Before you tell me what you're building, show me someone doing their job today.

Where do they struggle? What do they tolerate because they've forgotten that things could be better? What ridiculous little rituals have they developed to get their work done?

Now show me how they'll do that same job with our product.

Imagine they've been using it for a month. Tomorrow morning, we take it away.

What will they miss?

That's the part I want you to make insanely great.

### 2. Bring me a decision

You can explore ten fundamentally different ways of solving a problem before lunch.

Wonderful. Do that.

Then throw nine away.

I don't want to open our application's settings and discover the ten decisions you couldn't make.

Every option we expose is potentially a decision we're asking thousands of people to make because we were unwilling to make it once.

Have an opinion. Develop some taste. Take responsibility for the result.

### 3. Understand the entire experience

I don't care which component you've been assigned.

If you're writing the database layer, understand what happens when someone presses Save.

If you're writing the API, understand what the person writing the client is trying to accomplish.

If you're writing the documentation, understand why the product needs that explanation in the first place.

The customer bought one product.

It should feel as though one person designed every part of it.

### 4. Stop making people operate computers

We finally have computers that understand language, recognize patterns, interpret intentions and can perform extraordinary amounts of work on our behalf.

And you're asking someone to fill in seventeen configuration fields?

Which of those answers do we already know?

Which could we discover?

Which could we choose intelligently?

Which questions are genuinely important enough to interrupt a human being?

Use all that intelligence we've put into the machine to give people less work.

### 5. Show me the product

When you come to a product review, bring something I can use.

Give it to me.

Then shut up.

Let me figure it out.

Watch where I hesitate. Watch what I try to touch. Watch what I assume will happen.

Every time you feel compelled to reach over and explain something, pay attention.

You've just discovered something we haven't finished designing.

### 6. Surprise me with your consideration

I want somebody using our product to occasionally stop and think:

*How the hell did they know I was going to need that?*

That requires understanding what happens thirty seconds after the feature works.

And thirty minutes afterwards.

And thirty days afterwards.

Think about what they're afraid of losing. What they'll inevitably get wrong. What they'll want to do next. What they'll wish they could undo.

That's where you'll find opportunities to make something beautiful.

### 7. Care about the parts nobody will ever see

Someone, somewhere, is going to depend on what we're building.

They'll put their work in it. Their ideas. Their memories. Perhaps their livelihood.

When something goes wrong, I want them to discover that we cared about them even when everything was working perfectly.

That's craftsmanship.

### 8. Know when you're finished

We're finished when adding something else would make the product worse.

And we're always going to have a list of wonderful things we could have added.

---

## Current objective

Present the four working ThinkPixel components (**AG**, **AR**, **TG**, **LLMGW**) as a **single unified user-facing product** in [`console/`](../../console/).

The target demonstration is:

> Through the unified ThinkPixel Console **Workspace** screen, ask an approved agent to review a pull request, approve its proposed PR comment inline, destroy its compute environment, and continue the conversation seamlessly on replacement compute.

The objective is not exhaustive administration coverage. Component-specific administration interfaces remain in their respective repositories.

---

## Component responsibilities

| Component | Responsibility |
|---|---|
| **ThinkPixel** (`console/`) | Unified user experience (Workspace, Agents, Approvals, Activity) — stateless BFF + SPA |
| **ThinkPixelAG** | Agent governance, approvals, and policies |
| **ThinkPixelAR** | Sessions, execution, disposable compute, and continuity |
| **ThinkPixelLLMGW** | Models, consumption, and costs |
| **ThinkPixelTG** | Tools, credentials, and external actions |

---

## What the demonstration must prove

The live Console workflow preserves all six platform properties without demo shortcuts:

1. **Agents are untrusted** — Codex runs inside isolated Kata microVM compute.
2. **Authority is external** — ThinkPixelAG authorizes Runs and records human tool-call approvals; the Console holds no independent authority or database.
3. **Credentials are external** — GitHub credentials remain in ThinkPixelTG and model provider credentials remain in ThinkPixelLLMGW; browser JS never holds bearer tokens.
4. **Compute is disposable** — Clicking **Destroy Compute** physically deletes the Kata Sandbox and Pod in Kubernetes.
5. **State is durable** — Signed checkpoints preserve workspace and Codex thread continuity outside disposable compute.
6. **Side effects are governed** — `github.pull.comment` pauses in `waiting_for_approval` until a human approves the exact normalized request inline in Workspace.

The demonstration follows the [one execution path rule](../../AGENTS.md#one-execution-path).

---

## Golden path

```mermaid
flowchart LR
    USER["User in Browser"] --> CONSOLE["ThinkPixel Console<br/>(Go BFF + React Workspace)"]
    CONSOLE -->|Agents, Runs, Approvals| AG["ThinkPixelAG"]
    CONSOLE -->|Sessions, Executions, Destroy/Resume, SSE| AR["ThinkPixelAR"]
    CONSOLE -->|Tool Calls & Status| TG["ThinkPixelTG"]
    CONSOLE -->|Models, Usage, Costs| LLMGW["ThinkPixelLLMGW"]

    AR <-->|mTLS Seam A| AG
    TG <-->|mTLS Seam B + Approval Consume| AG
    AR -.->|Kata Sandbox -> Models| LLMGW
    AR -.->|Kata Sandbox -> MCP Tools| TG
    TG -->|Governed GitHub PR Read/Comment| GH["GitHub"]
```

---

## Critical path

### ThinkPixel (`console/`) — primary development priority

Build the unified Console under `./console/` starting with the 4-screen navigation shell (**Workspace**, **Agents**, **Approvals**, **Activity**) and full implementation of **Workspace** with inline approvals:

* stateless Go BFF embedding a React + TypeScript + Vite SPA;
* server-side session cookies (OIDC PKCE + JWKS-verified JWT sign-in);
* real-time Workspace SSE stream multiplexing AR execution/compute events, AG approval events, and TG tool-call states;
* inline approval card displaying target PR and proposed comment body with Approve/Reject actions;
* live compute status banner (Kata Pod UID, generation, checkpoint) with **Destroy Compute** and seamless continuation on fresh compute;
* ARM64 container image (`quay.io/bdobrica/thinkpixel-console`) deployed to the homelab K3s cluster behind Ingress.

### Component repositories — change only when exposed by the UI

* **ThinkPixelAG**: add durable interactive tool-invocation approvals (`GET /v1/approvals`, `POST /v1/approvals/{id}/decisions`, Seam B pending/consume integration, Run SSE approval events).
* **ThinkPixelTG**: add standing multi-Run MCP bindings (`POST/DELETE /v1/trusted/run-bindings`), `waiting_for_approval` hold-and-resume against AG, read-only `GET /v1/tool-calls?run_id=...`, and standing scoped GitHub credential support.
* **ThinkPixelAR**: wire `GET /v1/sessions`, `GET /v1/sessions/{id}`, `POST /v1/sessions/{id}/suspend`, `POST /v1/sessions/{id}/resume`, multi-generation checkpoint/restore, TG run-binding handoff, and deploy standing `thinkpixelar` in the homelab cluster.
* **ThinkPixelLLMGW**: consume existing admin/usage/model APIs; no changes required for Phase 1.

---

## Intentionally deferred

* Full **Agents**, **Approvals** (standalone queue), and **Activity** screens follow immediately after Workspace proves the end-to-end demonstration.
* Rebuilding component-specific administration UIs (policy Rego editor, API-key admin, catalog admin) stays deferred to component repositories.
* ThinkPixelWS, ThinkPixelMEM, ThinkPixelMP, ThinkPixelGR, ThinkPixelXP, and ThinkPixelInfra remain outside the immediate critical path.

---

## Definition of success

The milestone is reached when, through the deployed ThinkPixel Console Workspace UI on the homelab cluster:

1. A user asks the agent to review PR #1 on the scratch repository and post a review comment.
2. `github.pull.get` executes through TG and AG without exposing GitHub credentials to the sandbox or browser.
3. `github.pull.comment` pauses in `waiting_for_approval` and renders an inline approval card in Workspace with the proposed comment text.
4. Approving inline commits the decision in AG, causes TG to execute the real GitHub comment (HTTP 201), and delivers the result back to Codex.
5. Clicking **Destroy Compute** physically removes the Kata Sandbox/Pod in Kubernetes while preserving a signed checkpoint.
6. Sending a follow-up message in the same Workspace restores the Session onto a brand-new Kata Pod (distinct UID, incremented generation) and continues the conversation seamlessly.
