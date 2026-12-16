> Historical design working notes, captured on 2026-12-16. This is not the
> current specification; see [the specification index](../../spec/README.md).

# Acquisition adapters — revision 2

Adapters supply raw data to the collector. Common contextual documents are
produced by the [normalizer](normalization.md), not by an adapter that returns
preselected observations.

## Contract

```text
Fetch(scope, committed_checkpoint, read_budget)
  -> RawPage(records, coverage, next_checkpoint, more)
```

A raw record includes source-native occurrence/revision and object identities,
native order/position, available source time, observed time and original bytes
with envelope metadata/format version. These are acquisition facts.

The adapter owns I/O, discovery, credentials, native revision semantics and its
versioned resume token. It proposes progress. The collector atomically commits
permitted raw content, denial markers, coverage and checkpoint. An error leaves
progress unchanged. Overlap on resume is legal; identical identity/bytes
deduplicates, conflicting bytes hold. Empty pages may advance past explicit
denials. `more=true` without progress is an adapter error.

A source ID binds an immutable scope. Credential rotation preserves that scope.
A different directory/account/feed needs a new ID or explicit migration.
Changing a decoder can replay stored raw data without reacquiring it.

## Initial sources

| Kind        | Raw acquisition                                             | Continuity                                     |
| ----------- | ----------------------------------------------------------- | ---------------------------------------------- |
| Claude Code | Complete native JSONL records and session metadata          | Generation, file position and native UUIDs     |
| Codex       | Complete native JSONL records and session metadata          | Generation, position and native event/call IDs |
| Markdown    | Stable original UTF-8 revisions and observed removal events | Source scope, object path, revision sequence   |

An unfinished JSONL tail waits. A rewritten prefix records discontinuity and
preserves unchanged occurrences before a new generation. A/B/A are three
document revisions. Repeated unchanged scans add nothing. Deletion requires
complete successful enumeration; unavailable roots and partial pages cannot
delete anything. Renames are removal/addition unless native identity proves
continuity. File mtime is not the described event's time.

Include unattended and child runs. Preserve known lineage, never infer it from
equal text. Non-file feeds use the same contract with private native tokens.

## Admission before persistence

Raw acquisition does not grant permission to retain every byte. Scope exclusions
run before opening sources where possible. Content/tool policy uses a
side-effect-free inspector associated with the format decoder. It parses
ephemeral bytes and recorded dependencies, not relevance.

Store only permitted raw payload spans and safe envelope metadata. A compound
record containing a denied component cannot be retained whole. Preserve
permitted components with native offsets and explicit gaps, or hold the compound
record when safe separation is impossible. Unknown policy dependencies hold
content without persisting its body. Minimal opaque progress/denial markers may
remain.

Check all available session locations relevant to path exclusions before body
admission. A denied tool call denies its result. An unmatched result waits for
the call's policy outcome; irrecoverable absence becomes a coverage hold. Do not
retain credentials or private reasoning. Skip symlinks and Akasha's own data
tree. Pattern matching is not a universal secret detector.

## Registration and tests

Keep Go source-specific implementations in `internal/adapters/claude.go`,
`codex.go`, `markdown.go`, and future source files, with source-specific tests.
Shared interfaces and the explicit registration table have their own files.
Collection orchestration lives in `internal/collection`; the root executable
does not contain parsers. Format-specific normalization implementations will
live under `internal/normalization` separately from acquisition.

The current prototype now follows this physical layout, but its adapter
`Context` still exposes the old observation/admission state. That compatibility
boundary must be replaced by the raw-data contract when implementing revision 2.

A source registration binds acquisition factory, policy inspector and
normalization strategy. Parsers may be shared; state ownership is not. No
adapter invokes inference, constructs Cortex batches or marks screening done.

Contract fixtures cover initial history, fresh-process resume, overlapping
pages, denial, partial failure, empty progress, scope conflicts, rewrites and
incomplete enumeration. A non-file feed must reach the same
normalization/screening/export path without source-kind branches in those
engines.
