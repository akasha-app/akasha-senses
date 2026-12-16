#!/usr/bin/env python3
"""Record an opt-in Cortex run of the shared just ci gate."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
from artifact import verify_cortex, source_digest

parser = argparse.ArgumentParser()
parser.add_argument("--cortex", required=True)
parser.add_argument("--output", default="evaluation/revision2-contracts.json")
args = parser.parse_args()
provenance = verify_cortex(args.cortex)
env = dict(os.environ, SENSES_TEST_CORTEX=str(Path(args.cortex).resolve()), PYTHONDONTWRITEBYTECODE="1")
source_before = source_digest()
subprocess.run(["just", "build"], env=env, check=True)
binary_before = hashlib.sha256(Path("akasha-senses").read_bytes()).hexdigest()
result = subprocess.run(["just", "ci"], env=env, text=True, capture_output=True)
if result.returncode:
    print(result.stdout, result.stderr)
    raise SystemExit("just ci failed")
if source_before != source_digest() or binary_before != hashlib.sha256(Path("akasha-senses").read_bytes()).hexdigest():
    raise SystemExit("Source or binary changed during verification; restart acceptance")
report = dict(gate="just ci", race=True, formatting=True, vet=True,
              quality_checker_adversarial_tests=True,
              all_passed=True, source_sha256=source_before,
              senses_binary_sha256=binary_before,
              go_version=subprocess.run(["go", "version"], env=env, check=True, text=True, capture_output=True).stdout.strip(),
              cortex=provenance)
Path(args.output).write_text(json.dumps(report, indent=2)+"\n")
print(json.dumps(report, indent=2))
