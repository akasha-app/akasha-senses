# Akasha Senses

Senses collects raw activity through adapters, normalizes it with context, and
owns bulk screening with rules and optional LLM inference. Selected Markdown
goes through Cortex's `fragment` and `mutate` commands.

**Revision 2 is a target design, not implemented.** The Go code and commands
below are the earlier experiment: external summary selection and direct keyed
adds. Its successful tests do not validate the new architecture.

Start with the [concept](docs/concept.md), [target specification](docs/spec.md),
[architecture](docs/design/architecture.md),
[normalization](docs/design/normalization.md),
[owned screening](docs/design/screening.md), and
[Cortex handoff](docs/design/processing.md). See
[target configuration](docs/configuration.md),
[implementation gaps](docs/implementation-status.md), and the
[new acceptance plan](docs/experiments/redesign-acceptance.md).

## Historical prototype

The Go code is organized under `internal/`, with source adapters in separate
files and a thin root executable. See the [package guide](docs/packages.md).

The [prototype configuration](docs/experiments/prototype-configuration.md),
[native coverage](docs/native-formats.md), and
[acceptance evidence](docs/experiments/acceptance.md) describe revision 1 only.
The following build and run examples remain available for reproducing that
experiment, not for using the revision-2 configuration.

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
`go test` skips them unless `SENSES_TEST_CORTEX` is set. The pinned build needs
Nix and cached dependencies. For opt-in real-model evaluation on labeled
synthetic data:

```sh
python3 scripts/evaluate.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex --output evaluation/primary-final.json
python3 scripts/evaluate.py --holdout --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex --output evaluation/validation-final.json
python3 scripts/evaluate-markdown.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex
python3 scripts/measure.py
```

This needs an authenticated `codex` executable. Set `SENSES_CODEX` to its path
if necessary. The wrapper uses an empty temporary working directory, ephemeral
sessions, ignored user configuration/rules, zero project instruction bytes,
disabled tool features and no approval prompts. Tool-use events are rejected. It
explicitly selects `gpt-6-luna` with `low` reasoning. Override these with
`SENSES_MODEL` and `SENSES_REASONING_EFFORT` when deliberately comparing models.
The executable remains trusted code; the read-only sandbox is an additional
restriction, not a guarantee against every form of external disclosure.
Experiments send only generated facts and preserve summaries for review. The
original failed label run and its correction are retained in
[the label ledger](evaluation/label-decisions.md). The prior Claude results are
retained in `evaluation/claude-baseline/` and the parent jj change. The active
acceptance reports are generated with Codex Luna. The CLI settings are
documented in the
[official configuration sample](https://learn.chatgpt.com/docs/config-file/config-sample).

## Configure and run

Use a fresh absolute data root for experimentation. Do not point this prototype
at an ordinary personal history or production memory store.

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
  "screener": [
    "python3",
    "/absolute/path/to/akasha-senses/testdata/screener.py"
  ],
  "mode": "local",
  "criteria": "Select commitments and decisions; preserve uncertainty.",
  "cortex": "/tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex",
  "connect": "lexical",
  "timeout_seconds": 30,
  "max_items": 100
}
```

Other adapter kinds are `claude` and `codex`, reading `.jsonl` files below an
explicitly selected root. Nothing auto-discovers a home directory. `screen` and
`deliver` are opt-in per source. The optional remote mode requires explicit
`remote_categories` for every source and content category, including context.
The old `allow_remote_synthetic` flag grants no permission. The executable is
trusted code; declaring it local does not sandbox it.

For the reference Luna screener, set `screener` to
`["python3", "/absolute/path/to/akasha-senses/scripts/codex-screener.py"]`,
`mode` to `remote`, and `model_identity` to
`Codex CLI gpt-6-luna reasoning=low`. Grant `remote_categories: ["document"]` on
a synthetic Markdown source (and the corresponding message/tool categories on
conversation sources). No global Codex model setting is changed.

```sh
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses run --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses status --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses read --config config.json
AKASHA_DATA=/absolute/private/experiment-data ./akasha-senses read --config config.json --source senses:SELECTION_ID
```

The independent stages are `collect`, `screen`, `rescreen` and `deliver`.
`inbox` returns eligible pending selections without acknowledging them. `run`
attempts all stages and returns nonzero when any stage fails. Readers load
committed snapshots while one writer holds the lock. Unknown flags and
single-hyphen long flags are rejected. The JSON configuration is reread before
screening attempts, after screening responses, and before each delivery attempt.
A policy that becomes unreadable blocks that work.
Execution-mode/command/criteria/model changes during a command require
restarting it. `read` pages with store-bound cursors; `read --source` returns
the selection, assessment, cited passages and observations.

An accepted selection gets one stable memory ID, `senses:` key and frozen
addition before the Cortex process starts. An uncertain attempt is retried with
the same bytes and connection policy. The default initializes lexical
associations; both the keyed receipt and the final report are required. A batch
can already be applied while association work still needs a retry. Explicit
`retry --selection ID` repairs a hold without changing its frozen operation. The
same Cortex store must retain its receipt history. Neither exclusions nor
document removals retract previously delivered copies.
