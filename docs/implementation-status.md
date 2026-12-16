# Implementation status and migration

> The recorded validation belongs to its candidate hashes. Current checks run
> through `just ci`; historical reports do not attest to the current tree.

The root executable now runs the revision-2 pipeline. The previous runtime is
isolated under `internal/legacy` and `cmd/senses-prototype`. Its historical
results are preserved and are not evidence for this implementation.

| Area          | Implemented behavior                                                                                                                                  |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Collection    | Raw native bytes, immutable occurrence/revision identity, bounded persisted traversal and checkpoints                                                 |
| Normalization | Separate decoder registry, recorded roles/times, tool dependencies, native turn boundaries, bounded same-object context and late-context reassessment |
| Screening     | Internal rules, indexed fair queue, old/fresh lanes, batching, workers, global input/call limits, leases, validation, cache and persistent retries    |
| LLM           | Inference-only Codex Luna low adapter; ID-based decisions and supporting IDs, no generated summary                                                    |
| Store         | Separate version-2 config/SQLite schema, indexed stage state, per-stage locks, transactional body accounting                                          |
| Ingestion     | Immutable selected original Markdown → actual Cortex fragment → frozen exact mutate bytes                                                             |
| Recovery      | Destination/binary binding, uncertain outcome replay, optional processed count, separate receipt/association completion, explicit retry allowance     |
| Provenance    | md: publication resolution and embedded evidence IDs → original permitted raw bytes                                                                   |
| CLI           | Independent stages, bounded run, no-inference plan, read cursor, status and publication retry                                                         |

## Evidence

See [revision-2 acceptance](experiments/redesign-acceptance.md) and the
generated reports in `evaluation/revision2-*.json`. Reports bind source and
binary hashes; check those before treating an old report as current.

The Cortex binary used by these runtime tests is the isolated build of
`e6ddbfce29227184991340df66ddb0ba4476e871`, SHA-256
`90f0634714f819a6b6d1d5661ec6fbfbd17f8be3ca6c935fce8f6bbb2ca7e9d7`. The
interface design also consulted main documentation at
`2b55b212b55d49e3fd687e9058bea6661c6cd932`; that newer commit is not the tested
binary. The selected Markdown renderer does not require YAML front matter.

The 10,000-target test uses a mechanical classifier. It establishes bounded
passes, batching, complete decision coverage and no extra calls after restart;
it does not measure Luna's semantic accuracy or real-data utility. The optional
`scripts/evaluate-revision2.py` uses generated-only facts with labels and search
questions fixed before inference. Its result must be reported separately from
throughput and from personal-data utility.

The [real-data attempt](experiments/real-data.md) remains incomplete. Personal
logs were not submitted to the new model path. Host approval rejected the
previous real-log transmission; it was not bypassed. Independent external
code/design review is also not claimed. Local author checks are separate from
independent review.

## Explicit implementation limits

- The supported acquisition adapters are local files. Remote/paginated service
  connectors are not implemented.
- A native file must be stable UTF-8 and at most 16 MiB. Larger session files
  are reported as gaps; streaming arbitrarily large files is not implemented.
- Context is bounded within a source object, generation and policy boundary.
  Parent/call IDs are retained, but full cross-file fork/mirror reconciliation
  and arbitrary child-session lineage are not implemented.
- Native completed turns are separated. Open views are exposed immediately; the
  idle watermark is reserved rather than an implemented timer.
- Document context is original revision text and bounded previous-revision
  material, not a semantic diff or a separate Markdown heading AST.
- Retries use per-view persisted attempt limits. Automatic batch bisection and
  its shared-family budgeting are not implemented; invalid responses commit no
  model decisions and other jobs continue.
- Byte reservations include known prompt/schema overhead and transport headroom.
  They are not exact token metering, provider pricing or universal
  context-window certification.
- Body quota includes JSON and published Markdown, not SQLite indexes, journals
  or total filesystem allocation. Configure additional disk headroom.
- No automatic retention, legacy migration, binary upgrade reconciliation or
  retraction of previously delivered Cortex memories is implemented.

These limits are not hidden behind historical successful experiments. The
responsibility boundaries and vertical revision-2 path are implemented; broader
operational/quality acceptance still requires the relevant evidence.

## Migration

Start revision 2 in a fresh private data root and destination. A revision-1
`state.sqlite3` root is rejected. Do not relabel old summaries as raw evidence
or old assessments as revision-2 decisions. Old `senses:` direct-add and new
`md:` publication keys do not provide cross-protocol deduplication. Ordinary
personal Cortex adoption requires an explicit inventory and reconciliation.
