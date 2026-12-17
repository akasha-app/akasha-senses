# Return changes to the calling agent instead of writing to Cortex

Status: Accepted. Supersedes
[20261216-delegate-memory-fragmentation-to-cortex.md](20261216-delegate-memory-fragmentation-to-cortex.md)
and
[20261216-preserve-original-evidence-in-selected-memory.md](20261216-preserve-original-evidence-in-selected-memory.md)

## Context

Akasha exists to help one person delegate decisions as circumstances change.
Cortex cannot detect a change by itself, and it leaves the choice of what to
admit to its caller. Someone has to notice the change, and someone has to decide
what it means before memory is updated. An agent already sits next to Cortex and
can recall related memories while it decides.

## Decision

Senses is a tool the agent calls. It returns the detected changes, with their
content and provenance, to the agent. The agent updates Cortex. Senses does not
write to Cortex.

## Alternatives considered

- Senses writes selected material into Cortex itself. Senses would need to judge
  meaning without the memories that give it meaning, and the agent would learn
  of a change only by searching memory for it.
- Senses only signals that something changed and the agent fetches it. The agent
  would fetch material that Senses has already read.

## Consequences

- Senses needs no Cortex executable, version binding or delivery state.
- Every change that matters passes through an agent, which costs model work per
  change; Senses keeps answers small by reporting differences only.
- An agent that does not call Senses learns nothing; scheduling is the caller's.
