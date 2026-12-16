#!/usr/bin/env python3
"""Codex Luna implementation of the external screening protocol."""
import json
import copy
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import re
from screening_protocol import DEFAULT_MODEL, DEFAULT_EFFORT, SCHEMA, SYSTEM_PROMPT


def main():
    request = sys.stdin.buffer.read()
    evidence=json.dumps(json.loads(request)["passages"],ensure_ascii=False)
    east_asian=re.compile(r"[\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af]")
    restrict_script=east_asian.search(evidence) is None
    model = os.environ.get("SENSES_MODEL", DEFAULT_MODEL)
    effort = os.environ.get("SENSES_REASONING_EFFORT", DEFAULT_EFFORT)
    if not model.strip() or effort not in {"low", "medium", "high", "xhigh", "max"}:
        raise ValueError("invalid model configuration")
    env = dict(os.environ)
    # The enclosing agent session must not become an instruction or identity input.
    for name in ["CODEX_THREAD_ID", "CODEX_INTERNAL_ORIGINATOR_OVERRIDE", "CLAUDECODE"]:
        env.pop(name, None)
    started = time.monotonic()
    with tempfile.TemporaryDirectory(prefix="senses-codex-classifier-") as directory:
        work = Path(directory)
        schema = work / "schema.json"
        instructions = work / "instructions.txt"
        output = work / "response.json"
        output_schema=copy.deepcopy(SCHEMA)
        language_instruction=""
        if restrict_script:
            output_schema["properties"]["selections"]["items"]["properties"]["summary"]["pattern"]=r"^[^\u3040-\u30ff\u3400-\u9fff\uac00-\ud7af]*$"
            language_instruction="\nFor this request, the supplied evidence contains no CJK or Hangul text. Keep its original language. Do not introduce CJK or Hangul characters in summaries."
        schema.write_text(json.dumps(output_schema))
        instructions.write_text(SYSTEM_PROMPT+language_instruction)
        arguments = [
            os.environ.get("SENSES_CODEX", "codex"), "exec",
            "--ignore-user-config", "--ignore-rules", "--strict-config", "--ephemeral",
            "--skip-git-repo-check", "--sandbox", "read-only", "--model", model,
            "--config", "model_reasoning_effort=" + json.dumps(effort),
            "--config", "model_instructions_file=" + json.dumps(str(instructions)),
            "--config", "project_doc_max_bytes=0",
            "--config", 'web_search="disabled"',
            "--config", 'approval_policy="never"',
            "--config", "agents.enabled=false",
            "--config", "skills.bundled.enabled=false",
            "--config", "skills.include_instructions=false",
            "--config", "suppress_unstable_features_warning=true",
            "--output-schema", str(schema), "--output-last-message", str(output), "--json",
        ]
        for feature in ["shell_tool", "apps", "plugins", "hooks", "memories", "view_image",
                        "browser_use", "browser_use_external", "computer_use", "in_app_browser",
                        "image_generation", "goals", "sleep_tool", "multi_agent", "multi_agent_v2"]:
            arguments.extend(["--disable", feature])
        arguments.extend(["--enable", "skip_host_skill_discovery"])
        result = subprocess.run(arguments, input=request, capture_output=True, cwd=work, env=env, timeout=100)
        if result.returncode or not output.is_file() or len(result.stdout) > 8 * 1024 * 1024:
            raise ValueError("Codex command failed")
        usage, completed = None, False
        for line in result.stdout.splitlines():
            event = json.loads(line)
            if event.get("type") in {"error", "turn.failed"}:
                raise ValueError("Codex turn failed")
            item = event.get("item")
            if item is not None and item.get("type") not in {"agent_message", "reasoning"}:
                raise ValueError("classifier attempted tool use")
            if event.get("type") == "turn.completed":
                completed, usage = True, event.get("usage")
        if not completed:
            raise ValueError("Codex turn incomplete")
        response = output.read_bytes()
        if not response or len(response) > 1024 * 1024:
            raise ValueError("invalid response size")
        if restrict_script:
            for selection in json.loads(response).get("selections",[]):
                if east_asian.search(selection["summary"]):
                    raise ValueError("summary introduced an absent script")
        telemetry = os.environ.get("SENSES_MODEL_TELEMETRY")
        if telemetry:
            with open(telemetry, "a") as stream:
                stream.write(json.dumps(dict(provider="Codex CLI", requested_model=model,
                    reasoning_effort=effort, usage=usage, tool_calls=0,
                    elapsed_ms=round((time.monotonic()-started)*1000))) + "\n")
        # Preserve raw JSON so Senses can detect duplicate keys and extra output.
        sys.stdout.buffer.write(response)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.TimeoutExpired):
        raise SystemExit("Codex screener failed")
