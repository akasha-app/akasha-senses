#!/usr/bin/env python3
"""Record bounded local collection/replay costs for a declared synthetic corpus."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

binary = str(Path("akasha-senses").resolve())
with tempfile.TemporaryDirectory(prefix="senses-scale-") as directory:
    work = Path(directory)
    root, source = work / "data", work / "source"
    root.mkdir(mode=0o700)
    source.mkdir(mode=0o700)
    count, input_bytes = 1000, 0
    for i in range(count):
        text = f"# Synthetic note {i}\n\n" + "A generated historical observation about a synthetic project.\n" * 64
        input_bytes += len(text.encode())
        (source / f"note-{i:04d}.md").write_text(text)
    config = work / "config.json"
    config.write_text(json.dumps(dict(sources=[dict(id="scale", kind="markdown", root=str(source))], collect_files=200)))
    env = dict(os.environ, AKASHA_DATA=str(root))
    def command(name):
        result = subprocess.run([binary, name, "--config", str(config)], capture_output=True, text=True, env=env, check=True)
        return json.loads(result.stdout) if result.stdout.strip() else None
    started = time.monotonic()
    passes = 0
    while True:
        command("collect")
        passes += 1
        status = command("status")
        if status["observations"] == count: break
        assert passes < 10, status
    initial = time.monotonic()-started
    before = status["observations"]
    started = time.monotonic()
    command("collect")
    replay = time.monotonic()-started
    assert command("status")["observations"] == before
    report = dict(files=count, input_bytes=input_bytes, per_pass_file_budget=200, initial_passes=passes,
                  initial_collection_seconds=round(initial, 3), one_replay_pass_seconds=round(replay, 3),
                  store_bytes=sum(p.stat().st_size for p in (root / "senses").iterdir() if p.is_file()),
                  duplicate_observations=0, synthetic_only=True, storage="single atomic JSON state in SQLite",
                  limitation="One local run; measures collection only. Does not establish production throughput or model costs.")
    Path("evaluation/scale.json").write_text(json.dumps(report, indent=2)+"\n")
    print(json.dumps(report, indent=2))
