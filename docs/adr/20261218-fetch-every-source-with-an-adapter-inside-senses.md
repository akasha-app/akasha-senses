# Fetch every source with an adapter inside Senses

Status: Accepted

## Context

Senses exists so that an agent learns what changed without fetching it. Local
logs, chat, calendars, mail and GitHub differ in where they live, how they are
read and what counts as a change.

## Decision

Senses fetches every source itself. Each kind of source has an adapter inside
Senses that reads it, keeps what the next comparison needs and reports the
differences in the shared change shapes. A remote service is an adapter that
holds the credentials it needs and uses them only to read.

## Alternatives considered

- Have the person supply a command per remote service that lists its items. The
  core work of Senses, reaching the source, would fall to the person, and each
  source would be read differently.

## Consequences

- Senses grows an adapter, and its tests, for every kind of source.
- Credentials for remote services are kept by Senses and must stay private to
  it.
- Adding a source is configuration, not programming, for the person.
