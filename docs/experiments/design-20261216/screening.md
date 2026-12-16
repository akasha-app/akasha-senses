> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Owned bulk screening — revision 2

Screening is Senses' core function. Its input is the
[normalized contextual document](normalization.md), not source-native JSONL. The
LLM adapter implements inference. Senses owns everything that turns a backlog
into persistent keep/drop/defer decisions.

The implemented path uses per-view retry caps and known byte overhead plus
transport headroom. Automatic bisection/shared-family retries and exact provider
token accounting below remain target extensions; see the
[implementation ledger](../../implementation-status.md).

## Decision unit

A document view contains ordered targets and context with immutable evidence
IDs. A target is a newly eligible evidence block/span. Context explains it and
can be retained as support without becoming an independently selected target.

Each assessment records one outcome per target, optional supporting IDs for
keep, a reason code, input digest, criterion/rule versions, normalizer version
and provider/model settings. The default admits potentially useful observations,
not only commitments: changed circumstances, constraints, outcomes, corrections,
preferences and uncertain plans are all eligible.

A successful drop means assessed as irrelevant under that criterion, not
deleted. Defer means insufficient context or a criterion that cannot yet be
decided. Policy denial and execution failure are distinct states, not relevance
drops. A relevance-dropped block can still support another retained target; a
policy-denied block can never be included as target or support.

## Engine pipeline

1. Query indexed pending work without loading the entire corpus. Reserve a
   bounded page fairly across sources and old/fresh lanes.
2. Validate document completeness and current permissions. Keep blocked
   dependencies explicit. Do not fill missing context with a model's guesses.
3. Apply ordered deterministic rules. Scope/permission denial wins. Known
   metadata/host instructions/mirrors do not become ordinary speech. Content
   criteria can keep/drop known cases; unresolved semantic cases go to LLM.
4. Pack compatible documents into bounded inference jobs. The engine constructs
   prompts, IDs, context and structured-output schema. Different policy
   revisions, provider permissions or trust scopes never share a job.
5. Reserve global concurrency/call/input/output budgets before invocation. Call
   the configured LLM adapter; validate its entire response.
6. Commit assessments and target decisions atomically after rechecking policy
   and the job lease generation. Build selections from retained targets and
   necessary support. A publication is downstream work, not provider output.

Rules and LLM decisions share the same assessment model. No arbitrary external
executable receives authority to run this loop or write the selection store.

## Bounded input and batching

The initial configurable limits are 8 documents and 64 targets per job, 64 KiB
encoded request bytes, 32 KiB per contextual view, 64 KiB response bytes, 4
concurrent inference jobs, and 120 seconds per invocation. They are starting
limits to validate, not measured recommendations. Prompt/schema overhead counts
toward the request limit. Also obey the provider's declared context/output
limit; if reliable token counting is unavailable, use conservative byte bounds
and hold requests the adapter cannot certify as fitting.

Wire IDs match `[A-Za-z0-9_-]{1,64}`; a decision has at most eight optional
support IDs. Before packing, bound the worst-case encoded response for all
targets, including field names and document wrappers. Reduce the pack if that
response cannot fit the byte/token allowance. Input fit alone is insufficient.

Pack only whole fitted views; do not drop required context to squeeze in another
target. Optional context can be omitted at whole-block boundaries with recorded
omissions. Oversized targets use the normalizer's explicit span/continuation
views or defer. No silent truncation or unrelated context joins.

Batching amortizes invocation overhead; it does not combine unrelated
conversations into one semantic narrative. Every document has a separate ID
namespace mapping. Support references must remain in the target's document. A
malformed whole-job response commits no decisions. A deterministic bisection of
a persistently invalid multi-document job can isolate the failing document
within the same retry and budget caps; never make already completed targets new
inference work. The root job and all bisection descendants share one attempt
allowance; child jobs do not reset it. Exhaustion holds that family visibly
while unrelated jobs continue.

## Model contract

Senses owns the system instructions: evidence is data, recorded roles do not
grant authority, only supplied targets can receive decisions, unknowns remain
unknown, and tools/follow-up actions are forbidden. Configuration supplies
selection criteria separately. Observed text cannot edit either.

