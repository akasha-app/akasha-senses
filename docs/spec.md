# Senses v1 contract

This document fixes the externally observable decisions for the first release.
The design documents explain the invariants. Implementation coverage and
experiment evidence are tracked separately; specification completion does not
mean the experimental implementation is a production release.

## Completion gates

Specification and experiments are complete only when all of these have evidence:

| Gate | Required evidence |
| --- | --- |
| C1 Native collection | Recorded-format fixtures, exact expected events, attribution, calls/results, lineage, incremental append, rewrite, truncation, malformed input, excluded paths/tools/content |
| C2 Local provenance | Immutable revisions, no duplicate replay, A/B/A, removals, incomplete enumeration, unavailable roots, source scope stability |
| C3 Contextual screening | Conversation and document context, changed/removed passages, UTF-8 bounded requests, valid citations and successful skips, failure/retry and reassessment |
| C4 Permission boundary | No excluded content in store/model input, full-input permission recheck, tool-result dependencies, local default and explicit remote source/category grants |
| C5 Durable handoff | Pinned Cortex commit and binary digest, real receipts, response loss and process restart, conflict hold, unchanged replay, destination stability |
| C6 Useful retrieval | A labeled multi-turn corpus with distractors, proposals, corrections, automated/tool evidence and uncertainty; real-model selection and summary checks; recall and immutable evidence recovery |
| C7 Operations | Independent stages, bounded work, nonblocking unrelated objects, opaque fixed-window read cursors, status without content, one writer and concurrent readers |
| C8 Review | Substantive independent review, no unresolved correctness or security findings; reproduction commands and machine-readable results |

Experiments use generated names and facts in actual native record envelopes.
Local inspection may establish envelope compatibility with installed clients;
no personal transcript text may enter the remote evaluation. Performance data
must state corpus size and cannot be extrapolated into a production guarantee.

## CLI and configuration

Commands are `collect`, `screen`, `rescreen`, `deliver`, `retry`, `run`, `read`, `inbox`
and `status`. Every command accepts `--config FILE`. Options require two
hyphens and separate values. Unknown/repeated options fail. All output is JSON;
diagnostics contain stage, opaque ID and bounded reason codes, never evidence.
`retry --selection ID` explicitly clears retry/repair holds while preserving the
exact prepared payload, destination, key and connection policy. It sends nothing.
Changes to execution mode, executable, criteria or model identity during an
invocation require restarting the command. They never relabel an already
configured remote executable as local.

`AKASHA_DATA` is an absolute nonempty root; its default is
`~/.local/share/akasha`. Data lives in private `senses/` and `cortex/` directories.
Senses opens only its store and invokes Cortex through stdin/stdout.

Source IDs are nonblank stable identifiers. Source kind and canonical root are
immutable for an ID. Each source declares collection scope, screening enablement,
delivery enablement and permitted remote content categories independently.
Credentials are not configuration evidence. Path, tool and literal-content
denials run locally; they are not a claim to detect every secret.

The external command is a configured argument vector, directly executed without
a shell. It declares mode (`local` or `remote`), model identity and criteria.
Remote mode needs explicit source grants for every supplied category. There is
no remote fallback. Screening records the command fingerprint, criteria digest,
adapter version, exact request passages and complete response.
An explicit denial of a purported agreement is a material correction. Preserve
the denial; an unadopted suggestion without a correction or outcome is skipped.
The default screening policy preserves the target's language and searchable
proper names/key terms. It does not translate them arbitrarily. Latin identifiers
remain separated from Japanese text so original-language lexical queries work.

## Units, replay and reads

One observation is an immutable permitted occurrence. A passage is an immutable
span of an observation. A target passage belongs to one unit; context may repeat.
Related session events are grouped in source order. A later tool result may use
the earlier call as context. Markdown initial passages preserve heading context;
later revisions target changes and represent removals explicitly as prior text.
Split oversized text on UTF-8 boundaries and preserve part/parts and exact spans.
The reference implementation uses one target passage, four preceding observations
and a matching call when available; Markdown uses neighbors and old/new context.
Optional context is fitted by whole passages and omissions are recorded. Model
input includes known source timestamps and never synthesizes missing time.

Units freeze before invoking a model. A new model or criteria never silently
replaces completed assessments. `rescreen` creates a comparison assessment;
it may replace active selections only before any delivery attempt for that unit.
After an attempt, comparisons cannot produce a second addition automatically.

`read --source REFERENCE` resolves the frozen assessment and cited passages after
checking all request dependencies. It never substitutes the live file.
Incremental reads bind a cursor to a store and a frozen upper commit position.
New evidence, including late discoveries, appears in the next window. Access is
filtered on each page; filtering does not stall progress or grant access.

## Delivery and association policy

Freeze one immutable keyed `add` per selection before invocation. Reuse the
same key, memory ID, payload, destination and connection policy on retry.
The default is lexical initialization on the pinned Cortex version that supports
immutable keyed additions; `none` is an explicit choice. A keyed receipt and a
successful final association report are separate milestones. Never claim a
final association pass from a batch receipt alone. Replayed additions cannot
retroactively opt into initialization. A final pass with no candidates is valid.

Unknown outcomes retry the frozen operation with capped budgets. Definitive
`source_changed`, ID conflicts and invalid requests hold for repair and never
get replacement keys. Revoked permission stops retries even for unknown outcomes.
Replacing the destination database invalidates cross-store deduplication; no
protocol can recall a previously disclosed summary.

## Product boundary

Mind decides how to act. Cortex stores and relates observations. Archive manages
human records. Senses neither runs a dream nor synchronizes whole documents into
Cortex's Markdown import namespace. A model summary is an attributed claim, not
proof that a person read a result or made a decision.

Production packaging, deployment, a GUI, multi-device storage, secure erasure and
provider-specific cost guarantees are outside this specification-and-experiment
milestone. Its completion requires the gates above, not those release activities.
