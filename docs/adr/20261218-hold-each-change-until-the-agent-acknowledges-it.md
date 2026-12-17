# Hold each change until the agent acknowledges it

Status: Accepted

## Context

An agent reads changes, then records them in Cortex. It can stop between the
two. A change that was consumed by the read would then be lost, and the agent
could not tell.

## Decision

Reading changes does not consume them. Each consumer acknowledges the changes it
has finished, and Senses returns the rest again on the next read.

## Alternatives considered

- Consume changes on read. A failure after reading loses the change silently.
- Let the agent remember its own position. Every agent would need durable state
  and the same recovery logic.

## Consequences

- A change can be delivered more than once; each carries a stable identity the
  agent can use to make recording idempotent.
- Senses keeps unacknowledged changes for a bounded time, and tells a consumer
  when changes expired before it read them.
