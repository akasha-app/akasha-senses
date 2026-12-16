# Review ledger

Round 1 is retained in `review-round1.md`. Confirmed findings were reproduced
with generated inputs, then fixed. No style-only issues were used as acceptance
blockers.

| Finding | Outcome and proof |
| --- | --- |
| Remote grant failure stopped unrelated sources | Fixed: unit-level policy hold, aggregated failure; `TestRemotePolicyHoldDoesNotStopGrantedSource` |
| Markdown changes lost subject and revision context | Fixed: nearby old/new passages with exact immutable spans; `TestMarkdownChangeKeepsNearbySubjectAndExactSpans` and real-model document update |
| Zero-byte truncation lost continuity | Fixed: gap and generation transition; `TestZeroByteTruncationStartsNewGeneration` |
| Status hid unfinished/failed screening | Fixed: source counts for ununitized/unfinished/failed/retrying/exhausted/policy-held work in `status.go`; no payload output |
| Quality checks accepted inverted outcomes/approval | Fixed: numeric outcome pairing, attribution/approval and uncertainty checks; executable malicious-summary counterexamples |
| Claimed Cortex commit was not bound to binary | Fixed: isolated source-archive build manifest, digest verification before evaluation, unrelated-artifact rejection test; Senses source/binary are bound too |
| Final spec contradicted earlier design | Fixed: final connection/report contract in processing design; historical smoke-test report labeled with its change; current CLI, config and acceptance references aligned |

Additional concrete defects found during the same pass were fixed and covered:
canonical/relative/nested/escaped content exclusions, inherited tool guards,
rewrite-followed-by-append replay, execution-mode relabeling during a model call,
empty-store cursors, unknown-outcome revocation, source scope rebinding and
delivery conflict/destination holds. Final round evidence is recorded separately.

Round 2 (`review-round2.md`) reported no findings and deferred only the final
report/source hash check while evaluation was running. The completed
`acceptance.json` verifies the source, Senses binary, Cortex binary and source
archive against all three final evaluation reports. The retrieval-language
failure and repaired policy are recorded in `label-decisions.md`; unchanged
queries pass in the final reports. No substantive finding remains open for this
bounded specification-and-experiment milestone.
