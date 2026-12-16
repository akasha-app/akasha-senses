# Revision-2 acceptance plan

Status: not executed. This plan replaces the old experiment as the gate for the
[new design](../spec.md). A documentation review is not runtime acceptance.

## Contract fixtures

- Acquisition: complete raw identity/bytes, overlap/restart, A/B/A, partial
  tails, rewrite, denied compound content, paired call/result policy and bounded
  traversal.
- Normalization: exact expected common blocks/relations, turns/replies/tools,
  late results, source revisions/removals, native mirrors, host roles, unknown
  formats, quoted text, missing lineage and policy gaps.
- Context: multi-turn choices, references beyond a four-record window, explicit
  missing context, oversized continuation views and no joins across denials.
- Selection: deterministic keep/drop/defer, support closure, criterion versions,
  no generated memory text, rule/LLM parity and reassessment of earlier drops.
- Inference: whole-response validation, unknown/duplicate/missing targets,
  cross-document/cyclic support, oversized output, tool attempt, timeout,
  auth/rate limits and cancellation.
- Queue: global concurrent budget reservations, expired/late claims, source
  fairness, fresh/backfill progress, poison-job isolation, cache identity,
  retry/bisection caps and disk backpressure without silent drops.
- Policy: no denied raw body on disk; complete-input grants/rechecks; tightening
  while inference runs; forbidden support; local mode without remote fallback.

These are tests of the new interfaces, not a renamed invocation of old fixtures.

## Cortex handoff

Pin source revision, binary digest and parser version. Use a separate data root.
For selected Markdown with conversations, tool output, code, headings,
uncertainty and explicit prior text, inspect actual fragment batches and
resulting memories.

Verify full source resolution through md: manifests and embedded references.
Include shared blocks with multiple sources, original heading/fence escaping, no
accidental wrapper-only noise, and evidence after a dream edit.

Exercise fragment failure before delivery, actual encoded-size limits, lost
receipt after commit, exact-batch replay, association-only recovery,
source_changed, permission revocation, destination replacement and restart.
Verify every delivered document's final association state, including zero
candidates.

Repeated contextual support must be measured for duplicate memories and size. Do
not assume equal raw text survives rendering as equal fragment text. A later
document edit/removal must not silently mutate historical publications. Explicit
reassessment can add missed targets without duplicating prior admitted or
uncertain targets. Updating a published target's context requires explicit
repair.

## Bulk screening

Use a labeled corpus containing at least 10,000 targets, with substantial
distractors and both long and short conversations/documents. Freeze expected
important observations and a stratified negative sample before running.

Compare rule-only, unbatched model inference and the target batched engine using
the same model, criterion and input budget. Measure selection precision/recall,
support/context errors, requests, tokens, cached input, bytes, elapsed/queue
latency, peak memory and store growth. This is a required experiment size, not a
throughput promise. Holdouts must remain unseen during tuning.

Measure collection separately from normalization, semantic selection, export and
Cortex ingest. Run cold backlog, incremental updates, restart, failed provider,
a saturated source and simultaneous fresh work. Every target ends with a visible
decision, defer, failure, policy hold or remaining-budget state. Count
disagreements and missing coverage, not just success.

## Actual activity and useful retrieval

Use permitted real activity from multiple sessions and days, with scope and
provider permission fixed before inference. Do not convert host-agent approvals
into an item-by-item Senses flow. Where the operator's execution environment
requires a separate data-transmission approval, record it as an experiment
constraint, not a product feature.

Before seeing selected output, define natural later questions and their expected
source passages, including corrections, exceptions, uncertainty and unrelated
controls. Freeze the source cutoff to prevent evaluation questions or review
outputs from entering the corpus.

Compare raw-search top five, unselected normalized-document search, and
Senses-selected Cortex top five using the same question text and result budget.
Report expected-evidence hits, displaced useful results, reading bytes and
source resolution. Separately review whether a plausible answer preserves
conditions, uncertainty and later corrections. Lexical anchors are not a
complete semantic judge.

Manually audit a stratified sample of kept/dropped targets outside the
questions. Retrieve both earlier and corrected assertions and check that the
caller can distinguish them. No Cortex weight or selection ratio alone proves
better decisions. Retain failed cases and tuning history. A revised run on the
same cases is validation, not an untouched holdout.

## Completion claims

- Design reviewed: ownership/contracts are consistent; no runtime claim.
- Mechanics verified: new boundary/failure tests pass for recorded artifacts.
- Bulk behavior measured: phase-specific workload and quality metrics exist.
- Useful on tested real activity: fixed-question comparison and independent
  selection audit support that bounded conclusion.
- Operational adoption: separate packaging/migration and ordinary-store
  validation.

Publish these statuses separately. Old acceptance results do not satisfy the new
gates. Source content and provider credentials never enter tracked reports.
