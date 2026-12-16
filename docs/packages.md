# Go package layout

> Historical layout notes for the initial revision-2 implementation. The
> maintained contributor layout and dependency rules are in
> [AGENTS.md](../AGENTS.md).

The root executable is revision 2. All implementation packages are private.

```text
main.go                         thin executable entry point
internal/
  app/cli.go                    argument parsing and JSON command interface
  config/                       strict versioned settings and live grant checks
  collection/                   raw admission, bounded traversal, checkpoints
  adapters/
    adapter.go                  acquisition contract and registry
    claude.go                   Claude file-source acquisition traits
    codex.go                    Codex file-source acquisition traits
    markdown.go                 Markdown revisions/removals
    filesystem.go               stable bounded native-byte reads
  formats/                      native-to-common decoding, registered by format
    claude.go
    codex.go
    markdown.go
  normalization/                contextual views, role/relationship/span identity
  screening/                    rules, fair queue, packing, workers, validation
  llm/                          inference-only Codex Luna adapter
  delivery/                     immutable Markdown, fragment/mutate and recovery
  runner/                       stage composition, read cursors, evidence lookup
  model/                        shared persisted and inference contracts
  policy/                       exclusions, stage and remote-category eligibility
  pathutil/                     pure path inspection shared by both generations
  storage/                      SQLite rows/transactions, stage locks, body quota
  identity/                     hashes and opaque lease IDs
  codec/                        strict duplicate/unknown-key JSON decoding
  legacy/                       isolated revision-1 implementation and its tests
cmd/senses-prototype/main.go     explicit legacy executable
```

`main → app → runner` composes independent stage packages. Adapters obtain raw
records; they do not classify, normalize context or call Cortex. Format decoders
produce common events; normalization assembles views. Screening owns inference
scheduling and persistence; `llm` only invokes a provider. Delivery consumes
selected IDs and original evidence. Storage imports no application models.

To add a file source, implement/register `FileAdapter` in
`internal/adapters/NAME.go` and a decoder in `internal/formats/NAME.go`.
Register both explicitly; no central collector/runner source-name switch is
needed. Remote/non-file acquisition is a future extension, not an implemented
connector.

Integration and recovery tests live in `internal/runner`. The 10,000-target test
checks mechanical bulk operation. `scripts/artifact.py` hashes nested Go source
and `cmd` entry points. Historical reports retain their original source hashes.
