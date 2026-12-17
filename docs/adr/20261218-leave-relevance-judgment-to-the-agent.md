# Leave relevance judgment to the agent

Status: Accepted. Supersedes
[20261216-keep-screening-inside-senses.md](20261216-keep-screening-inside-senses.md)

## Context

Whether a change matters depends on what the person is doing and what memory
already holds. Senses sees only the change.

## Decision

Senses does not decide whether a change is relevant and does not call a model.
It filters only by explicit configuration: exclusions and the kinds of entries a
source reports.

## Alternatives considered

- Screen changes with rules and a model inside Senses. The judgment would be
  made without memory, would need its own model permissions and failure states,
  and would duplicate the agent that receives the result anyway.

## Consequences

- Senses runs offline and its output is deterministic for a given source state.
- Volume is controlled by configuration and by reporting differences, not by a
  judgment of importance.
