# Akasha Senses

Design revision 2: target architecture, not the existing experimental binary.
See [implementation status](implementation-status.md).

## Purpose

Senses turns a large stream of activity into selected observations that Cortex
can remember. It owns selection: rules, contextual LLM judgments, scheduling and
the record of what was kept or skipped.

Cortex fragments, stores, relates and recalls memories. It does not watch the
outside world. Mind uses observations and recalled memories to decide how to
act. Archive maintains human-readable records. Senses can operate without Mind
running.

Selection is broader than decisions and commitments. Events, circumstances,
constraints, failures, preferences, corrections and uncertain plans can all
become useful cues. Future relevance cannot be predicted perfectly.

## Four responsibilities

| Responsibility | Owner                                  | Input → output                                      |
| -------------- | -------------------------------------- | --------------------------------------------------- |
| Collection     | Collector through acquisition adapters | Source changes → permitted raw data                 |
| Normalization  | Normalizer through format decoders     | Raw data → contextual documents in a common format  |
| Screening      | Senses screening engine                | Normalized documents → keep/drop/defer decisions    |
| Ingestion      | Delivery coordinator and Cortex        | Selected Markdown → Cortex fragment → Cortex mutate |

Normalization includes context assembly. It preserves evidence and recorded
relationships; it does not decide what is worth remembering. Screening does. An
LLM adapter supplies inference, not a replacement screening engine. Fragment
boundaries and memory IDs belong to Cortex.

```mermaid
flowchart LR
  A[Sources] --> B[Collector + adapters]
  B --> C[Permitted raw records]
  C --> D[Normalizer: common format + context]
  D --> E[Senses screening engine]
  E --> F[Selected Markdown]
  F --> G[Cortex fragment]
  G --> H[Cortex mutate]
  E <--> I[LLM adapter]
```

Policy, storage, provenance and recovery apply across these components. They are
not extra semantic stages.

## Preserve the observation

A conversation records the usual blue paper, a proposed white-paper exception
for a winter exhibition, and an acceptance. Normalization supplies that related
conversation with recorded roles and times. Screening can retain the acceptance
and supporting passages. Export preserves those passages rather than inventing a
summary claiming that every print should now be white.

Unselected permitted evidence remains available for reassessment. A successful
skip, insufficient context, policy hold and model failure are distinct. A stored
claim is neither verified truth nor permission to act. Source-preserving
selection keeps the original language and identifiers available to recall.

## Operation

The person configures sources, exclusions, admission policy and model
permissions. A normal run processes permitted work automatically within budgets;
it does not ask a person or Mind to approve each observation. Rule-only work
needs no model. Remote inference is an explicit deployment choice, never an
automatic fallback. The host agent's execution approvals are not part of Senses'
product workflow.

Initial scope: one person's local machine, Claude Code and Codex logs, and
Markdown directories. A CLI and an external scheduler suffice. No coordinating
server or Senses dream process is required.

See the [target specification](spec.md), [architecture](design/architecture.md)
and [new acceptance plan](experiments/redesign-acceptance.md).
