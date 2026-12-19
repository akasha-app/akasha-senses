# Enter the flake devShell first, or use direnv.
set shell := ["bash", "-euo", "pipefail", "-c"]

default:
    @just --list

fmt:
    cargo fmt --all
    nixfmt flake.nix
    deno fmt README.md AGENTS.md CONTRIBUTING.md docs skills .github

fmt-check:
    cargo fmt --all --check
    nixfmt --check flake.nix
    deno fmt --check README.md AGENTS.md CONTRIBUTING.md docs skills .github

lint:
    cargo clippy --locked --all-targets -- -D warnings
    actionlint
    perl scripts/check-docs.pl

test:
    cargo test --locked

build:
    cargo build --release --locked

# Exercise the same stamping and archive path as a release, without publishing.
package-check:
    perl scripts/package-check.pl

package version directory:
    perl scripts/package.pl {{quote(version)}} {{quote(directory)}}

nix-check:
    nix flake check --no-build --all-systems
    nix build --no-link

# This is the sole local and CI quality gate; it never invokes a remote model.
ci: fmt-check lint test package-check nix-check

