# Strict integer YAML decoding

## 2026-12-20 — Refuse float literals in count and clusters.*.workers (draft PR #46, round run_00mxv100lw_0a2f62335bbe)

**Status:** Landed on the round branch.  **Commits:** `3d6935a`, `29eace3`, and this commit on `strict-int-yaml`. Draft PR: https://github.com/stackrox/kind-ocp/pull/46

### What
- config/resolve.go: after `LoadFile`'s strict decode, a second lenient decode runs the same bytes through `fileGate`, a struct mirroring `File` field-for-field with its two integer fields gated by types that refuse any scalar resolving as a YAML float — decimal point, exponent, leading dot, explicit `!!float` tag. The error names the field and the literal as typed: `count: the literal "2.9" resolves as a floating-point number, not an integer`; the workers path names `clusters.*.workers`.
- config/strictint_test.go: the refusal table (every float spelling — 1.5, 2.9, 1e1, 1.5e3, 1.0, .5, +.5, !!float 2, via alias, via merge key, plus the workers cases — each asserting the quoted literal), integer literals decoding unchanged (2, !!int 2, 0x10, +2, workers: 2), the quoted `"2"` refusal pinned as yaml's own wrong-type error, the Resolve-level wrap naming the file, a golden config asserting every field's exact decoded value, an alias-heavy regression (64 cluster overrides over a 300-deep merge chain: count and every workers value intact), and `TestFileGateMirrorsFileSchema`, a reflection walk pinning the mirror to `File`'s schema.

### Why
yaml.v3's int decoding truncates float scalars silently: `count: 2.9` built 2 clusters and `workers: 1.5` one worker node. Wrong types (string, bool, oversized) were already refused loudly, so floats were the only silent path into an int field. Found by the verify round over increment 3a (2026-12-08, non-blocking); the review round over the landed 3a (2026-12-09) deferred it to this round. The review round over this change then found the first cut — two partial gate decodes — rejecting a valid alias-heavy config the strict decode accepts, which forced the full-mirror design.

### How
One lenient re-decode of the same bytes runs after the strict decode. Running after the strict pass keeps every error yaml itself raises — unknown keys, wrong types, oversized numbers, multi-document files — at its message and precedence; the re-decode exists to refuse what the strict pass silently truncates, and keeps nothing it decodes. The gate schema mirrors `File` in full because yaml.v3 guards against alias bombs as a ratio over the nodes a decode visits: a struct that skips fields visits fewer nodes, so a partial gate rejects alias-heavy files the strict pass accepts. `strictCount`/`strictWorkers` are empty marker types — they refuse `!!float` and accept everything else untouched, since the strict pass has already type-checked it. One type per field: a single decode cannot tell an unmarshaler its path, so each bakes its field name into the refusal message. `TestFileGateMirrorsFileSchema` fails the moment the mirror drops a field. Aliases reach the unmarshaler already resolved, so alias- and merge-key-carried floats are caught without walking the node tree.

### Decisions & trade-offs
- Public API shapes stay untouched (`File.Count *int`, `ClusterOverride.Workers int`, `LoadFile` signature), per the round's non-goals. The gate types are package-private.
- The refuse rule is "resolves as !!float", so `1.0` and `!!float 2` are refused, not just fractional values. Oversized integers, NaN, and .inf already error at the strict decode and keep those messages.
- Quoted `"2"` stays refused as a wrong type (yaml's `!!str` error). Accepting it would loosen the schema beyond this fail-closed round.
- The workers error names `clusters.*.workers` without the cluster key: the round's contract is field + literal as typed, and the single gate decode has no map key to show.
- The gate decodes the file a second time instead of reusing the strict pass's result: `yaml.Node.Decode` cannot enforce unknown-field strictness, and merging the gate into the strict decode would change error precedence for mixed-invalid files.

### Testing / verification
- The refusal and Resolve-wrap tests were red against the truncating decode before the fix and green after; the integer-literal, quoted-refusal, and golden-config tests were green before and after — the golden config is the round-trip proof that valid configs decode to the exact pre-change values.
- The alias-heavy regression was red against the two-pass gate (`clusters.*.workers: yaml: document contains excessive aliasing`, exit 1 from the built CLI) and green against the mirror gate (list exits 0).
- `go test -count=1 ./...` green (47 packages); `make lint` 0 issues. Hermetic: no Docker involved.
- Built CLI battery: `count: 2.9` and `workers: 1.5` fail naming field and literal; `count: "2"`, string, oversized, duplicate-key, unknown-key, multi-doc, `.inf`, `.nan` keep yaml's own errors and exit 1; float-via-merge-key is refused naming count and "1.5".

### Follow-ups
- A future integer field in `File` needs a gate type, a `fileGate` field, and a pair in `TestFileGateMirrorsFileSchema`'s substitution rule.
- PR #46 stays draft; this round never marks it ready, merges, or rebases — the orchestrator owns the merge turn.
