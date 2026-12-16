# Senses specification and experiment acceptance

> Historical revision-1 acceptance only. The [revision-2 target](../spec.md)
> replaces this architecture and is not implemented or validated by these
> results. Use the [new acceptance plan](redesign-acceptance.md) for the revised
> design.

This is the prototype acceptance record. The earlier `vertical-slice.md`
describes the initial connection smoke test, not the final prototype.
Specification completion means the bounded v1 contract is decided and its
experiment gates have evidence. It does not mean a production deployment or
universally reliable memory.

## Final result

All eight specification-and-experiment gates passed. The consolidated result is
`evaluation/acceptance.json`; its source and artifact digests match the contract
and all three final model-evaluation reports.

- 47 Go test/subtest results passed with the real pinned Cortex, race checks,
  formatting and `go vet`; four quality/artifact-checker tests and six Codex
  adapter tests passed.
- Primary conversation corpus: 13 cases, six selections, seven skips. Revised
  validation: six cases, four selections, two skips. There were no selection
  false positives/negatives in these final specified cases. Every selected case
  passed fact/attribution checks, recall and immutable evidence resolution.
- Markdown: four assessed units across two revisions, three confirmed memories;
  current Friday wording, original Tuesday evidence and removed prior wording
  remained distinct. Repeating the pass changed no completed work.
- 1000 generated Markdown files (3,989,890 input bytes) were collected in five
  200-file passes without duplicates. One measured run took 0.501 seconds for
  the initial passes and 0.049 seconds for one replay pass. This is a local
  collection measurement, not a production performance guarantee.
- Independent round 2 reported no substantive findings after the seven fixes.
  Its remaining condition was final artifact consistency; the completed
  acceptance check verifies that condition after all final reports were written.
  The Luna migration received an additional no-findings static review in
  `evaluation/luna-review.md`; actual CLI behavior is verified by the model
  runs.

The real search miss caused by arbitrary translation is retained in the failure
ledger. The reference policy now preserves target language, original names and
key terms. The unchanged queries pass after that repair. These are validation
results for specified cases, not untouched holdout or population-wide accuracy.

The first Luna low run selected/skipped all primary targets correctly but
produced one mixed Japanese/English correction for English-only evidence. That
failed report is `evaluation/luna-low-initial.json`. The Codex adapter now makes
the request's script restriction explicit and enforces it with both
structured-output schema and a local response check. Selection labels and
queries remain unchanged.

## Fixed dependencies and data

Cortex is built from `e6ddbfce29227184991340df66ddb0ba4476e871`, using its own
pinned Nix environment, locked offline Cargo dependencies, an isolated target
and no optional dense-search features. `evaluation/cortex-build.json` binds the
exact source archive to the binary digest. Evaluation checks that digest before
running; an unrelated binary is rejected. No shared checkout, target or
distribution was modified. Text lookup and lexical associations are the tested
retrieval modes.

The reference screener is Codex CLI with `--model gpt-6-luna` and `low`
reasoning. The requested model, reasoning effort, client version and returned
usage are recorded explicitly; CLI usage does not independently attest the
server's model identity. There is no automatic fallback. Prior Claude
`claude-fable-5-1` results are retained in `evaluation/claude-baseline/` as
historical comparison evidence. Each experiment uses a private temporary
Senses/Cortex root. The model receives invented facts in recorded-format
envelopes, never personal transcript contents. Local envelope inspection exports
only format counts (`evaluation/native-shapes.json`).

## Required gates and evidence

| Gate                    | Evidence                                                                                                                                                                                                                                                               |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| C1 Native collection    | `TestNativeFixtureMappingsExactly`, `TestSessionAppendRewriteTailAndMalformed`, `TestZeroByteTruncationStartsNewGeneration`, `TestNativeLineageAndIntentionalReasoningOmission`, unsupported/nested-payload and exclusion tests; declared scope in `native-formats.md` |
| C2 Local provenance     | `TestMarkdownRevisionsAndRestart`, `TestIncompleteEnumerationCannotRemoveDocuments`, `TestRebindingSourceScopeIsRejected`, `TestRegisteredNonFileFeedResumesInFreshReader`, atomic/conflicting/overlapping adapter pages                                               |
| C3 Contextual screening | Context and immutable-span tests, nearby Markdown subject test, UTF-8 split/changed/removed passages, strict response/citation validation, timeout/output-limit tests, before/after-attempt rescreen tests, real-model document update experiment                      |
| C4 Permission boundary  | Path aliases/nested/relative arguments and inherited result guards, full-request context exclusion, policy tightening during a model call, execution-mode relabel prevention, source/category remote grants and independent policy holds                               |
| C5 Durable handoff      | Real Cortex response-loss/restart replay with `applied:false`, exact frozen batch, real immutable-key conflict hold, destination-change hold, unknown-outcome permission revocation and explicit repair preserving identity                                            |
| C6 Useful retrieval     | Primary 13-case corpus, revised six-case validation, Markdown update/removal corpus; actual-model summaries, proposition checks and inspected lexical edges; every selected case must be retrievable and resolve immutable evidence                                    |
| C7 Operations           | Independent stages, request/byte/file budgets, source rotation, failed-object isolation, retry cap/backoff/repair, content-free source status, authenticated fixed-window cursors, concurrent reader and exclusive-writer tests, 1000-document measurement             |
| C8 Review               | Round 1 findings reproduced/fixed, round 2 no findings, final source/binary/report consistency verified in `evaluation/acceptance.json`                                                                                                                                |

