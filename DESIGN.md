# Human Eye Filter design

`Human Eye Filter` is not a command rewriter. It is an output reducer.

The long-term target is to accept output from many common developer tools and
return a smaller representation without losing the lines that matter for
debugging or decision making.

## Strategy

Do not build reducers around tools. The pipeline looks only at repeated patterns
in the output text and applies a filter only when the result is shorter.

Current minimal filters:

- `RepeatedLine`: collapse consecutive identical lines.
- `PathLineGroup`: collect search matches by file when every line is a match.
- `DirectoryGroup`: group file listings under a shared directory.
- `SequentialRange`: collapse consecutive numeric runs such as `001..020`.
- `CommonPrefix`: alias long prefixes shared by many lines.
- `DictionaryToken`: alias repeated long paths, URLs, IDs, and GUIDs.
- `BoundedSample` selects distinct diagnostics and focus matches from normalized input when the reduced output still exceeds the budget. Nearby lines and both ends share the remaining sample space in original order.

The line and Unicode character limits include any summary. The final newline is excluded.
When raw input exceeds the byte budget, keep the beginning and end and mark the gap.
Neither the input buffer nor the final sample guarantees that all diagnostics survive.

Add new filters only when they describe an output pattern, not a command or tool.
## Future local agent layer

A local agent can be added later, but it should sit behind the reducer. The
cheap deterministic reducers should run first. A local agent should only see
already-short output or a bounded raw excerpt.

Good use cases for a local agent:

- naming repeated error families
- selecting which raw section should be opened next
- mapping tool-specific noise to known causes

Bad use cases for a local agent:

- reading unbounded logs
- replacing deterministic grouping
- making command execution decisions in MVP

## Raw retention

The MVP does not maintain a raw output database. If raw retention is needed,
add explicit `--save-raw <path>` later rather than hidden caching.
