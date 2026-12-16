#!/usr/bin/env python3
"""Deterministic protocol fixture, not a relevance or model-quality test."""
import json
import sys

request = json.load(sys.stdin)
selections = []
for passage in request["passages"]:
    if passage["role"] == "target" and "Commitment:" in passage["text"]:
        selections.append({"summary": passage["text"], "citations": [passage["id"]]})
json.dump({"version": 1, "selections": selections}, sys.stdout)
