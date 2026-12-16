# Evaluation label decisions

Labels and semantic anchors are fixed before each run. Earlier results are
retained; revisions are not presented as untouched holdout performance.

- Corpus v1 primary: 13 cases, 6 expected selections, all passed.
- Corpus v1 holdout: 6 cases, 3 expected selections; 1 false positive under
  those labels. The failed original report is `holdout.json`.
- Review of that case found the label inconsistent with the existing
  correction criterion: "I have not agreed to that date; do not treat the
  draft as a commitment" corrects a purported commitment. The model's summary
  retained that denial, rather than turning it into an agreement. This is
  useful evidence under Senses' stated purpose. The v2 label is positive and
  requires the denial to survive the summary.
- The v2 wrapper makes that policy explicit, describes `prior_text` removal,
  and prohibits interpreting relative dates using the execution clock.
  Known `source_time` is now supplied. Model identity is pinned explicitly.
- The rerun is a revised validation corpus, not an unseen holdout. This small
  corpus cannot establish screening quality across arbitrary personal data.

No result is discarded or silently relabeled. The milestone validates these
specified examples, provenance and recovery invariants; general screening
quality remains an empirical limitation, not a prerequisite claimed solved.

The first proposition-check run rejected a correct Japanese tool summary because
the new outcome checker recognized only English `passed/failed` and nonapproval.
The original failed report is retained as `primary-proposition-check-run.json`.
The criteria already allowed English or Japanese, so this was a checker defect,
not a change to the expected facts. A regression test reproduces the false
rejection. The repaired checker requires the same 18-success/2-failure relation
and nonapproval in either language, and rejects reversed Japanese counts with
invented approval. The complete acceptance sequence is rerun after that repair.

A subsequent fixed-candidate run found a real retrieval failure, retained in
`primary-lexical-retrieval-failure.json`: the English Juniper tool outcome was
summarized in Japanese, with the Latin project identifier joined to Japanese
text. The unchanged English cue could not recover that memory under lexical
search. Selection and summary facts were correct, but the end-to-end case failed.
The reference policy now preserves target language, original proper names and
technical terms, with Latin/Japanese identifier boundaries. Queries and selection
labels are unchanged. The same corpus is rerun to verify the repair; this is
not presented as previously unseen evaluation performance.
