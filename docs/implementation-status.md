# Implementation status and migration

The repository currently contains a revision-1 experiment and a revision-2
target design. The design is not implemented. Existing acceptance does not
validate it.

The existing prototype has been physically organized under `internal/` with a
thin root entry point and source-specific adapter files. This preserves its
revision-1 runtime/store/selection behavior; it does not implement the new raw
normalization boundary or owned bulk screening. See the
[package guide](packages.md).

| Area          | Existing prototype                                          | Revision-2 target                                                        |
| ------------- | ----------------------------------------------------------- | ------------------------------------------------------------------------ |
| Collection    | Decoder produces observations directly                      | Collector admits raw records through acquisition adapters                |
| Normalization | Embedded parsing and small context windows                  | Separate versioned contextual-document normalizer                        |
| Context       | One target plus globally preceding observations             | Source/thread/turn/tool-aware bounded documents                          |
| Screening     | External selection/summary command, mostly per target       | Senses-owned bulk engine with rules and ID-based inference               |
| LLM adapter   | Codex wrapper returns summaries                             | Narrow inference-only adapter; no selection persistence                  |
| Store         | One JSON state document in SQLite                           | Indexed rows, queues, leases, bounded body access                        |
| Ingestion     | Direct immutable keyed add per summary                      | Immutable selected Markdown → Cortex fragment → frozen mutate batch      |
| Provenance    | senses: selection reference                                 | md: publication manifest plus embedded evidence references               |
| CLI           | collect/screen/rescreen/deliver/run/read/inbox/status/retry | Explicit raw/normalize/screen/export/ingest stages and no-inference plan |
| Evidence      | Bounded synthetic model cases, local collection scale       | New mechanics, actual bulk selection and real-data utility tests         |

## Evidence ledger

The old [acceptance report](experiments/acceptance.md) remains historical. Its
19 synthetic conversation cases and 1000-document collection experiment cannot
establish revision-2 bulk-screening throughput or real-life usefulness. The
[real-data attempt](experiments/real-data.md) completed local preparation and
raw-search comparison, not remote selection or Cortex comparison. Its external
model invocation was rejected by the host approval system before execution.
Those operations are paused while the design is replaced.

The Cortex interface used for this design was read from the local main checkout
at `2b55b212b55d49e3fd687e9058bea6661c6cd932`. This is documentation/contract
inspection, not a new runtime compatibility test. The old isolated test binary
is `e6ddbfce...`; its results are not evidence for a new parser or handoff.

## Implementation sequence

1. Establish the data contracts and fixtures: raw admission, role preservation,
   contextual documents and stable span identity.
2. Implement indexed storage/checkpoints and independent collector/normalizer.
3. Implement the owned rule engine, scheduler, request packer and inference-only
   Codex Luna adapter, testing them without remote calls first.
4. Implement deterministic selected-Markdown export, stable publication
   manifests and real Cortex fragment/mutate recovery in an isolated
   destination.
5. Run the [new acceptance plan](experiments/redesign-acceptance.md), including
   permitted real activity with questions fixed before seeing model results.

Each implementation intent gets its own described jj change and substantive
tests before code. Reuse native parsing helpers only after testing the new
boundary. Do not preserve the old external screener protocol as the product API.

## Migration

Keep revision-1 stores readable through the old version. Start revision 2 in a
fresh private store/destination for validation. An eventual migration may import
permitted immutable source evidence through an explicit, tested adapter; it must
not relabel old summaries as raw evidence or old assessments as revision-2
decisions.

Never import the same activity into a user's existing Cortex store
automatically. Old `senses:` direct-add receipts and new `md:` publication
identity are not cross-protocol deduplication. Any adoption plan needs an
inventory and explicit reconciliation strategy before ordinary-store use.

## Unresolved questions requiring evidence

Target defaults are chosen starting points. Batch size, context completeness,
selection policy quality, quota sizing and provider cost remain empirical. The
exact CLI schemas/flags are implementation work; component ownership and data
invariants are decided here. These uncertainties do not authorize claiming the
new pipeline implemented or validated.
