# Test-file commentary sweep

The 2026-12-18 production-code trim (PR #38) left the test files'
commentary untouched; this file records the round that sweeps every
`*_test.go` file against the stricter bar. The round's bar and
increment checklist live in PLAN §7's round item.

## 2026-12-21 — Increment 1: kindocp (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- All six `kindocp/*_test.go` files swept to the round's bar:
  1,527 comment lines → 919 (974 lines deleted, 366 added; every
  changed line a comment, trailing comment, blank, or gofmt
  realignment).
- One `t.Run` case-label fold in delete_proof_test.go ("the kind
  shape proves and deletes" → "kind's exact export shape proves and
  deletes", carrying the cut comment's definition of the shape). No
  Test-function renames, so no SHARD_N_TESTS/PROOF_TESTS change.

### Why
The objective's bar: tests are held stricter than production —
comments that restate the test name/case label or narrate visible
fixture facts are findings; only pinned invariants, encoded hazards,
and calibration derivations survive.

### How
- Cut wholesale: helper/const doc comments that narrated their
  bodies, scene-setting blocks whose asserts and error messages
  already said the same thing, history narration ("the review asked",
  "first shipped with", "the old design would"), and per-subtest
  repeats of a why stated once at a more load-bearing site (the
  pairing hazard, the record-less-cache provenance, the macOS /var
  note, the concurrent-wave mutex why — kept once each, at the
  fakeProvisioner declaration and the first hazard site).
- Kept, compressed where mixed with narration: file and Test doc
  comments stating the invariant the suite pins (the delete proof's
  refusal ordering, the two-read cache-verdict window, the moved-root
  refusals, the pre-readiness publish), fake-fidelity notes (kind's
  lock-file and parent-dir behavior, client-go reactor precedence,
  the fake tracker ignoring UID preconditions), calibration
  derivations (aliasBomb's guard-tripping size, the corrupt-count
  classifier derivation, the 2^16 truncation case, deadline
  budgets), and deliberate-absence markers (no faked proofClientset).
- `main_test.go`'s TestMain comment cut: internal/testscratch's
  package doc is canonical and lists this package among its callers.

### Decisions & trade-offs
- Over-trim is the round's expected failure mode and the gates can
  restore; where a comment mixed a keep-class why with narration,
  only the why was kept, rewrapped to the file's column style.
- A comment family repeated across a file keeps one copy at the most
  load-bearing site rather than one per subtest; cross-file dedup is
  increment 9's pass, so cross-file families (the TestMain comment)
  were handled only where the canonical home already exists.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l kindocp/` empty; TestCIContractHolds green.
- Raw-diff audit (`git diff --no-ext-diff`): every changed line is a
  comment, trailing comment, blank, gofmt realignment, or the one
  t.Run label — no assertion, literal, or coverage change.

### Follow-ups
- Increments 2–9 per PLAN §7's round item.
