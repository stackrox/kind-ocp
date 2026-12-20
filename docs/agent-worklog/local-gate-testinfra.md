# Local-gate test infrastructure

The local gate's own hardening: lint discipline for its bash, the
offline statics moved under `make test`, and path-assert fidelity
under odd TMPDIRs. The gate gates the consumer actions
(docs/design/consumer-github-actions.md); this topic is about the
gate itself, which CI never runs.

## 2026-12-20 — the step arrays are readonly; the statics refuse writes and prove the runtime (review P1/P2 remediation, run_00mxvi3hmm_d649f0c7d550, branch local-gate-testinfra)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit

### What
- lib.sh: each of the four step arrays is followed by
  `readonly NAME`. A write past the declarations — the review's
  demonstrated `unset 'CREATE_RUN_STEPS[5]'` — fails the gate
  instead of removing a step from the drivers' call sequence.
- gate_statics_test.go: the array parse requires the readonly
  marker as part of the literal format and requires each array be
  read back as `"${NAME[@]}"`; a write scan over all ten gate bash
  bodies refuses any line that references an array outside a
  comment, the declaration, the marker, or a pure read.
- TestGateStepArraysRefusePostDeclarationWrites executes the
  verbatim declaration text (never the live harness) in PATH's
  bash and proves the unset fails with every array intact; with
  the markers sabotaged out the probe fails instead, so it is not
  vacuous. Four new mutation rows pin the statics side (unset
  after the declarations, marker removed, driver stops iterating,
  dispatcher write) — 41 rows total.
- lb.sh: the stop probe extracts its run script with
  `.[0].run // empty`, so a null or missing run dies at the
  extraction guard with the recorded diagnostic instead of
  crossing into the container as the word "null".
- Makefile SHARD_1_TESTS gains the new test; PLAN.md's
  Increment-2 box states the readonly fact and the new counts.

### Why
Review P1 on the fe7d37e tree: the statics parsed the array
declarations, but nothing tied the parsed text to the arrays the
drivers iterate — an `unset` appended after the declarations kept
`make test` green while bash dropped "Verify the clusters" from
the call sequence. The readonly marker is the tie: the runtime
arrays cannot change after declaration, so the parsed declarations
are the sequence the drivers use; the statics require the marker,
refuse writes textually from any gate file, and the runtime probe
proves the readonly semantics with the real text.

### How
- The marker is part of the parsed literal shape: gateLibRunSteps
  errors when the line after `)` is not exactly `readonly NAME`,
  so deleting the marker is a static error, never a silent
  reopening of the hole.
- The scan covers the dispatcher plus the nine files it sources
  (gateBashFiles, the dispatcher's own source order): the arrays
  are global to the gate's shell, so a write from any of them
  changes the drivers' sequence. In the harness lib the scan
  allows the opener and marker shapes the parser validates;
  elsewhere only comments and pure reads pass, so a same-format
  re-declaration in a scenario file is refused too.
- The scan is allowlist-based — strip `"${NAME[@]}"` reads and
  flag any residue naming an array — not a write-shape blacklist:
  exotic writes (eval, printf -v, read -a) defeat pattern lists
  and readonly blocks them at runtime regardless; the scan's job
  is failing fast under make test, not completeness. Line shapes
  only; this is not a shell parser.
- The probe builds its script from gateLibRunSteps's verbatim decl
  return — the same lines the statics parse — and asserts
  `unset 'NAME[last]'` exits non-zero with the element count
  unchanged, for all four arrays. Verified against bash 3.2.57 and
  5.3.20 (PATH's bash, the gate's shebang resolution).

### Decisions & trade-offs
- readonly declarations over a shared literal file both Go and
  bash consume: the declarations already are that shared literal;
  a separate file would add a loader whose own correctness would
  need the same runtime proof one level down.
- Kept the write scan inside checkGateStatics (not a separate
  top-level test) so the mutation matrix exercises it through the
  same bodies map.

### Testing / verification
- `go clean -testcache && make test` all packages ok;
  TestLocalGateStaticsHolds PASS; 41/41 mutation rows PASS
  (0 SKIP, 0 FAIL) including the four new;
  TestGateStepArraysRefusePostDeclarationWrites PASS — probe
  output: all four arrays intact, unset rc=1, under both
  /bin/bash 3.2.57 and bash 5.3.20.
- `make lint` 0 issues; `make lint-shell` exit 0 (shellcheck
  0.12.0, ten files).
- Live, final tree, fresh odd TMPDIR (`…/tv3-café#dir/`, trailing
  slash, `#`, `é`): `tools/local-gate.sh all` exit 0, ALL PASS,
  64 PASS / 0 FAIL, all seven scenarios ran, `step: Verify the
  clusters` executed 5 times through the readonly arrays;
  `tokenprobe` standalone exit 0, ALL PASS. Docker left with
  0 containers.

## 2026-12-20 — the second conciseness pass: one home per fact; standing hazards replace provenance (run_00mxvi3hmm_d649f0c7d550, branch local-gate-testinfra)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (commentary and PLAN.md only; no behavior change)

### What
- The step-array invariant lives in the dispatcher's Design block
  alone. lib.sh's array comment keeps the format contract — one
  quoted name per line is the shape the Go statics parse — and
  points at the test; the test's compare site points at
  gateLibRunSteps's parse rationale; run_create_action's "(see its
  comment)" pointer, which the shrink orphaned, goes.
