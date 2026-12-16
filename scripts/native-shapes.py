#!/usr/bin/env python3
"""Inspect local record envelopes without exporting transcript text or identities."""
from collections import Counter
import json
from pathlib import Path
import subprocess

home = Path.home()
report = {"content_exported": False, "selection": "three most recently modified JSONL files per client", "clients": {}}
for kind, root in [("claude", home / ".claude/projects"), ("codex", home / ".codex/sessions")]:
    files = sorted(root.rglob("*.jsonl"), key=lambda p: p.stat().st_mtime, reverse=True)[:3]
    records, blocks, keys, errors = Counter(), Counter(), Counter(), 0
    for file in files:
        for line in file.read_text(errors="replace").splitlines():
            try:
                value = json.loads(line)
                record_type = value.get("type", "missing")
                if not isinstance(record_type, str):
                    record_type = "invalid"
                records[record_type] += 1
                for key in ["cwd", "uuid", "parentUuid", "sessionId", "isSidechain", "timestamp"]:
                    if key in value:
                        keys[key] += 1
                message = value.get("message", {}) if kind == "claude" else value.get("payload", {})
                if isinstance(message, dict):
                    if kind == "codex":
                        blocks[message.get("type", "metadata")] += 1
                    else:
                        content = message.get("content", [])
                        if isinstance(content, list):
                            for block in content:
                                if isinstance(block, dict):
                                    blocks[block.get("type", "missing")] += 1
            except (ValueError, TypeError):
                errors += 1
    report["clients"][kind] = dict(files=len(files), records=dict(records), blocks=dict(blocks), metadata_presence=dict(keys), malformed=errors)
for command in ["claude", "codex"]:
    result = subprocess.run([command, "--version"], capture_output=True, text=True)
    report["clients"][command]["version"] = result.stdout.strip()
Path("evaluation").mkdir(exist_ok=True)
Path("evaluation/native-shapes.json").write_text(json.dumps(report, indent=2) + "\n")
print(json.dumps(report, indent=2))
