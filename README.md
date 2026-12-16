# Akasha Senses

Senses collects raw activity through adapters, normalizes it with context, and
owns bulk screening with rules and optional LLM inference. Selected original
Markdown goes through Cortex's `fragment` and `mutate` commands.

The root executable implements revision 2. The earlier summary-based experiment
is isolated in `internal/legacy` and `cmd/senses-prototype`; its results are
historical and do not establish revision-2 selection quality.

Read the [concept](docs/concept.md), [specification](docs/spec.md),
[architecture](docs/design/architecture.md),
[configuration](docs/configuration.md), [package guide](docs/packages.md), and
[implementation/evidence ledger](docs/implementation-status.md).

## Build and test

Requires Go 1.26+, CGO, a C compiler and SQLite development headers. There are
no third-party Go modules. macOS Command Line Tools supply SQLite.

```sh
go build -o akasha-senses .
go test ./...
go test -race ./...
go vet ./...
SENSES_TEST_CORTEX=/absolute/path/to/akasha-cortex go test ./internal/runner
```

The integration tests use private temporary stores. Set `SENSES_TEST_CORTEX` to
include real `fragment`/`mutate`, search, replay and lost-receipt tests. The
10,000-target test uses a mechanical provider: it validates batching and resume,
not LLM quality. `go test -short ./...` skips that workload.

## Run

Create an explicit version-2 [configuration](docs/configuration.md) and a fresh,
private absolute `AKASHA_DATA` root. Sources and all four stage permissions are
explicit; no home-directory discovery or per-item approval is part of Senses.

```sh
export AKASHA_DATA=/absolute/path/to/private-experiment
./akasha-senses plan --config /absolute/path/to/config.json
./akasha-senses run --config /absolute/path/to/config.json
./akasha-senses status --config /absolute/path/to/config.json
./akasha-senses read --config /absolute/path/to/config.json --kind normalized --limit 20
```

`run` performs one bounded pass. Repeat it to drain a backlog. Collection,
normalization, screening, export and ingestion also run independently.
Model-free rules run locally. The optional Codex inference profile explicitly
uses `gpt-6-luna` with `low` reasoning, and requires remote category grants. The
LLM returns IDs and decisions, never a replacement summary.

## Reproducing the earlier experiment

```sh
go build -o /tmp/senses-prototype ./cmd/senses-prototype
```

Use the [prototype configuration](docs/experiments/prototype-configuration.md)
and an independent data root. Old evaluation scripts and
[acceptance reports](docs/experiments/acceptance.md) describe revision 1. Never
migrate old summaries into the new raw-evidence tables implicitly.
