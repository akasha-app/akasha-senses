#!/usr/bin/env bash
set -euo pipefail
export PYTHONDONTWRITEBYTECODE=1
cortex_binary=${1:?usage: bash scripts/accept.sh /absolute/path/to/pinned/akasha-cortex}
candidate_source_before=$(python3 -c 'from scripts.artifact import source_digest; print(source_digest())')
go build -o akasha-senses .
candidate_source_after=$(python3 -c 'from scripts.artifact import source_digest; print(source_digest())')
if [[ "$candidate_source_before" != "$candidate_source_after" ]]; then
  echo 'Source changed during build; restart acceptance' >&2
  exit 1
fi
python3 scripts/verify.py --cortex "$cortex_binary"
python3 scripts/evaluate.py --cortex "$cortex_binary" --output evaluation/primary-final.json
python3 scripts/evaluate.py --holdout --cortex "$cortex_binary" --output evaluation/validation-final.json
python3 scripts/evaluate-markdown.py --cortex "$cortex_binary"
python3 scripts/measure.py
candidate_source_after=$(python3 -c 'from scripts.artifact import source_digest; print(source_digest())')
if [[ "$candidate_source_before" != "$candidate_source_after" ]]; then
  echo 'Source changed during acceptance; restart acceptance' >&2
  exit 1
fi