- lb.sh's probe story lives in the header record alone. Block 2
  keeps the local whys (name-is-never-ownership, the
  procps-warning channel, no-re-implementation, the old args=
  fixture proof); the extraction-parity why stays at the extraction
  site; the unlink comment is one sentence.
- Provenance ("the review's P1", "the review's spaced collision",
  "the review's defect", "fixture-side idiom") is replaced by the
  standing hazards: the spaced path-prefix lookalike; the fixture
  reproduces the real defect, not a lookalike.
- The statics split is stated once in the Design block: no double
  file-naming there; the yaml gist and the yaml.sh/smoke.sh headers
  carry one-line pointers; the floor, the run_step-reassert, and
  the empty-defaults parenthetical each keep one home.
- gate_statics_test.go's header keeps what no check says (untagged
  scope, the transcription-drift residual, what stays in bash, the
  split pointer); the invariant bullets are cut.
- Fold-ins: the dispatcher's lint-shell comment points at the
  Makefile's design record; equalStrings says order-sensitive
  equality; PLAN.md's Increment-2 box states the standing facts
  (the 37-row matrix, SHARD_1_TESTS membership), not the process.

### Verification
`make lint-shell` exit 0 (shellcheck 0.12.0, ten files); `go clean
-testcache && make test` ok (the holds test plus 37/37 mutation
subtests); `make lint` 0 issues; the full `tools/local-gate.sh all`
battery under TMPDIR `…/café#dir/` (é + `#` + trailing slash) on
the idle daemon: 64 PASS lines, ALL PASS, exit 0, the daemon left
clean (0 containers, no provider processes); `tokenprobe`
standalone ALL PASS exit 0 under the same TMPDIR.

## 2026-12-20 — review round 2: the setup-go count and the default's string type enforced; the decoder drops its key scan (run_00mxvi3hmm_d649f0c7d550, branch local-gate-testinfra)

