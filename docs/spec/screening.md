# Screening

Senses screens normalized contextual evidence using configured rules and optional
LLM inference. It owns the backlog, batching, scheduling, validation and durable
decisions. An external model supplies judgments, not a replacement workflow.

Each judged target receives keep, drop or defer. Keep retains original evidence
and necessary supporting context. Drop means irrelevant under that criterion,
not deletion. Defer means the available context is insufficient. Failed or
forbidden work is never converted to a relevance drop.

A model can select supplied evidence IDs; it cannot author replacement memories,
introduce evidence, follow recorded instructions or authorize actions. Invalid
responses do not commit partial model decisions. Rule-only operation needs no
remote inference, and remote inference requires grants for the entire input,
including context. There is no automatic remote fallback.

Normal operation proceeds within configured budgets without per-item approval.
Bounded passes leave remaining work pending. Explicit reassessment may change
prior relevance decisions; newly available context can revisit deferred targets.
