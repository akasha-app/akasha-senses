# Akasha Senses experiment

An experimental local CLI for collecting observations, screening them with an
external command, and submitting immutable keyed additions to Cortex.
See the [v1 specification](docs/spec.md), [CLI/configuration reference](docs/configuration.md),
[native coverage](docs/native-formats.md), and [acceptance evidence](docs/experiments/acceptance.md).
This is the reference experiment, not a production deployment.

## Build and test

Requires Go 1.26 or later, CGO, a C compiler and SQLite development headers.
There are no third-party Go modules. On macOS the Command Line Tools supply
SQLite; on Linux install the SQLite development package.

```sh
go test ./...
go build -o akasha-senses .
python3 scripts/build-cortex.py --repo /path/to/akasha-cortex --dest /tmp/senses-cortex-e6ddbfce
python3 scripts/verify.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex
```

The integration tests create private temporary data roots. `verify.py` enables
real-Cortex tests against the artifact recorded by the isolated build. Ordinary
`go test` skips them unless `SENSES_TEST_CORTEX` is set. The pinned build needs Nix
and cached dependencies. For opt-in real-model evaluation on labeled synthetic data:

```sh
python3 scripts/evaluate.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex --output evaluation/primary-final.json
python3 scripts/evaluate.py --holdout --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex --output evaluation/validation-final.json
python3 scripts/evaluate-markdown.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex
python3 scripts/measure.py
```

This needs an authenticated `claude` executable. Set `SENSES_CLAUDE` to its
path if necessary. The wrapper disables tools, MCP servers, customizations
and session persistence, and uses an empty temporary working directory.
The wrapper explicitly selects `claude-fable-5-1`. Experiments send only generated
facts and preserve summaries for review. The original failed label run and its
correction are retained in [the label ledger](evaluation/label-decisions.md).

## Configure and run

Use a fresh absolute data root for experimentation. Do not point this
prototype at an ordinary personal history or production memory store.

```json
{
  "sources": [
    {
      "id": "experiment-notes",
      "kind": "markdown",
      "root": "/absolute/path/to/synthetic-notes",
      "screen": true,
      "deliver": true
    }
  ],
  "exclude_paths": ["/absolute/path/to/synthetic-notes/private"],
  "exclude_tools": ["Read"],
  "exclude_text": ["EXPERIMENT-SECRET"],
  "screener": ["python3", "/absolute/path/to/akasha-senses/testdata/screener.py"],
  "mode": "local",
  "criteria": "Select commitments and decisions; preserve uncertainty.",
  "cortex": "/tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex",
  "connect": "lexical",
  "timeout_seconds": 30,
  "max_items": 100
}
```

Other adapter kinds are `claude` and `codex`, reading `.jsonl` files below
an explicitly selected root. Nothing auto-discovers a home directory.
`screen` and `deliver` are opt-in per source. The optional remote mode
requires explicit `remote_categories` for every source and content category,
including context. The old `allow_remote_synthetic` flag grants no permission.
The executable is trusted code; declaring it local does not sandbox it.

```sh
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses run --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses status --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses read --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses read --config config.json --source senses:SELECTION_ID
```

The independent stages are `collect`, `screen`, `rescreen` and `deliver`. `inbox` returns
eligible pending selections without acknowledging them. `run` attempts all
stages and returns nonzero when any stage fails. Readers load committed snapshots
while one writer holds the lock. Unknown flags and single-hyphen long flags
are rejected. The JSON configuration is reread before screening attempts,
after screening responses, and before each delivery attempt. A policy that
becomes unreadable blocks that work. Execution-mode/command/criteria/model changes
during a command require restarting it. `read` pages with store-bound cursors;
`read --source` returns the selection, assessment, cited passages and observations.

An accepted selection gets one stable memory ID, `senses:` key and frozen
addition before the Cortex process starts. An uncertain attempt is retried
with the same bytes and connection policy. The default initializes lexical
associations; both the keyed receipt and the final report are required. A batch
can already be applied while association work still needs a retry. Explicit
`retry --selection ID` repairs a hold without changing its frozen operation.
The same Cortex store must retain its receipt history.
Neither exclusions nor document removals retract previously delivered copies.
