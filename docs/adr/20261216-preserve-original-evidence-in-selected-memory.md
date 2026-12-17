# Preserve original evidence in selected memory

Status: Superseded by
[20261218-return-changes-to-the-calling-agent-instead-of-writing-to-cortex.md](20261218-return-changes-to-the-calling-agent-instead-of-writing-to-cortex.md)

## Context

A paraphrase can lose scope, uncertainty, language and identifiers that later
recall needs.

## Decision

Selection retains original passages and the context needed to understand them.

## Alternatives considered

- Make a generated summary the only retained memory input. Its omissions and
  reinterpretations become difficult to audit.

## Consequences

Selection needs evidence references and context rather than generated
replacement facts.
