# Akasha Senses

Senses selects contextual activity evidence for Akasha Cortex.

## How it is built

- Test first: red → green → refactor.
- Keep each fact in the layer that owns it.

  | Layer             | Holds                                                                        |
  | ----------------- | ---------------------------------------------------------------------------- |
  | `docs/concept.md` | Purpose, audience and principles                                             |
  | `docs/adr/`       | One significant decision and why                                             |
  | `docs/spec/`      | Promises to users and other components; complete project-owned input formats |
  | Tests             | Detailed rules, boundaries, native mappings and failure behavior             |
  | Code              | Implementation                                                               |
  | Commits           | Why a change is needed                                                       |
  | Comments          | Why an alternative is not used                                               |

  Read `docs/adr/README.md` before writing or reviewing an ADR. Read
  `docs/spec/README.md` before writing or reviewing a specification. Accepted
  ADRs are superseded by new records, never rewritten as ordinary documentation.
- Enter the flake devShell for tools. Look up upstream releases before adding or
  updating versions; do not copy versions from another repository.
- Preserve original source bytes, attribution, uncertainty and provenance.
  Adapters collect raw data. Normalization includes context assembly. Senses
  owns screening; the LLM adapter supplies inference only. Cortex owns memory
  fragmentation. Keep those package boundaries intact.
- Raw private logs, credentials and captured real-model payloads stay outside
  tracked files. Normal checks must not invoke external models.

## Quality gate

Run `nix develop --command just ci` before reporting a change as done. CI runs
the same `just ci`. It includes formatting, static checks, tests, the Nix build
and the same packaging path used by a release.

Use `just fmt` to format. `just integration /absolute/path/to/akasha-cortex`
enables real-Cortex tests through that same gate in private temporary stores.
Model experiments are explicit opt-in tasks, not quality-gate dependencies.

## Layout

| Path                | What lives there                                                                       |
| ------------------- | -------------------------------------------------------------------------------------- |
| `main.go`, `go.mod` | Thin CLI entry point and Go module                                                     |
| `internal/`         | Private application, adapters, normalization, screening, delivery and storage packages |
| `cmd/`              | Explicit additional executables; the historical prototype is isolated here             |
| `testdata/`         | Generated/native-shape fixtures; no private logs                                       |
| `scripts/`          | Check, packaging and explicit experiment tools                                         |
| `docs/`             | Concept, ADRs, specifications and clearly labeled experiment notes                     |
| `evaluation/`       | Candidate-bound historical reports; never proof that current HEAD passes               |
| `.github/`          | CI and GitHub Release workflows                                                        |
| `.claude/`          | Thin ADR/spec writing reminders; AGENTS.md remains the sole general guide              |

Source adapters belong in `internal/adapters/NAME.go`; decoders belong in
`internal/formats/NAME.go`. Register capabilities there rather than adding
source-name branches to screening or delivery. Keep the root entry point thin.
`internal/legacy` exists only to preserve revision-1 experiments.

## Language

- README, documentation and commit messages: English.
- Code comments, log messages and error messages: English.
- File names, ADR slugs and branch names: English.

## Commits

Preserve the repository's existing Scoped Commits convention:

```text
<scope>: <description>

<why this change is needed>
```

Use jj. Describe the change before editing; start a new change for a new intent.
Do not rewrite existing history or push unless the user asks. Descriptions start
in lower case, have no trailing period and stay within 72 characters. A breaking
change explains the break and carries a `BREAKING CHANGE:` trailer.

| Scope                           | Covers                                             |
| ------------------------------- | -------------------------------------------------- |
| `senses`, `screening`, `layout` | Runtime and package organization                   |
| `docs`, `design`, `adr`, `spec` | Documentation and architectural decisions          |
| `evaluation`                    | Experiment tools and recorded evidence             |
| `nix`                           | Development shell, task runner and packaging tools |
| `ci`                            | GitHub workflows                                   |
| `license`                       | Redistribution terms                               |
| `deps`                          | Dependency updates                                 |
| `release`                       | Release preparation                                |

Use multiple scopes for a change across several areas, or `treewide` for the
whole tree. Add a scope when a new area appears.
