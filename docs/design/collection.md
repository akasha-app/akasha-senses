# From observation to Cortex

Working proposal for the [Senses goals](../concept.md). The command names
describe the intended interface. An [experimental vertical slice](../experiments/vertical-slice.md)
implements a subset; the complete behavior below is not yet implemented.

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
Senses applies the configured admission policy and delivers eligible
observations to Cortex without a per-item decision from Mind.

Use `$AKASHA_DATA/senses`. The shared root defaults to
`~/.local/share/akasha` when unset. Use a fresh temporary root for tests.

## Source boundaries

A source is a configured stream of changes.
Its [adapter](adapters.md) owns discovery, credentials, native identities,
checkpoint interpretation and the meaning of changes. The shared store
commits progress. Keep credentials out of evidence and model requests.

Distinguish the source, the object it describes and each observation of
that object. Preserve relationships and ordering where known. Treat loss
of access or continuity as a coverage gap. Absence from a partial response
cannot establish deletion.

## CLI conventions

Follow Cortex's `akasha-senses <command> --option-name <value>` pattern.
Long options require two leading hyphens and use lowercase words separated
by hyphens. Pass values as separate arguments. Reject single-hyphen long
options even if the argument parser accepts them by default.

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
4. **inbox** shows pending summaries and their evidence references.
   Inspection is optional and leaves delivery state unchanged.
5. **deliver** rechecks eligibility, calls `akasha-cortex mutate` and
   records each confirmed receipt. A failed delivery leaves collection
   and screening available. Keep historical evidence after delivery.

An external runner can invoke **run** for one bounded pass through
collect, screen and deliver. The same stages can run independently.
No running Mind session or dream pass is required. **status** reports
coverage, backlogs and failures without returning evidence.

See [running and recovering a pass](processing.md) for checkpoints,
reassessment and delivery. See [screening](screening.md) for model input
and output.

## Observation and coverage

Give each observation an opaque ID and a position within its source.
Keep source time when known, observation time, adapter version and event
kind separately. Repeated identical messages at distinct positions matter.
Treat missing time, parentage, authorship or tool status as unknown.

The initial adapters target the following evidence. A versioned fixture
suite must demonstrate each mapping before the adapter claims coverage.

| Adapter | Primary representation | Ambiguity to retain |
| --- | --- | --- |
| Claude Code | Message text and tool-use and tool-result blocks, paired by tool-use ID | A result inside a user envelope is tool output. Compaction summaries and side branches have their own provenance. |
| Codex | Session and turn metadata plus response items for messages, calls and outputs, paired by call ID | A second event stream can repeat a response. A user-role envelope can contain injected instructions. |
| Markdown | Regular UTF-8 Markdown files under selected roots, including nested directories | File metadata cannot establish when the described event happened. |

Keep interaction mode and parentage separate. An automated run can also
be a child. Preserve links to unknown parents without importing their
content. Unsupported payloads get a coverage reason. Do not reconstruct
missing arguments, outputs or private reasoning from surrounding text.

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
own data tree and avoid following symlinks in local sources. For sessions,
check all known working
directories before emitting any part of a session. Remember an exclusion
across restarts and directory changes. With directory exclusions active,
hold sessions whose location cannot be established. Recheck policy before
reads, screening and delivery. A newly excluded session blocks access to
earlier observations and stops pending work. Previously delivered copies
cannot be recalled. Blocking access alone does not erase stored data.

Apply configured path, tool and content rules locally before persistence,
including to nested arguments and results. If a call is excluded, suppress
its corresponding result. Hold ambiguous results until eligibility is known.
Matching a few secret patterns cannot guarantee that a transcript is safe
to transmit.

Prefer a local screener. Remote screening requires explicit permission for
the source and content categories, with no fallback from local failure to
remote processing. Keep credentials in the configured provider or collector.
Pass only permitted content to a tool-free classifier. Treat input as
untrusted data. Collection and local reads remain usable without a model.
The configured executable is trusted code. Standard streams alone do not
restrict its filesystem or network access. Never take the executable or
its arguments from observed text.

## Handoff to the current Cortex CLI

The [Cortex memory contract](https://github.com/akasha-app/akasha-cortex/blob/main/docs/spec/memory.md)
has no inbox reader. Senses owns the inbox and acts as the Cortex caller.
It never opens the Cortex store.

Admit a selection only when policy permits delivery of material derived
from every passage in the request. A summary can reveal uncited context.
Recheck before each attempt. If a passage becomes ineligible, withhold
the entire selection. Keep operations, keys and permissions under Senses'
control.

Senses builds one immutable `add` batch per selection. Mark the text as
an observation summary and preserve attribution, available source time
and uncertainty. An opaque `source` reference resolves in Senses to the
exact passages and screening record. A valid citation establishes where
to check a claim. It cannot establish that the summary is accurate.

Markdown follows the same observation path. A later edit or removal can
produce new evidence. It cannot rewrite or retire an earlier memory.
Whole-document synchronization through `fragment` is outside this flow.

## Implementation recommendation

Use Go for the CLI and a local SQLite database for atomic progress and
indexed replay. The existing Go collectors offer useful parsing examples.
Their initial Markdown inventory omits bodies, and their conversation
projection discards tool traffic and unattended sessions. Build the adapters
against synthetic fixtures for the coverage above. The process boundary
with Cortex allows independent releases without sharing its Rust types.
Measure backfill time, disk growth and replay costs before adding parallel
workers or a second storage tier.
