# Akasha Senses

Senses selects contextual activity evidence for Akasha Cortex.

It collects permitted raw activity, normalizes it with context, and owns bulk
screening through rules and optional LLM inference. Selected original passages
reach Cortex through its fragment/mutate interface. Cortex owns memory
fragmentation, storage, associations and recall.

## Develop

Tools come from the locked Nix devShell. Copy `.envrc.sample` to `.envrc` and
run `direnv allow`, or enter the environment explicitly:

```sh
nix develop
just build
just ci
```

`just ci` is the local and CI quality gate. It checks formatting, static
analysis, tests, the Nix package and release packaging without invoking a remote
model. `just fmt` formats the tree. No Go module dependencies are required;
SQLite is linked through CGO. The flake supports Linux x86_64/ARM64 and macOS
ARM64.

## Try it locally

Create a private directory for a small experiment, put a Markdown note such as
`The winter exhibition will use white paper.` under your chosen source
directory, and save this configuration with absolute paths:

```json
{
  "version": 2,
  "sources": [{
    "id": "notes",
    "kind": "markdown",
    "root": "/absolute/path/to/notes",
    "collect": true,
    "normalize": true,
    "screen": true,
    "deliver": false
  }],
  "screening": {
    "default": "drop",
    "rules": [{ "contains": "winter exhibition", "decision": "keep" }]
  },
  "storage": { "quota_bytes": 268435456 }
}
```

```sh
export AKASHA_DATA=/absolute/path/to/private-experiment
./akasha-senses plan --config /absolute/path/to/config.json
./akasha-senses run --config /absolute/path/to/config.json
./akasha-senses read --config /absolute/path/to/config.json --kind normalized --limit 20
```

This example uses local rules and leaves Cortex delivery disabled. To ingest,
configure a compatible Cortex executable and destination instance, enable
`deliver`, then export and ingest. See the full
[configuration and CLI](docs/spec/configuration.md). Use a fresh experiment
root; legacy Senses stores require explicit reconciliation.

The optional model profile is Codex CLI `gpt-6-luna` with `low` reasoning.
Remote inference requires explicit source/category grants. The model returns
decisions and evidence IDs, not replacement memories. Normal operation has no
per-item approval step.

## Verify Cortex integration

```sh
just integration /absolute/path/to/pinned/akasha-cortex
```

This uses private temporary stores and includes actual fragment/mutate, recall,
original-source lookup and lost-receipt recovery. Ordinary `just ci` skips these
external-binary tests unless `SENSES_TEST_CORTEX` is set. Cortex `v0.1.0` lacks
the required keyed protocol; the recorded experiment pins a later commit.

The 10,000-target mechanical workload validates batching and restart behavior.
[Recorded experiments](docs/experiments/README.md) distinguish that evidence
from generated-model fixtures and the incomplete real-data utility study.
Historical reports do not attest to the current source tree.

## Read more

- [Concept](docs/concept.md): purpose and principles.
- [Specification](docs/spec/README.md): user-visible promises and configuration.
- [ADRs](docs/adr/README.md): significant decisions and their reasons.
- [Contributing](CONTRIBUTING.md): development and release procedures.
- [Current limits](docs/spec/limits.md): supported scope and constraints.

## License

[MIT](LICENSE), copyright Alisue.
