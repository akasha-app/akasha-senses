> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Normalization and context — revision 2

Normalization includes common-format conversion and context assembly. Its output
is data that the source-independent screening engine can judge. It does not rank
importance or invent facts.

This document also describes broader target behavior. The current implementation
uses native turns and bounded same-object views; cross-file lineage, semantic
revision diffs and idle timers are listed as limits in the
[implementation ledger](../../implementation-status.md).

## Representation

| Record              | Content                                                                                                                                                 |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Evidence block      | Stable ID, immutable raw revision/spans, event kind, recorded role, original text, source/observed times and order                                      |
| Relation            | Recorded reply/parent/call/result/revision/continuation link; unknown endpoints explicit                                                                |
| Normalized document | Logical scope, immutable view revision, ordered target/context block references, structural required-context IDs per target, relations and completeness |

Common kinds include message, tool call/result, document revision and observed
removal. Roles distinguish assistant, user envelope, tool, host instruction and
unknown actor. Native user role does not prove human authorship. Host
instructions are typed and excluded from ordinary screening by default. They
never become user preferences merely because a log contains them.

Known mirrors reference a canonical occurrence rather than creating new targets.
Unsupported primary types create gaps and stay outside screening until
supported. Quotes remain quotes; tool reports remain reports. Text retains
language and order. Every body span maps to permitted raw bytes. A new decoder
version creates a new view, not a mutation of earlier evidence or assessments.

Block identity includes the normalizer version, acquisition occurrence,
component selector and decoded UTF-8 text range. A range locates text within
that decoded component, not offsets into JSON escape syntax. Original native
bytes remain in the raw record. Publication admission checks the canonical
occurrence/component/range independently of the view ID, so different span
segmentation cannot bypass prior admission or an uncertain reservation.

## Conversation documents

Recorded sessions, turns, replies, tool relations and lineage determine related
context. A typical view includes the triggering message, related replies/tools
and available antecedents in the same thread. It is neither one isolated message
nor the globally preceding four observations.

Native turn completion seals available context. Without a completion marker, a
configured idle watermark seals a snapshot marked open-context. Late replies or
results create a new view: new blocks are targets, prior blocks are context.
Each block has one target assignment per normalizer version; it may be context
in many views. The target registry prevents context from becoming repeated work.

Structural links are deterministic. No LLM guesses a missing antecedent.
Explicit reply/call IDs are strong links; adjacency is bounded context labeled
as such. Do not join across denied passages or unrelated sessions. Proven copied
fork history is context, not a new target. Unknown copied lineage stays unknown.

Bound long conversations by native turns and complete records. A single
oversized record can have UTF-8-safe span views with offsets and
continuation/part metadata. These are screening input windows, not Cortex memory
fragments. Export coalesces selected adjacent spans. No target is silently
truncated. If required context cannot fit, the target is deferred rather than
judged as independent.

## Document changes

Retain Markdown structure and revision identity. Context includes heading
ancestry, neighboring material and old/new spans on an edit. Label removed text
as prior evidence; its removal does not prove cancellation of a real event.
Empty and removed documents differ. Source event time stays unknown unless
actually recorded.

Identifying structural spans supports bounded screening. It does not allocate
memory IDs or duplicate Cortex's fragmentation algorithm.

## Streaming and completeness

Incrementally persist raw-to-block mappings, relations, pending counterparts and
document views. Use indexed lookups and bounded body reads. Cap open in-memory
contexts and spill relationships to storage. Backpressure pauses acquisition
before disk quota rather than deleting unprocessed history.

Completeness is complete/open/missing/policy-blocked, with reason and
dependencies. A blocked target does not stall unrelated complete targets. An
open-context target can proceed only if its configured criterion is decidable
from available context; otherwise record defer. New dependencies requeue
deferred targets with a new input digest. Incomplete context is not an explicit
negative relevance decision.

## Markdown rendering

Normalized data has a deterministic Markdown representation: stable evidence
headings, kind/role/time labels, prior-text labels and quoted source bodies.
Each rendered evidence block carries a `senses://evidence/ID` reference. Escape
source headings and choose safe fences/quoting so source text cannot impersonate
wrapper metadata. Rendering is not the original raw record; exact text is
recovered through evidence references.

Selection projects this representation onto retained targets and supporting
context. It does not paraphrase. Publication IDs live in sidecar manifests, not
in global headings that change every repeated block's inherited heading. Stable
evidence headings keep repeated support text identical where possible. Actual
Cortex reconciliation/deduplication must still be tested.

The shape of the selected Markdown is Senses' contract; its memory fragmentation
is exclusively Cortex's contract.
