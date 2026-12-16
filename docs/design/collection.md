# From observation to inbox

Working proposal for the [Senses goals](../concept.md). The command names
describe a possible interface. No commands are implemented yet.

## Agreed scope

The first release starts with three local adapters. Collect all available
history on the first scan of each configured source.
Apply exclusions to the backfill and every later scan.

| Source | Evidence to keep |
| --- | --- |
| Claude Code and Codex sessions | Messages, tool calls with arguments, result bodies, and available call, session and parent identifiers |
| Markdown directories | Existing documents and successive observed changes under each selected directory |

Include automated runs and subagents. Preserve their origin and relationships
when available. Keep permitted observations locally for incremental reads
and historical review. Run a local or low-cost model through an external
command over stdin and stdout. Deliver a short summary and references to
supporting passages in the inbox. Keep the permitted original for review.

Use `$AKASHA_DATA/senses`. The shared root defaults to
`~/.local/share/akasha` when unset. Use a fresh temporary root for tests.

## Source boundaries

A source is a configured stream of changes.
Its adapter owns discovery, credentials, native identities, checkpoints
and the meaning of changes. Keep adapter state private and credentials
out of evidence and model requests.

Distinguish the source, the object it describes and each observation of
that object. Preserve relationships and ordering where known. Treat loss
of access or continuity as a coverage gap. Absence from a partial response
cannot establish deletion.

## Proposed workflow

1. **collect** scans configured sources once. Persist each accepted observation
   and its source checkpoint together. Continue other sources after a failure
   and report incomplete coverage even if some sources succeeded.
2. **read** pages through observations after an opaque cursor or retrieves
   an observation by ID. Reads never acknowledge work. Independent callers
   can keep different cursors. Local commit order lets a late discovery
   appear in the next page even if its source timestamp is old.
3. **screen** evaluates bounded groups of observations. Persist selections,
   explicit skips and failures separately from evidence. A new policy or
   model can revisit history without rereading the original files.
4. **inbox** returns pending candidates with references to their evidence.
   The caller can inspect the relevant context, consult Cortex and decide
   whether anything warrants a memory change.
5. **ack** records the caller's disposition for a candidate ID. A repeated
   acknowledgment is harmless. Unacknowledged candidates remain available
   with the same ID and payload. Acknowledging leaves history intact.

Start with one logical inbox consumer. Store a screening run's input IDs,
policy version and model identity. Retrying a failed unit must preserve
successful units. An explicit rescreen produces a separate assessment.
Do not silently enqueue the same selection twice.

## Observation and coverage

Give each observation an opaque ID and a position within its source.
Keep source time when known, observation time, adapter version and event
kind separately. Repeated identical messages at distinct positions matter.
Treat missing time, parentage, authorship or tool status as unknown.

- **Sessions.** Read complete records through a fixed scan boundary. Leave
  an unfinished tail for the next scan. Use one representation per logical
  event where the format mirrors messages. Correlate calls and results by
  recorded IDs. Preserve unmatched events and identify missing counterparts.
  A rewritten prefix or truncation breaks continuity. Report the break and
  reconcile before continuing under a new generation.
- **Markdown.** Emit the first full text, then a new revision for each
  observed content change, including a return to earlier text. Identify
  documents by source and relative path. Report disappearance only after
  a successful enumeration of the relevant directory. A rename is a removal
  and an addition. An empty document differs from a missing one. Scans
  cannot recover intermediate edits that were never observed.
- **Coverage.** Each versioned adapter declares supported records and
  omissions. Report malformed, unknown, truncated and inaccessible input
  separately from exclusions and empty results. Never treat a failed read
  as a successful checkpoint. Keep diagnostics free of source contents.

## Exclusions and screening

Reject empty or relative data roots. Keep the store private, skip Akasha's
own data tree and avoid following symlinks. Check all known working
directories before emitting any part of a session. Remember an exclusion
across restarts and directory changes. With directory exclusions active,
hold sessions whose location cannot be established. Recheck policy before
reads, screening and delivery. A newly excluded session blocks access to
earlier observations and cancels pending work. Previously delivered copies
cannot be recalled. Blocking access alone does not erase stored data.

Apply configured path, tool and content rules locally before persistence,
including to nested arguments and results. If a call is excluded, suppress
its corresponding result. Hold ambiguous results until eligibility is known.
Matching a few secret patterns cannot guarantee that a transcript is safe
to transmit.

Send one bounded JSON request on stdin. Include the selection criteria,
permitted passages with opaque IDs and enough context to distinguish
quoted text from the speaker. Expect one JSON response on stdout with
a list of short summaries, each citing one or more supplied passage IDs.
Resolve citations against the stored revision, even after the source
changes. An empty list is a successful skip. Reject unknown references,
oversized output and failed exits. Keep stderr out of the inbox.

Prefer a local screener. Remote screening requires explicit permission for
the source and content categories, with no fallback from local failure to
remote processing. Keep credentials in the configured provider or collector.
Pass only permitted content to a tool-free classifier. Treat input as
untrusted data. Validate returned references against the supplied group.
A timeout or malformed answer leaves work pending. Collection and local
reads remain usable without a model. The configured executable is trusted
code. Standard streams alone do not restrict its filesystem or network
access. Never take the executable or its arguments from observed text.

## Handoff to the current Cortex CLI

The [Cortex memory contract](https://github.com/akasha-app/akasha-cortex/blob/main/docs/spec/memory.md)
has no inbox reader. The caller owns admission and keeps the exact intended
mutation until its receipt is recorded. Senses never opens the Cortex store.

- For a selected fact, use an immutable keyed addition batch with stable
  IDs and a source reference. Keep the key outside the reserved `md:`
  namespace. After a lost response, resend the identical batch. A matching
  receipt with `applied:false` also confirms success. A changed payload
  under that key requires review. A candidate may instead be dismissed
  without any Cortex write.
- For a deliberate whole-file import, `akasha-cortex fragment` keys a file
  by canonical path and stdin by content. Sending successive snapshots
  through stdin creates independent documents. Use the original path only
  for a separately authorized current-file import, where the caller can
  inspect the generated batch before `mutate`. Never substitute a live file
  for reviewed historical or filtered evidence.
- Keep document versions in order. Cortex can accept an unseen older batch
  as an edit. Stop on `source_changed` and require a fresh decision before
  restoring a prior version. A missing file, an empty file or an exclusion
  does not authorize retirement. Check each receipt in a partial stream.

## Implementation recommendation

Use Go for the CLI and a local SQLite database for atomic progress and
indexed replay. The existing Go collectors offer useful parsing examples.
Their initial Markdown inventory omits bodies, and their conversation
projection discards tool traffic and unattended sessions. Build the adapters
against synthetic fixtures for the coverage above. The process boundary
with Cortex allows independent releases without sharing its Rust types.
Measure backfill time, disk growth and replay costs before adding parallel
workers or a second storage tier.
