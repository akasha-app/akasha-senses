# Akasha Senses

**Design goals.** The [local prototype](spec/changes.md) implements a subset.

## What it is

Akasha helps one person delegate decisions as their circumstances change. Senses
tells an agent what changed. It is a standalone Rust CLI that Claude Code and
Codex can call directly. Like Cortex, it works offline, without a running
service or a model account. One command can stay up to tell at once that
something changed; no other needs it.

Imagine the same fictional print studio. Its proofs normally go on blue paper,
and the winter show's exhibition copies switch to white. One morning the pickup
for proof PX-17 moves a day earlier in the shared calendar. The next time the
agent asks Senses, it receives that event, its old and new times and where it
came from. It recalls from Cortex that coated reed stock needs overnight drying,
records the new pickup time and warns the person. Senses did not decide that the
move mattered. It made sure the agent saw it without fetching the calendar
again.

## Who it is for

One person whose agents act for them over time. An agent needs a small, complete
answer to "what changed since I last looked?" and a way to cite where each
change came from. The person needs private material kept out of the answer and
needs to trust that no change is silently skipped.

## When a caller needs changes

| Moment                  | Caller and setting                                        | Exchange and purpose                                                                                    |
| ----------------------- | --------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| On a schedule           | An authorized agent started by the person's runner        | Read unacknowledged changes. Recall what each affects, record what matters in Cortex, then acknowledge. |
| As soon as it happens   | A program of the person that stays up and starts an agent | Learn from a signal that a source has changes waiting. The agent reads them as on a schedule.           |
| After working elsewhere | An interactive agent starting a session                   | Learn what moved in mail, chat or another agent's session before continuing a task.                     |
| When a source is added  | The person editing the source list                        | Name the account or directory. Senses fetches it itself and compares each run with the previous one.    |

For example, a Codex session ended with "use matte coating for PX-17". A later
Claude Code session reads that appended entry before it drafts the order,
instead of repeating the old assumption.

Skip Senses when the current request already names its facts. Senses reports
what changed in the sources it was given. It cannot say whether a change
matters, whether it is true or whether to act on it.

## Boundaries

Senses fetches the sources the person configured, each with an adapter of its
own: local session logs and notes, Akasha Task through its command, and services
such as chat, calendar, mail and GitHub through their APIs. Cortex stores,
relates and recalls memories. Archive keeps finished writing. Task keeps open
work and knows when it is due. The agent decides what a change means, what to
remember and what to do. A runner decides when the agent starts, if it likes on
a signal from Senses. Senses never writes to Cortex and never sends material to
a model service. Credentials a service needs stay with Senses, which uses them
only to read.

## What it reports

A change carries the source's own words and values: new entries of a session,
the lines that differ in a note, the fields that differ in an event or a
message. A time that arrives is a change too, so a task that became due is
reported like the rest. Senses does not summarize, translate or judge relevance.
Reading does not consume a change. The agent acknowledges what it has recorded,
so an interruption repeats work instead of losing it. Each change has a stable
identity the agent can reuse as an idempotent Cortex key.

Exclusions apply before a change is stored or returned, because whatever Senses
returns can reach a model and memory. Filtering exists to keep private material
out and to limit volume, not to rank importance.

## Storage and limits

SQLite keeps the last state of each source, the unacknowledged changes and each
consumer's position under the shared data root. Senses keeps no history beyond
that. A change that no consumer acknowledges expires after a retention period,
and a consumer that missed it is told so. Senses does not replay a source's
past, reassess earlier changes or guarantee that a source's own history is
complete.

## How to judge a change

Run a fixed fictional set of sources through a sequence of edits. Compare the
reported changes with the edits made: every edit reported once, nothing excluded
reported, no unrelated text. Measure the size of each answer against the size of
the sources it covers.

See the [decisions](adr/README.md) and the [agent protocol](spec/changes.md).
