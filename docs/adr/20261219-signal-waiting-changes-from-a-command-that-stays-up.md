# Signal waiting changes from a command that stays up

Status: Proposed

## Context

Senses notices a change only while it is called. Whoever starts an agent can
call it at intervals, but then an urgent message or a due task waits for the
next one, and most calls find nothing.

## Decision

Senses has one command that stays up, watches the sources and signals which of
them have changes waiting for a consumer. It records each change before it
signals it, and the signal carries nothing of the change. Every other command
works without it.

## Alternatives considered

- Hand the changes over in the signal. A change would arrive in two ways, and
  one that was signalled but not handled would need a record of its own. Its
  text would also reach a program that has no use for it.
- Let another program watch the sources and call Senses. It would have to know
  each source and the exclusions, which Senses already knows.
- Start the agent from Senses. Senses would have to know the agents and limit
  their runs, also for a person who only wants to know what changed.

## Consequences

- A lost or repeated signal does no harm; what was recorded decides.
- Someone has to keep the command running and turn its signals into runs.
- Senses depends on the file system telling it about edits, and compares the
  sources itself where that fails.
