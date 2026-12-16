#!/usr/bin/env python3
"""Exercise the public CLI with synthetic evidence and a real Cortex store."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
from screening_protocol import model_identity

parser = argparse.ArgumentParser()
parser.add_argument("--binary", default="./akasha-senses")
parser.add_argument("--cortex", default="akasha-cortex")
parser.add_argument("--model", action="store_true", help="Use Codex Luna on one synthetic Markdown observation")
args = parser.parse_args()
repo = Path(__file__).resolve().parent.parent
binary = str(Path(args.binary).resolve())
cortex = shutil.which(args.cortex)
if not cortex:
    raise SystemExit("Cortex executable not found")

with tempfile.TemporaryDirectory(prefix="senses-experiment-") as directory:
    work = Path(directory)
    root = work / "data"
    root.mkdir(mode=0o700)
    env = dict(os.environ, AKASHA_DATA=str(root))
    sources = []
    for kind in (["markdown"] if args.model else ["markdown", "claude", "codex"]):
        path = work / kind
        path.mkdir(mode=0o700)
        sources.append(dict(id=kind, kind=kind, root=str(path), screen=True, deliver=True,
                            remote_categories=["document"] if args.model else []))
        if kind == "markdown":
            (path / "plan.md").write_text("Commitment: ORCHID-729 launches on Thursday. The owner confirmed this decision.")
        else:
            content = (repo / "testdata" / f"{kind}.jsonl").read_text()
            (path / "session.jsonl").write_text(content.replace("/synthetic/project", str(path)))
    config = work / "config.json"
    screener = "scripts/codex-screener.py" if args.model else "testdata/screener.py"
    config.write_text(json.dumps(dict(
        sources=sources,
        screener=["/usr/bin/python3", str(repo / screener)],
        mode="remote" if args.model else "local",
        allow_remote_synthetic=args.model,
        model_identity=model_identity() if args.model else "deterministic protocol fixture",
        criteria="Select explicit commitments and decisions. Preserve the distinctive project identifier and source attribution.",
        cortex=cortex,
        timeout_seconds=120,
    )))

    def run(program, *arguments, request=None):
        result = subprocess.run([program, *arguments], input=None if request is None else json.dumps(request),
                                text=True, capture_output=True, env=env, timeout=180)
        if result.returncode:
            raise RuntimeError(f"{Path(program).name} {arguments[0]} failed: {result.stderr.strip()}")
        return json.loads(result.stdout) if result.stdout.strip() else None

    def senses(command, *extra):
        return run(binary, command, "--config", str(config), *extra)

    senses("run")
    first = senses("status")
    expected = 1 if args.model else 3
    assert first["delivered"] == expected, first
    assert first["observations"] == (1 if args.model else 7), first
    count = run(cortex, "inspect", request={"aggregate": "count", "type": "memory"})
    assert count["count"] == expected, count
    recall = run(cortex, "recall", request={"cue": "ORCHID-729"})
    assert recall["items"], recall
    evidence = senses("read", "--source", recall["items"][0]["source"])
    assert len(evidence["observations"]) == 1 and "ORCHID-729" in evidence["observations"][0]["text"], evidence
    senses("run")
    second = senses("status")
    assert first == second, (first, second)
    assert run(cortex, "inspect", request={"aggregate": "count", "type": "memory"})["count"] == expected
    print(json.dumps(dict(
        screener=model_identity() if args.model else "deterministic protocol fixture",
        status=second, cortex_memories=count["count"],
        recall_and_source_resolution=True, rerun_unchanged=True,
        synthetic_only=True, temporary_store_removed_on_exit=True,
    ), indent=2))
