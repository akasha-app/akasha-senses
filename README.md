# Akasha Senses experiment

An experimental local CLI for collecting observations, screening them with an
external command, and submitting immutable keyed additions to Cortex.
See [the goals](docs/concept.md), [the design](docs/design/collection.md), and
[the experiment results and limitations](docs/experiments/vertical-slice.md).

## Build and test

Requires Go 1.26 or later, CGO, a C compiler and SQLite development headers.
There are no third-party Go modules. On macOS the Command Line Tools supply
SQLite; on Linux install the SQLite development package.

```sh
go test ./...
go build -o akasha-senses .
SENSES_TEST_CORTEX="$(command -v akasha-cortex)" go test -v ./...
python3 scripts/experiment.py
```

The integration tests and experiment create private temporary data roots.
They never use the default Cortex store. The default experiment uses a
deterministic protocol fixture, not a language model. To exercise a real
external model on one synthetic Markdown observation:

```sh
python3 scripts/experiment.py --model
```

This needs an authenticated `claude` executable. Set `SENSES_CLAUDE` to its
path if necessary. The wrapper disables tools, MCP servers, customizations
and session persistence, and uses an empty temporary working directory.
The experiment sends only its generated synthetic observation. This is a
connectivity test, not a measurement of screening quality.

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
  "cortex": "akasha-cortex",
  "timeout_seconds": 30,
  "max_items": 100
}
```

Other adapter kinds are `claude` and `codex`, reading `.jsonl` files below
an explicitly selected root. Nothing auto-discovers a home directory.
`screen` and `deliver` are opt-in per source. The optional remote mode
requires `allow_remote_synthetic: true`; that flag is exclusively for
synthetic experiments, not a production data-category permission system.
The executable is trusted code; declaring it local does not sandbox it.

```sh
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses run --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses status --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses read --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses read --config config.json --source senses:SELECTION_ID
```

The independent stages are `collect`, `screen` and `deliver`. `inbox` returns
eligible pending selections without acknowledging them. `run` attempts all
stages and returns nonzero when any stage fails. Read commands also acquire
the experiment's exclusive lock. Unknown flags and single-hyphen long flags
are rejected. The JSON configuration is reread before screening attempts,
after screening responses, and before each delivery attempt. A policy that
becomes unreadable blocks that work.

An accepted selection gets one stable memory ID, `senses:` key and frozen
addition before the Cortex process starts. An uncertain attempt is retried
with the same bytes. A valid receipt closes the selection even when
`applied` is false. The same Cortex store must retain its receipt history.
Neither exclusions nor document removals retract previously delivered copies.
