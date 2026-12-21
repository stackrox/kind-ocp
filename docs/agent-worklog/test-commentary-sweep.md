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
- The seven increment-1 gate findings folded in: six kindocp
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

## 2026-12-21 — Increment 3: internal rest (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- All 43 `internal/**/*_test.go` files outside internal/layers swept
  to the round's bar: 1,776 comment lines → 1,459 (381 deleted, 58
  added; every changed line a comment, a blank, or a
  trailing-comment strip's code line). No Test renames, no
  case-label folds, no Makefile change.
- The increment-2 record corrected in PLAN §7 and above: six kindocp
  comment rescopes, not five — seedManagedRecord,
  lifecycleOnlyProvisioner, damaged-record, wrong-context,
  delete_proof, preflight — which with the worklog's Why make the
  seven findings.

### Why
internal/ outside layers held the round's third-largest commentary
mass (1,776 lines across 43 files) in the packages every other part
of the tree composes — the state tree's safety proofs, the kube
client boundaries, the registry digest probe, the CLI command tree —
so sweeping it third keeps those canonical contract statements honest
before tools/ and test/integration lean on them.

### How
- Cut wholesale: helper/const doc comments that unpacked their names
  (fake builders, path-key functions, trailing-answer wrappers),
  file-header indexes whose Test docs each carried their piece
  (catalog, digestcheck, fetcher, the three crane files), Test docs
  restating their Test names (cancelled-context, refuses-missing-
  inputs, keeps-stderr), assert-message rephrases, within-file
  repeats of a why stated at a more load-bearing site (the 0500
  staging trick, the /collect disclosure note, the deadline-vs-
  interval poll note), and history narration ("the review gate's
  finding", "a prior revision", "the old comma-joined format").
- Trimmed, not cut, where narration and why shared a block: the
  verified-delete refusal whys (consequence tails dropped), the
  platform-signer note (its field-comment repeat dropped), the
  mid-body TLS fixture note, the empty-kubeconfig loader block, and
  p-2/p-3's probe-visibility hazard (the literal-carried halves
  dropped).
