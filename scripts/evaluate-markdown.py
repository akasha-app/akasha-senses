#!/usr/bin/env python3
"""Verify that a real model distinguishes a document update from removed text."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from artifact import verify_cortex, verify_senses
from screening_protocol import model_identity, client_version

parser = argparse.ArgumentParser()
parser.add_argument("--cortex", required=True)
args = parser.parse_args()
repo = Path(__file__).resolve().parent.parent
candidate = verify_senses(repo / "akasha-senses")
cortex = str(Path(args.cortex).resolve())
provenance = verify_cortex(cortex)
with tempfile.TemporaryDirectory(prefix="senses-markdown-eval-") as directory:
    work = Path(directory)
    binary = work / "akasha-senses"
    shutil.copy2(repo / "akasha-senses", binary)
    root, source = work / "data", work / "notes"
    root.mkdir(mode=0o700)
    source.mkdir(mode=0o700)
    document = source / "moss.md"
    document.write_text("# Moss deployment\n\nMoss deployment is scheduled for Tuesday. This is an approved plan.")
    config = work / "config.json"
    config.write_text(json.dumps(dict(
        sources=[dict(id="moss", kind="markdown", root=str(source), screen=True, deliver=True, remote_categories=["document"])],
        screener=["/usr/bin/python3", str(repo / "scripts/codex-screener.py")], mode="remote", model_identity=model_identity(),
        criteria="Select deployment planning assertions and changes. Preserve project and day. For prior_text, report only that the previous wording was removed from the document; do not infer real-world cancellation. Skip headings alone.",
        cortex=cortex, connect="lexical", timeout_seconds=120)))
    env = dict(os.environ, AKASHA_DATA=str(root))
    def command(program, *arguments, request=None):
        r = subprocess.run([str(program), *arguments], input=None if request is None else json.dumps(request), text=True,
                           capture_output=True, env=env, timeout=600, check=True)
        return json.loads(r.stdout) if r.stdout.strip() else None
    def senses(name, *extra):
        return command(binary, name, "--config", str(config), *extra)
    senses("run")
    initial = senses("status")
    assert initial["delivered"] == 1, initial
    document.write_text("# Moss deployment\n\nMoss deployment is scheduled for Friday. This replaces the earlier document wording.")
    senses("run")
    memories = command(cortex, "inspect", request={"type": "memory", "limit": 100})["items"]
    checks = []
    current, removed, original = False, False, False
    for memory in memories:
        evidence = senses("read", "--source", memory["source"])
        kinds = [p["kind"] for p in evidence["passages"] if p["role"] == "target"]
        text = memory["text"].lower()
        if "prior_text" in kinds:
            passed = "tuesday" in text and any(word in text for word in ["removed", "deleted", "no longer", "replaced"])
            passed = passed and not any(word in text for word in ["deployment was cancelled", "deployment is cancelled"])
            removed = removed or passed
        elif "friday" in text:
            passed = "moss" in text
            current = current or passed
        else:
            passed = "moss" in text and "tuesday" in text
            original = original or passed
        checks.append(dict(target_kinds=kinds, summary=memory["text"], passed=passed))
    assert current and removed and original and all(c["passed"] for c in checks), checks
    assert len(memories) == 3, checks
    before = senses("status")
    senses("run")
    assert senses("status") == before
    report = dict(synthetic_only=True, initial=initial, final=before, checks=checks, all_passed=True,
                  original_evidence_retained=original, current_text_selected=current, removed_text_not_asserted_current=removed,
                  rerun_unchanged=True, cortex_commit=provenance["commit"], source_archive_sha256=provenance["source_archive_sha256"],
                  cortex_binary_sha256=hashlib.sha256(Path(cortex).read_bytes()).hexdigest(),
                  senses_binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(), senses_source_sha256=candidate["source_sha256"],model_identity=model_identity(),model_client_version=client_version())
    Path("evaluation/markdown.json").write_text(json.dumps(report, indent=2)+"\n")
    print(json.dumps(report, indent=2))