`evaluation/contracts.json` lists the actual tests, source digest, Go version,
race/static/format checks and Cortex artifact. The final evaluation reports bind
each run to a copied Senses binary and the verified Cortex artifact.

## Selection and quality evaluation

The primary corpus contains 13 observations: six useful targets and seven skips.
It includes a choice resolved from earlier options, rationale, an unadopted
proposal, routine acknowledgments, uncertainty, a subsequent correction, quoted
instruction injection, Japanese reference resolution, tool traffic, failed tests
and a lasting preference. The six-case validation adds different subjects and
wording. Selection is checked by primary target observation, not any context
citation. Every selected conversational case must pass its semantic checks and
be found in Cortex.

The original holdout run failed one label (`evaluation/holdout.json`): denial of
a purported commitment had incorrectly been labeled discardable. The existing
correction policy supports retaining it. `evaluation/label-decisions.md` records
the reason, the explicit policy clarification and the revised labels. The rerun
is called revised validation, not untouched holdout performance. No failed
result is discarded. Passing these cases does not imply population-wide
precision/recall.

Automated quality checks verify required semantic anchors and specific
relations. For the test-result case they require **18 passed / 2 failed**, tool
attribution and no human approval. Executable counterexamples reverse the
numbers or invent human sign-off and must fail. Tentative plans cannot become
confirmed. These are bounded proposition checks, not a universal semantic
verifier. Actual summaries are retained for independent review of attribution,
negation and unsupported claims.

The Markdown experiment starts with an approved Tuesday plan, changes its
document wording to Friday, and expects a separate observation that the old
wording was removed. Removal must not become proof that the real event was
cancelled. The original observation remains accessible. Repeating the same scans
must add nothing.

## Reproduce

```sh
python3 scripts/build-cortex.py --repo /path/to/akasha-cortex --dest /tmp/senses-cortex-e6ddbfce
go build -o akasha-senses .
python3 scripts/verify.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex
python3 scripts/evaluate.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex --output evaluation/primary-final.json
python3 scripts/evaluate.py --holdout --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex --output evaluation/validation-final.json
python3 scripts/evaluate-markdown.py --cortex /tmp/senses-cortex-e6ddbfce/target/release/akasha-cortex
python3 scripts/measure.py
```

An authenticated Codex CLI is needed for model runs. Set `SENSES_CODEX` to its
absolute path if not on PATH. Model calls are opt-in and have per-call limits;
the reported usage is the provider's observation, not a contractual charge
quote.

## Product limits retained after this milestone

- Native text coverage is explicit, versioned and narrower than every possible
  client payload. Unknown types and unsupported attachments report gaps. Private
  reasoning is omitted. Complete historical recovery and unknown lineage cannot
  be fabricated.
- Literal/path/tool exclusions are not a general secret classifier. The local
  store and executable are trusted; no per-agent access control, secure erasure
  or retroactive recall of an external disclosure is claimed.
- The SQLite experiment uses a single atomic state document. Enumeration still
  visits directory metadata; storage/index migrations and a fully streaming
  discovery implementation require production work. Schema 2 rejects the old
  smoke-test schema instead of silently duplicating its evidence.
- Context is a bounded heuristic with explicit omitted-passage counts. Screening
  is fallible, including on unseen inputs. The fixed evaluation corpus
  establishes specific behavior and process viability, not sufficient real-world
  recall.
- Replacing a Cortex database invalidates cross-store deduplication assumptions.
  A corpus with no lexical neighbors may produce no initial links. There is no
  dream, deployment, GUI or whole-document synchronization in this milestone.

These are bounded product constraints, not unresolved choices in the v1
interface.
