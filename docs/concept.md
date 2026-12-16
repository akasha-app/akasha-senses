# Akasha Senses

Senses turns activity into contextual evidence that Cortex can remember. It is
for people who want useful continuity across their conversations and work
without reviewing every log entry themselves.

Cortex fragments, stores, relates and recalls memories. Mind decides how to act.
Archive holds human-readable records. Senses owns the input and selection of
observations, and can run without Mind.

## Principles

- Preserve the original observation, its attribution, uncertainty and context.
- Collect through adapters; normalize data and assemble context together.
- Own selection inside Senses. Rules and LLM inference help it judge large
  backlogs; an inference adapter does not own the screening workflow.
- Let Cortex own memory fragmentation and associations.
- Operate within explicit source and model permissions, without per-item review.
- Distinguish irrelevance, missing context, policy denial and execution failure.

Selection includes events, constraints, outcomes, preferences, corrections and
uncertain plans. It is not limited to decisions and commitments. A stored claim
is neither verified truth nor permission to act.

A conversation may discuss blue paper, propose white for a winter exhibition,
and accept that exception. Useful memory preserves that scope and the passages
needed to understand it, rather than turning it into a rule to always use white.

## Scope

The initial product runs on one person's local machine, with explicitly chosen
Claude Code logs, Codex logs and Markdown directories. It provides a CLI for an
external scheduler. It does not execute actions, coordinate multiple devices,
provide a GUI, predict all future relevance or securely erase prior disclosures.
