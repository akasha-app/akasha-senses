# Ask Akasha Task what is due through its command

Status: Proposed

## Context

A time that arrives is a change an agent has to learn of, like a message. Akasha
Task keeps open work with its times, and another component's data is not Senses'
to read.

## Decision

Akasha Task is a source of Senses. Its adapter runs the command of Akasha Task,
asks what is due and reports each occasion a task comes up as one change.

## Alternatives considered

- Read the files of Akasha Task. Senses would depend on their layout and repeat
  the rules of when a task is due.
- Report every edit of a task. The agent's own updates would come back to it as
  news.
- Leave due tasks to whoever starts the agent. There would be a second way for
  news to arrive, with its own record of what was already passed on.

## Consequences

- A due task is returned until it is acknowledged, like any other change.
- A task added or edited is noticed only when Senses asks.
- Senses needs the command of Akasha Task where such a source is configured.
