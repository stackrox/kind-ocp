# Strict integer YAML decoding

## 2026-12-20 — Refuse float literals in count and clusters.*.workers (draft PR #46, round run_00mxv100lw_0a2f62335bbe)

**Status:** Landed on the round branch.  **Commits:** `3d6935a` + this commit on `strict-int-yaml`. Draft PR: https://github.com/stackrox/kind-ocp/pull/46

### What
- config/resolve.go: `LoadFile` re-decodes the file's two integer fields through a private `strictInt` unmarshaler that refuses any scalar resolving as a YAML float — decimal point, exponent, leading dot, explicit `!!float` tag. The error names the field and the literal as typed: `count: the literal "2.9" resolves as a floating-point number, not an integer`; the workers path names `clusters.*.workers`. The values the re-decodes produce are discarded.
- config/strictint_test.go: the refusal table (1.5, 2.9, 1e1, 1.0, .5, !!float 2, float-via-alias, and the workers cases), integer literals decoding unchanged (2, !!int 2, 0x10, +2, workers: 2), the quoted `"2"` refusal pinned as yaml's own wrong-type error, the Resolve-level wrap naming the file, and a golden config asserting every field's exact decoded value.

### Why
yaml.v3's int decoding truncates float scalars silently: `count: 2.9` built 2 clusters and `workers: 1.5` one worker node. Wrong types (string, bool, oversized) were already refused loudly, so floats were the only silent path into an int field. Found by the verify round over increment 3a (2026-12-08, non-blocking); the review round over the landed 3a (2026-12-09) deferred it to this round.

### How
Two lenient re-decodes of the same bytes run after `LoadFile`'s strict decode, one per field path so the error carries the field name. Running after the strict pass keeps every error yaml itself raises — unknown keys, wrong types, oversized numbers — at today's message and precedence; the re-decodes exist only to refuse what the strict pass silently truncates. Aliases reach the unmarshaler already resolved, so alias-carried floats are caught without walking the node tree.

### Decisions & trade-offs
- Public API shapes stay untouched (`File.Count *int`, `ClusterOverride.Workers int`, `LoadFile` signature), per the round's non-goals. `strictInt` is package-private: the `config.Duration` custom-type precedent without exporting a type.
- The refuse rule is "resolves as !!float", so `1.0` and `!!float 2` are refused, not just fractional values. Oversized integers and NaN already error at the strict decode and keep those messages.
- Quoted `"2"` stays refused as a wrong type (yaml's `!!str` error). Accepting it would loosen the schema beyond this fail-closed round.
- The workers error names `clusters.*.workers` without the cluster key: the map decode loses the key, and the round's contract is field + literal as typed.

### Testing / verification
- The refusal and Resolve-wrap tests were red against the truncating decode before the fix and green after. The integer-literal, quoted-refusal, and golden-config tests were green before and after — the golden config is the round-trip proof that valid configs decode to the exact pre-change values.
- `go test ./config/...` green; `make test` green (47 packages); `make lint` 0 issues. Hermetic: no Docker involved.
- Built CLI: `--config` with `count: 2.9` fails naming count and "2.9"; `workers: 1.5` fails naming the workers path and "1.5"; `count: "2"` keeps yaml's `!!str` refusal; a valid config loads and `list` succeeds.

### Follow-ups
- A future integer field in `File` needs its own pass in `refuseFloatLiterals`; the `strictInt` gate itself is reusable as-is.
- PR #46 stays draft; this round never marks it ready, merges, or rebases — the orchestrator owns the merge turn.
