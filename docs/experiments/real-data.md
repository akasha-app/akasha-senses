# Real development-log evaluation

> The revision-1 local baseline below is historical preparation. The new local
> capture is described separately for the
> [new architecture](design-20261216/architecture.md). No remote real-data
> inference was performed in this attempt.

Status: local preparation and raw-search baseline complete. Remote screening and
Cortex comparison are pending explicit approval to transmit the concrete
payload. No real observations have been sent to the model by this experiment.

## Revision-2 local preparation

The final new binary has locally collected/normalized the same fixed development
snapshots into a fresh private store: **1,811 raw records including metadata, 82
contextual views and 101 screening targets**. An independent SQLite backup and a
local inference stub captured **12 requests / 161,262 bytes**. No external model
ran; the stub's defer assessments are confined to the capture store and will not
be reused for real selection.

The proposed destination is Codex CLI remote inference, `gpt-6-luna` / `low`.
The exact private payload is
`.experiment/revision2-real-20261216/capture/requests.jsonl`; its digest and
source/binary binding are in the content-free
[preparation report](../../evaluation/real-data/revision2-preparation.json).
Host instructions and tool bodies are excluded. Metadata and intentional
omissions are not a claim of complete native-format coverage.

External screening remains blocked on explicit permission to transmit this
concrete real-log payload, following the earlier automatic approval rejection.
The product's unattended pipeline has no per-item approval step. After approval,
screen the prepared actual store, export selected originals, ingest into its
isolated Cortex destination and evaluate the unchanged questions.

## Historical baseline scope fixed before screening

Two native Codex sessions from actual Senses and Cortex development are
snapshotted at a fixed cutoff, `2026-12-16T05:05:00Z`, before the request for
this experiment. These are actual development conversations, not synthetic
examples. The domain and questions are familiar to the evaluator; this is not a
blind holdout or a longitudinal test. Assistant status reports are reported
claims, not independent verification of the historical work they describe.

The experiment uses the previously verified Senses binary and isolated Cortex
`e6ddbfce29227184991340df66ddb0ba4476e871` with lexical search. Neither the
ordinary Akasha store nor the source logs is modified. Private snapshots, raw
observations, model inputs and outputs remain under ignored
`.experiment/real-20261216-v3/`. Only the runner, aggregate results and
development-specific questions are tracked.

All tool calls/results and all host instruction messages are locally excluded
before storage or screening. This is a conversation-only trial, not an
end-to-end evaluation of tool-result ingestion. The current native adapter
admits developer messages as unknown actors; this trial explicitly excludes each
such message's text through local policy. This workaround is not a general
adapter fix. The initial local admission retained 128 observations; host-message
exclusions reduce the final corpus to 101 (Cortex 56, Senses 45). That change
precedes any model run; the ten questions remain unchanged.

`evaluation/real-data/questions.json` defines ten natural questions, expected
original evidence, and essential answer terms before model execution. They cover
opt-in association, receipt versus association completion, changed replay, CI
failure, the limits of the initial experiment, shared-build correction,
translation-induced retrieval failure, test-summary inversion, and model choice.
Question wording must not be tuned after seeing recall results.

## Local results

The raw-search baseline uses BM25 over admitted original observations, with
Latin identifiers and Japanese bigrams. It uses exactly the question text,
returns at most five observations, and receives no answer terms. It retrieves
the fixed expected evidence for **8 of 10 questions**. This is a transparent
local baseline, not a claim to outperform every existing transcript-search
product.

Offline capture through a separate Senses store creates 101 screening requests,
309,527 bytes including repeated context and metadata. The capture command is a
local program that writes requests and returns empty selections; it invokes no
model. Its resulting assessments must never be reused for the actual experiment.
The exact proposed input is available locally at
`.experiment/real-20261216-v3/capture/requests.jsonl`.

The actual logs expose four coverage-gap entries: unsupported response items and
an unsupported session record. Native envelopes include `additional_tools`,
`agent_message`, and `inter_agent_communication_metadata`. Private reasoning and
known metadata/mirrors remain deliberate omissions. The trial does not claim
complete native-format coverage or infer that an unrecognized item is harmless.

## Remaining comparison

After approval, use the new owned Codex Luna low screening path. Deliver
selected original Markdown through fragment/mutate into the isolated Cortex
store. For each unchanged question, compare:

- Presence of the expected evidence among selections and Cortex's top five.
- Essential answer terms, with manual review of corrections and attribution.
- Bytes returned for reading, versus the original-search top five.
- Exact source resolution for every delivered memory.
- Screening duration and token counts, and unchanged results after replay.

Do not equate citation overlap or keyword checks with complete semantic
accuracy. A useful-memory claim requires inspecting selected originals and the
earlier and corrected assertions together. Ten targeted retrospective questions
cannot establish general selection precision, operational cost, or daily
usefulness.

The initial attempt to start remote screening was rejected by automatic approval
review because potentially confidential real log contents and the external model
destination lacked explicit approval. The model was not started. Local work
continued; the user was shown the concrete input scope and asked to approve it.

## Reproducing the historical preparation

Run `evaluation/real-data/evaluate.py prepare --work PRIVATE_DIRECTORY`,
followed by `offline` with the same arguments, in a visible Adroit terminal.
`prepare` reads only the two identified native sessions and freezes local
configuration, questions, source snapshots and binary provenance. It requires
the original logs and previously verified local binaries. The capture directory
is separate from the actual store.

Only after the user approves the concrete payload and destination, run `run`
with `--allow-remote-real-data`, then `score`. The approval flag is an operator
safeguard, not a substitute for permission. Raw logs, responses and private
per-question evidence must not be copied into tracked reports.
