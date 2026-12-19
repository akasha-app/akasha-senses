# Akasha Senses

Senses tells an agent what changed in the person's sources, so the agent can
update Akasha Cortex.

## How it is built

- Test first: red → green → refactor.
- Keep each fact in the layer that owns it.

  | Layer             | Holds                                                                   |
  | ----------------- | ----------------------------------------------------------------------- |
  | `docs/concept.md` | Purpose, audience and principles                                        |
  | `docs/adr/`       | One significant decision and why                                        |
  | `docs/spec/`      | Promises to agents and other components; complete project-owned formats |
  | Tests             | Detailed rules, boundaries, native mappings and failure behavior        |
  | Code              | Implementation                                                          |
  | Commits           | Why a change is needed                                                  |
  | Comments          | Why an alternative is not used                                          |

  Read `docs/adr/README.md` before writing or reviewing an ADR. Read
  `docs/spec/README.md` before writing or reviewing a specification. Accepted
  ADRs are superseded by new records, never rewritten as ordinary documentation.
  Follow the writing style of Akasha Cortex's documentation: short paragraphs,
  the fictional print studio as the running example, JSON examples for every
  exchange.
- Enter the flake devShell for tools. Look up upstream releases before adding or
  updating versions; do not copy versions from another repository.
- Senses returns changes to the calling agent. It never writes to Cortex, never
  calls a model. Every source is fetched by an adapter inside Senses.
- Keep the source's words. Do not summarize, translate or judge relevance.
- Apply exclusions before a change is stored or returned.
- Personal logs, notes and credentials stay outside tracked files. Tests use
  generated fixtures.

## Quality gate

Run `nix develop --command just ci` before reporting a change as done. CI runs
the same `just ci`. It includes formatting, static checks, tests, the Nix build
and the same packaging path used by a release. Use `just fmt` to format.

## Layout

| Path                          | What lives there                                                  |
| ----------------------------- | ----------------------------------------------------------------- |
| `src/main.rs`, `src/cli.rs`   | Entry point and commands                                          |
| `src/flags.rs`                | Option parsing                                                    |
| `src/error.rs`                | Error codes and how they are written                              |
| `src/data_root.rs`            | Where data is kept and private directories                        |
| `src/config.rs`               | The configuration format                                          |
| `src/feed/`                   | Change detection per source kind, recording, reading and acks     |
| `src/watch/`                  | Staying up: file notices, when to read a source and signals       |
| `src/sessions.rs`             | Native Claude Code and Codex log decoding                         |
| `src/textdiff.rs`             | Line diffs for notes                                              |
| `src/store.rs`                | SQLite access and the store schema                                |
| `src/json.rs`, `src/paths.rs` | JSON and path handling that existing stores depend on             |
| `src/skills.rs`               | Skill installation                                                |
| `tests/`                      | Behavior of the feed and of the binary, with generated fixtures   |
| `skills/`                     | The bundled agent skill installed by `install skills`             |
| `scripts/`                    | Documentation checks and release packaging                        |
| `docs/`                       | Concept, ADRs and the specification                               |
| `.github/`                    | CI and GitHub Release workflows                                   |
| `.claude/`                    | Thin ADR/spec writing reminders; AGENTS.md remains the sole guide |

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

| Scope                      | Covers                                             |
| -------------------------- | -------------------------------------------------- |
| `senses`, `feed`, `layout` | Runtime and package organization                   |
| `docs`, `adr`, `spec`      | Documentation and architectural decisions          |
| `skills`                   | The bundled agent skill                            |
| `nix`                      | Development shell, task runner and packaging tools |
| `ci`                       | GitHub workflows                                   |
| `license`                  | Redistribution terms                               |
| `deps`                     | Dependency updates                                 |
| `release`                  | Release preparation                                |

Use multiple scopes for a change across several areas, or `treewide` for the
whole tree. Add a scope when a new area appears.
