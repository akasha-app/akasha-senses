#!/usr/bin/env python3
"""Record machine-readable evidence for the specification's deterministic gates."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
from artifact import verify_cortex, source_digest, source_files

parser = argparse.ArgumentParser()
parser.add_argument("--cortex", required=True)
parser.add_argument("--output", default="evaluation/contracts.json")
args = parser.parse_args()
provenance = verify_cortex(args.cortex)
source_before = source_digest()
binary_before = hashlib.sha256(Path("akasha-senses").read_bytes()).hexdigest()
env = dict(os.environ, SENSES_TEST_CORTEX=str(Path(args.cortex).resolve()), PYTHONDONTWRITEBYTECODE="1")
def check(arguments):
    result = subprocess.run(arguments, env=env, text=True, capture_output=True)
    if result.returncode:
        print(result.stdout, result.stderr)
        raise SystemExit(f"failed: {arguments[0]}")
    return result
formatted = check(["gofmt", "-l", *[str(path) for path in source_files() if path.suffix == ".go"]])
if formatted.stdout.strip():
    raise SystemExit("Go files require formatting")
result = check(["go", "test", "-json", "-race", "-count=1", "./..."])
events = [json.loads(line) for line in result.stdout.splitlines()]
failed = [e["Test"] for e in events if e["Action"] == "fail" and "Test" in e]
passed = [e["Test"] for e in events if e["Action"] == "pass" and "Test" in e]
check(["go", "vet", "./..."])
check(["python3", "-m", "unittest", "discover", "-s", "scripts", "-p", "test_*.py", "-v"])
if source_before != source_digest() or binary_before != hashlib.sha256(Path("akasha-senses").read_bytes()).hexdigest():
    raise SystemExit("Source or binary changed during verification; restart acceptance")
report = dict(race=True, formatting=True, vet=True, quality_checker_adversarial_tests=True,
              tests_passed=passed, tests_failed=failed, all_passed=not failed, source_sha256=source_before,
              senses_binary_sha256=binary_before,
              go_version=check(["go", "version"]).stdout.strip(), cortex=provenance)
Path(args.output).write_text(json.dumps(report, indent=2)+"\n")
print(json.dumps(report, indent=2))