**Status:** review-remediation landing on branch
`local-gate-testinfra` (draft PR #48)
**Commits:** this commit

### What
The second review round's findings, fixed:

- The create/delete defaults cluster enforces the two checks the
  removed bash aggregated over. Every step named "Set up Go"
  contributes its if to the compare, so a SECOND such step —
  whatever its gate — fails like a missing one. The
  use_release_binary default must be the YAML string 'false' (node
  tag): the boolean spelling, which a plain string field decodes to
  the same text, is refused. Two matrix rows pin both; the table
  carries 37.
- gateStepShape/gateInputShape drop the custom UnmarshalYAML and its
  five presence booleans for direct yaml.v3 fields: Run is *string
  (nil = a missing or null run), if/continue-on-error/
  working-directory are yaml.Node (IsZero = absent; `if: null` and
  `if: false` read as present), the default is a yaml.Node (the tag
  survives), and the dead Uses field goes. The Install kind-ocp
  lookup skips run-less steps of that name; the VERSION/install.sh
  references must be regular files (the old lib.sh `-f`).
- Review P2s: lb.sh's pattern census declares `action`/`yml` local
  again (lost with the static loop's removal); e2e/spaced declare
  their `gate_path_value` scratch local (the resolve-before-export
  shape unchanged).
- The mutations test's name-restating comment goes; the body's own
  precondition message (the unmutated tree must satisfy the
  statics) already carries it.

### Why
The Go port accepted two mutants the removed bash rejected, and the
key-presence machinery cost a hand-rolled decoder the typed fields
express directly.

### How
Paired evidence for both new rows, both ways, on this machine's yq
(mikefarah v4.54.3, the flavor the pre-port yaml.sh ran):

- a second Set up Go step gated always(): yq emits both if values —
  `always()` then `inputs.use_release_binary != 'true'` — and the
  bash equality fails; the Go aggregation refuses with
  "got 'always()\ninputs.use_release_binary != 'true''".
- the unquoted default: yq's `// ""` collapses the YAML boolean to
  empty, so the bash compare failed with got ''; the Go tag check
  refuses with "must default to the string 'false', got false" —
  the bare spelling against the quoted contract.

### Decisions & trade-offs
- kind_ocp_version now refuses ANY declared default key, including
  `default: null` and `default: ''`, which the string-field era and
  the bash jq-`//` artifact both tolerated: the message's contract
  is "declares no default", and the fail-closed direction cannot
  mint a false green.

### Testing / verification
`go clean -testcache && make test` ok (37/37 mutation rows + the
holds test); `make lint` 0 issues; `make lint-shell` exit 0 (0.12.0,
ten files); the full `tools/local-gate.sh all` battery under TMPDIR
`…/café#dir/` (UTF-8 + `#` + trailing slash): 64 PASS lines, 0 FAIL,
ALL PASS, the daemon left clean (0 containers); `tokenprobe`
standalone ALL PASS exit 0 under the same TMPDIR.

## 2026-12-20 — the conciseness gate's findings, fixed: each comment fact stated once (run_00mxvi3hmm_d649f0c7d550, branch local-gate-testinfra)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (commentary only; no behavior change)

### What
- yaml.sh loses the dead `disable=SC2016` and its why-comment —
  the check patterns they cited moved to gate_statics_test.go in
  increment 2. The gate asked for the whole directive line to go;
  deleting the dialect pin too makes shellcheck 0.12.0 fail the
  file with SC2148 (dialect unknown — verified live), so
  `shell=bash` stays, matching the other five scenario files.
- gate_statics_test.go's file header states each invariant once
  and points at the check sites for the why; the mutation table's
  var comment is the one home of the table's contract; the test
  function's comment says only what the var comment does not.
- lib.sh's START_YML/STOP_YML disables lose the false "read by
  the lb scenario only" claim: gate_pins_resolve reads START_YML,
  and yaml and lb both read STOP_YML.
- The resolve-before-export hazard (export's own status is 0, so
  an inline export masks a helper's failure) moves to gate_path's
  doc comment; the per-site copies in e2e, spaced, and smoke go.
- lb.sh's collider comment states the property (a path-prefix
  match would wrongly catch it) instead of naming the review
  round.
- The Makefile's lint-shell block and yaml.sh's header stop
  restating maintenance.md's recipes and toolchain version.
- PLAN.md's Increment-2 box matches the tree: the stop script
  crosses as one quoted docker argument, and the mutation matrix
  carries 35 rows.

### Corrections
The mutation table carries 35 rows, not the 36 the two entries
below report — "36/36" counted the parent test beside its 35
subtests. PLAN.md's box said 30, the parity-time count.

### Verification
`bash -n` over every edited bash file; `make lint-shell` exit 0
(shellcheck 0.12.0) with the yaml.sh disable gone; `make test`
fresh (uncached) ok — the holds test plus 35/35 mutation rows;
`make lint` 0 issues; `tools/local-gate.sh yaml` and `smoke` ALL
PASS live on the final tree (the scenarios that source the edited
files; the full `all` battery is the round's verify pass).

## 2026-12-20 — review remediation: the statics read the real arrays, YAML parity restored, the probe simplified (run_00mxvi3hmm_d649f0c7d550, branch local-gate-testinfra)

**Status:** review-remediation landing on branch
`local-gate-testinfra` (draft PR #48)
**Commits:** this commit

### What
The review round's findings, fixed:

- The Go statics parse the four step arrays out of
  tools/local-gate/lib.sh itself (gateLibRunSteps) instead of
  transcribing them, so a harness-side edit that drops or reorders
  a step fails `make test` — the reviewer's proof edit (removing
  `Verify the clusters` from CREATE_RUN_STEPS) is now refused, and
  two harness-side mutation rows pin the omission and the reorder.
- YAML parity restored: if:/continue-on-error:/working-directory:
  refuse on key PRESENCE (`if: null` decodes into the same nil as
  absence); a step with an empty-string run counts as declared for
  the sequence check (select(.run != null) semantics); the whole
  YAML stream must parse and no document may follow the first. The
  three reviewer mutations are permanent matrix rows.
- gate_url_path pins LC_ALL=C: bash slices per character in a UTF-8
  locale, so the `é` of a scratch path encoded to `%e9` — bytes the
  real file does not carry, curl exit 37. Each byte encodes now
  (`%c3%a9`).
- The lb container probe drops the base64 transport and the temp
  script file: the stop script crosses as one quoted docker
  argument; the extraction requires exactly one step named
  "Stop the cloud provider" (run_step's query); only the operative
  lib.sh is mounted; the fourth (unlinked-binary) process is gone —
  the recorded binary itself is unlinked before the real stop code
  runs, so the ` (deleted)` strip it matches through is the
  action's own code.
- run_step's PATH: the step subshell is the left operand of
  `|| rc=$?`, so set -e is off inside it — a failing gate_path now
  exits explicitly (`|| exit $?`) instead of handing the step a
  half-built PATH.
- The pin-comment mutation rows select the uses: line by dependency
  name (stripPinComment), so a routine pin bump cannot rot the
  fixture's anchor.
- maintenance.md's two bump recipes run `make test` beside
  `make lint-shell`.

### Why
The Go port accepted three inputs the bash checks rejected (a
present `if: null`, an added `run: ''` step, a malformed trailing
document) and could not see harness-side array edits at all; smoke
false-failed on a UTF-8 TMPDIR; the base64 transport was complexity
without a requirement.

### How
Parity for the three new rows was proven BOTH ways before landing:
the pre-removal tree (git archive 0bf1237, the INC 2 base) refuses
all three live — smoke's probe-1 preflight dies "carries an if:
condition", yaml dies "the declared run steps and the gate's
CREATE_RUN_STEPS differ", and the malformed trailing document
aborts the yaml scenario at `yq eval` (exit 1, no ALL PASS) — and
the Go check refuses all three through the permanent matrix.

### Decisions & trade-offs
- The id/env tables stay transcribed. Reading them would mean
  executing a bash case statement from `make test` (a subprocess
  contract plus a die stub), and their harness-side drift is caught
  live: check_step re-asserts them per invocation, fail-closed. The
  arrays were different — their drift was silent (the step just
  never ran).
- A WELL-FORMED trailing document is refused where the old yq
  selectors accepted one (verified: `yq eval '.'` and the sequence
  query both exit 0 over `first-doc + --- + {}`). Fail-closed
  direction, the runner's own single-document contract, and the
  review's instruction; the malformed case is the permanent row.

### Testing / verification
- `make test` fresh (uncached): ok — 36/36 mutation rows and the
  holds test; `make lint` 0 issues; `make lint-shell` exit 0
  (0.12.0).
- `tools/local-gate.sh all` under TMPDIR `…/café#dir/` (UTF-8 + `#`
  + trailing slash): 64 PASS lines, 0 FAIL, ALL PASS — the fixture
  URL shows `caf%c3%a9%23dir//` and curl reads it; the lb probe
  runs the real stop code against the unlinked recorded binary.
- `tokenprobe` standalone ALL PASS; the daemon left clean (0
  containers, no provider processes).

## 2026-12-20 — the concise pass: standing facts where the comments retold the migration (run_00mxvi3hmm_d649f0c7d550, branch local-gate-testinfra)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (commentary only; no behavior change)

### What
The concise gate found the bash→Go migration retold as history in
comments where standing facts plus a pointer are the requirement.
Every fix is comment-only:

- The yaml.sh and smoke.sh scenario headers and
  gate_statics_test.go's file header say where the statics live,
  not how they moved; the Go header bullet's tail is the standing
  reason every declared step needs a static check (run_step
  asserts wiring per invocation, so a step no scenario reaches is
  never statically checked).
- The parity sentence keeps one home: the mutation table's
  comment, with its worklog pointer. The file header's copy is
  cut.
- gateEnvTokenRe's doc drops "matching the bash original" — the
  ACTION_VERSION_FILE exclusion has no standing reason (the bash
  set grew one token per round that introduced one;
  ACTION_VERSION_FILE was simply never added), so the sentence is
  cut, not re-justified. The verbatim env-equality compare pins
  ACTION_VERSION_FILE's mapping on every step whose script
  references it.
- lb.sh drops "still"; equalStrings and gateFileKey lose their
  bash-original tails; the file-level divider drops the yaml
  scenario attribution.
- maintenance.md's lint-shell paragraph keeps the PATH, override,
  and version-install facts; the advisory/not-CI rationale stays
  at its Makefile home.
- smoke.sh's fixture_base call site keeps the
  resolve-before-export rationale; the percent-encoding why stays
  in gate_url_path's own doc comment.

### Verification
`make test`, `make lint` (0 issues), `make lint-shell` (0.12.0)
green; `tools/local-gate.sh all` ALL PASS (64 PASS lines, exit 0)
and `tokenprobe` standalone ALL PASS on the final tree; the
daemon left clean.

## 2026-12-20 — raw-path asserts proven under odd TMPDIRs (increment 3)

**Status:** Landed on branch `local-gate-testinfra` (draft PR #48; run
run_00mxvi3hmm_d649f0c7d550)

### What
The failure-C P2 fix (the cleaned state root resolves into a
variable BEFORE the recovery hint is built, so a failed lookup dies
with cli_path's own error under set -e instead of feeding the
pipeline an empty word that surfaces later as a match failure;
fail-closed either way) plus the live odd-TMPDIR matrix for the
scenarios that had never run under one. One false-die was found
and fixed: smoke's install-branch probe builds its fixture as a
`file://` URL over the gate's own scratch path, and a TMPDIR
carrying `#` made curl read the URL as ending there (fragment
delimiter) — `curl: (37) Couldn't open file`. The probe now
percent-encodes the fixture path (`gate_url_path`; curl decodes
%xx back on file:// reads).

### Why
The gate's smoke/e2e asserts compare the scope step's RAW outputs
and gate-side raw paths; only the failure scenario had been run
under a TMPDIR whose bytes differ from what the CLI prints after
Abs/Clean (PR #33). The others were assumed raw==raw — never
proven.

### How
The scope step writes `state_root="${INPUT_STATE_ROOT:-${RUNNER_TEMP}/kind-ocp}"` raw (no filepath.Abs), so every same-shape assert — e2e.sh:32, failure.sh:67, verifykill.sh:71, smoke.sh:71/124/676 — compares raw bytes against raw bytes and holds under a doubled slash or a `#` by construction; the live runs below are the proof, and no speculative edits were made to any of them.

### Testing / verification
All on the idle daemon, umask 022:

- `TMPDIR=…/lg-trail/` (trailing slash): `smoke` ALL PASS, `e2e`
  ALL PASS — the doubled-slash roots false-die nowhere.
- `TMPDIR=…/lg-hash#dir`: `smoke` failed at the install fixture
  (the curl fragment truncation above), ALL PASS after the
  percent-encoding fix; `e2e` ALL PASS.
- The full battery on the final tree: `tools/local-gate.sh all`
  ALL PASS (yaml, smoke, e2e, failure — the refused delete and the
  --recover clean through the reworked hint —, verifykill, spaced,
  lb with the real-code probe); `tokenprobe` standalone ALL PASS;
  `make test`, `make lint`, `make lint-shell` green.

## 2026-12-20 — the yaml scenario's offline statics move into untagged Go tests (increment 2)

**Status:** Landed on branch `local-gate-testinfra` (draft PR #48; run
run_00mxvi3hmm_d649f0c7d550)

### What
`test/integration/gate_statics_test.go` (package integration, no
build tag, offline, under `make test`) now holds every static check
the gate's yaml scenario ran plus the per-step wiring preflights its
smoke and lb scenarios opened with: parse, no-${{}}-in-run (four
actions + self-test + operative lib), the lib's bash -n, no
pull_request_target, SHA-pin-with-comment shape, the four step
arrays, EVERY declared run step's recorded wiring (shell, no
if:/continue-on-error:/working-directory:, id, env verbatim,
INPUT_*/ACTION_LIB/ACTION_INSTALLER coverage, inputs/steps-ids
references, action_path references), the action outputs sections,
and the create/delete defaults (use_release_binary, setup-go gate,
install branch contract, kind_ocp_version no-default-but-present).
Two tests: `TestLocalGateStaticsHolds` over the real tree and
`TestLocalGateStaticsMutations` (30 rows, TestSelfTestContractMutations
style — real files, from/to anchors, drifted anchors fail). Both
joined `SHARD_1_TESTS` in the same commit.

Deleted from bash after the parity proof below: all of gate_yaml's
statics (yaml keeps `gate_pins_resolve` and its header now says so),
smoke's and lb's step-1 wiring preflights, and lib.sh's now-dead
`check_action_outputs`/`expected_action_outputs`.
`run_step`'s per-invocation `check_step` stays — the live
scenarios keep their wiring enforcement at run time. The lb
ubuntu:24.04 probe no longer re-implements the /proc/<pid>/exe
ownership scan: it extracts the stop action's real "Stop the cloud
provider" script (the same yq query run_step reads steps with),
ships it into the container base64, mounts `.github` read-only, and
runs it against a planted launch marker — three planted
executables, only the recorded one signaled, empty output. All
prior probe assertions (comm truncation, exact exe paths, pattern
match set, empty pgrep stderr, the old args= prefix-compare fixture
proof, the unlinked " (deleted)" strip) are preserved.

### Why
run_step asserted wiring per invocation, so a step no scenario
reached was never statically checked — `make test` now provides the
floor on every declared run step of all four actions. Ranked
recommendation 2 of the 2026-12-18 assessment (kind-ocp-local-gate-split),
with its own caution honored: parity before deletion, because a
false green here can leak data into runner logs or authorize wrong
cleanup.

### How
The recorded tables (step arrays, expected_step_id/env, action
outputs) are transcribed into the Go file; the mutation test pins
the transcription against the real action.yml files. Parity was
proven BOTH ways before any bash check was deleted: the same 30-row
matrix was rejected by the Go check (permanent,
`TestLocalGateStaticsMutations`) and by the live bash statics (a
throwaway driver extracted a clean `git archive HEAD` copy per row,
applied the mutation, ran the scenario whose check the row targets
— yaml for the file-level/defaults/arrays rows, smoke for
create/delete wiring, lb for start/stop wiring — and required the
refusal; 30/30 rejected with the expected FAIL lines). Two
branches are unreachable by file mutation in BOTH implementations —
the env-equality compare dies before the value-reference loop, so
a mutated declared env value never reaches the inputs-refs or
action_path branches; those checks are covered by the reachable
rows (count-input removal, id renames) and the fail-closed file
loads. Residual: lib.sh's tables and the Go tables are two copies;
a drift in lib.sh's alone is caught live by run_step, not by make
test.

### Decisions & trade-offs
- yaml keeps only `gate_pins_resolve`: the network resolution is
  the one check `make test` cannot hold, and the scenario keeps a
  purpose (plus its tokenprobe companion).
- The probe's container mounts only `.github` (the operative lib
  the script sources), not the whole repository — least exposure.
- Mutation-row probe numbers in smoke/lb were left as-is: the
  deletion removes step 1 and the remaining numbers stay stable
  rather than renumbering 14 blocks of navigational comments.

### Testing / verification
`make test` green (both new tests join the SHARD_1 partition);
`make lint` 0 issues; `make lint-shell` green; `tools/local-gate.sh
yaml` ALL PASS post-deletion; `tools/local-gate.sh lb` ALL PASS on
the idle daemon with the real-code probe (full lifecycle: create →
start → LoadBalancer EXTERNAL-IP 172.18.0.3 + kindccm container →
stop → every refusal leg → delete → clean).

## 2026-12-20 — ShellCheck target over the gate's ten bash files (increment 1)

**Status:** Landed on branch `local-gate-testinfra` (draft PR #48; run
run_00mxvi3hmm_d649f0c7d550)

### What
`make lint-shell` runs ShellCheck (verified 0.12.0,
`SHELLCHECK ?= shellcheck`) over all ten gate files:
`tools/local-gate.sh` plus
`tools/local-gate/{lib,yaml,smoke,e2e,failure,verifykill,spaced,lb,tokenprobe}.sh`.
Advisory only: not in `make lint` or `make all`, no CI wiring —
CI lints Go, and the gate's scenarios stay the real check.
maintenance.md's two bump procedures (consumer-actions VERSION,
LoadBalancer provider) run it beside the gate, and its Lint
toolchain section names the version.

### Why
~3800 lines of bash with no lint discipline: nothing catches a
shell mistake in the harness until a scenario run burns on it.
Ranked recommendation 1 of the 2026-12-18 architecture assessment
(kind-ocp-local-gate-split): keep bash for the action drivers, but
harden the harness. ShellCheck catches shell mistakes, not wrong
assertions — the assessment's own caveat.

### How
Every file is a lint root (followed files are parsed for
definitions but not checked, verified against 0.12.0), so each is
fully checked; `-x` plus `# shellcheck source=` directives on the
dispatcher's nine source lines hand the linter the same source
graph the dispatcher builds at run time, so a variable used only
across files (`REPO` in the harness) counts as used.
`--source-path=SCRIPTDIR` makes the directives resolve beside the
dispatcher regardless of the invocation directory. Directives carry
why-comments: the sourced files get `shell=bash` (never executed
standalone — a shebang would invite direct runs), `SC2016` is
disabled file-level where the content is deliberately verbatim
`${{ }}` literals, and the cross-file-only assignments
(`CURRENT_RUN_ID`, `GATE_PATH_PREPEND`, `START_YML`…) get per-line
`SC2034` disables naming lib.sh's run_step as the reader.

Three findings were real and fixed, not suppressed: the inline
`export PATH="$(…)"` in lib.sh's run_step, e2e.sh, and spaced.sh
masked a `gate_path` failure and would have handed steps a
half-built PATH; each now resolves into a variable first.

### Decisions & trade-offs
- Lint roots over follow-only: shellcheck 0.12.0 does not report
  issues inside files reached only through `source` directives, so
  "scenario files linted via the dispatcher's source graph" alone
  would check almost none of the gate's code. All ten files are
  inputs; the dispatcher's graph still feeds its own analysis.
- Explicit file list over a glob: an eleventh scenario must update
  the target loudly, matching the gate's named-file discipline.
- `tools/release/local-gate.sh` stays out of scope (it is the
  release workflow's smoke, a different owner).

### Testing / verification
`make lint-shell` green at shellcheck 0.12.0 (exit 0, no output);
`tools/local-gate.sh yaml` ALL PASS after the edits (the gate's
runtime behavior unchanged — directives are comments, the three
PATH fixes are behavior-identical on every reachable path).
