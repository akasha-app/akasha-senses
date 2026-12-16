# Go package layout

The implemented layout below organizes the existing experimental runtime. It
does not claim implementation of the revision-2 pipeline.

```text
main.go                         executable entry point only
internal/
  app/                          CLI commands and prototype orchestration
  collection/collector.go       source scans, budgets, progress and admission
  adapters/
    registry.go                 explicit file-adapter registration and traits
    reader.go                   non-file reader/page contract
    context.go                  prototype admission callbacks
    claude.go                   Claude-native envelopes and metadata
    codex.go                    Codex-native envelopes and metadata
    markdown.go                 Markdown revisions and observed removals
    session.go                  shared session continuity and event handling
    filesystem.go               stable, bounded local-file reads
  model/types.go                shared persisted data types
  policy/paths.go               shared path inspection
  storage/sqlite.go             SQLite persistence, independent of app types
```

Dependencies point inward: `main` imports `app`; `app` uses `collection`,
`adapters`, `model`, `policy` and `storage`; `collection` uses adapter contracts
and models; adapters use models/policy, never app/collection. SQLite accepts
serializable state without importing the application. There is no import cycle.

App-local type aliases keep the existing prototype API/tests readable without
duplicating shared type definitions. Integration tests stay in `internal/app`
and use the repository's shared `testdata` fixtures. Run `go test ./...` from
the repository root. `go build -o akasha-senses .` remains supported.

## Adding a source to the current runtime

For a file source, add `internal/adapters/NAME.go` implementing `FileAdapter`,
plus its tests, then add one entry in `registry.go`. Expose the filename
extension and generic `Traits`, such as document context or required session
location. Core collection, configuration validation and eligibility must query
the registry rather than gain another source-name branch. A session format can
reuse the common continuity layer while keeping its envelope decoding in its own
file.

For a non-file source, implement the `Reader` page contract and register a
factory through the application's composition wiring. No dynamically discovered
Go plugin or hidden init-time registration is introduced.

The adapter `Context` is deliberately a compatibility bridge for the old
runtime: it exposes observation state and admission callbacks. Revision 2
replaces that bridge with acquisition of raw records and separate normalization.
Do not extend it into screening, LLM execution or Cortex delivery.

The target additionally separates normalization, screening, LLM providers,
delivery, evidence and runner packages as described in the
[architecture](design/architecture.md).

## Verification artifacts

`scripts/artifact.py` includes nested `internal/` and future `cmd/` Go files in
source digests. `scripts/verify.py` checks their formatting and can write a
separate report via `--output`, preserving historical acceptance reports.
`evaluation/layout-contracts.json` records race/static/unit checks for this
structural change, not revision-2 functional acceptance. The deterministic
Cortex smoke test checks the existing direct-add path without model inference.