- Kept: every pinned invariant (the before-use refusals, the
  tree-pinning/moved-root/replace-refusal families, the profiles
  empty-200 semantics, the ext4/APFS pin-identity note, the
  racy-controller regression), fake-fidelity notes (client-go reactor
  UID assignment, the frozen deadline context, the macOS /var and
  UTF-8 filesystem facts), calibration derivations (the 8-byte
  RLIMIT_FSIZE, Central's 1.5 MiB answers, poll-interval budgets),
  frozen provenance (Docker 28.1.1's zero-exit rm, the nightly
  testlog failure 49682070538, client-go v0.37.4's loader fallback),
  and table-case whys.
- The TestMain comments in internal/cli, internal/state,
  internal/fscheck, internal/provider/kind, and internal/verify/
  stackrox were cut on increment 1's precedent: internal/testscratch's
  package doc is the canonical home and lists each package among its
  callers. internal/fscheck's kept only its import-cycle clause, a
  fact that doc cannot carry.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l internal/` empty; `GOOS=darwin go vet
  ./internal/fscheck/` clean for the darwin-tagged ACL file;
  TestCIContractHolds green.
- Token-level audit (go/scanner with comments dropped) over all 29
  changed files: identical token streams — no directive, assertion,
  literal, or coverage change.

### Follow-ups
- Increments 5–9 per PLAN §7's round item; the increment-2 gates'
  carried findings (kindocp/delete_proof's unselected-entries clause,
  the machineconfig/serviceca fixture notes, the
  configopenshift/openshiftapicrds/nodelabels doc-copy family) wait
  for increment 9's dedup pass or the next increment touching those
  files.
- The increment-3 gates' carried P3 findings, none in tools/, for
  increment 9's dedup pass or the next increment touching the file:
  (1) internal/centralapi/centralapi_test.go:73-75
  TestDoSurfacesNonOKAnswers doc — keep only the why, drop the
  doc-anchor encroachment and name-restatement; (2)
  internal/provider/kind/kind_tls_integration_test.go:289-291
  hasClusterLabelFilter — drop the name-unpack clause, keep the
  daemon-side-filtering why; (3)
  internal/state/state_test.go:1656-1657 — drop the
  label-restating sentence, keep "Renames preserve identity" +
  "refusals must target replacements, not restores"; (4)
  internal/kube/wait_test.go:253-267 — make the existing
  parallel-CRD note cover both retry fixtures' 1,500 ms rationale,
  timeouts unchanged; (5)
  internal/verify/compliance/compliance_test.go:152-155 — delete
  the helper doc repeating lines 63-69.
- Round-level note (carried from triage): the "TestName pins Y:"
  doc-anchor prefix is uniform across swept packages including
  approved increments 1-3; if the round folds it away, increment 9
  is the venue, applied round-wide.

## 2026-12-21 — Increment 4: tools (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- All 31 `tools/**/*_test.go` files swept to the round's bar:
  2,573 comment lines → 1,951 (952 deleted, 328 added; every changed
  line a comment, a blank, or a gofmt realignment). No Test renames,
  no case-label folds, no Makefile change.

### Why
tools/ held the round's fourth-largest commentary mass in the
packages that police the repository's own pins — check-pins' canned
fixtures and mutation tables, the regeneration command path, the
release workflow contract, and the install/quickstart prose the
README pins — so sweeping it after internal/ holds the gate's own
test corpus to the bar before test/integration's shards lean on it.

### How
- Cut wholesale: file-header indexes whose Test docs each carried
  their piece (releasetags, existence; the two workflow-contract
  headers trimmed to their boundary and fail-closed facts), helper
  doc comments that unpacked their names (the per-checker result
  runners, URL builders, fixture renderers), Test docs restating
  their names, their tables, or their assert messages
  (install_test.go's per-scenario docs, the checkers' shape-table
  enumerations), within-file repeats of a why stated at a more
  load-bearing site (the synthetic-bodies-cannot-hash family kept
  once at cannedSourcesTransport; the alias, duplicated-key, and
  1e309 families kept in regenerate's TestRun and dropped from its
  TestUpdateObjects legs; workflow_test's `017`/`17` and yaml.v3
  coercion facts kept at ciFacts and workflowJobShape), and gate or
  AC history narration ("increment 4's", "the security gate's
  finding on 654b085", "(AC-1.2)", "an earlier version of the
  parser").
- Fixed pre-existing defects the bar demands: existence_test.go's
  fixtureManifestURLs doc sat on the fixtureProbe type (re-anchored
  onto the function); install_test.go claimed the platform-mapping
  fixture's newest tag was v0.2.0 (it is v0.4.0); report_test.go
  claimed no checker had landed (nineteen are wired); binding_test.go
  dated its drift shape "today's live state" (the shape kept, the
  dating dropped); the serviceca/machineconfig headers carried
  origin-CI-era retirement narration (dropped, the boundary facts
  kept).
- Kept: every pinned invariant, fake-fidelity note, calibration
  derivation, frozen provenance (the recorded OKD graph and its
  re-recording rules, cli/cli v2.60.0 and git/git v2.45.0, the
  pinned-clock header values), table-case whys, and the recipe
  hazards (SIGPIPE/pipefail, `set -e`'s `&&` exemption, curl's 22 as
  the gate, the zsh INTERACTIVE_COMMENTS parse).

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l tools/` empty; TestCIContractHolds green.
- Token-level audit (go/scanner with comments dropped) over all 31
  changed files: identical token streams — no directive, assertion,
  literal, or coverage change. The audit caught three mid-pass
  editing slips (a renamed variable, deleted assert blocks) that
  were reverted before commit.
- Doc-comment misanchor check (leading subject token vs declared
  name) over all 31 files: clean.

### Follow-ups
- Increments 5–9 per PLAN §7's round item.

## 2026-12-21 — Increment 5: test/integration (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- 20 of the 22 `test/integration/*_test.go` files swept to the
  round's bar: 2,402 comment lines → 2,053 (558 deleted, 209
  added; every changed line a comment or a moved comment's
  blank). airgap_test.go and compliance_test.go were already at
  the bar and are untouched. No Test renames, no case-label
  folds, no Makefile change.
- Four misanchored doc comments re-anchored: ci_contract's
  goTestTargets doc sat on the goTestTargetSpec type and its
  workerJobs doc on the logoutPreRun const;
  failure_diagnostics' serveDiagAPI doc sat on newDiagTLS and
  its plantKubeconfig doc on diagKubeconfig (plantKubeconfig
  itself had no doc). olmdigestmapguard's FetchManifest doc
  (a cross-reference to internal/kube) is qualified to
  kube.FetchManifest so it cannot read as a doc anchor.
- One stale claim fixed: ci_contract's mutationWorkers doc said
  "three workers"; the fixture carries four.

### Why
test/integration is the round's fifth mass and the CI contract's
own corpus — the shard partition, the deadline hierarchy, and the
three untagged statics files every `make test` run executes — so
sweeping it holds the suite that polices the repository's own
gates to the bar before test/publicapi and examples lean on it.

### How
- Cut wholesale: the staging/git-mv provenance in the two
  workflow-guard headers (the operative placed-file and
  fail-closed facts kept, increment 4's review precedent), the
  header indexes enumerating what each assert and mutation case
  already carries (ci_contract's three-probe and job-set
  paragraphs, selftest's contract and execution-test indexes),
  helper docs unpacking their names or bodies, assert-message
  rephrases and within-file repeats (the kind-List-ignores-context
  triple kept once at captureFailureDiagnostics, the
  only-a-NotFound-proves-absence pair once at the refusal table),
  and history narration: review probes ("the review's probe"),
  roadmap/increment provenance ("the MCO roadmap item's increment
  2"), AC tags, "(must-1)", "the old two-grep assert", "before the
  fix", "the flake's timing", stale step numbers (6/8, 1/4/5/6,
  1/4/6/7 — all cut bare, text kept).
- Trimmed, not cut, where narration and why shared a block: the
  fixture-provenance constants and their re-pick rules, the
  daemon-preflight calibration chain, the publication-posture
  tests' dense contracts — each kept at its load-bearing site.
- Kept: every pinned invariant (the probe-before-delete ordering,
  the pull-status priority chain, the shard partition property),
  frozen provenance (recorded run IDs, the 2026-12-14 refuted
  diagnosis, fixture digest derivations), fake-fidelity notes
  (kind's lock-file and List semantics, the sub-make environment
  scrub), table-case whys, and the deliberate-absence markers.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49
  packages); `gofmt -l test/integration/` empty;
  TestCIContractHolds and the whole untagged contract set green
  (the shard partition needs no Makefile change — nothing was
  renamed).
- Token-level audit (go/scanner with comments dropped, directive
  set compared) over all 20 changed files: identical token
  streams. Doc-comment misanchor check (block-leading identifier
  token vs declared name) over all 22 files: clean. The Docker-gated
  22 files cannot run here; the audit plus both vet configurations
  is the per-file evidence, per the round's triage guidance.
- The audit caught one mid-pass editing slip (a const moved instead
  of its doc, redeclaring logoutPreRun) — reverted and redone as a
  comment-only move.

### Follow-ups
- Increments 6–9 per PLAN §7's round item. The increment-4 gates'
  carried P2/P3 findings (all in tools/) still wait for increment
  9's dedup pass or the next touch of their files.

## 2026-12-21 — Increment 6: test/publicapi (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- Both test/publicapi/*_test.go files swept to the round's bar: 72
  comment lines → 35 (every changed line a comment, a blank, or a
  trailing-comment strip's code line). No Test renames, no case-label
  folds, no Makefile change.

### Why
test/publicapi is the public API surface's own smoke suite — the
package whose discipline is importing only the public packages — so
it is swept before the examples/ fixtures that lean on the same
embedding patterns.

### How
- Cut: main_test.go's TestMain comment (internal/testscratch's
  package doc is canonical and lists this package among its callers,
  the increment-1/3 precedent); helper docs unpacking their names
  (labeledLayer, imageObserverLayer, findCheck) and their fields
  (verifyCacheFn/verifyLoadFn, loaded's format note); Test docs
  restating their names, bodies, or assert messages
  (TestPublicAPILifecycle's whole doc, TestPublicAPILayerSettings's,
  the verify-environment block whose error messages already say "only
  Apply gets one (Verify leaves no state behind)", the mutation
  marker under TestPublicAPIClientSnapshotsConfig); within-file
  repeats kept once at the load-bearing site (the cross-cluster SKIP
  block comments cut at both sites — the `continue` pointers and the
  asserts carry them; the loader-binding why kept at
  labeledLayer.Apply, cut at its assert).
- Trimmed: the package doc (the import list carries the four public
  packages), smokeProvisioner's and fakeAPIServer's fidelity notes
  (their visible halves dropped), lifecycleOnlySmoke to its scenario
  why, TestPublicAPILifecycleOnlyProvisioner to the pluggability pin
  (the "a layer that needs one refuses to run" clause dropped: the
  canonical home is layers/layer.go's LoadImage field doc, and this
  test registers only the observer, which needs no loader),
  smokeConfig to its CLI-resolution why, settingsLayer to its
  defaults-first fidelity note (the `// the layer's default` repeat
  cut).
- Kept: the delete path's verified-removal contract, the
  symlinked-tmp HasSuffix hazard, the caller-supplied-registry why,
  the empty-pin and cluster-bound-loader markers at labeledLayer.Apply,
  the `continue` pointers, and the snapshot and unsafe-prefix hazards
  on their Test docs.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l test/publicapi/` empty; TestCIContractHolds green.
- Token-level audit (go/scanner with comments dropped) over both
  changed files: identical token streams — no directive, assertion,
  literal, or coverage change. Doc-comment misanchor check: clean.

### Follow-ups
- Increments 7–9 per PLAN §7's round item.

## 2026-12-21 — Increment 6 rework: the lifecycle-only test's true coverage (review, round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- TestPublicAPILifecycleOnlyProvisioner's doc claimed the embedding
  "still creates, verifies, and deletes clusters". The test ends
  after Create and Verify; every Delete in the file runs against the
  image-capable smokeProvisioner. The doc now states only the
  invariant the test guards: a lifecycle-only provisioner creates
  and verifies clusters when its layers need no image loader.
- The two P3s the gates routed to this file's next touch folded in:
  smokeProvisioner's doc keeps only the fidelity why (its kubeconfig
  must reach a real HTTP server speaking enough of the nodes API for
  client-go — the wiring is visible at Create and the kubeconfig
  renderer), and labeledLayer.Apply's loader-bound comment is cut
  (the prov.loaded assertion already pins the binding). 34 comment
  lines remain.

### Why
Review P1 on b5479d5: a comment claiming coverage the test does not
provide is the false-prose class the sweep exists to remove. No
coverage change rides the fix — the doc shrank to the truth, per the
review's instruction.

### Testing / verification
- `go build ./...`, `go vet ./test/publicapi/`, `gofmt -l` empty;
  `go test -count=1 ./test/publicapi/` green.
- Token audit vs b5479d5 (go/scanner, comments dropped): identical
  token streams — comments-only.

### Follow-ups
- Increments 7–9 per PLAN §7's round item; the remaining carried P3s
  (the doc-anchor family, the repeated `continue` pointers) stay
  parked for increment 9.

## 2026-12-21 — Increment 7: examples (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- All 14 `examples/**/*_test.go` files swept to the round's bar:
  1,099 comment lines → 789 (every changed line a comment, a blank,
  or a comment rewrap). No Test renames, no case-label folds, no
  Makefile change.

### Why
examples/ is the round's last large mass — the StackRox recipe's
security posture notes, the Strimzi driver's regression provenance,
and the workload gate's refusal rationale — so it closes the biggest
block left before the assets/config/layers remainder and
increment 9's dedup.

### How
- Cut wholesale: the file-header indexes (catalog's and the workload
  objects' whole; proof's folded into its helper docs; gate's trimmed
  to its two unique whys — the division with the in-memory policy
  table and the no-SSA modeling boundary), helper/const docs
  unpacking their names (the path helpers, fixture builders, call
  indexers, map wideners), Test docs restating their bodies or
  assert messages (the olm waits' "proves the X wait" family, the
  catalog assembly, drift, and pin-shape enumerations), within-file
  repeats kept once at the load-bearing site (the server-side
  filtering why at poolsList, the benign-foreign-field fact at
  convergedWorld), the "The P1's own shape" gate-provenance case
  comment, and the "restored" dating in strimzi's help-path doc (the
  regression it introduced stays).
- The three TestMain comments cut (examples/stackrox, examples/strimzi,
  examples/strimzi/proof) on the increment-1/3/6 precedent
  (internal/testscratch's package doc lists all three packages among its
  callers).
- Trimmed, not cut, where narration and why shared a block:
  fakeDeployment's blind-spot doc, the binding-gate matrix's respin
  hazard, kafkaClusterReady's regression provenance (the two live
  observations and the bytecode read), the retained-field security
  docs, fixtureCSV's and poolPins' fidelity notes, and the
  cross-cluster listener's advertisement why.
- Kept: every pinned invariant, fake-fidelity note, calibration
  derivation (testBudgets, retryBudgets, the ConfigMap 1 MiB budget
  and its headroom margin, OLM's 420/3600 deltas), frozen provenance
  (Strimzi's Util.parseMap semantics, helm v4.3.1's CSV -f parsing,
  the pool-list 404-skip regression, the operator's
  status-before-rerender window), table-case whys, and the no-echo
  security disciplines.
- One misanchored doc re-anchored: helmRunner's -f-ordering doc sat
  on TestUpgradeInstallOrdersValuesFiles.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l examples/` empty; TestCIContractHolds green (nothing was
  renamed, so the shard partition needs no Makefile change).
- Token-level audit (go/scanner, comments dropped) over all 14
  changed files: identical token streams — no directive, assertion,
  literal, or coverage change. Doc-comment misanchor check over all
  14 files: the one finding above, fixed. The per-file token audit
  caught two mid-pass editing slips (a TestMain and a Test function
  briefly removed with the comments above them) — both restored
  before commit; the final diff is comments-only.

### Follow-ups
- Increments 8–9 per PLAN §7's round item; the carried P2/P3s from
  the earlier increments' gates still wait for increment 9 or the
  next touch of their files.

## 2026-12-21 — Increment 7 rework: the declared-deployment doc's true coverage (review, round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- fixtureCSV's doc claimed the declared-deployment test compares the
  fixture's runtime inputs against the live operator. The test checks
  the typed result of ValidateManifests against fixture values; the
  live comparison is the rollout wait's, in
  examples/strimzi/olm/waits.go. The comparison clause now lives
  once, on TestValidateManifestsCarriesTheDeclaredDeployments's doc,
  which lists the typed runtime inputs the test checks — container
  names, the env entries and their valueFrom-vs-literal split,
  envFrom, volumes, volume mounts — never "every declared field". No
  coverage change rides the fix.
- TestValidateManifestsRefusesDriftedPins's doc is cut: pure name
  restatement, with each refusal's why already carried by
  ValidateManifests's own doc and the assert messages (the concise
  gate's next-touch finding for this file, folded in).
- Records corrected with this commit: PLAN §7's increment-7 line and
  the increment-7 entry above say three TestMain comments were cut
  (proof's is the third); the increment-6 rework clause takes the
  end-state form; the increment-7 Why drops its false "only suite
  never trimmed" claim.

### Why
Review P1 on a91c5d8: a comment claiming coverage the test does not
provide is the false-prose class the sweep exists to remove. The doc
shrank to the truth, per the review's instruction.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l examples/` empty; TestCIContractHolds green.
- Token audit vs a91c5d8 (go/scanner, comments dropped) over
  catalog_test.go: identical token streams — comments-only.

### Follow-ups
- Increments 8–9 per PLAN §7's round item. gate_test.go's "no
  network" phrase and within-file repeats, and the name-restatement
  lead-ins in driver, helm, and waits tests, stay parked for
  increment 9's dedup pass as the gates routed them.

## 2026-12-21 — Increment 9 rework, round 5: the two security-comment corrections (security, round run_00mxxhaol7_8281f597b0c5, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- Security finding 1: delete_proof_test.go's malformed-export
  subtest doc said the CLI surfaces client-go's decode error
  verbatim. The production reader does the opposite —
  restricted.go suppresses the raw error and emits the fixed
  "does not parse as a kubeconfig" diagnostic, which the
  subtest's assertions check. The doc now states the suppression
  and keeps its reason (client-go's conversion error prints
  every colliding entry, credentials included).
- Security finding 2: workflow_contract_test.go's ban block doc
  presented the strings.Contains bans as enforcement over the
  rest of the workflow. They are literal text checks over the
  whole file body; the attach step's script is the only part
  executed as behavior, by attach_step_test.go. The doc now
  states both facts in the file's own vocabulary ("refuses the
  file", per its header).
- No test logic, directive, or workflow file changed.

### Why
A comment that misstates what the code does is the same
false-prose class the sweep removes; security traced both
claims to the behavior their tests actually assert.

### Testing / verification
- Comments-only .go deltas: go/scanner audit (comments dropped)
  over both changed files vs 76c2455 — identical token streams.
- `gofmt -l` empty; `go test ./kindocp -run
  TestDeleteProofLoadsTheExportAsUntrustedData -count=1` and
  `go test ./tools/release -run 'TestReleaseWorkflowContract|
  TestReleaseWorkflowContractMutations|TestCIContractHolds'
  -count=1` green.
- PR #51 stays draft at the new head; no rebase onto main.

### Follow-ups
- Review and security rerun on this head, then the chait
  kind-ocp close-out (AC5).

## 2026-12-21 — Increment 9 rework, round 4: the unproven timing claim cut (review, round run_00mxxhaol7_8281f597b0c5, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- Review P1: TestOpenClusterRefusesClusterWithoutWorkload's doc
  claimed the refusal lands in seconds, never at a wait's timeout.
  The test asserts only that the error names the workload layer, and
  BrokerPods appends that diagnostic to every node-pool GET error —
  a deadline error included: openCluster passes its discover bound
  into the GET's context (proof/exec.go), and the wrap carries the
  workload-layer phrase regardless of cause (workload/waits.go). The
  doc is deleted; the test logic is untouched.
- Review P3: TestCreateWithMonitoringLayer's doc repeated the
  CRD-Established precondition its numbered step 4 already states —
  doc cut, in-test copy kept.
- Review P3: PLAN §7's round item states the operative merge order
  (first of the wave, ahead of the reshard round) where it read
  "last".
- Counts re-measured at the new head, the round's uniform go/scanner
  method: examples 720, test/integration 1,933 — 8,726 across all
  159 test files, from 12,454 at the branch base. PLAN §7 and PR
  #51's body carry the new totals.

### Why
A doc claiming coverage its test does not provide is the false-prose
class the sweep exists to remove; review traced the timeout path
that falsifies this one.

### Decisions & trade-offs
- The two review P3s ride the P1's forced rework — the gates' rule
  is fold-in only when a rework lands anyway, and one landed.

### Testing / verification
- Comments-only .go deltas: go/scanner audit (comments dropped) over
  both changed files vs 31ec0e1 — identical token streams; no Test
  rename, no shard move.
- AC3 bar green at the new head: `go build ./...`; `go vet ./...`;
  `go vet -tags integration ./test/...`; `gofmt -l` empty;
  `go test -count=1 ./...` green (49 packages, 0 fail/skip/cached);
  TestCIContractHolds green via the shard-1 invocation shape.
- PR #51 stays draft at the new head; no rebase onto main.

### Follow-ups
- Security on this head, then the chait kind-ocp close-out.

## 2026-12-21 — Increment 9 rework, round 3: the PLAN increment entries state present fact (concise gate, round run_00mxxhaol7_8281f597b0c5, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- Concise P1: docs/PLAN.md's nine increment entries for this round
  carried dated process ledgers ("Done 2026-12-21:", "Re-worked …
  (review P1):" strata) restating this worklog nearly verbatim,
  with superseded counts left inline (72 → 35 beside 72 → 34;
  → 789 beside 789 → 787). Rewritten as present fact: scope plus
  one final count per increment, increment 9's entry carrying the
  two surviving standing decisions (the content rule governs the
  anchor family; the Docker-size provenance is row-scoped). No
  dates, strata, or gate-run narration. Prose only — no .go file
  changed, so the comments-dropped token streams are identical by
  construction.
- The per-increment counts are re-measured uniformly at the final
  head with increment 8's recorded method (go/scanner COMMENT-token
  lines): kindocp 899, internal/layers 1,831, internal rest 1,384,
  tools 1,669, test/integration 1,935, test/publicapi 30, examples
  722, assets/config/layers 260 — 8,730 across all 159 test files,
  from 12,454 at the branch base. The old entries' strata numbers
  (919, 1,947, 1,459, 1,951, 2,053, 34, 787, 279) are era
  artifacts: each increment counted with its own scratch counter,
  and the anchor-family sweep later touched every set. The uniform
  method reproduces the two recorded base anchors exactly
  (test/publicapi 72, assets/config/layers 460).
- PR #51's body refreshed to match the final head: the stale
  per-directory stats dropped for the uniform total, the "reworked
  in increments 6, 7, and 8" process sentence cut, the withdrawn
  venue-call sentence replaced with the content-rule standing
  decision, the "no case-label folds" claim corrected (increment
  1's one recorded fold), and the merge-order line updated to the
  operative order (this PR first, the reshard PR second; the
  orchestrator holds both merge turns).

### Why
docs/PLAN.md holds present fact; this worklog is the one dated
record. The strata stated both and contradicted themselves.

### Decisions & trade-offs
- The re-measure over the strata numbers: a count that is false at
  the final head is not present fact; the per-increment entries
  below keep the era numbers as history.

### Testing / verification
- `git diff --name-only` at the commit: docs/PLAN.md and this
  worklog only.
- AC3 bar green at the new head: `go build ./...`; `go vet ./...`;
  `go vet -tags integration ./test/...`; `gofmt -l` empty;
  `go test -count=1 ./...` green (49 packages); TestCIContractHolds
  green.
- PR #51 stays draft at the new head; no rebase onto main.

### Follow-ups
- Review, then security, on this head; the chait kind-ocp
  close-out after both are green.

## 2026-12-21 — Increment 9 rework, round 2: the Docker-size provenance back on its rows (review, round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- Review's P1: TestParseDockerSize's table carries the provenance
  its introducing commit 25f7bc1 recorded, as data on the rows it
  belongs to — "1.673GB (100%)" and "10.69GB (100%)" are this
  daemon's actual 2026-12-10 `docker system df` rendering,
  "64.34GB (66%)" the recorded full-store day's scale behind
  daemonFullBytes. The table-wide "live samples from this daemon"
  claim is deleted; the other five rows carry no source.
- P3s folded: the broken fragment above TestVerifyImageManifest
  (registry_test.go) deleted; the anchor family's span — ~90
  files, 63 of the increment's 65 changed files carrying one —
  replaces "across 65 files" here and in PLAN (65 was the
  changed-file count).

### Why
The increment-9 rework's one-liner promoted three rows' recorded
capture into a claim about every literal; frozen-probe provenance
stays as data, scoped to the rows it was recorded for.

### How
- Leading comments inside the table literal; values untouched, no
  helper, no source attributed to the unsampled rows.

### Testing / verification
- `gofmt -l` empty; `go build ./...`; `go vet ./...` and
  `go vet -tags integration ./test/...` clean; `go test -count=1
  ./...` green (49 packages); TestCIContractHolds green.
- Live Docker shards not run in-node, per the round's gate bar;
  the changed test files compile under the integration tag.

### Follow-ups
- None; PR #51 stays draft, merge order last of the wave.

## 2026-12-21 — Increment 9 rework: the anchor family swept under the content rule (review, round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- Review's P1 withdrew the venue call: the "TestX pins Y:" anchor
  prefix is not exempt from the round's binding restatement rule.
  The content rule now covers the whole parked family — 425
  self-named Test docs (269 strict "pins" form) spanning ~90
  files, 63 of the increment's 65 changed files carrying one:
  150 pure restatements deleted, 80 trimmed to their surviving why
  (name-restating lead-ins cut, why-first), 195 kept as standing.
- Review's named sites: the catalog determinism doc keeps only the
  binding-gate consequence; reconcile_test's three case-label
  paraphrases are deleted (the ordering why lives on the loop
  Tests); the exporter's two dial docs now state what the test
  proves — runDial returns the resolution failure — never the
  process exit code only main() maps.
- One stale claim died with its doc: TestCheckAPIServed asserted
  the missing-API failure its test never exercises.
- 5,023 → 4,203 comment tokens over the changed files (raw //
  lines 5,198 → 4,378); every changed line a comment or a blank.

### Why
The venue call had parked the family under a form-based exemption;
review ruled that only content exempts a comment, and tests are
held stricter than production.

### How
- Per-doc judgment against the bar: a clause derivable from the
  name, case labels, assertions, or error strings is restatement; a
  named consumer, live-world fact, hazard, calibration derivation,
  or deliberate boundary is a why. A fact repeated across the
  family keeps one canonical home per package; a trimmed doc keeps
  exactly its why clauses.
- No Test renames, no case-label folds, no shard moves, no
  directive, assertion, literal, or coverage change.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `gofmt -l` empty; `go test -count=1 ./...`
  green (49 packages); TestCIContractHolds green (nothing renamed,
  so the shard partition needs no Makefile change).
- Token-level audit (go/scanner, comments dropped) over all 65
  changed files vs b77c00f: identical token streams — comments-only.
- Round close stands: PR #51 stays draft; the chait kind-ocp
  announcement from the close still names it.

### Follow-ups
- None for this pass; merge order stays last of the wave, by design.

## 2026-12-21 — Increment 9: cross-file dedup and the round close (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- The dedup pass over the swept set, 13 files: 1,024 comment lines →
  994 (plus the increment-8 rework's main_test.go 48 → 49). Every
  changed line a comment or a cut comment's blank. No Test renames,
  no case-label folds, no Makefile change. Counting method,
  canonical here: go/scanner COMMENT-token lines; the raw `//` grep
  over the same files reads 1,031 → 1,001, the seven-line gap being
  `//` inside string literals (three in helm, two each in centralapi
  and kind_tls), unchanged by the pass.
- Cross-file families deduped to one canonical copy:
  - the domain-read revocation clause ("which is what lets the loop
    revoke it without that read") keeps its canonical home on
    TestLoopDisabledHostlessRouteIsRevokedWhenTheDomainReadFails and
    is cut from TestDecide's two table-case comments;
  - the transport-match why stays on TestLoopProtocolRefusalAndDrift
    and is cut from TestServiceMatches's drifted-fixture case;
  - the changed-backend stale-admission state is stated once (the
    parenthetical NodePort/status form), the abstract restatement
    cut;
  - the cross-cluster `continue` pointer stays at
    TestPublicAPILifecycleOnlyProvisioner, cut at
    TestPublicAPILifecycle.
- Every gate-routed finding folded in: loop_test's ghost subject at
  line 26 (the field is checkDeletePreconditions), the
  name-restating lead-ins on the two domain-read family Tests and on
  strictint's integer-literals doc (cut, or started at the why),
  helm's seven prose lead-ins restating their Test names (started at
  the why) and its "Spell the … in the other case" twins (the case
  names and ToUpper carry them), gate_test's "No Docker, no network"
  corrected to "No Docker." (the fake apiserver serves over loopback
  TCP, so "no network" was false), the two "Object paths" section
  headers reduced to their coupling fact (gate_test, driver_test),
  centralapi's TestDoSurfacesNonOKAnswers kept only the
  consumer-branching why, kind_tls's hasClusterLabelFilter kept only
  the daemon-side-filtering why, state's rename case dropped the
  label restatement, wait's parallel-CRD retry note extended to name
  the UID-gone retry's 1,500 ms budget (timeouts unchanged),
  compliance's publishServiceCA doc deleted (the serviceCA field doc
  is canonical), and review's loop P3: the next-pass narration
  before the stale-admission recovery pass deleted.
- Venue call, the round-wide parked family: a Test doc may open with
  its own Test name — the "TestX pins Y:" anchor prefix, 425
  self-named docs (269 in the strict pins verb form), the standing
  style triaged before increment 1 and approved in
  every increment — or start at the why, but must not open with a
  different identifier, which reads as a doc for that identifier. On
  that rule the four subject-named docs (routeOnlyRefusal,
  backendRefusal, fileGate, ResolveDir) folded to the why-first
  form, and driver's and waits' anchor-form docs and helm's
  re-anchored -f-ordering doc stay. The conditional round-wide
  anchor fold (the increment-3 note) never triggered; folding the
  family at the closing increment would re-open every gated
  file with no restoration budget left. Withdrawn by review P1: the
  content rule applies to the family — the increment-9 rework entry
  records the sweep.
- gate_test's bounded-context pair (runGate, runDeploySource)
  reviewed and kept: distinct whys (the gate only reads vs the
  deploy that could hold a 15-minute wait) sharing one consequence
  clause.

### Why
Increment 9 is the round's planned dedup pass: one canonical copy
per repeated family plus every finding the gates parked at recorded
lines — the file-by-file increments left the cross-file repeats for
this pass.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l` empty over every touched tree; TestCIContractHolds
  green (nothing renamed, so the shard partition needs no Makefile
  change).
- Token-level audit (go/scanner, comments dropped) over all 13
  changed files vs 0618f0f: identical token streams — no directive,
  assertion, literal, or coverage change.
- Round close: scratch/ and /tmp/opencode/verify-tok removed; branch
  pushed; draft PR opened (never marked ready); the PR number
  announced in the chait kind-ocp room.

### Follow-ups
- None: the round's nine increments are complete. Merge order stays
  last of the wave, by design.

## 2026-12-21 — Increment 8 rework: the exporter's mux doc claims only its true coverage (review, round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** implemented; gate cycle continues  **Commits:** this commit

### What
- The file header's claim that the handler is exercised "through the
  same path the cluster's scrape takes" is deleted: handler() builds
  its own mux, and runServe constructs the production mux inline
  (main.go:81–91), so removing main's /metrics registration would not
  fail these tests. The helper doc now names handler's mux a copy of
  runServe's routes exercised through the real net/http machinery —
  never main's registration; the live scrape check is assertScrapeProof
  (test/integration/monitoring_test.go). 48 → 49 comment lines in
  main_test.go.

### Why
Review P1 on 0618f0f: a comment claiming coverage the test does not
provide is the false-prose class the sweep exists to remove. No
coverage change rides the fix — the doc shrank to the truth, per the
review's instruction.

### Testing / verification
- `go build ./...`, `go vet ./assets/monitoring-exporter/`,
  `gofmt -l assets/monitoring-exporter/` empty;
  `go test -count=1 ./assets/monitoring-exporter/` green.
- Token audit vs 0618f0f (go/scanner, comments dropped): identical
  token streams — comments-only.

### Follow-ups
- Increment 9 per PLAN §7's round item, carrying review's loop_test
  P3 (the next-pass narration at 979–980) with the rest of the
  gate-routed list.

## 2026-12-21 — Increment 8: assets, config, layers (round run_00mxx0wej2_d2a1b7f49796, branch test-commentary-sweep)

**Status:** Implemented; gate cycle pending  **Commits:** this commit

### What
- 8 of the 9 in-scope files swept to the round's bar: 460 comment
  lines → 279 (every changed line a comment, a blank, or a trailing
  comment strip's realignment of its literal). layers/mirror_test.go
  was already at the bar and is untouched. No Test renames, no
  case-label folds, no Makefile change. Counting method: go/scanner
  COMMENT-token lines (scratch/count); the raw `//` grep reads
  463 → 282, the gap being three `"http://"` string literals in
  main_test.go.

### Why
These nine files are the round's planned remainder — the per-layer
test masses the earlier increments did not cover — swept after the
patterns were set, so the sweep ends with the smallest, most
patterned corpus before increment 9's cross-file dedup.

### How
- Cut wholesale: seeding-helper docs that unpacked their names
  (loop's seedRoute/seedService/removeService/routeStatus/
  callsSince/testNamespace/targetServiceJSON), header indexes
  enumerating what the Test names carry (loop's proven-by list,
  monitoring's /metrics-and-/healthz enumeration, main's contract
  tail), Test docs restating their names, bodies, or assert messages
  (the loop's refusal and transition docs, reconcile's NamesThe*
  enumerations, strictint's golden doc), and within-file repeats
  kept once at the load-bearing site (the domain-read family
  invariant on TestLoopDisabledHostlessRouteIsRevokedWhenTheDomainReadFails,
  the create-only boundary on TestResolveRejectsBadInput, the
  transport-match why on TestLoopProtocolRefusalAndDrift).
- Two stale claims fell with their docs: TestEdgeRefusalNamesTheTermination's
  doc asserted the message "never mention[s] anything else under
  spec.tls", a check the test does not make; seedIngressController's
  doc said "a nil obj removes it" for a string parameter.
- Kept: every fake-fidelity note (fakeAPI's knob docs, the apiserver
  allocation and resourceVersion precondition semantics, the re-list
  carries the stored status, TEST-NET-1, the JSON round-trip's
  float64), the pinned ordering contracts (routeOnlyRefusal and
  backendRefusal boundaries, the drift-gated revocation), calibration
  and provenance (strictint's alias-heavy fixture sizing under the
  alias-bomb limit, the CRD's stored default weight 100, int64Ptr's
  omitted-vs-zero distinction), the table-case whys, and the
  `hostless` markers.

### Testing / verification
- `go build ./...`, `go vet ./...`, `go vet -tags integration
  ./test/...` clean; `go test -count=1 ./...` green (49 packages);
  `gofmt -l assets/ config/ layers/` empty; TestCIContractHolds green
  (nothing was renamed, so the shard partition needs no Makefile
  change).
- Token-level audit (go/scanner with comments dropped) over all 8
  changed files: identical token streams — no directive, assertion,
  literal, or coverage change. One mid-pass editing slip (an
  executable line briefly removed with a cut comment) was caught and
  restored before the first build; the final diff is comments-only.
- Doc-comment misanchor check over all 9 files: no doc sits on a
  wrong declaration; the subject-named Test docs (routeOnlyRefusal,
  backendRefusal, fileGate, Resolve) are the round-wide parked
  family awaiting increment 9's venue call.

### Follow-ups
- Increment 9 per PLAN §7's round item: the cross-file dedup pass
  and the round close (push, draft PR, the chait kind-ocp room).
  The carried P2/P3s from the earlier increments' gates still wait
  for increment 9 or the next touch of their files.
