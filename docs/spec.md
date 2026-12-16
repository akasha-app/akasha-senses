# Senses target specification — revision 2

Status: revision-2 core pipeline implemented. This supersedes the earlier
summary-per-observation prototype contract. Historical experiments do not
establish compliance with this revision. Advanced target behavior and current
limits are distinguished in the implementation ledger.
[Implementation status](implementation-status.md) separates design from runtime
facts.

## Responsibilities

Senses collects raw activity through adapters, normalizes it into contextual
documents, owns bulk screening, and coordinates Cortex ingestion. Mind owns
action decisions. Cortex owns fragmentation, memory identities, storage,
associations and recall. Senses does not implement a parallel fragmenter or
require an external executable to own selection.

Initial sources are explicitly configured local Claude Code sessions, Codex
sessions and Markdown directories, including unattended and child runs. The
first scan covers available history; subsequent scans cover changes. Partial
coverage must never be reported as complete.

## Data contracts

| Boundary            | Required content                                                                                                                             |
| ------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Raw record          | Source/scope, native occurrence/revision and position, original permitted bytes, observed time, available source time, acquisition version   |
| Normalized document | Versioned schema, ordered evidence blocks with immutable raw-span references, recorded roles/relations, targets, context and completeness    |
| Assessment          | Frozen target/context references, policy/model/normalizer versions, one keep/drop/defer outcome per target, support IDs, reason and attempts |
| Publication         | Immutable selected Markdown plus manifest mapping evidence and decisions to a stable canonical file                                          |
| Delivery            | Frozen Cortex batch/key, binary digest, destination, receipt and final association result                                                    |

Occurrence identity is not text identity. Same native identity/same bytes
deduplicates; different bytes under an immutable identity conflict. Genuine
edits, including A/B/A, have distinct revisions. A new decoder version creates a
new derived view without rewriting raw evidence or old assessments.

Normalization includes context assembly, not relevance judgment. It preserves
language, recorded roles, chronology, calls/results, prior document text and
uncertainty. It does not summarize, infer human approval or guess missing
authorship. Context can be incomplete or blocked; those states are explicit.

## Senses owns screening

The screening engine owns persistent backlog enumeration, rules, contextual
batch construction, model prompts and contracts, response validation, decisions,
worker scheduling, budgets, retries, caching, reassessment and selection
manifests. The LLM adapter performs one bounded inference invocation and returns
usage. It cannot discover sources, edit progress, choose policy or invoke
Cortex.

Rules may keep/drop known cases without inference. Semantic criteria route
remaining targets to the model. The reference inference choice remains Codex CLI
`gpt-6-luna`, reasoning `low`; the old wrapper is not assumed compatible. LLM
output references supplied IDs with keep/drop/defer and support IDs. It does not
generate the text stored as memory.

Selection is not limited to promises or decisions. A proposal, question or tool
report may supply necessary context without proving a human commitment. Required
unavailable context produces defer, not drop. Failures are not skips.

Bulk work uses indexed queues, bounded contextual windows, batching, fair
scheduling and backpressure. Neither full-history memory loading nor one model
call per raw message is the architecture. The
[screening design](design/screening.md) defines the ownership and
request/response invariants.

## Cortex handoff

Senses deterministically renders retained targets and required support in
Markdown. Original language, source terms, roles, time and evidence references
remain. Wrappers describe observations, not verified truth. No LLM paraphrase is
required. Cortex `fragment` alone creates memory fragments and order links.

Each publication is a new immutable historical document with a durable canonical
file path; stdin content identity is not used. Later observations do not rewrite
earlier publications. Freeze the exact fragment output before invoking mutate.
Check both processes, the matching document receipt and the separate final
association report. Default initialization is lexical; no candidates is valid.

Retries reuse the exact batch. Unknown outcomes never authorize a replacement
key. Source conflicts and destination/binary changes hold unfinished work. No
source edit, removal or changed screening policy automatically retires an
existing Cortex memory. Cortex supports mutable Markdown imports, but this
pipeline deliberately uses immutable historical publications. See
[delivery and recovery](design/processing.md).

## Policy across stages

Exclusions apply before persisting raw content. Policy inspection may decode
ephemeral bytes to check paths, host roles and tool dependencies. It does not
persist denied bodies. Unknown policy dependencies are held. A denied tool call
also denies its result. Host instructions and private reasoning are not ordinary
speech. Unsupported primary records create coverage gaps, not invented
observations.

Collection, model use and Cortex admission have separately configured
permissions. Check all model input, including context, before inference, after
response, before export and before delivery. Remote mode requires
source/category grants. There is no remote fallback and no per-item approval in
configured operation. Unreadable policy blocks affected work. A CLI executable
is trusted code, not an operating-system isolation boundary. Exclusion does not
retract disclosures or guarantee secure erasure.

## Execution and storage

Implemented stages are `collect`, `normalize`, `screen`, `export`, `ingest`.
`run` performs one bounded pass; `plan` estimates work without inference,
`status` reports progress, `read` resolves permitted evidence and `rescreen`
explicitly reassesses history. See the executable
[CLI grammar](configuration.md). Each stage is independently resumable.

Use indexed SQLite data under `$AKASHA_DATA/senses`; only Cortex opens its
store. Commit collection checkpoints, normalization views, assessments,
publications and delivery milestones at their own boundaries. No transaction
spans a model or Cortex process. Readers see committed snapshots.

Status exposes raw, normalized, pending, kept, dropped, deferred, exported,
delivered, failed and held counts. Richer per-source ages and budget telemetry
remain a target extension. Counts do not prove usefulness. Diagnostics contain
IDs/reasons, not evidence or credentials.

## Validation and limits

The [acceptance plan](experiments/redesign-acceptance.md) requires contract
fixtures, bulk-screening measurements, actual Cortex fragment/replay tests and
fixed-question retrieval comparisons on permitted actual activity. Synthetic
fixtures establish mechanics, not daily usefulness. Real-data evaluation follows
configured data permissions and actual operator authorization; synthetic-only
evaluation is not a product restriction.

The old Go/SQLite prototype is isolated under `internal/legacy` and
`cmd/senses-prototype`; the root binary implements revision 2. Old
assessments/direct-add deliveries cannot be relabeled revision 2. GUI,
multi-device sync, action execution and secure erasure remain out of scope.
Capacity, latency, relevance quality and provider cost require measurement.
