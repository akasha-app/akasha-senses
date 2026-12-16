# Screening observations

External command contract for [Senses v1](../spec.md).
The command classifies supplied text. Senses controls which text leaves
the store and which selections may enter Cortex.
The reference external command is `scripts/codex-screener.py`, using Codex CLI
`gpt-6-luna` with `low` reasoning. Other configured classifiers implement the same
JSON contract. The optional legacy Claude wrapper is not the reference default.
The Codex adapter also restricts generated summary scripts when every supplied
passage lacks CJK/Hangul characters. It adds a response-schema pattern and checks
the returned summary before emitting it. Japanese evidence remains supported.
This is a specific original-script safeguard, not a general language/meaning
verifier. Failed responses remain unfinished work under the normal retry rules.

## Selection policy

Start with changes in circumstances, commitments, corrections, preferences,
decisions and reasons, and outcomes that may affect later choices. Preserve
uncertainty and scope. Distinguish a request, a proposal and an observed
result. Avoid routine acknowledgments, repeated context and incidental
output. Let each source refine the criteria. A model's selection criteria
cannot override exclusions.
The reference policy preserves the target's language, proper names and key terms.
Latin identifiers are separated from adjacent Japanese text. Unrequested
translation can remove the lexical cues needed to retrieve the memory; query
rephrasing is not a substitute for preserving those cues.

Keep screening opt-in per source. Collection can finish before a screener
is configured. Default to local processing. Require a declared execution
mode and explicit authorization for remote input categories. Configure the
executable and argument vector locally. Invoke directly without a shell,
pass no observed content in arguments, and keep credentials outside the
recorded configuration.

## Units and context

Group adjacent passages from one source object and one policy scope.
Each passage belongs to one target unit. Earlier passages may be repeated
as context. Record the exact revision and span behind each opaque ID.
Preserve speaker and event kind, and label inherited or quoted context
when known. Unknown attribution remains unknown.

- For sessions, group related messages, calls and results where possible.
  A result arriving in a later pass can cite an earlier call as context.
  A result alone says nothing about the effect on a decision.
- For Markdown, split the initial document at structural boundaries and
  retain heading context. For subsequent revisions, target changed passages
  with nearby context. Mark removed passages as prior text so a deletion
  is distinguishable from a current assertion.
- Split oversized passages on UTF-8 boundaries with explicit continuation
  metadata. Measure the encoded request including context. If required
  metadata alone exceeds the limit, report a blocked unit. Never truncate
  silently or join text across an excluded span.

Keep records produced by Senses' own screening commands out of automatic
rescreening when their origin can be identified. Require an isolated
output location or an explicit exclusion for transcript-producing commands.
Do not discard unrelated automated sessions.

## Protocol v1

One process receives one UTF-8 JSON object on stdin followed by EOF.
It returns one UTF-8 JSON object on stdout and exits successfully.
These invented examples form a request and its response.

```json
{
  "version": 1,
  "criteria": "Select changes to commitments. Preserve uncertainty.",
  "passages": [
    {
      "id": "p1",
      "role": "context",
      "kind": "message",
      "actor": "person",
      "text": "The pickup was planned for Friday."
    },
    {
      "id": "p2",
      "role": "target",
      "kind": "message",
      "actor": "person",
      "text": "Thursday is possible, but still unconfirmed."
    }
  ]
}
```

```json
{
  "version": 1,
  "selections": [
    {
      "summary": "The person reported a possible pickup change from Friday to Thursday. It remains unconfirmed.",
      "citations": ["p1", "p2"]
    }
  ]
}
```

All shown fields are required. Passage IDs are unique within the request.
The role is `target` or `context`. Kind and actor are descriptive strings
supplied by the adapter. Optional `part` and `parts` are positive integers
giving the one-based position and total count for split passages.
Optional `source_time` retains the recorded source timestamp. A screener must not
interpret relative dates using its execution clock when source time is unknown.
The reference experiment uses one target passage per unit and up to four earlier
observations as session context, plus the matching call when available. Markdown
uses neighboring passages and old/new revision context. Whole optional context
passages may be omitted to fit the request; the unit records `context_omitted`.
Target passages and required metadata are never silently truncated.

An empty selections array is a successful skip. Require each selection to
have a nonblank summary and distinct supplied citations including at least
one target. Reject unknown fields, duplicate JSON keys, invalid references,
unsupported versions and extra output. Reject the entire response on any
error. Enforce configured limits on elapsed time, response bytes, selection
count and summary length. A timeout, invalid output or nonzero exit leaves
the unit unfinished. Do not record stderr as evidence.

The [assessment record](processing.md#reassessment) keeps the mapping
from request-local IDs to immutable passages. Cortex receives a summary
attributed to the observation with a reference back to Senses. Recovering
the evidence requires the original Senses store and current permission.
