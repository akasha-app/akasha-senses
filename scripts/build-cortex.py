#!/usr/bin/env python3
"""Build one committed Cortex source archive and record verified artifact provenance."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import subprocess
import tarfile

parser = argparse.ArgumentParser()
parser.add_argument("--repo", required=True)
parser.add_argument("--dest", required=True)
args = parser.parse_args()
commit = "e6ddbfce29227184991340df66ddb0ba4476e871"
archive = subprocess.check_output(["git", "-C", args.repo, "archive", commit])
dest = Path(args.dest).resolve()
dest.mkdir(parents=True, exist_ok=True)
with tarfile.open(fileobj=io.BytesIO(archive)) as stream:
    for member in stream.getmembers():
        if Path(member.name).is_absolute() or ".." in Path(member.name).parts:
            raise ValueError("unsafe archive path")
        if member.issym() or member.islnk():
            if Path(member.linkname).is_absolute() or ".." in Path(member.linkname).parts:
                raise ValueError("unsafe archive link")
    stream.extractall(dest)
command = ["nix", "develop", str(dest), "--command", "cargo", "build", "--locked", "--offline", "--release", "--no-default-features"]
subprocess.run(command, cwd=dest, check=True)
binary = dest / "target/release/akasha-cortex"
manifest = dict(commit=commit, source_archive_sha256=hashlib.sha256(archive).hexdigest(),
                binary_sha256=hashlib.sha256(binary.read_bytes()).hexdigest(),
                binary=str(binary), command=command, features="no-default-features; lexical search", isolated_target=True,
                success=True)
Path("evaluation/cortex-build.json").write_text(json.dumps(manifest, indent=2)+"\n")
print(json.dumps(manifest, indent=2))
