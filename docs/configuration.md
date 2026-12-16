# Target configuration and CLI — revision 2

This is a configuration design, not the parser implemented by the current
binary. For runnable old commands, use the
[prototype reference](experiments/prototype-configuration.md). Target settings
are grouped by responsibility; the arbitrary `screener` executable field is not
carried forward.

## Configuration groups

| Group         | Contents                                                                               |
| ------------- | -------------------------------------------------------------------------------------- |
| sources       | Stable ID/scope, acquisition adapter, format decoder, stage enablement                 |
| policy        | Collection exclusions, model source/category grants, admission rules                   |
| normalization | Context/window limits, idle watermark, decoder versions                                |
| screening     | Criterion, deterministic rules, model reference, queue/batch/worker budgets            |
| llm           | Provider implementation, local/remote declaration, model/effort, credential reference  |
| delivery      | Cortex executable/digest, destination binding, publication size and association method |
| storage       | Private root, raw/body quota, indexed queue limits and retention policy                |
| runner        | Per-stage work reservations, freshness fairness and retry limits                       |

Secrets are provider/OS credential references, never observed data or recorded
configuration bodies. A model profile cannot override source grants or
exclusions. A policy snapshot has a digest and version. A running job freezes
behavior-related settings; permission tightening is rechecked before committing
its result.

Initial operational defaults, pending measurement:

| Setting                         | Initial value | Meaning                                                            |
| ------------------------------- | ------------- | ------------------------------------------------------------------ |
| acquisition files/pass          | 1000          | Bounded reads; traversal state is also bounded                     |
| acquisition body bytes/pass     | 64 MiB        | Includes rejected inspected bytes; never implies complete coverage |
| normalized view bytes           | 32 KiB        | Explicit span views or defer for overflow                          |
| inference request bytes         | 64 KiB        | Entire prompt/schema/payload                                       |
| documents/targets per inference | 8 / 64        | Pack whole fitted documents                                        |
| inference workers               | 4             | Global local coordinator cap                                       |
| inference output bytes          | 64 KiB        | Worst-case response must fit before dispatch                       |
| inference deadline              | 120 seconds   | Stop the provider process group                                    |
| inference calls/pass            | 100           | Failed/retried calls count                                         |
| inference input bytes/pass      | 4 MiB         | Reserve before launching concurrent jobs                           |
| attempts/job family             | 3             | Root and bisection descendants share the cap                       |
| retry backoff cap               | 60 seconds    | State persists across runs                                         |
| publication bytes               | 1 MiB         | Also enforce Cortex's actual 16 MiB encoded batch limit            |
| idle watermark                  | 60 seconds    | Seal an open-context view; not proof of completeness               |

Also honor the provider context/output-token limits and reserve output usage
before dispatch. Byte limits cannot promise a provider bill. Raw-store disk
quota is required at setup and must leave enough reserve for prepared
outbox/receipts; at its watermark, pause collection rather than delete pending
evidence. No universal quota size is prescribed without workload measurement.
Retain permitted evidence by default; no automatic expiry is introduced in this
revision. Any explicit retention action must preserve or invalidate dependent
assessments/publications visibly, never leave apparently resolvable dangling
IDs.

Stage flags default disabled until explicitly configured; planning and local
inspection remain available. Local mode is the default declaration, not an
automatic provider choice. An explicitly remote Codex CLI profile declares
`model=gpt-6-luna` and `reasoning_effort=low` and needs grants for every
category in the entire request. No remote fallback or per-item confirmation.

## Target CLI

| Command   | Responsibility                                                         |
| --------- | ---------------------------------------------------------------------- |
| collect   | Fetch/admit raw source pages                                           |
| normalize | Decode raw evidence and assemble contextual document views             |
| screen    | Run Senses rules, owned model jobs and decision validation             |
| export    | Materialize selected Markdown/manifests                                |
| ingest    | Freeze fragment output, deliver and reconcile receipts                 |
| run       | One bounded pass over all enabled stages                               |
| plan      | No-inference counts/bytes, holds and model workload estimate           |
| rescreen  | Explicit versioned reassessment of a selected scope                    |
| read      | Policy-filtered raw/normalized/selected evidence and source resolution |
| status    | Content-free stage/source backlog and failure state                    |

These commands accept explicit configuration and absolute data roots, JSON
output and two-hyphen long flags. The exact flag grammar and machine-readable
schemas must be implemented against the target contracts before release; the old
binary does not accept this configuration. Do not infer a stage from another
stage's permission. Reads never acknowledge work.

`plan` estimates requests from current normalization and packing; it does not
promise exact inference time or charges. A later data/policy change invalidates
the estimate. Policy-granted `run` is unattended; a host tool's separate
approval mechanism must not be represented as part of the product's selection
behavior.

## Version and migration

Revision 2 needs a distinct schema/config version and a new store or explicit
migration. Unknown/duplicate keys and unsupported versions fail. Do not silently
interpret prototype `screener`, `senses:` batches or prior completed assessments
as new model profiles, publications or decisions.
