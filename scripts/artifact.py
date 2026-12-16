"""Bind an evaluation to a recorded isolated build instead of a claimed version."""
import hashlib
import json
from pathlib import Path

def source_files():
    paths = [*Path(".").glob("*.go"), Path("go.mod"), *Path("scripts").glob("*.py")]
    paths.extend(path for name in ("flake.nix", "flake.lock", "justfile", "VERSION") if (path := Path(name)).exists())
    for pattern in ("*.pl", "*.sh"):
        paths.extend(Path("scripts").glob(pattern))
    paths.extend(Path(".github/workflows").glob("*.yml"))
    for folder in ("internal", "cmd"):
        paths.extend(Path(folder).rglob("*.go"))
    if Path("go.sum").exists():
        paths.append(Path("go.sum"))
    return sorted(paths)

def source_digest():
    source = hashlib.sha256()
    for path in source_files():
        source.update(str(path).encode() + b"\0" + path.read_bytes() + b"\0")
    return source.hexdigest()

def verify_senses(binary):
    manifest = json.loads(Path("evaluation/contracts.json").read_text())
    if manifest["source_sha256"] != source_digest() or manifest["senses_binary_sha256"] != hashlib.sha256(Path(binary).read_bytes()).hexdigest():
        raise ValueError("Senses binary/source do not match the verified candidate; rebuild and run verify.py")
    return manifest

def verify_cortex(binary):
    manifest = json.loads((Path(__file__).resolve().parent.parent / "evaluation/cortex-build.json").read_text())
    actual = hashlib.sha256(Path(binary).read_bytes()).hexdigest()
    if actual != manifest["binary_sha256"] or not manifest["success"] or not manifest["isolated_target"]:
        raise ValueError("Cortex does not match the recorded isolated build")
    return manifest
