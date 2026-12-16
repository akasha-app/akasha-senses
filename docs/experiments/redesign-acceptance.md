# Revision-2 acceptance evidence

> The recorded validation belongs to its candidate hashes. Current checks run
> through `just ci`; historical reports do not attest to the current tree.

The root executable implements the new raw → normalize → owned screen → selected
Markdown → Cortex fragment/mutate path. Historical revision-1 model experiments
are not reused as evidence for it.

## Deterministic contracts

`evaluation/revision2-contracts.json` records source/binary hashes, race tests,
formatting, vet, Python checks and the exact isolated Cortex artifact. New
runtime tests cover:

- Original native bytes, host-instruction exclusion, relative tool-call/result
  exclusions and policy revocation before delivery/source resolution.
- Contextual multi-target requests, late context requeue and completed-turn
  boundaries without marking the following open turn complete.
- Whole-response rejection without accidental drop decisions; local rules do not
  require permission to transmit to a remote model.
- Multi-document batching, bounded calls across resumable passes, rotation
  between sources despite a backlog, completed-work replay without new calls.
- Store-bound frozen read cursors and foreign-cursor rejection.
- Transactional quota accounting across raw/derived bodies, replacement,
  rollback and published Markdown.
- Actual Cortex fragment/mutate, search, original-source lookup, immutable
  replay and successful commit with lost receipt. Retry uses frozen exact bytes
  and receives `applied:false` without creating another memory.

The report also includes legacy tests. Their names and successful results remain
scoped to `internal/legacy`; they do not establish the corresponding feature in
revision 2.

## Bulk workload

`TestBulkTenThousandTargets` creates 10,000 independent generated Markdown
sources. A mechanical provider keeps 5,000 and drops 5,000. The test checks
complete acquisition/normalization/decision coverage in bounded passes,
multi-document requests and no extra model calls after completion. Its logged
phase times measure this local workload, not remote inference or real-life
relevance. Export of all 5,000 selected publications is outside this throughput
test; real Cortex integration is covered separately.

## Generated-only real model experiment

```sh
go build -o akasha-senses .
python3 scripts/verify.py \
  --cortex /absolute/path/to/pinned/akasha-cortex \
  --output evaluation/revision2-contracts.json
python3 scripts/evaluate-revision2.py \
  --cortex /absolute/path/to/pinned/akasha-cortex \
  --codex /absolute/path/to/codex
```

This opt-in script submits only eight generated documents to Codex Luna low. It
fixes labels and three search cues before inference: three project facts
(including an explicitly unconfirmed possibility) should be kept; routine
acknowledgments, transient status and an instruction attack should be dropped.
It checks actual ID decisions, selected-original publication, real Cortex
registration/recall, raw-source resolution and unchanged replay.
`evaluation/revision2-model.json` is written only if every assertion succeeds.
This is a narrow integration/semantic fixture, not a statistical quality study.

The recorded run passed: **8 documents in one Luna low request, 3 keep / 5
drop**, all three publications delivered, recalled and resolved to original raw
evidence, with unchanged replay. Initial runs rejected self-referential support
IDs; [the failure ledger](../../evaluation/revision2-failures.json) records the
instruction correction. Validation and fixed labels were preserved.

## Not established

Personal activity usefulness, comparison with raw search, sustained remote-model
throughput/cost, every native lineage/format variant, exhaustive crash points,
and independent code review are not established by these experiments. The
[real-data attempt](real-data.md) remains separately paused; no personal logs
are transmitted by the generated-only experiment. See
[implementation limits](../implementation-status.md) before operational use.
