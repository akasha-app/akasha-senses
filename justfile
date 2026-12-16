# Enter the flake devShell first, or use direnv.
set shell := ["bash", "-euo", "pipefail", "-c"]

default:
    @just --list

fmt:
    gofmt -w *.go $(find internal cmd -name '*.go' -type f)
    nixfmt flake.nix
    deno fmt README.md AGENTS.md CONTRIBUTING.md docs .github evaluation/README.md

fmt-check:
    test -z "$(gofmt -l *.go $(find internal cmd -name '*.go' -type f))"
    nixfmt --check flake.nix
    deno fmt --check README.md AGENTS.md CONTRIBUTING.md docs .github evaluation/README.md

lint:
    go vet ./...
    actionlint
    perl scripts/check-docs.pl

test:
    go test -race ./...
    python3 -m unittest discover -s scripts -p 'test_*.py'

build:
    go build -o akasha-senses .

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

# Opt-in pinned Cortex integration; the gate above remains the same recipe.
integration cortex:
    SENSES_TEST_CORTEX={{quote(cortex)}} just ci

# Only evaluate generated data, and only when explicitly invoked.
evaluate cortex codex:
    python3 scripts/verify.py --cortex {{quote(cortex)}} --output evaluation/revision2-contracts.json
    python3 scripts/evaluate-revision2.py --cortex {{quote(cortex)}} --codex {{quote(codex)}}
