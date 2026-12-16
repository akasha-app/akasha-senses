> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Collection and stage boundaries — revision 2

The collector obtains raw data through [acquisition adapters](adapters.md). It
does not normalize a conversation into a summary or decide admission to memory.

## Collection

Discover work inside configured scopes. Fetch bounded pages, apply raw-retention
policy and atomically commit permitted raw spans, gaps, denial markers and the
proposed checkpoint. Initial backfill and later changes follow the same path.

Enumeration itself must be paginated/bounded where the source allows it.
Filesystem adapters use durable traversal state and per-directory work queues;
they must not first load an entire directory tree to enforce a later file
budget. Unstable file reads wait. Unsupported/inaccessible/malformed data has
visible coverage status separate from intentional omissions and explicit
denials.

Readers access committed raw and normalized evidence through policy checks. A
read neither acknowledges screening nor advances acquisition. Local commit-order
cursors have fixed upper bounds so late-discovered old events appear in a later
window; source timestamps never determine cursor progress.

## Stage contracts

| Stage     | Input                         | Durable output                           | No authority to              |
| --------- | ----------------------------- | ---------------------------------------- | ---------------------------- |
| collect   | Adapter pages                 | Permitted raw records + source progress  | Choose relevant observations |
| normalize | Raw records + relations       | Common contextual document views         | Keep/drop for relevance      |
| screen    | Normalized documents + policy | Assessments + selections                 | Create memory fragments      |
| export    | Selections + support          | Immutable Markdown + provenance manifest | Invent a summary             |
| ingest    | Published document            | Frozen fragment batch + receipts         | Change selected content      |

Export and ingest are technical parts of the single ingestion responsibility,
not extra semantic responsibilities. Each stage remains runnable independently.
The target runner visits every enabled stage within separate budgets so backlog
cannot indefinitely starve current changes or already-selected deliveries.

Sources configure collection, normalization, screening and delivery
independently. Permission to collect does not enable remote inference or memory
admission. Once configured, normal operation has no per-item user/Mind
confirmation.

## Policy and evidence access

Denial wins over inclusion. Missing policy inputs hold affected content.
Collection checks before raw persistence; later reads and derived outputs
recheck current eligibility. Model requests track every target/context
dependency. A newly denied context blocks derived selections even when it was
not cited. Already-disclosed content cannot be recalled by changing local
exclusions.

The first providers are local Claude/Codex log readers and Markdown directories,
but the contract also admits non-file sources. Normalizer/adapter versions and
coverage declarations remain explicit. Decoder gaps cannot be repaired by
silently treating arbitrary native text as user speech.

See [normalization](normalization.md), [screening](screening.md), and
[delivery/recovery](processing.md) for their separate responsibilities.
