# Reading evidence

Reading does not acknowledge or consume pending work. A page cursor belongs to
its store and freezes its current window; its completed cursor can start the
next window. Current exclusions apply to every page and source lookup.

Raw records that fit are returned inline. An oversized raw record is represented
explicitly by a `raw-reference` item so the page can continue to later records.
It is not silently truncated or treated as absent. This reference works before
normalization and does not require an evidence-block ID.

## Raw body references

A reference item has these fields:

| Field       | Meaning                                         |
| ----------- | ----------------------------------------------- |
| `kind`      | `raw-reference`                                 |
| `id`        | Immutable raw-record ID                         |
| `reference` | URI accepted by `read --source`                 |
| `bytes`     | Length in bytes of the complete stored raw JSON |
| `sha256`    | SHA-256 of those exact JSON bytes               |

The URI format is `senses://raw/ID/SHA256/OFFSET`. `OFFSET` is a nonnegative
decimal byte offset into the stored raw JSON. The reference initially points to
offset zero. Treat the returned continuation as opaque; do not assume a fixed
chunk size.

`read --source URI` returns a bounded JSON response:

| Field      | Meaning                                                |
| ---------- | ------------------------------------------------------ |
| `kind`     | `raw-body`                                             |
| `id`       | The same raw-record ID                                 |
| `offset`   | Start of this chunk in the complete JSON byte sequence |
| `bytes`    | Length of the complete JSON, not the chunk             |
| `sha256`   | Digest of the complete JSON                            |
| `encoding` | `json`: the assembled body is a JSON document          |
| `data`     | Base64-encoded bytes for this chunk                    |
| `next`     | URI for the next chunk, or an empty string at the end  |

Decode each `data` value, concatenate in continuation order, verify the total
length and digest, then parse the assembled JSON as a raw record. Its `data`
field contains the Base64-encoded original source bytes, as with inline records.
Individual chunks need not be complete JSON or UTF-8 strings.

References are identifiers, not access grants. Revocation blocks subsequent
chunks. A mismatched digest or out-of-range offset fails instead of returning
bytes from a different revision. No automatic expiry of retained evidence is
introduced by this format.
