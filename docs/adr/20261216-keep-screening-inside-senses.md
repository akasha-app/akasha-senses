# Keep screening inside Senses

Status: Superseded by
[20261218-leave-relevance-judgment-to-the-agent.md](20261218-leave-relevance-judgment-to-the-agent.md)

## Context

Large activity streams need durable selection and recovery independently of any
model invocation.

## Decision

Senses owns screening; a model adapter supplies inference only.

## Alternatives considered

- Let an external classifier own the workflow. This couples policy, backlog and
  persistence to the inference tool.

## Consequences

Rules and model-assisted judgments share one owner for permissions, progress and
decisions.
