# Delegate memory fragmentation to Cortex

Status: Superseded by
[20261218-return-changes-to-the-calling-agent-instead-of-writing-to-cortex.md](20261218-return-changes-to-the-calling-agent-instead-of-writing-to-cortex.md)

## Context

Both source selection and memory preparation are needed, but they have different
owners.

## Decision

Cortex owns the boundaries and identities of stored memory fragments.

## Alternatives considered

- Fragment memories independently in Senses. This duplicates the memory system
  and couples its input adapters to storage internals.

## Consequences

Senses hands selected evidence to Cortex and follows its ingestion contract.
