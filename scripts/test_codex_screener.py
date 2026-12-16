import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class CodexScreenerTests(unittest.TestCase):
    def invoke(self, mode="valid", japanese=False):
        with tempfile.TemporaryDirectory() as directory:
            folder = Path(directory)
            capture = folder / "capture.json"
            fake = folder / "codex"
            fake.write_text('''#!/usr/bin/python3
import json,os,sys
from pathlib import Path
args=sys.argv[1:]
request=sys.stdin.read()
instructions=next(a.split('=',1)[1] for a in args if a.startswith('model_instructions_file='))
Path(os.environ['CAPTURE']).write_text(json.dumps({'args':args,'input':request,'instructions':Path(json.loads(instructions)).read_text()}))
mode=os.environ['FAKE_MODE']
if mode=='exit':
 print('private diagnostic',file=sys.stderr);sys.exit(1)
payload='{"version":1,"selections":[{"summary":"observed","citations":["p1"]}]}'
if mode=='duplicate': payload='{"version":1,"version":1,"selections":[]}'
if mode=='script': payload=json.dumps({'version':1,'selections':[{'summary':'日本語へ翻訳した結果','citations':['p1']}]})
Path(args[args.index('--output-last-message')+1]).write_text(payload)
print(json.dumps({'type':'thread.started','thread_id':'synthetic'}))
if mode=='tool': print(json.dumps({'type':'item.completed','item':{'type':'command_execution','command':'forbidden'}}))
print(json.dumps({'type':'item.completed','item':{'type':'agent_message','text':payload}}))
print(json.dumps({'type':'turn.completed','usage':{'input_tokens':10,'output_tokens':5}}))
''')
            fake.chmod(0o700)
            request = dict(version=1, criteria="Select changes", passages=[dict(
                id="p1", role="target", kind="message", actor="unknown",
                text="PRIVATE-PASSAGE は日本語の観測です" if japanese else "PRIVATE-PASSAGE must only appear on stdin")])
            env = dict(os.environ, SENSES_CODEX=str(fake), CAPTURE=str(capture), FAKE_MODE=mode,
                       SENSES_MODEL="gpt-6-luna", SENSES_REASONING_EFFORT="low")
            result = subprocess.run(["/usr/bin/python3", "scripts/codex-screener.py"],
                                    input=json.dumps(request), text=True, capture_output=True, env=env)
            return result, json.loads(capture.read_text()) if capture.exists() else None

    def test_model_is_luna_and_observations_only_use_stdin(self):
        result, capture = self.invoke()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout)["selections"][0]["citations"], ["p1"])
        arguments = capture["args"]
        self.assertEqual(arguments[arguments.index("--model")+1], "gpt-6-luna")
        self.assertIn('model_reasoning_effort="low"', arguments)
        for flag in ["--ephemeral", "--ignore-user-config", "--ignore-rules", "--output-schema"]:
            self.assertIn(flag, arguments)
        self.assertNotIn("PRIVATE-PASSAGE", " ".join(arguments))
        self.assertIn("PRIVATE-PASSAGE", capture["input"])

    def test_tool_use_is_rejected(self):
        result, _ = self.invoke("tool")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, "")

    def test_unrequested_script_translation_is_rejected(self):
        result, _ = self.invoke("script")
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual(result.stdout, "")

    def test_japanese_evidence_can_produce_japanese_summary(self):
        result, _ = self.invoke("script", japanese=True)
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_process_failure_does_not_forward_diagnostics(self):
        result, _ = self.invoke("exit")
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("private diagnostic", result.stderr)
        self.assertEqual(result.stdout, "")

    def test_response_is_not_rewritten_before_strict_senses_validation(self):
        result, _ = self.invoke("duplicate")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.count('"version"'), 2)


if __name__ == "__main__":
    unittest.main()
