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
kindocp carried the round's densest single-package commentary (1,527
lines across six files) and the invariants most dangerous to over-trim
— the delete proof's refusal ordering — so it went first to surface
the bar's judgment calls where a restoration would be cheapest.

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

## 2026-12-21 — Increment 2: internal/layers (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- All 32 `internal/layers/**/*_test.go` files swept to the round's
  bar: 2,368 comment lines → 1,947 (475 deleted, 48 added; every
  changed line a comment or a cut trailing comment's whitespace).
  No Test renames, no case-label folds, no Makefile change.
- The seven increment-1 gate findings folded in: five kindocp
  comment rescopes (the seedManagedRecord clause re-anchored, the
  lifecycleOnlyProvisioner name-unpack cut, the damaged-record
  invariant narrowed to "the probe does not decode records", the
  duplicated wrong-context hazard kept once, delete_proof's
  validation scope bounded to the selected context's entries,
  preflight's mirror-override claim scoped to digest preflight's
  resolver), plus the worklog's Why rewritten to state increment 1's
  motivation.

### Why
internal/layers held the tree's largest test-commentary mass (2,368
lines across 32 files) and the patterns most remaining files repeat
— fake apiservers, per-layer registryimages/render/verify suites —
so sweeping it second cuts the biggest block and sets the pattern
for the increments behind it.

### How
- Cut wholesale: helper/const doc comments that unpacked their
  names, knob-use sites that restated the struct-field comments,
  assert-message rephrases, fixture narration the literal carried,
  section headers over self-evident asserts, and within-file repeats
  of a why stated at a more load-bearing site (the routeshim
  sweep-phase comments, the monitoring proof-answer reset note kept
  once).
- Fixed two pre-existing defects the sweep's own bar demands: the
  daemonResyncWorld doc misanchored on podsGVR (machineconfig) and
  a doubled doc comment on healthy (serviceca).
- Trimmed, not cut, where narration and why shared a block: the
  file headers (machineconfig verify_test, serviceca verify_test,
  monitoring's fakeAPIServer), managedAtImages, convergedWorld, the
  configopenshift CRD-endpoints note, and TestCatalogServerPodShape.
- Kept: every pinned invariant, fake-fidelity note, calibration
  derivation, frozen-probe provenance (the CDN 618 replay, the
  recorded upstream fixtures, the PoC-ported asset pins), and
  table-case whys.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l internal/layers/` empty; TestCIContractHolds green.
- Whitespace-normalized token audit over all 22 changed files:
  every diff is comments-only — no directive, assertion, literal,
  or coverage change.
- Doc-comment misanchor check (leading subject token vs declared
  name) over all 32 files: clean.

### Follow-ups
- Increments 3–9 per PLAN §7's round item.
