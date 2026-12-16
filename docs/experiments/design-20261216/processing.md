> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Publications and recovery — revision 2

Senses exports selected evidence and coordinates Cortex ingestion. It does not
allocate memory IDs or create its own fragment algorithm.

## Stable publication

Project selected targets and their support from the deterministic normalized
Markdown representation. Preserve source order, role/time labels, original text,
uncertainty and prior-text status. Coalesce adjacent selected spans. A selection
cannot publish a context-free reply when its meaning depends on an antecedent. A
generated wrapper labels evidence, never invents a conclusion. No model summary
is required.

A publication has an opaque ID and a private canonical file under
`$AKASHA_DATA/senses/publications/ID/document.md`. Its sidecar manifest records
source raw revisions/spans, normalized view, target/support roles, assessment,
policy, exact Markdown digest and destination binding. Source bodies use stable
evidence headings and `senses://evidence/ID` references. Unique publication
metadata stays in the manifest so it does not alter repeated evidence headings.

Write the immutable Markdown, then atomically reserve its target spans and
commit its authoritative manifest in SQLite. The sidecar is a readable copy;
after a crash it may be absent even though the database manifest exists.
Uncommitted orphan files are never ingested. Neither the Markdown nor its
recorded provenance may change once fragment starts. This path is a durable part
of Cortex identity: do not use a temporary file, symlink, moved data root, or
stdin. Cortex hashes canonical file paths for file keys; edited stdin is a new
document. The manifest maps the eventual `md:` key back to the publication.

## Fragment, freeze, then mutate

1. Check eligibility of the entire assessment input and publication, including
   context that might not have appeared in the selected output.
2. Invoke the pinned Cortex executable as `akasha-cortex fragment FILE`. Capture
   the complete batch; check exit status and byte limits before delivery. Do not
   stream directly to mutate: that could commit a prefix before an upstream
   error was known.
3. Persist the exact batch, document key, binary digest, destination, Markdown
   digest and association policy before the first mutate invocation.
4. Invoke `akasha-cortex mutate --connect lexical` with that batch and EOF.
   Require successful exit, matching keyed receipt, and the final association
   report with no pending work and a version at least as new as the receipt.
   `processed` is optional on an already-completed replay. Candidate-free
   success is valid.
5. Commit receipt and association state separately so an accepted batch with
   unfinished associations does not appear unregistered.

Cortex limits input and encoded output to 16 MiB per document/batch. Enforce the
smaller configured publication limit before invoking it, then enforce the actual
encoded batch limit. Empty/fully dropped publications are not sent; empty source
revisions remain observations. Oversized output is held, not truncated. Check
Cortex errors on its documented output channel; diagnostics are not evidence.

Freeze CLI identity for a destination's publication stream. Parser changes can
replace Markdown blocks and retire incident links, so a new Cortex version needs
an explicit compatibility run before any re-fragmentation. Existing frozen
batches remain tied to their recorded version and are not regenerated on retry.

## Recovery

| Outcome                                       | Behavior                                                             |
| --------------------------------------------- | -------------------------------------------------------------------- |
| Fragment fails                                | No mutate; retain export for retry/repair                            |
| Matching receipt + successful final report    | Mark delivery complete, including applied:false                      |
| Receipt known, association incomplete         | Mark registration confirmed; replay exact batch/policy within budget |
| Process/receipt lost after possible commit    | Unknown; retry identical batch to same destination                   |
| Missing/malformed/mismatched output           | Unknown; never assign a new key                                      |
| source_changed, retired_id or invalid request | Hold for explicit repair                                             |
| Permission revoked after unknown result       | Stop retries; report that a copy may exist                           |
| Destination or binary binding changes         | Hold old outbox until explicit reconciliation                        |

Deduplication depends on the same Cortex store retaining its receipt history. A
database restored/replaced at the same path may violate that assumption. A
destination binding uses an operator-managed instance ID plus canonical root;
the current Cortex API does not attest database identity. Require a new binding
on known replacement, and never claim to detect an unannounced replacement.

## History and reassessment

Source revisions produce new historical observations and new publications, not
edits to earlier published files. A removal describes a removal; it does not
automatically retire a Cortex memory. Cortex can reconcile mutable Markdown
documents, but Senses deliberately avoids doing that to historical publications.

Before fragment starts, a new assessment can atomically replace a pending
selection/export and its reservations under the same publication claim.
Afterwards, freeze that publication and finish or repair it. An explicit
rescreen may admit previously unadmitted target IDs into a new publication with
required support, but it must not publish already admitted evidence again just
because a model, normalizer or criterion changed. Admission uses canonical raw
occurrence/component byte-range coverage, not version-specific view IDs.
Subtract existing admitted/reserved ranges when assembling new target content;
previously admitted material can still appear as supporting context.

Reserve target evidence ranges per destination when a publication is prepared,
before starting fragment; unknown delivery keeps those reservations. Release
only after a proven no-commit outcome or explicit operator reconciliation.
Rescreen therefore cannot bypass an uncertain old publication. Existing admitted
targets whose new assessment drops them remain historical; surface the
difference without automatic retirement.

A request to change the context of an already published target is a separate
explicit repair workflow, not permission to overwrite its file or fabricate a
new identity. There is no automatic retraction of disclosed observations.

## Evidence resolution

Cortex memory `source`/`sources` contain Markdown document keys, not the old
`senses:selection` source. Resolve each known `md:` key through the publication
manifest to selected evidence and its full assessment dependencies. Unknown keys
are not Senses-owned. A memory shared across documents can have multiple source
keys; do not assume its first source is the only one.

Evidence references embedded in stable block headings allow narrower resolution
when those headings survive fragmentation. Always offer document-level manifest
resolution as a fallback. A later dream can edit a memory; its current wording
is not guaranteed to match the original imported passage. Never assert exact
current-memory authorship from an old import manifest alone.

Policy checks apply to all resolution paths. Never substitute a live source file
for a frozen revision. Holding evidence locally does not turn Cortex source
filters into access control, retract past copies, or promise secure erasure.

## Independent progress and storage

Collection commits raw admission/checkpoint; normalization commits views/target
assignments; screening commits assessments/decisions; export commits Markdown/
manifest; ingest commits outbox and each receipt milestone. External processes
run outside transactions under renewable job leases.

Indexed queues and quotas enforce backpressure. Independent budgets reserve
progress for normalization, screening and delivery while backfill continues. Use
bounded reads, fair lanes, capped retries, content-free status and fixed-window
read cursors. Interrupted jobs recover by claim generation, not a permanent
process-wide lock.