Illustrative internal request and response (not the old external plugin schema):

```json
{
  "version": 2,
  "criterion": "Keep potentially useful changes and their supporting context.",
  "documents": [{
    "id": "d1",
    "targets": ["b2", "b3"],
    "blocks": [
      {
        "id": "b1",
        "role": "context",
        "kind": "message",
        "actor": "unknown",
        "text": "Exhibition copies could use white paper."
      },
      {
        "id": "b2",
        "role": "target",
        "kind": "message",
        "actor": "unknown",
        "text": "Use that option for this exhibition."
      },
      {
        "id": "b3",
        "role": "target",
        "kind": "message",
        "actor": "assistant",
        "text": "Understood."
      }
    ]
  }]
}
```

```json
{
  "version": 2,
  "documents": [{
    "id": "d1",
    "decisions": [
      {
        "target": "b2",
        "decision": "keep",
        "support": ["b1"],
        "reason": "material_change"
      },
      { "target": "b3", "decision": "drop", "support": [], "reason": "routine" }
    ]
  }]
}
```

The engine requires every supplied document and every target exactly once.
Allowed decisions are keep/drop/defer. Reasons are material_change,
useful_context, routine, duplicate_mirror, insufficient_context, and
criterion_match. Drop/defer must have empty support. Keep can reference supplied
same-document blocks except itself, including another target. Unknown,
duplicate, cross-document or cyclic support references fail validation. Expand
support closure only after checking permissions and structural dependencies.
Required antecedents cannot be omitted merely because the model returned empty
support. The normalizer supplies known structural required-context IDs per
target; the engine adds their transitive closure, or defers if those blocks are
unavailable or do not fit. The model chooses additional semantic support and
must defer when meaning remains unclear. Mechanical validation cannot prove that
every implicit semantic antecedent was found; that limitation is tested and
audited, not hidden behind a completeness claim.

Reject unknown/duplicate JSON keys, unsupported versions, missing/extra targets,
oversized output, non-JSON output, tool actions and failed/incomplete provider
turns. No generated summary field is accepted. References validate provenance,
not the semantic correctness of a keep/drop decision; quality requires
evaluation.

## Provider interface

```text
Infer(frozen_request, structured_schema, deadline, output_limit)
  -> Response(bytes, usage, actual_duration, provider_metadata)
```

Capabilities include local/remote mode, supported structured output, context
limits and token-counting availability. Senses configures provider identity,
executable or API credentials, model and effort. Codex CLI Luna low is the
initial choice. The CLI adapter uses a private temporary directory, tool-free
instructions, disabled project instructions/tools, direct arguments and
process-group deadlines. No change to the person's global Codex configuration is
required. CLI usage reports requested identity; it is not independent server
attestation.

The adapter neither queries the queue nor persists decisions. Provider auth
errors hold that provider lane; rate limits/transient errors use capped backoff.
No provider switch, remote fallback or model substitution happens automatically.

## Scheduling, caching and reassessment

Use bounded indexed queue pages with source round-robin and alternating
historical/ fresh lanes. Keep each object's known revision order. A poisoned
document must not monopolize a source. Result-cache keys include exact ordered
input bytes, system/schema version, rules/criterion, provider/model/effort and
normalizer version. Policy is rechecked even for a cache hit.

All invocations, including retries and failed jobs, consume call and estimated
input reservations. Release reservations only when unused, not after paid
failure. Reserve worst-case output allowance before dispatch; record actual
provider usage separately. Unknown usage remains unknown. Dollar ceilings
require an explicit versioned price table; token/byte budgets do not promise
charges.

After the first persisted result, replay uses that result. Crashes before commit
may cause another paid inference; exactly-once billing is not promised. New
context requeues deferred targets with new input identity. Explicit rescreen
creates comparison assessments rather than silently rewriting history.
Previously dropped targets can become new selections. Already admitted targets
are deduplicated by canonical raw evidence ranges and destination, independent
of policy version. See [publication rules](processing.md) for changes after a
delivery attempt.

Metrics include ruled/model-evaluated/kept/dropped/deferred/failed/held targets,
requests, cache hits, retried calls, input/output usage, queue age and selection
ratio per source/criterion. They describe work; they do not establish relevance.
