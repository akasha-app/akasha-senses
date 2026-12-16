#!/usr/bin/env bash
# Explicit generated-only model experiment; the quality gate is always just ci.
set -euo pipefail
cortex_binary=${1:?usage: bash scripts/accept.sh /absolute/path/to/pinned/akasha-cortex}
codex_binary=${SENSES_CODEX:-$(command -v codex)}
just evaluate "$cortex_binary" "$codex_binary"
