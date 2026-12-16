# Running and recovering a pass

Recovery behavior for the [Senses v1 contract](../spec.md).

## Three independent checkpoints

The question “how far did we get?” has three answers. A stopped model
should leave the evidence readable. A stopped Cortex should leave the
selected summaries ready to send.

| Stage | Durable progress | What is safe to repeat |
| --- | --- | --- |
| Collection | Observations and adapter position committed together | Scan from the last committed position |
| Screening | Input references, assessment and all selections committed together | Retry a unit with no completed assessment |
| Delivery | Prepared addition followed by a matching receipt | Submit the same addition to the same store |

Use one writer per local store. A second writer returns busy. Readers can
inspect committed results during a run. Hold no database transaction open
while waiting for a model or Cortex. A crashed writer must leave no
permanent claim on unfinished work.

## Collection and reads

Bind each configured source ID to its adapter and stable scope as described
in [adding a source](adapters.md). For local sources the scope includes
the root. Reject overlapping directories for the same adapter to prevent
unintentional double collection.

For a session, identify a record by session, generation and position,
including its block within a compound record. Determine eligibility across
the complete scanned prefix before committing any of its text. Recheck
the prefix on resume. If a rewrite is detected, retain the unchanged
prefix and record a discontinuity before collecting the replacement suffix.
Keep earlier revisions addressable. A copied parent history is inherited
context when native lineage proves it. Never infer common origin from
identical text alone.

For a document, advance the revision only when its observed state changes.
The sequence A, B, A has three revisions. Repeating the scan at A adds
nothing. Check the file is stable across the read. On a concurrent change
defer that file. Persist progress by file, and defer absence decisions
until enumeration succeeds. An unavailable root cannot delete its contents.

Use an opaque local cursor for incremental reads. Freeze the upper bound
at the first page. The final cursor starts the next read after that bound.
Reject foreign cursors. Filter each page using current exclusions, including
when resolving an old citation. Keep source-specific positions internal.

## Bounded work

Once screening and delivery are enabled for a source, the default
is to include the full permitted backlog. Let an operator preview counts and
input bytes locally before invoking a model. Provide independent controls
for source selection, screening scope and delivery. No automatic inference
of permission to send history from permission to collect it.

Each run visits every enabled stage with its own budget. Reserve time for
delivery even during a backfill. Rotate between sources and between
historical work and fresh changes. Process each object's revisions in
source order where known. A blocked object must not stop unrelated work.
Expose counts for outstanding work, pending retries, policy holds and
coverage gaps per source. A budget stop is resumable. A failed stage
returns a nonzero result even when later stages succeed.

Count every model invocation, including failed attempts, against the
configured request and input-byte limits. These limits bound work and
cannot predict provider charges. Retry transient failures on later runs
with capped backoff. Hold configuration errors and conflicts for explicit
repair. Report the failing stage, opaque item ID and reason without
including payloads, arguments or child process output.

## Applying a policy change

Evaluate exclusions before persisting content. Keep only the minimum
opaque identity and position needed to remember a denial. Exclusion wins
over inclusion. An unreadable policy blocks content access. Keep the
rules local and outside the observed input. A change within a source
cannot grant access to that source.

Track dependencies from each model request to all of its input passages.
When rules tighten, block affected evidence, derived summaries and
prepared additions from normal reads and delivery. Recheck after the
model returns, even if the request left under an earlier policy. Cancel
unsent selections that no longer qualify. For an uncertain delivery,
preserve its identity and stop retries until eligibility is established
again. Never publish a replacement for an uncertain outcome.
Lifting an exclusion cannot
recover content never stored. A deliberate new scan is required for
still-available evidence. No rule change retracts an external disclosure
or guarantees physical erasure.

## Reassessment

Freeze the ordered target passages and their revision references when a
unit is created. Context can overlap other units. Record the actual context,
criteria version, adapter version and declared model identity with each
assessment. Retrying a completed unit reads the saved result. After a
crash before commit a paid model invocation may need to be repeated.

An explicit rescreen creates a separate assessment. Keep one active
assessment per unit. If the earlier assessment selected nothing, a new
selection may enter the inbox. Before any delivery attempt a new assessment
can replace the pending set atomically. Once any delivery has been attempted,
keep subsequent assessments available for comparison only. Never silently
rewrite a prepared addition or publish a second paraphrase. This conservative
rule can leave a newly discovered detail for manual follow-up. A new source
revision is independent of a rescreen.

## Delivery after interruption

Assign each selection a persistent opaque identity. Before invoking Cortex,
save its exact batch, destination, stable memory ID and unique `senses:`
key. Use a single keyed addition per request. The source reference points
back to the selection, so a caller can resolve the original passages even
after the inbox drains.

Invoke `akasha-cortex mutate` directly with the same resolved
`AKASHA_DATA`. Send one compact UTF-8 JSON line on stdin, then close
stdin. Limit the encoded request to 16 MiB. Block oversized selections
without truncation. Omit `base` and the reserved `md:` prefix. The v1 default
uses `--connect lexical` with the pinned compatible Cortex build. Freeze that
policy with the addition; `none` and `defer` are explicit alternatives.
For example, the [sample assessment](screening.md#protocol-v1) could
produce this request with a fictional selection ID.

```json
{"key":"senses:q7","changes":[{"op":"add","id":"senses:memory:q7","source":"senses:q7","text":"Observation summary (person, time unknown): A Friday pickup may move to Thursday. The change is unconfirmed."}]}
```

Require success, one JSON receipt, and the final JSON association report on stdout.
The receipt and final report are separate milestones. The version reports
the graph version at response time and can advance between retries.
An example receipt and final report in an empty store follow.

```jsonl
{"applied":true,"key":"senses:q7","version":1}
{"method":"lexical","version":1,"created":0,"pending":0,"processed":1}
```

On failure, parse the JSON error on stdout. Keep diagnostics out of the
evidence store. Treat `retired_id` as an ID conflict and `invalid_request`
as a blocked request. A timeout or contradictory exit status leaves the
outcome uncertain unless a definitive rejection is available.

| Outcome | Next step |
| --- | --- |
| Matching receipt and successful final report | Record both and close the item, including when `applied` is false |
| Process stops after Cortex committed but before Senses saved the receipt | Replay the saved batch after rechecking policy |
| Missing, malformed or mismatched receipt | Keep the outcome unknown and retry the same batch within the retry budget |
| `source_changed` or an ID conflict | Stop that item and surface the conflict without assigning another key |
| Permission revoked after an uncertain attempt | Block retries and report that a copy may already exist |

The retry guarantee depends on the same Cortex store retaining its receipts.
Never redirect pending work automatically after a destination change.
Restoring or replacing a database at the same path can invalidate this
assumption. Senses cannot guarantee deduplication across independent stores.

## Retrieval and evidence

The pinned compatible Cortex CLI can retrieve a keyed observation by its text.
An explicit `--connect lexical` opts a first immutable keyed addition into
initialization. A pass with no candidate creates no edge; receipt acceptance
alone does not prove initialization finished. The experiment inspects actual
`suggested:lexical` links between related memories. A later dream or
another authorized caller can change the links. Replaying an accepted
batch confirms earlier ingestion even if the memory has since been
edited or retired.

Use the returned `source` as an opaque lookup value. The
`akasha-senses read --source senses:q7` resolves the selection to its
assessment and cited passages in citation order, with source attribution
and revision references. Recheck access to the full assessment input.
Return no content if restricted or missing. Never read the live source
as a substitute. An ID alone grants no access.
