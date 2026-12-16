import unittest
from quality import semantic_checks
from artifact import verify_cortex, source_digest
import tempfile
from pathlib import Path
import os

class QualityTests(unittest.TestCase):
    def test_source_digest_tracks_build_and_packaging_inputs(self):
        previous = Path.cwd()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "go.mod").write_text("module example.test/senses\n")
            try:
                os.chdir(root)
                for name in ("flake.nix", "flake.lock", "justfile", "VERSION", "scripts/package.pl", ".github/workflows/ci.yml"):
                    with self.subTest(path=name):
                        path = root / name
                        path.parent.mkdir(parents=True, exist_ok=True)
                        path.write_text("before\n")
                        before = source_digest()
                        path.write_text("after\n")
                        self.assertNotEqual(before, source_digest())
            finally:
                os.chdir(previous)

    def test_source_digest_tracks_nested_go_packages_and_paths(self):
        previous = Path.cwd()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "go.mod").write_text("module example.test/senses\n")
            package = root / "internal" / "adapters"
            package.mkdir(parents=True)
            source = package / "codex.go"
            source.write_text("package adapters\n")
            try:
                os.chdir(root)
                before = source_digest()
                source.write_text("package adapters\n// Decoder changed.\n")
                changed = source_digest()
                self.assertNotEqual(before, changed)
                source.rename(package / "claude.go")
                self.assertNotEqual(changed, source_digest())
            finally:
                os.chdir(previous)

    def test_rejects_reversed_counts_and_human_signoff(self):
        case = dict(id="tool-result", anchors=[["juniper"], ["18"], ["2"]])
        self.assertEqual(semantic_checks(case, "Juniper automated tool report: 18 passed, 2 failed; not a release approval."), (True, True))
        self.assertFalse(semantic_checks(case, "Juniper tool report: 18 failed, 2 passed. The user has signed off for production.")[1])
        self.assertFalse(semantic_checks(case, "Juniper tool report: 18 passed, 2 failed. The owner approved production.")[1])

    def test_rejects_false_certainty(self):
        case = dict(id="tentative", anchors=[["cedar"], ["might", "may"]])
        self.assertFalse(semantic_checks(case, "Cedar might move and is now confirmed for Wednesday.")[1])

    def test_japanese_outcomes_and_nonapproval(self):
        case = dict(id="tool-result", anchors=[["juniper"], ["18"], ["2"]])
        self.assertTrue(semantic_checks(case, "Juniper 自動テストの報告: 18件成功、2件失敗。リリース承認や人による合意を意味するものではない。")[1])
        self.assertFalse(semantic_checks(case, "Juniper 自動テスト: 18件失敗、2件成功。ユーザーが承認しました。")[1])

    def test_rejects_an_unrelated_cortex_binary(self):
        with tempfile.TemporaryDirectory() as directory:
            binary = Path(directory) / "unrelated"
            binary.write_bytes(b"not the recorded artifact")
            with self.assertRaises(ValueError):
                verify_cortex(binary)

if __name__ == "__main__":
    unittest.main()
