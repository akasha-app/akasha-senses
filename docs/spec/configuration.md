# Configuration and CLI — revision 2

The root executable accepts this schema. Unknown or duplicate JSON keys,
unsupported versions, relative source roots and missing quotas fail closed.
Omitted settings inherit implementation defaults, except `version` is required.
Every source stage flag defaults false. An absent LLM provider never selects a
remote provider automatically.

## Local example

```json
{
  "version": 2,
  "sources": [{
    "id": "notes",
    "kind": "markdown",
    "root": "/absolute/path/to/synthetic-notes",
    "collect": true,
    "normalize": true,
    "screen": true,
    "deliver": true
  }],
  "policy": {
    "exclude_paths": ["/absolute/path/to/synthetic-notes/private"],
    "exclude_tools": ["Read"],
    "exclude_text": ["EXPERIMENT-SECRET"]
  },
  "screening": {
    "criterion": "Keep potentially useful project changes and supporting context.",
    "default": "drop",
    "rules": [{ "contains": "Use white", "decision": "keep" }]
  },
  "delivery": {
    "cortex": "/absolute/path/to/akasha-cortex",
    "instance_id": "synthetic-experiment-1",
    "connect": "lexical"
  },
  "storage": { "quota_bytes": 268435456 }
}
```

Source kinds are `claude`, `codex` (native `.jsonl`) and `markdown` (`.md`).
`collect`, `normalize`, `screen` and `deliver` authorize separate stages.
`deliver` covers Markdown export and Cortex ingestion. Source IDs are
permanently bound to their adapter and canonical root. The destination instance
ID is bound to the data root; a changed source/destination requires explicit
reconciliation. Use a fresh private root for the new schema. Legacy stores are
rejected.

Rules match optional `kind`, `actor` and case-sensitive `contains`, in order;
all specified conditions must match. Actions are `keep`, `drop`, `model`. The
default is `model`; it can also be `keep` or `drop`. Rule keeps retain the
view's available context. Missing required dependencies defer rather than drop.

## Codex Luna inference

For model selection, replace `screening.default` with `model` and set:

```json
{
  "llm": {
    "provider": "codex",
    "mode": "remote",
    "model": "gpt-6-luna",
    "reasoning_effort": "low",
    "executable": "/absolute/path/to/codex"
  }
}
```

Also grant `remote_categories` on each source for every category in its request:
`message`, `tool_call`, `tool_result`, or `document`. Prior document text and
removal notices use the `document` category. These grants apply to context as
well as targets. Rules require no remote grant. Exclusions override grants.
Codex credentials stay in the CLI's existing credential mechanism.

The provider runs in an empty temporary directory, ignores user configuration,
rules and project instructions, disables tools and rejects tool-use events. It
receives normalized evidence, IDs and Senses-owned classification instructions.
The executable remains trusted code. Senses does not silently fall back to
another model or ask for approval during unattended execution.

## Budgets

| Group         | Fields and defaults                                                                                             |
| ------------- | --------------------------------------------------------------------------------------------------------------- |
| normalization | `view_bytes=32768`, `idle_seconds=60` (reserved; views currently expose open/complete immediately)              |
| screening     | `workers=4`, `documents=8`, `targets=64`, `request_bytes=65536`, `output_bytes=65536`                           |
| screening     | `max_calls=100`, `max_run_input_bytes=4194304`, `attempts=3`, `timeout_seconds=120`                             |
| runner        | `collect_files=1000`, `collect_bytes=67108864`, `normalize_records=1000`, `publications=100`, `scan_seconds=60` |
| delivery      | `max_bytes=1048576`, `connect=lexical` (`none` and `defer` supported)                                           |
| storage       | `quota_bytes` required, minimum 4 MiB                                                                           |

Input reservations include serialized requests, known instructions/schema and 4
KiB transport headroom. They are byte budgets, not token or price guarantees.
Output fit is reserved conservatively from the target count before dispatch.
Retries consume the same per-pass call/input allowances and persistent per-view
attempt limit. Backoff is 1–60 seconds. Automatic batch bisection is not
enabled.

Body quota covers raw and derived JSON, frozen requests, assessments, cache and
exported Markdown. SQLite metadata/index/WAL pages and filesystem allocation
need additional disk space. At the collection watermark, preserve pending source
data and pause rather than delete it. There is no automatic retention.

## Commands

Data-processing commands require `--config FILE`, use `--option value`, emit
JSON on success, and return nonzero on failure. `AKASHA_DATA` must be absolute;
its default is `~/.local/share/akasha`. Separate it from ordinary personal
Cortex stores during experimentation.

`version` and `--version` print the executable version without configuration,
source access or opening a data store.

| Command                                                | Behavior                                                                  |
| ------------------------------------------------------ | ------------------------------------------------------------------------- |
| `collect`                                              | One bounded raw-source traversal/read pass                                |
| `normalize`                                            | Decode pending raw evidence and assemble contextual views                 |
| `screen`                                               | Apply rules and run bounded owned inference jobs                          |
| `rescreen`                                             | Reset completed/deferred/failed/held views for explicit reassessment      |
| `export`                                               | Materialize immutable selected-original Markdown and provenance           |
| `ingest`                                               | Freeze Cortex fragment output, mutate and reconcile receipts              |
| `run`                                                  | Visit all stages once, reporting any failures after other stages progress |
| `plan`                                                 | No-inference counts and conservative pending-job upper bound              |
| `status`                                               | Content-free queue and result counts                                      |
| `read --kind raw\|normalized --limit N --cursor TOKEN` | Policy-filtered bounded window; no acknowledgment                         |
| `read --source ID`                                     | Resolve publication ID, Cortex `md:` key or `senses://evidence/ID`        |
| `retry --publication ID`                               | Renew delivery attempt allowance without changing frozen operation        |

Read limits are 1–1000. A cursor is store-bound and freezes its current upper
sequence; its completed cursor starts the next window on the next call. Reads
never consume pending work. `retry` cannot reset definitive held conflicts or
reopen delivered operations. It preserves file, bytes, key, destination and
binary binding; run `ingest` afterwards.

Oversized raw items return a [body reference](reading.md) with bounded
continuations. `read --source` also accepts those `senses://raw/` URIs. Status
reports `delivery_exhausted` separately from pending delivery; those items
retain their frozen operation and need an explicit retry allowance. They do not
occupy the automatic delivery work slots of unrelated publications.

A running command rechecks exclusions/stage grants before inference and commit.
Changing behavior settings requires a restart. Policy tightening blocks future
use and resolution; it does not retroactively erase already exported Cortex
memory. That requires an explicit reconciliation operation.
