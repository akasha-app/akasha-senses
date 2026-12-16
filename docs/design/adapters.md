# Adding a source

Internal boundary for [collection](collection.md). Start with
built-in Go adapters. Multiple instances of an existing adapter need
configuration only. A new format needs a package and one registration
in the CLI. Adding a package requires rebuilding the binary.
The reference experiment keeps local file discovery shared between its three
decoders; `adapters.go` exercises the `Reader` boundary and atomic page admission
with a non-file fixture. Moving each built-in decoder to its own package is a
production organization task, not a different source protocol.

## What an adapter implements

Register a stable kind and a factory. The factory validates its own
configuration and returns a reader bound to a stable scope. Changing
credentials for the same scope preserves progress. Rebinding a source ID
to a different scope requires explicit migration or a new ID.

```go
type Reader interface {
    Next(ctx context.Context, after Checkpoint, limit Budget) (Page, error)
}
```

The zero checkpoint starts history. Each call reads a bounded portion
of one source. The adapter proposes progress and never commits it.
The core supplies the last committed checkpoint on restart. A reader
must be able to resume in a fresh process. The checkpoint is private,
versioned adapter state. Resolve credentials separately.

| Page field | Contract |
| --- | --- |
| Candidates | Ordered observations with enough provenance for local policy checks |
| Gaps | Unsupported or missing coverage, with an opaque scope and reason |
| Next | Position safe to commit with all accepted content and exclusion decisions |
| More | Further work is available in this pass |

An error discards the page and leaves progress unchanged. A successful
empty page may advance past excluded records. Reject a page that asks to
continue without progress. A gap may advance only with a durable record of
what was missed and how to revisit it. Never skip an unresolved exclusion
check. If a decision spans pages, perform a metadata pass first or defer
the affected scope. Do not stage prohibited bodies on disk.

## What crosses the boundary

Each candidate supplies a stable occurrence identity within its source,
an object identity, the observed change, optional source time and order,
attribution, policy inputs and typed relationships. Include the allowed
representation of the original and proposed target or context spans.
These spans let each adapter preserve structure while the shared screener
handles model limits. References must resolve to permitted revisions.
Removal can carry metadata alone. Mark unavailable information explicitly.

The core assigns opaque public IDs and observation time. It validates
scope, applies exclusion policy and commits evidence, gaps and progress
together. Repeated occurrence IDs with identical content are harmless.
Different content under one occurrence ID is a conflict. A genuine edit
needs a distinct occurrence even when it restores earlier text.

Adapters can narrow what is collected. They cannot grant access, call
the screener, choose a Cortex operation or mark delivery complete. The
core handles reads, scheduling, retries, screening and delivery uniformly.
Unknown policy inputs block the affected content until support exists.

## Pressure test without files

Consider a paginated change feed. Its scope identifies a collection,
its checkpoint contains a continuation token and its occurrence IDs
identify revisions. Pages can overlap. A repeated revision is ignored
even after a restart. An expired token triggers a reported gap and
reconciliation using stable IDs. Never equate token expiry with deletion.
If the source can recover only current state, preserve the historical
gap. This requires no path, byte offset or new delivery command.

## Acceptance criteria

Run a common contract suite for every registration with synthetic data.
Exercise initial history, a fresh reader after interruption, replay,
overlap, exclusion, partial failure, empty pages and stable scope.
Verify a permitted observation reaches the same screening request and
Cortex delivery path without a branch on adapter kind. Keep native
format fixtures and coverage claims with the adapter.

New permission semantics or evidence that cannot be represented as
text with provenance may require extending the shared contract. Make
that change explicit before enabling the source.
