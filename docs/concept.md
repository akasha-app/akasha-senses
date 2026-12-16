# Akasha Senses

Design goals for a local CLI that agents can call directly.

## What it is

Senses observes changes in a person's activity and surroundings.
It keeps permitted evidence on the person's machine so a caller can
catch up on changes or revisit earlier observations with a new question.

Several observations may reflect a single change. A recorded tool result
alone cannot establish that anyone read it or used it in a decision.

## Who it is for

One person working across agents and services. A caller catching up needs
a small inbox with short summaries and references to the supporting passages.
A caller investigating a missed change needs the underlying evidence,
including material an earlier screening pass left out.

## Principles

- Apply exclusions before keeping content or showing it to a model.
- Preserve provenance, source order and gaps. Distinguish what a session
  recorded from what a person said.
- Make screening repeatable. A cheap first pass can miss relevant evidence.
- Keep the evidence local. Give the person control over what a remote
  screening model may receive.

## What it does not do

The caller interprets observations, decides what enters Cortex and owns
any action. An observation cannot authorize a tool call. Cortex maintains
machine-oriented memory. Archive manages human-readable records.
Senses needs no coordinating server and runs no autonomous decision loop.
