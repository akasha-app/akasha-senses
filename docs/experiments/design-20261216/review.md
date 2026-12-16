> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Revision-2 design review record

Status: local author review and contract checks completed. Independent model
review was not executed. This is not runtime acceptance.

## Scope and method

Reviewed the responsibility boundaries, common contextual-document contract,
owned bulk selection, queue/budget behavior, selected-Markdown publication and
Cortex handoff against local Cortex documentation at
`2b55b212b55d49e3fd687e9058bea6661c6cd932`.

The doc-review-codex skill invocation was rejected by automatic approval review
before execution: sending repository design documents to an external model
lacked explicit transmission approval. No alternate external invocation was
attempted. Local author review, Markdown-link checks and JSON-example parsing
were performed instead. No independent no-findings claim is made.

## Confirmed issues corrected during author review

1. The first draft allowed 128 decisions but only 8 KiB of output. Complete
   responses could exceed the cap even when input fitted. Target defaults now
   allow at most 64 decisions and 64 KiB output, bound IDs and support count,
   and require worst-case response fitting before dispatch.
2. Batch bisection did not explicitly share the parent's attempt cap. Child jobs
   could reset the budget. Root/descendant attempts now share one allowance,
   with visible family exhaustion and independent unrelated work.
3. Admission deduplication used target/view identity alone. A new normalizer or
   different span segmentation could republish old evidence. Admission now
   tracks canonical raw occurrence/component byte-range coverage, including
   reservations made before fragment starts and retained on uncertainty.
4. Required context was described as mechanically verifiable without
   distinguishing recorded relationships from implicit meaning. The normalizer
   now supplies known structural dependencies; the engine expands/checks them.
   Semantic support is model judgment subject to deferral and quality
   evaluation, not a proof.

## Contract checks

- Cortex `fragment` is Markdown-to-batch without store access; `mutate`
  persists.
- File identity depends on canonical path; stdin identity depends on content.
- Markdown imports reconcile occurrences and can retire incident links, so the
  target uses immutable historical files and a pinned parser version.
- Receipt acceptance and association completion are different milestones.
- Markdown source keys and shared `sources` require manifest-based resolution;
  the old senses: direct-add resolver is not assumed to work.
- Relative documentation links resolve and JSON examples parse. Formatting is
  checked separately. These are document checks, not executable schema
  validation.

The implementation, provider behavior, bulk metrics and real-data usefulness
remain unverified for revision 2. See the
[acceptance plan](../redesign-acceptance.md).
