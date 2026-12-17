# Current scope and limitations

Senses currently supports local UTF-8 file sources on Linux and macOS. A source
file must be stable and no larger than 16 MiB. Larger sessions and unsupported
native records are coverage limitations, not silently complete acquisition.

Context is bounded within a source object and its policy boundary. Full
cross-file fork/mirror reconciliation, arbitrary child-session lineage and
semantic document diffs are not supported. Open views are available immediately;
the reserved idle-watermark setting does not currently delay processing.

The built-in inference adapter is Codex CLI. Byte budgets include known prompt
and schema overhead plus transport headroom; they are not exact token metering,
cost predictions or a guarantee for every provider context limit. Automatic
batch bisection is not implemented.

The storage quota accounts for retained bodies and exported Markdown, not all
SQLite indexes, journals or filesystem allocation. Additional disk headroom is
required. There is no automatic retention, legacy-store migration, upgrade
reconciliation or retraction of already delivered Cortex memories. Older
compound tool results with incomplete call guards are withheld from further use
rather than treated as policy-safe.

Generated fixtures and candidate-bound experiments do not establish personal
activity usefulness, long-term relevance or sustained model throughput. The
real-data utility comparison is incomplete.
