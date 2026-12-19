# Contributing

Read [AGENTS.md](AGENTS.md) for module boundaries, document layers and the
existing commit convention. The project uses jj; describe an intent before
editing and keep unrelated changes separate.

## Development

Enter `nix develop`, or copy `.envrc.sample` to `.envrc` and allow direnv. The
repository ignores the local `.envrc`. The flake locks tool versions and
provides Rust, just, formatting, workflow lint and packaging tools.

```sh
just fmt
just ci
```

`just ci` is the only quality gate. CI loads the same devShell and runs that
recipe on every supported release platform. It never reads personal sources or
calls a model. Tests use generated fixtures in temporary directories.

The tests of `watch` need the system to announce edits. A sandbox that withholds
those announcements makes them fail after a while.

A new session format belongs in `src/sessions.rs`; a new kind of source belongs
in `src/feed` and reports the same change shapes. A remote service becomes an
adapter of its own. Meaningful behavior changes begin with a failing test. Do
not move native mapping tables or algorithms into the specification.

## Documentation

[Concept](docs/concept.md) describes purpose. [ADRs](docs/adr/README.md) record
one durable decision and why. [Spec](docs/spec/README.md) describes what users
and integrations can rely on, including the configuration format they write.
Tests express the detailed what; code expresses how. The bundled agent skill
lives in `skills/`.

## Release

The project uses semver tags `vX.Y.Z`. A tag is the only release-version record;
`Cargo.toml` holds a placeholder and the packaging path injects the release
version. `VERSION` uses export-subst so a GitHub tag archive also gives the Nix
package its version through nix-github-release.

Preview the exact archive path without publishing:

```sh
just package 0.0.0-preview /tmp/senses-package
```

`just ci` exercises that same script with a CI placeholder, checks linkage and
checksums, extracts the archive and runs its binary. Linux assets are statically
linked; macOS assets use system libraries rather than Nix store libraries. The
Nix package is a separate normal Nix closure. Both release compilers come from
the flake. macOS also requires the installed Apple Command Line Tools SDK, so
that the binary links the system libraries.

When a release is ready, an authorized maintainer publishes a GitHub Release
with manually written notes. That event checks and builds each platform and
uploads its archive/checksum with `gh release upload --clobber`. A rerun
replaces assets for the same release. CI does not create tags, publish releases,
invent release notes, or use a long-lived publishing token. Merely changing the
repository does not publish anything.
