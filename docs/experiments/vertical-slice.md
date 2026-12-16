# Collection to Cortex: experiment

Historical smoke-test report for change `qptxxumo`, before the v1 acceptance
work. Its implementation-limit statements describe that snapshot. Current
results and product limits are in [the acceptance report](acceptance.md).

Verified locally on 2026-12-16. This implements an executable vertical slice of
the proposed design; it does not finish the production specification. All input
was synthetic. Both Senses and Cortex used temporary data roots.

## Results

| Experiment                                                                      | Observed result                                                                   |
| ------------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| Public CLI, Markdown + Claude Code + Codex fixtures                             | 7 observations, 7 assessments, 3 selections, 3 confirmed Cortex memories          |
| Run the public CLI a second time                                                | Counts unchanged; no duplicate selections or memories                             |
| Recall a distinctive identifier in Cortex                                       | A matching memory was returned                                                    |
| Resolve that memory's `source` with Senses `read --source`                      | The immutable original observation was returned                                   |
| Real Claude CLI screener on one synthetic Markdown observation                  | 1 assessment, 1 selection, 1 Cortex memory; recall and evidence resolution passed |
| Lose Cortex's first receipt after a real commit, close and reopen Senses, retry | Identical prepared batch; receipt `applied:false`; exactly 1 memory               |
| Tighten exclusions                                                              | Historical evidence, dependent tool results and pending selections are withheld   |
| Tighten policy while a screener executes                                        | Returned selection is not admitted                                                |
| Malformed model output or invented citation                                     | Assessment does not advance; a valid retry succeeds                               |
| A source root is unavailable                                                    | Another source is still collected; coverage failure is reported                   |

The real-model check uses a configured Claude CLI default model. It verifies the
process contract and retrieval path only. It does not establish recall,
precision, attribution accuracy, cost or performance on actual histories. The
deterministic fixture selects explicit `Commitment:` text and skips other
passages, independently of model behavior.

## Reproduce

From the repository root with Go, SQLite headers and Cortex available:

```sh
go build -o akasha-senses .
SENSES_TEST_CORTEX="$(command -v akasha-cortex)" go test -v ./...
python3 scripts/experiment.py
python3 scripts/experiment.py --model
go vet ./...
```

The scripts assert counts, recall, evidence resolution and unchanged reruns, and
remove their temporary stores on exit. `cortex_test.go` separately injects
response loss around the real Cortex executable. No graph internals are read by
Senses; all communication uses the public Cortex CLI.

## Implemented boundaries

The CLI has explicit roots and opt-in screening/delivery. It keeps stable
observation and selection IDs, Markdown revisions (including A, B, A and
removal), recorded calls and outputs, known session identity/parent metadata,
and source positions. User envelopes are not proof of human authorship. Codex's
mirrored event stream is ignored in favor of response items. Exclusions run
before evidence persistence and are checked on later access. Calls propagate
tool, path and content guards to their results. Unmatched results are held.
Unknown session records produce coverage gaps.

The external screener receives JSON over stdin with one target passage per
request. Output validation rejects duplicate/unknown keys, unsupported versions,
invented citations, extra output and oversized responses. Timeouts and nonzero
exits do not create assessments. Standard error is not persisted. Selection
preparation and delivery receipts survive restarts.

## Deliberate limits before production

- SQLite stores one atomic JSON state document, rather than indexed tables.
  Every command holds one exclusive lock, including readers. There is no
  migration path yet. Storage and backfill performance are unmeasured.
- Collection scans all configured files in memory. Individual files are limited
  to 16 MiB. Screening and delivery have item budgets, but collection has no
  total scan/time budget, fairness or persistent retry backoff.
- A request has one observation, no adjacent context or structural chunks.
  Oversized requests fail instead of splitting. Markdown changes retain full
  snapshots, not passage diffs. Screening failures stop that screening pass.
- Only the fixture-demonstrated native record subset is supported. Real
  versioned Claude/Codex format coverage, copied-parent reconciliation, native
  subagent relationships and rewritten-prefix reconciliation remain incomplete.
  A rewrite reports a gap and starts a new generation; unchanged events can be
  repeated. No private reasoning is reconstructed.
- Local path/tool/literal-content exclusions are an experimental filter, not a
  complete secret classifier or access-control system. An object's recorded
  denial is conservative and sticky. There is no deliberate reimport command
  after lifting exclusions, or secure erasure.
- Remote permission is a synthetic-test switch. Real content categories,
  source-specific remote grants and credential isolation are not implemented. Do
  not use the optional model wrapper for personal histories.
- There is no rescreen command, caller cursor pagination, assessments across
  model/policy versions, or independent concurrent readers. Evidence resolution
  returns the original observation, rather than a rich assessment view.
- Delivery does not request initial associations. It verifies keyed ingestion
  and text retrieval. Cortex destination replacement and receipt loss in its
  database remain outside Senses' deduplication guarantee. Definitive Cortex
  error classes are currently surfaced conservatively as uncertain delivery.

The experiment establishes that the process boundary and restart-safe keyed
handoff work with the installed Cortex CLI. It does not establish production
readiness or sufficient screening quality on real user activity.
