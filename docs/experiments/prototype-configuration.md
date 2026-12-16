> Historical revision-1 CLI/configuration. This describes the existing binary,
> not the revision-2 target design.

# Configuration and CLI reference

The CLI reads one UTF-8 JSON object, rejects duplicate/unknown keys and uses no
configuration from observed text. Paths are absolute. No credentials belong in
this file. The configured executable is trusted code, not a sandbox.

| Field                    | Type/default           | Contract                                                                         |
| ------------------------ | ---------------------- | -------------------------------------------------------------------------------- |
| `sources`                | Nonempty source array  | Independent collection streams                                                   |
| `exclude_paths`          | String array, empty    | Descendants are denied; filesystem aliases are resolved                          |
| `exclude_tools`          | String array, empty    | Exact tool names; matching results inherit the denial                            |
| `exclude_text`           | String array, empty    | Case-sensitive literal denial in content and call guards                         |
| `screener`               | Argument vector, unset | Executable first; direct process, stdin JSON, stdout JSON                        |
| `mode`                   | `local`                | `local` or `remote`; no remote fallback                                          |
| `model_identity`         | String, empty          | Declared model identity recorded in assessments; evaluation pins the exact model |
| `criteria`               | String, empty          | Policy supplied to the classifier, versioned by digest                           |
| `cortex`                 | `akasha-cortex`        | Trusted executable; same `AKASHA_DATA`                                           |
| `connect`                | `lexical`              | `lexical`, `none` or `defer`; frozen before first attempt                        |
| `timeout_seconds`        | 30                     | Positive process deadline; timed-out process group is stopped                    |
| `max_items`              | 100                    | Separate screening invocation and delivery-attempt budgets per pass              |
| `max_input_bytes`        | 32768                  | Encoded screening request including context and metadata                         |
| `max_run_input_bytes`    | 4194304                | Total request bytes, including failed model invocations                          |
| `collect_files`          | 1000                   | File reads per collection pass; subsequent passes rotate                         |
| `collect_bytes`          | 67108864               | Input-byte scan budget; each local file is at most 16 MiB                        |
| `max_attempts`           | 3                      | Automatic attempts per unit/selection; capped exponential delay up to 60 seconds |
| `allow_remote_synthetic` | Deprecated boolean     | Accepted for the original smoke-test config; grants no permission                |

Zero numeric budget fields select the defaults; negative values fail. A positive
budget smaller than a required item leaves it unprocessed. Collection enumerates
directory metadata before bounded content reads; the budget does not bound
enumeration memory or wall-clock time. That production scaling limit is
explicit.

Each source has `id`, `kind`, `root`, `screen`, `deliver`, and optionally
`remote_categories`. IDs exclude blank values, colon, slash, backslash and
space. Kinds are `markdown`, `claude`, `codex`. The canonical kind/root scope
cannot be rebound to an existing ID. Directory overlap for the same kind is
rejected. Screening/delivery booleans default false. A remote source grant lists
every supplied category: `message`, `tool_call`, `tool_result`, `document` or
`summary`. Heading and removed-document context use the `document` grant.
Context from a different category requires that grant too. Source grants cannot
override denials.

`collect` needs no model or delivery permission. `screen` freezes units and
assesses unfinished work. `rescreen` explicitly compares completed units using
current configuration, subject to the delivery-attempt rule. `deliver` sends
eligible selections. `retry --selection ID` clears an explicit repair hold
without changing its payload. `run` visits collection, screening and delivery
independently, and returns nonzero if any visited stage fails.

All commands require `--config FILE`. `read` alone accepts `--limit N` (1–1000),
`--cursor OPAQUE` or `--source senses:ID`. Source resolution cannot be combined
with pagination. `read` returns `{observations,next,complete}`; source
resolution returns `{selection,assessment,passages,observations}`. The full
assessment's input dependencies must remain readable. A cursor's completed
window starts the next snapshot on its next use. Cursors are store-bound and
authenticated.

`inbox` returns eligible pending selections and acknowledges nothing. `status`
returns global observation/assessment/delivery counts, coverage gaps,
intentional omissions and source-level ununitized observations, unfinished
units, failures, retry waits, exhausted attempts, policy holds and pending/held
deliveries. Sources with deferred content reads expose `collection_limited: 1`,
including byte-budget stops, so a budget stop is not mistaken for empty source
coverage. An observation count is not a promise of complete source coverage.

Nonempty success stdout is JSON. Errors are sanitized JSON on stderr with a
nonzero exit. No database transaction is held across child processes. One writer
holds the local lock; readers load a committed SQLite snapshot independently.
Initialization alone may create the private empty store and cursor identity.

The experiment uses one atomic state document in SQLite WAL mode. Indexed
tables, long-term schema migration and production packaging are separate
implementation work. Storage schema 2 rejects the original smoke-test schema. A
custom reader registers a source kind in code, binds a stable non-file `scope`,
and uses the same page admission, screening and delivery contracts; it cannot
choose a Cortex operation.
