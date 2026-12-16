# Native format coverage

> Historical revision-1 decoder coverage, not the revision-2 normalizer
> contract. The
> [new normalization design](experiments/design-20261216/normalization.md)
> explicitly separates raw acquisition, host roles, contextual documents and
> selection.

The local envelope audit is `evaluation/native-shapes.json`: three recently
modified files per client, Claude Code 2.1.347 and Codex CLI 0.177.4. It records
only counts, record/block type names and metadata-key presence. It does not copy
transcript text, paths, session IDs, arguments or outputs. The fixtures use the
observed envelopes with invented identities and facts.

| Format      | Primary supported text representation                                                                                                                                                                  | Known omissions / gaps                                                                                                                                                                                              |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `user` and `assistant` message strings; `text`, `tool_use.input` and `tool_result.content` blocks; call IDs, UUID/parent UUID, cwd, timestamp, sidechain flag                                          | `thinking` / `redacted_thinking` are intentionally omitted. Metadata/mirror records listed in `formats.go` are counted. Attachments, images, unknown blocks and unsupported summary envelopes report coverage gaps. |
| Codex       | `response_item` messages with input/output text; function-call arguments/output; custom-tool input/output; call IDs; session/turn cwd, session identity, origin, timestamp and available fork identity | `event_msg` mirrors and world/token metadata are counted as omissions; reasoning is deliberately omitted. Unknown primary items report coverage gaps.                                                               |
| Markdown    | Regular UTF-8 `.md` files, full observed revisions including empty text and A/B/A, observed removals after complete enumeration                                                                        | Symlinks are skipped. Unstable, invalid UTF-8, inaccessible or oversized files report gaps. Unobserved edits cannot be reconstructed.                                                                               |

No omission silently becomes human speech. A Claude user envelope is labeled
`user-envelope`; Codex user messages remain `unknown` because injected content
can share that role. Tool results remain `tool`. A result cannot establish that
a person saw it or agreed. Same-file call IDs are paired; unmatched results are
held. Native-ID-proven copied Claude sidechain events are inherited context,
rather than new target events. Missing Codex copied-history lineage remains
unknown; there is no claim to reconstruct every native subagent ancestry.

For sessions, a complete prefix is examined for all available working
directories before any body is admitted. Incomplete trailing records wait for
another scan. Malformed records do not advance evidence progress. Rewrites
retain the unchanged prefix and report a gap; zero-byte truncation is an
observed discontinuity. Later restoration is a new generation. Evidence identity
includes source, generation and position; equal text at a distinct occurrence is
not a duplicate.

Coverage is deliberately bounded by these declared text mappings. This milestone
does not claim to ingest every payload the clients have ever emitted. Adding an
unknown format requires fixtures and an explicit coverage update; it cannot
silently broaden what is sent to a remote classifier.
