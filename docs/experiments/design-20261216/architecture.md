> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Architecture — revision 2

Revision-2 architecture. The core path is implemented; consult
[implementation limits](../../implementation-status.md) for target behavior
still outside runtime coverage. The [specification](../../spec.md) defines
behavior; this document assigns ownership.

## Ownership

| Component            | Owns                                                             | Must not own                             |
| -------------------- | ---------------------------------------------------------------- | ---------------------------------------- |
| Collector            | Discovery, adapter invocation, raw admission and checkpoints     | Semantic relevance or memory operations  |
| Acquisition adapter  | Source I/O, native identities and resumable acquisition          | Screening or summarization               |
| Normalizer           | Common format, recorded relations and contextual documents       | Importance judgment                      |
| Screening engine     | Rules, contextual model jobs, decisions, batching and scheduling | Source I/O or memory fragmentation       |
| LLM adapter          | Bounded inference, capabilities and usage                        | Backlog, policy or admission persistence |
| Delivery coordinator | Markdown export, frozen fragment batches, receipts               | Invented content or memory boundaries    |
| Cortex               | Fragmentation, memory IDs, storage, associations, recall         | Watching sources or screening activity   |

Source registration binds acquisition and normalization capabilities separately.
They may share parsers, but the screening/delivery engines contain no branches
on Claude, Codex or Markdown.

## Persistent data flow

```mermaid
flowchart TD
  Sources --> Collector
  Collector --> Raw[(Raw records + checkpoints)]
  Raw --> Normalizer
  Normalizer --> Documents[(Contextual normalized documents)]
  Documents --> Rules[Screening: rules]
  Rules --> Decisions[(Assessments + selections)]
  Rules --> Jobs[Screening: bounded model jobs]
  Jobs --> Provider[LLM adapter]
  Provider --> Validate[Screening: validate + commit]
  Validate --> Decisions
  Decisions --> Export[Selected Markdown + manifest]
  Export --> Fragment[Cortex fragment]
  Fragment --> Outbox[(Frozen batches)]
  Outbox --> Mutate[Cortex mutate]
  Mutate --> Receipts[(Receipts + association results)]
```

Policy and evidence access are shared infrastructure alongside storage and the
runner. Denial blocks work; it cannot count as a successful relevance skip.

## Modules and storage

Go implementation packages live under `internal/`. Source-specific acquisition
files live in `internal/adapters/claude.go`, `codex.go`, and `markdown.go`, with
shared contracts and an explicit registry in that package. The collector lives
in `internal/collection`, not in the adapter implementations. Add a source by
adding its implementation/tests and one registry entry; core collection must not
switch on source names.

The current organized prototype also separates `internal/model`,
`internal/storage`, `internal/policy`, and `internal/app`, with a thin root
`main.go`. This is an implemented layout, not an implemented revision-2
pipeline. See the [package guide](../../packages.md) for the current dependency
graph.

Revision 2 additionally needs `internal/normalization`, `internal/screening`,
`internal/llm`, `internal/delivery`, `internal/evidence`, and `internal/runner`.
Only the LLM adapter launches inference; only delivery launches Cortex. The
runner allocates budgets rather than making semantic decisions.

Indexed SQLite rows represent sources/checkpoints, raw evidence, coverage,
normalized blocks/documents/relations, jobs/attempts, assessments, selections,
publications and deliveries. Large bodies may use content-addressed blobs if
availability and references commit atomically. Index pending state and source
order; do not read bodies just to find the backlog. One all-state JSON document
is not the target store.

Use short transactional claims with owner IDs and expiring leases. A coordinator
enforces the configured local concurrency cap. Leases recover crashes, not
permit unbounded independent runners. A late result compares the claim
generation before commit. Hold no database transaction while awaiting external
processes. Serialize this Senses destination's Cortex deliveries; unknown
outcomes cannot be overtaken for their publication. External Cortex writers
remain possible and are handled with documented receipts/conflicts, not direct
database access.

## Alternatives

An arbitrary external screening program is not the architecture: the core engine
must own scheduling, policy, validation and persistence. A CLI is acceptable as
an LLM adapter under that ownership. A future API provider implements that same
narrow interface.

Custom summary-to-add is not the default: it duplicates memory preparation and
makes a paraphrase the only searchable evidence. Source-preserving Markdown uses
Cortex's fragmenter. Optional summaries would need a separate quality
experiment.

Admitting all raw activity to Cortex is also unsuitable: native envelopes,
mirrored streams and incidental outputs are not selected observations. Rule-only
and model-assisted decisions share the same selection/export path.

## Decisions versus evidence still needed

Decided: four responsibilities, normalization with context, Senses-owned bulk
screening, ID-based judgments, selected original Markdown, Cortex
fragment/mutate, immutable historical publications, indexed durable queues and
explicit policy.

Still needs implementation/evidence: native context completeness, batch quality
versus latency, measured capacity, actual inference cost, model relevance and
fragmented-source resolution. Configuration limits are starting choices, not
measured optimal values. No new Cortex feature is assumed.
