# Parallelize the Docker-gated CI battery

Standing design: [docs/design/ci-sharding.md](../design/ci-sharding.md)
(§19). This file records the change events.

## 2026-12-24 — core re-level after the fast-fail: the monitoring create joins shard 6 (branch core-flatten-resplit, draft PR #62)

**Status:** Draft PR #62 to main — never marked ready, never merged; the
merge turn is the orchestrator's.

### What
- Makefile: `TestCreateWithMonitoringLayer` moves `SHARD_4_TESTS` →
  `SHARD_6_TESTS`. Shard count, targets, deadlines, budgets, and the
  workflow unchanged.
- The Makefile header and the stale content claims in
  docs/design/ci-sharding.md, docs/design/ci-failure-diagnostics.md,
  and docs/PLAN.md's CI-cadence row re-derived from the per-test
  hosted medians of four green runs (51508119555 — nightly on main
  d5c2e9b; 51336837252, 51325964977, 51325642381 — PR #60 heads);
  the per-test table's shard column follows the move.

### Why
PR #60's fast-fail collapsed the indivisible LPT floor: the red
override aborts its pool wait at the stable provenance refusal in
125.7 s hosted median (was ~17 m), so core content fell 75.3 m →
58.9 m (3,535 s over 61 tests; LPT bound 505 s per shard). Only
shard 4 sat over (741.0 s, 12:21 — the critical path) and only shard
6 far under (125.7 s), so the move direction was forced. One move
lands the max at shard 7's 574.8 s (9:35), within 13 % of the LPT
bound and level with the ~10 m StackRox proofs leg; each extra move
buys ≤ 25 s of max shard, a full LPT reshuffle (~53 moves) 63 s.

| shard | tests before → after | content before | content after |
|---|---|---:|---:|
| 1 | 3 → 3 | 546.5 s (9:07) | unchanged |
| 2 | 4 → 4 | 557.2 s (9:17) | unchanged |
| 3 | 5 → 5 | 456.7 s (7:37) | unchanged |
| 4 | 32 → 31 | 741.0 s (12:21) | 448.6 s (7:29) |
| 5 | 5 → 5 | 533.4 s (8:53) | unchanged |
| 6 | 1 → 2 | 125.7 s (2:06) | 418.1 s (6:58) |
| 7 | 11 → 11 | 574.8 s (9:35) | unchanged (now the slowest) |

Replayed per run (durations fixed, moved with the test) the max shard
drops 736.5→586.4 (nightly), 753.9→610.9 (pr60), 723.8→648.0 (r3),
756.3→553.4 (r4) — worst case 648.0 s ≈ 11.8 m of wall, far under the
30 m Go deadline.

### How
Makefile-only, no matrix or contract change — the guard reads shard
membership through `make -n`, so a same-count reshuffle needs nothing
else (PR #58 precedent; zero ci_contract_test.go edits).

### Decisions & trade-offs
- The monitoring create (292.39 s) over
  `TestMachineConfigLayerWithWorkerNode` (272.79 s): the largest
  shard-4 test (maximal relief per move), the tightest S4/S6 pair
  (448.6/418.1, 30 s apart vs 70 s), and it preserves PR #58's
  recorded three-way machine-config separation (shards 1/4/6).
- Full LPT reshuffle rejected: ~53 moves for 63 s of max shard.
- 30 m deadline and 21 m floor kept: the worst observed max after the
  move is 11.8 m of wall.

### Testing / verification
- `go build -tags integration ./...` green; gofmt clean; `go vet ./...`
  and `go vet -tags integration ./test/...` clean.
- `go test -tags integration -count=1 -run 'TestCIContractHolds|
  TestCIContractMutations' ./test/integration/...` green, tagged and
  untagged — the holds check validates the new partition against the
  real Makefile; all 60 mutation subtests refuse their breaks.
- Hosted CI on the draft PR is the proof: shard 4 expected ~8.5 m of
  wall (was 13:26–13:39), shard 6 ~8 m (was 3:17–3:52 — a ~3 m wall
  means the move did not take), no core leg over ~12 m, battery
  ~11 m (was 13:37–13:53).

### Follow-ups
- On the hosted run, confirm the projected walls (S4 ~8.5 m, S6 ~8 m,
  battery ~11 m); a single test's hosted variance (the S1
  machine-config outlier, 365.7 s in 51325964977) can push a run
  ~1 m past them and still stay 18 m under the Go deadline.

## 2026-12-23 — the proofs job split into two one-proof legs (branch ci-proofs-split, draft PR #59)

**Status:** Draft PR to main; the orchestrator holds the merge turn.

### What
- Makefile: `integration-proofs` (both proofs serial, `-timeout 150m`)
  is replaced by `integration-proofs-1` (`TestComplianceOperatorFitness`)
  and `integration-proofs-2` (`TestStackRoxSensorRoleDiscovery`),
  same recipe shape per leg; `PROOF_TESTS` → `PROOF_1_TESTS` /
  `PROOF_2_TESTS`; `.PHONY` updated. The 150 m Go deadline and the
  155 m job budget carry over unchanged per leg.
- ci.yaml: one proofs worker job becomes two (same steps, budget, and
  pin discipline); the three wrappers need both legs and the pinned
  verdict step checks `needs.integration-proofs-1.result` and
  `needs.integration-proofs-2.result`.
- test/integration/ci_contract_test.go: `proofLegs` pins the
  target↔proof pairing (replacing `proofsTarget`/`proofNames`/
  `proofPattern`); both legs pinned in `goTestTargets` and
  `workerJobs`; `wrapperNeeds` is four workers; `wrapperFixture`
  renders its needs list from `wrapperNeeds`; mutation cases
  re-anchored and extended — each leg dropped from the workflow, a
  leg dropped from the Makefile, both legs collapsed into the shard
  job, and a leg collapsed into the other leg's step (60 subtests,
  from 57).
- docs/design/{ci-sharding,ci-failure-diagnostics}.md and the
  lifecycle/stackrox test-file headers updated where they stated the
  single proofs job.

### Why
The proofs job ran both product proofs serially: 15:46 (51211725021),
22:23 (51230750049), 17:37 (51245887160) live; 14:03 and 15:16
dead-era (50905548016, 50918731877), peaking at 24:50. That sat above
every dead-era shard and second only to the live red-machine-config
shard. Per-test durations from those jobs' logs: CO
366.73/328.88/490.16 s, StackRox 509.61/953.45/496.60 s — live
medians 366.73 s and 509.61 s, job overhead outside Go 60–70 s. Each
proof is one indivisible test, so one proof per leg is the natural
split: expected ~7 m and ~10 m of wall per leg.

### How
Same contract-change class as the 4→7 reshard: pins, mutation
anchors, and fixtures move with the shape in one commit; the
partition property (union over seven shards plus two proof legs =
every test, each exactly once) is unchanged.

### Testing / verification
- `go build -tags integration ./...` green; `go vet` (tagged and
  untagged) and gofmt clean; `go test ./tools/...` green (check-pins
  reads the new ci.yaml).
- `go test -tags integration -run 'TestCIContractHolds|
  TestPlacedWorkflowResolutionPaths|TestCIContractMutations'` green,
  60/60 mutation subtests, each refusal matching its pinned reason.
- Hosted: the draft PR's run (51306659855) closed the full battery
  green — integration-proofs-1 6 m 26 s (CO 320.75 s in Go),
  integration-proofs-2 10 m 09 s (StackRox 546.22 s), both within
  the ~7 m / ~10 m expectation and ~17 m ahead of the wall-setting
  red-machine-config shard (27 m 21 s; battery 27 m 39 s).

### Follow-ups
- None; the hosted legs measured within the expectation.

## 2026-12-23 — shard-6 rebalance: the red machine-config override isolated (draft PR #58, branch ci-shard-isolate-red)

**Status:** Committed on the round branch, opened as draft PR #58 to
main — never marked ready, never merged; the merge turn is the
orchestrator's.

### What
- Makefile: `SHARD_6_TESTS` reduced to
  `TestImageOverridesRedMachineConfigOperatorCreate` alone.
  `TestMachineConfigLayer` → `SHARD_1_TESTS`,
  `TestMachineConfigLayerWithWorkerNode` → `SHARD_4_TESTS`, and
  `TestCreateWithDuplicatedWatchedNamespaces`,
  `TestDaemonPreflightWedgedStoreQueryWarnsOnly`,
  `TestAssertRuleGroupLoadedDeadlineNamesReadError`,
  `TestAssertRuleGroupLoadedDeadlineNamesLoadedGroups`,
  `TestCIContractMutations` → `SHARD_7_TESTS`. Shard count, targets,
  deadlines, and the workflow unchanged.
- The Makefile header and the stale content claims in
  docs/design/ci-sharding.md, docs/design/ci-failure-diagnostics.md,
  and docs/PLAN.md's CI-cadence row re-derived from the live-fixture
  per-test medians (runs 51211725021, 51230750049, 51245887160); the
  per-test table's shard column follows the new split.

### Why
PR #57's fixture re-pick made the red override's designed 15-minute
rollout bound visible: shard 6 ran 25:31–28:42 of Go against the
30 m deadline (Dec 23 nightly 51245887160 left 1:17.788), the long
pole in every live run. The bound makes the test the indivisible
long pole — the LPT floor — so isolating it attains the modeled
minimum worst shard: 26:08 → 17:12.

### How
Ranked option 1 of the runtime analysis: Makefile-only, no matrix or
contract change — the guard reads shard membership through `make -n`,
so a same-count reshuffle needs nothing else.

### Decisions & trade-offs
- Seven shards kept: five and six tie seven at the 17:12 floor but
  load the backup legs higher; eight buys nothing. Seven moved tests
  beat a full LPT reshuffle (same floor, every test moved) and
  separate all three machine-config tests.
- 30 m deadline kept: the red test alone spans 16:55–17:26 across the
  live runs; the 21 m floor is untouched.

### Testing / verification
- `go build -tags integration ./...` green; `go vet ./...` clean.
- `go test -tags integration -count=1 -run 'TestCIContractHolds|
  TestCIContractMutations' ./test/integration/...` green, tagged and
  untagged — the holds check validates the new partition against the
  real Makefile; all 57 mutation subtests refuse their breaks.
- Hosted CI on the draft PR is the proof: shard 6 expected ~17–18 m
  of Go (the red test alone), recipients +0:48 (shard 7), +3:56
  (shard 1), +4:13 (shard 4), all other shards unchanged.

### Follow-ups
- On the hosted run, confirm the red fixture reaches the intended
  pool-bound path and the recipient legs hold deadline margin.

## 2026-12-21 — concise P1: the commentary sweep's cuts re-applied to the folded contract file (run_00mxxp038n_a7ebc631d1be, branch ci-core-reshard)

**Status:** Committed on the round branch; PR #52 moves to the new
head. Concise P1 on the gate cycle: the main fold (492e587) resolved
test/integration/ci_contract_test.go to the branch's pre-sweep-derived
version, and 4860d4d's re-application of PR #51's cuts was partial —
every divergent comment block matched the pre-sweep text. This commit
restores main's swept wording for the blocks the gate enumerated:
what-narrating docs on readable code, comments duplicating their own
addf messages or the tables they sit beside, and the placement-history
sentence in readPlacedWorkflow (main states the timeless shadow
hazard). The round's re-anchors stay untouched — the 21 m floor
comment and diagnostic, the seven-shard counts, the verdict echo,
the matrix literals, the mutation fixtures, and the test-invariant
doc pins.

### What
- test/integration/ci_contract_test.go: main's wording restored for
  the proofNames, proofPattern, workerJobs, wrapperJobs,
  expandedTarget, checkCIContract workflow-jobs, readPlacedWorkflow,
  and wrapperFixture doc blocks; the ciShape and
  validateExpandedRecipe/recipeShapeError doc comments, the
  parseGoDuration first sentence, the expandedTarget field comment,
  the needs/strategy/go-budget/wrapper-loop comments, and the
  "The shard partition." label dropped — main has none of them.
- docs/design/ci-sharding.md (concise P3 folded in): the four-shard
  comparison clause dropped — the merge-latency sentence beside it
  carries the why; the round-relative "recorded proof run"/"head run"
  referents name runs 50895051255 and 50900401300; the 961 s
  duration naming of the machine-config override dropped.

### Testing / verification
- `make test` green; `make lint` 0 issues; gofmt clean;
  `go vet ./...` and `go vet -tags integration ./...` clean;
  `go build -tags integration ./...` green.
- `go test -tags integration -run 'TestCIContractHolds|
  TestPlacedWorkflowResolutionPaths|TestCIContractMutations'` green,
  57/57 mutation subtests — comment-only change: the fixtures pin
  workflow and Makefile strings, not this file's comments.

### Follow-ups
- None for this round.

## 2026-12-21 — review P1 fix: the shard content floor stays 21 m (run_00mxxp038n_a7ebc631d1be, branch ci-core-reshard)

**Status:** Committed on the round branch; PR #52 moves to the new
head. Review P1 on the round close: the 13 m floor (fe5238b, set
from the re-derived ~8.5 m content bound) admitted a 15 m shard-6 Go
deadline — 15 m clears the headroom rule under a 35 m job budget —
but hosted run 50895051255 spent 1069.142 s in Go on that shard,
green; its two serial machine-config tests alone ran 1019.79 s. A
deadline that would cut off a known green run greens nothing, so the
floor returns to its pre-reshard 21 m, which no live budget touches
(30 m Go deadline under a 35 m job); the reshard changes no workflow
budget.

### What
- test/integration/ci_contract_test.go:
  `shardContentFloorMinutes` 13 → 21, its comment and the floor
  diagnostic re-derived from the hosted green-run evidence instead
  of the content bound; the floor mutation now sets shard 6 to
  15 m — the exact deadline the 13 m floor let through, headroom
  intact, so the case proves the floor is the check that bites.
- Makefile, docs/design/ci-sharding.md, docs/PLAN.md round item:
  the 13 m floor references aligned to 21 m.
- docs/design/ci-sharding.md: the wall-clock section distinguishes
  its estimates from the recorded actuals (proof run 19 m shard /
  25 m 08 s battery vs head run 15 m 44 s — review P2); the
  staged-placement section drops its derived-number restatement
  (concise P3). The round entry below links the head run
  50900401300 beside the proof run.

### Testing / verification
- `go test ./test/integration/ -run 'TestCIContractHolds|
  TestCIContractMutations'` green: the holds check validates the
  placed seven-shard workflow against the real Makefile (30 m shard
  deadlines clear the 21 m floor), and all 57 mutation subtests
  refuse their breaks — the re-anchored floor case refuses its
  15 m shard-6 deadline on the floor alone.
- `make build test` green; `go vet ./...` and
  `go vet -tags integration ./...` clean; `make lint` 0 issues;
  gofmt clean.
- Hosted on the new head: run 50905548016 (b71df46, `pull_request`
  on draft PR #52) green — 13/13 job instances, wall 16 m 32 s
  (21:40:03Z → 21:56:35Z). lint-unit 161 s runs the new floor and
  its mutation case; the shard legs wall 6 m 21 s – 16 m 13 s with
  shard 6 at 9 m 51 s, the proofs 14 m 03 s — the long pole moved
  to shard 7 this run, the per-run variance the records state.

### Follow-ups
- None for this round.

## 2026-12-21 — integration-core rebalance: 4 → 7 shards (run_00mxxd725k, branch ci-core-reshard)

**Status:** Closed out as draft PR #52 — opened on the gate-approved
head plus the review-correction docs commit (985a586), never marked
ready, never merged by this round; the merge turn is the
orchestrator's. The orchestrator placed the staged `ci.yaml.staged`
byte-identical into `.github/workflows/` mid-verify; the placement
commit carries the placed workflow with the commentary-gate folds.
Main is folded at the branch head: 492e587 merges fba95d4 (PR #51,
the commentary sweep). On the folded head verify and concise
approved; review's P1 — the 13 m floor admitted a 15 m shard
deadline a green hosted run already exceeded — is folded in as the
entry above, and the cycle re-runs from that head. The hosted green
proof is recorded below.

### What
- Makefile: `SHARD_1..7_TESTS` (LPT over nightly 50727352225's 60
  per-test durations, 57.2 m of content), `integration-core-1..7`
  targets, `.PHONY`, and the header re-derived (worst-shard content
  8.5 m cross-run, cold-start costs, the 13 m floor, the
  least-loaded rule for new tests).
- test/integration/ci_contract_test.go: `shardTargets` 4 → 7,
  `shardContentFloorMinutes` 21 → 13 (cross-run worst 8.48 m plus the
  4 m cold-start allowance), the `verdictStepRun` echo "all seven
  core shards", the matrix diagnostic re-anchored, and the mutation
  fixtures rebuilt (`SHARD_5..7` patterns, TestShardFive/Six/Seven,
  "an eighth matrix value"). Comment blocks the commentary sweep
  already rewrites are taken at the sweep's wording, so the main fold
  stays trivial.
- `ci.yaml.staged` (repo root, untracked): byte-identical to the
  placed `.github/workflows/ci.yaml`. Against the old four-shard
  workflow its five changed spots are the matrix [1..7], the three
  count-worded comments (header, core-shard, integration-proofs),
  and the verdict echo.
- Stale count claims: docs/PLAN.md CI-cadence row plus the new §7
  round item; docs/design/ci-sharding.md (measurement, balance,
  budgets, concurrency/wall clock, staged placement, per-test
  assignment table); docs/design/ci-failure-diagnostics.md;
  lifecycle_test.go's package comment.

### Why
The 4-shard balance was shaped around a 961 s test that now refuses
at plan time (0.4 s), leaving shard 1 at 9.4 m of wall while shards
2–4 ran 16–19 m (nightly 50727352225: 563/1038/952/1132 s). Seven is
the smallest count whose worst shard meets the ~10 m per-shard wall
bar with margin: six balances at 9.67 m of content ≈ 10.9 m of wall
before pull variance adds minutes; eight buys 0.6 m for one more
runner per PR.

### How
LPT (sort descending, equal-duration tests keeping measurement
order; fill the least-loaded, ties to the lowest shard) over run
50727352225's durations, cross-checked by evaluating
the same partition on run 50580021703's durations for the 54 tests
the two runs share. TestOLMDigestMapCoversLatestReleasedTag (PR #49,
landed after the measured run) has no duration — a network-bound
release-side guard, no Docker — and lands in the least-loaded shard
(4). The deadline hierarchy keeps `-timeout 30m` under
`timeout-minutes` 35; the floor constant moves to 13 m, above the
re-derived content bound and far under the Go deadline.

Per-shard content (seconds; run-A = 50727352225, run-B view =
50580021703 durations where present, run-A for the six it predates):

| shard | tests | run-A | run-B view |
|---|---:|---:|---:|
| 1 | 2 | 490.62 | 490.62 |
| 2 | 4 | 495.65 | 508.52 |
| 3 | 5 | 496.21 | 468.42 |
| 4 | 31 | 487.80 | 485.28 |
| 5 | 5 | 488.68 | 487.00 |
| 6 | 8 | 488.01 | 494.01 |
| 7 | 6 | 488.02 | 481.34 |

Caps: max 496.21 s run-A (≤ 510), max 508.52 s run-B view (≤ 525).

### Testing / verification
- Post-placement, commentary folds in (umask 0022): `make test` green
  — every package ok, TestCIContractHolds validating the placed
  seven-shard matrix against the real Makefile, all 57 mutation
  subtests refusing their breaks — `make lint` 0 issues, gofmt clean,
  `go vet` untagged and `-tags integration` clean, `go build` green.
- The verify node re-derived both nightlies' per-test durations from
  the live `gh` logs and recomputed the balance and partition
  independently: identical to the tables above.
- Pre-placement: TestCIContractMutations green (every case refuses
  its break); TestSelfTestContractHolds/Mutations and
  TestPlacedWorkflowResolutionPaths green; TestCIContractHolds red
  with exactly the four placement-pending violations (matrix values,
  verdict echo × 3) and no Makefile-side violation — the partition
  (union of shards plus proofs = all 63 package tests, pairwise
  disjoint, no shard empty) passes against the real Makefile.
- A scratch probe ran the full contract check against the staged
  bytes: the only violation was the probe's own phantom test name,
  so the staged workflow satisfies every invariant and placement
  will go green (probe preserved at
  /tmp/opencode/staged-scratch-verify_test.go).
- `make -n integration-core-N` expands to the pinned one-line recipe
  for all seven shards; gofmt clean; `go vet` untagged and
  `-tags integration` clean; `go build ./...` green.
- Balance recomputed independently from the measurement files
  (/tmp/opencode/lpt.py cross-check): same partition, same sums.

### Hosted proof — run 50895051255 on PR #52

Green, `pull_request` on draft PR #52 at 985a586:
https://github.com/stackrox/kind-ocp/actions/runs/50895051255.
All 13 job instances green — nine battery workers (lint, seven
shard legs, proofs) plus the TLS lane and the three wrappers — wall
clock 25 m 08 s (20:45:06Z createdAt → 21:10:14Z final job
completed_at). The three required contexts report SUCCESS at the
head SHA beside the ten worker checks.

All seven shard legs started together, 20:45:12–20:45:14Z — inside
2 s, far inside the ~1 m bar. Per-job walls: shard 1 8 m 42 s,
shard 2 9 m 59 s, shard 3 8 m 57 s, shard 4 9 m 31 s, shard 5
9 m 04 s, shard 6 19 m 00 s, shard 7 9 m 48 s; lint-unit 2 m 29 s;
integration-tls 16 s; integration-proofs 24 m 50 s; the wrappers
2–3 s each, reporting after every worker.

Six of seven legs sit on the ~10 m bar. Shard 6's 19 m is one
test's variance, not the balance: TestMachineConfigLayer ran
739.90 s against 195.15 s measured (223.29 s cross-run view) — the
MCO rollout-wait behavior — and the leg's `ok` line is 1069.142 s
against 488.01 s of measured content, far under the 30 m Go
deadline. The proofs bound the battery as the design states:
TestStackRoxSensorRoleDiscovery ran 1004.49 s against the 563.06 s
cross-run max (`ok` 1422.358 s), so the battery wall is the proofs'
variance; the rebalanced core itself walls at ~9–10 m a leg. The
head run 50900401300 (6437f45) is the estimate side confirmed:
13/13 green, wall 15 m 44 s with the proofs at 15 m 28 s, per-leg
walls 6 m 38 s – 14 m 34 s — the long pole moves between runs; the
battery is bounded by the proofs either way.

### Follow-ups
- None for this round.

## 2026-12-16 — force-cancel probe: the wrappers never report, merging blocked by the unsatisfied ruleset (run_00mxq4lkp9_69590fc958de, branch ci-parallel)

**Status:** Committed on the round branch. Review P1 on the prior
pass: run 49818244516 was an ordinary `gh run cancel` — the ordinary
endpoint, not the force endpoint — and the entry below is corrected
in 2ef67b8. This pass force-cancels a fresh run and records the
state at its SHA.

- Probe — run 49825872729 at 2ef67b8 (docs-only tip, the battery
  unchanged):
  https://github.com/guzalv/kind-ocp/actions/runs/49825872729.
  All six workers started 14:56:08Z and were running when
  `gh run cancel --force 49825872729` was submitted at 14:56:32Z —
  acknowledgment "✓ Request to force cancel workflow 49825872729
  submitted.", exit 0. Every worker concluded CANCELLED at
  14:56:33Z (immediate kill, no grace) and the run at 14:56:34Z.
- Observed, and different from ordinary cancellation: the three
  always() wrappers were never scheduled. The SHA's check-runs API
  holds exactly six check runs — the workers, all github-actions,
  all conclusion cancelled — and zero for the required context
  names; the PR rollup at that head shows the same six. Run
  49818244516 (ordinary cancel) scheduled its wrappers after the
  cancellation and they reported FAILURE; force-cancel does not.
  The reviewer's concern was correct: ordinary cancellation's red
  wrappers do not prove the force case.
- Merging stays blocked, check-specifically: ruleset 29592739
  (ci-required-on-main, enforcement active) requires exactly
  "lint and unit tests", "integration core (Docker)",
  "integration proofs (Docker)" (integration_id 15368). At 2ef67b8
  none of the three exists as a check run, let alone SUCCESS — the
  ruleset is unsatisfied, so any non-bypass merge is refused. §19's
  allowance holds: a force-cancel need not produce a wrapper
  verdict as long as merging stays blocked.
- Exit condition: this commit's run — the new tip's — must be green
  (verified post-push, recorded by the gates against the live run).
  The prior tip's run 49819020173 (103c4b5) verified green, 9/9,
  20 m 55 s (createdAt 14:23:57Z → last job 14:44:52Z). Longest
  green run so far: 24 m 28 s (49802792989 at 116d9a8, 13:02:03Z →
  13:26:31Z). No green run has reached 25 m; the 788 re-shard item
  stays closed.
- Follow-up for a pass touching test/integration/ci_contract_test.go:
  review P2 (ENOTDIR refusal shape) and P3 (comment trim) remain.

## 2026-12-16 — red-path probes: failing shard and ordinary cancellation redden the required contexts (run_00mxq4lkp9_69590fc958de, branch ci-parallel)

**Status:** Committed on the round branch. Two probe commits pushed to
PR #15 and reverted; the restored tip is the revert commit 30a90dd
(empty tree diff against 79d99eb). Merging-blocked evidence is
GitHub's check data at the exact probe SHAs, not the draft's BLOCKED
mergeStateStatus: the CLI identity is the ruleset's PR bypass actor,
and a draft is BLOCKED regardless of checks.

- Failing shard — run 49814322100 at 4079a62:
  https://github.com/guzalv/kind-ocp/actions/runs/49814322100.
  The probe commit (4 insertions, one t.Fatalf) failed exactly one
  test, shard 2's TestAssertRuleGroupLoadedRetriesTransientFailure —
  the sole red in the leg's log; the guard, lint-unit, shards 1/3/4
  and the proofs worker all stayed green, fail-fast false letting
  every shard report. All three required contexts reported FAILURE
  with GraphQL CheckRun.isRequired(pullRequestNumber:15) = true —
  "lint and unit tests", "integration core (Docker)",
  "integration proofs (Docker)" — rollup FAILURE: the checks the
  ruleset requires on PR #15 all failed at the head SHA, so merging
  is blocked for any non-bypass actor. The verdict steps ran, not
  skipped ("battery red: the integration core shards reported
  failure"), and the failing shard stayed named by its own red check,
  "integration core shard 2 (Docker)". Wall clock 17 m 27 s
  (14:01:32Z → 14:18:59Z).
- Ordinary cancellation — run 49818244516 at 30a90dd, cancelled 95 s
  in: https://github.com/guzalv/kind-ocp/actions/runs/49818244516.
  The completed tool call was `gh run cancel` without `--force` —
  the ordinary cancel endpoint, not the force endpoint. All six
  workers concluded CANCELLED; the three required contexts still ran
  and reported FAILURE (isRequired = true, rollup FAILURE), the
  verdict step naming the cancelled workers ("battery red: the lint
  and unit tests worker reported cancelled"). Observed: GitHub
  scheduled the always() wrappers after the workers' cancellation,
  so an ordinary cancel reddens the contexts outright — stronger
  than the contract's allowance for a force-cancel, which only
  requires merging to stay blocked with the contexts never green.
  The required checks failed at the head SHA; merging stays blocked.
  The force-cancel probe (`gh run cancel --force`, a different
  endpoint) stays open; the entry above records it.
- Exit condition: the battery at the restored tip is byte-identical
  to 79d99eb, and this commit's run — the tip's latest — must be
  green (verified post-push, recorded by the gates against the live
  run).

## 2026-12-16 — hosted green proof: 19 m 57 s at the PR #15 tip (run_00mxq4lkp9_69590fc958de, branch ci-parallel)

**Status:** Committed on the round branch. Docs-only pass — evidence
recording; no code, workflow, or Makefile change.

- Evidence run 49805625516 — `pull_request` on PR #15 at e100ed7,
  the tip carrying the Lstat guard fix:
  https://github.com/guzalv/kind-ocp/actions/runs/49805625516.
  All 9 jobs green. Wall clock 19 m 57 s (createdAt 13:16:51Z →
  final job completed_at 13:36:48Z) — inside §19's ~19 m estimate,
  under the 25 m bar.
- Per-job: lint-unit 2 m 04 s; core shard 1 16 m 50 s, shard 2
  16 m 33 s, shard 3 15 m 53 s, shard 4 19 m 32 s (long pole);
  integration-proofs 14 m 42 s; wrappers — lint and unit tests 5 s,
  integration core 3 s, integration proofs 3 s, each reporting after
  all workers.
- The three required contexts report success at e100ed7 via the
  github-actions app: "lint and unit tests", "integration core
  (Docker)", "integration proofs (Docker)", beside the four shard
  checks and both worker checks.
- Corroboration: 49800152292 (4888408) 21 m 50 s and 49802792989
  (116d9a8) 24 m 28 s, both all-green (same measure: run createdAt →
  final job completed_at). The long pole moves between
  runs (shard 3: 24 m 16 s there, 15 m 53 s here) — hosted runtime
  variance; these timings alone do not show where the added time went.
  No green run reached 25 m; the
  conditional re-shard increment closes as not triggered.
- Follow-up for a pass touching test/integration/ci_contract_test.go:
  review P2 (ENOTDIR refusal shape) and P3 (comment trim) remain.

## 2026-12-16 — staging-probe review fix: any entry at the staging path refuses (run_00mxq4lkp9_69590fc958de, branch ci-parallel)

**Status:** Committed on the round branch. Review P1 on the flip:
the staging probe read the file, so a dangling symlink at the
staging path read as `ErrNotExist` — treated as absence — and a
directory there failed naming only the staged path.

- `readCIWorkflow`'s staging probe is `os.Lstat`: any entry at the
  staging path is the refusal naming both paths; only a clean
  `ErrNotExist` falls through; any other lookup error is the same
  refusal, also naming both paths. The placed-file side is
  unchanged.
- `TestReadCIWorkflowPaths` pins the two shapes the read-based
  probe mishandled: a dangling staging symlink beside the placed
  workflow, and a directory at the staging path. Both reuse
  refusalMustNameBoth. The 54 mutation cases are untouched.
- Red-green proof (throwaway detached worktree at 116d9a8, test
  edits only): the symlink probe reddened the old code by serving
  the placed body; the directory probe reddened it by omitting the
  placed path from the error.
- Design §18's contract-test paragraph now states the any-entry
  rule (lstat probe, only a missing entry falls through).

Verified under umask 0022: TestCIContractHolds,
TestReadCIWorkflowPaths, TestCIContractMutations 54/54 green —
tagged and untagged; `make build test`, `go vet` untagged and
`-tags integration`, `make lint` (0 issues), gofmt clean.

## 2026-12-16 — flip repair: TestCIContractHolds call order restored (run_00mxq4lkp9_69590fc958de, branch ci-parallel)

**Status:** Committed on the round branch; a4bc7e4 as pushed failed
its own guard.

- a4bc7e4 swept up a concurrent edit to the TestCIContractHolds call
  site — the arguments swapped against the unchanged (staged, placed)
  signature — so the pushed tip read the placed file as a "staging
  copy" and refused it: TestCIContractHolds red locally, lint-unit
  failure on run 49802215467 (cancelled as superseded).
- Repair: the call reads (stagedWorkflowPath, placedWorkflowPath)
  again; nothing else changes. Verified under umask 0022:
  TestCIContractHolds, TestCIContractMutations (54/54),
  TestReadCIWorkflowPaths green; go vet untagged and -tags
  integration; gofmt clean.
- B's evidence run is the post-repair push's run; 49802215467 never
  qualified.

## 2026-12-16 — placement landed (4888408, PR #15, recorded after the cancelled run) + the readCIWorkflow flip to the placed file (run_00mxq4lkp9_69590fc958de, branch ci-parallel)

**Status:** Both committed on the round branch. The placement landed
in a normal session after run run_00mxpzmxu4_4bb73c284022 was
cancelled at step 19 — this entry records it because the cancelled
run's entry was never written. Not merged; PR #15 stays draft.

### What
- Placement (4888408): `git mv -f tools/ci/workflow-staging.yaml
  .github/workflows/ci.yaml`; the staging path is gone, the branch
  pushed, draft PR #15 opened. First sharded run 49800152292 was
  in flight on that commit as this pass started.
- `test/integration/ci_contract_test.go`: `readCIWorkflow` serves
  the placed file alone. A staging copy at the old path is a
  refusal naming both paths — with the placed file present or not —
  and the staged body is never returned.
  `TestReadCIWorkflowPaths` pins all four shapes: staging alone,
  both present, placed alone (serves), neither. The file-header and
  function comments now state the placed-file-only contract.
- Docs: §19's staged-placement paragraph records the landed move
  and flip (and its "authored" typo); §18's record
  (docs/design/ci-failure-diagnostics.md) drops the stale
  staged-wins resolution wording and the stale "four go-test
  targets" count (seven since the sharding increment); PLAN.md §7
  splits the third sub-increment — placement+flip checked, the
  hosted green proof, the red-path probes, and the conditional
  re-shard left open.

### Why
A staging copy left beside the placed workflow would make the guard
validate a file GitHub never runs — the silent-shadow shape the
design record refuses. With the placement landed, preferring the
staged copy is no longer the move's convenience; it is a hole, and
the flip closes it with a refusal.

### How
`readCIWorkflow` reads the staged path first: any successful read
is the refusal; `ErrNotExist` falls through to the placed file; any
other read error fails closed. Neither file present fails naming
both paths. On this checkout the resolution is placed-serves —
`TestCIContractHolds` green against the placed file is that proof.

### Testing / verification
- `go test ./test/integration/ -run 'TestCIContractHolds|
  TestReadCIWorkflowPaths'` under umask 0022: green.
- `TestCIContractMutations`: 54/54 subtests refuse their breaks
  (counted from -v output).
- `make build test`, `go vet ./...`, `go vet -tags integration
  ./...`, `make lint` (0 issues), gofmt clean — all under umask
  0022.

### Follow-ups
- Hosted green proof on PR #15: the flip commit's pull_request run
  green, wall clock under 25 m, run URL and per-job timings here.
- Red-path probes: a single failing shard reddens all three
  required contexts; a force-cancelled run leaves merging blocked.
- Re-shard only if the green proof runs 25 m or more.

## 2026-12-16 — increment 3 (dev share): origin/main merged, merge-key refusal added; placement handed to a normal session (run_00mxpzmxu4_4bb73c284022, branch ci-parallel)

**Status:** Committed on the round branch, local only — the placement
`git mv` needs a normal session: the session protection refuses
workflow nodes writing `.github`, exactly as the design record said.

### What
- `origin/main` d3e8250 (PRs #13/#14 + the P1 endgame) merged into
  `ci-parallel` (856ddb3). The round brief's expected
  `test/integration/preflight_test.go` conflict did not materialize;
  only `docs/PLAN.md` §7 conflicted and auto-merged with both sides'
  items intact. Main touched nothing under `test/`, `Makefile`,
  `.github/`, or `tools/ci` that this round changes.
- Full local battery on the merged tree, before and after this
  change set: contract guard + mutations, `make build test`,
  `go vet ./...`, `make lint` — all green.
- `test/integration/ci_contract_test.go`: the guard refuses a literal
  `<<:` in the workflow text before the yaml.v3 decode (verify's
  close: yaml.v3 folds merge keys, GitHub's parser rejects them —
  the guard would otherwise stay green on a workflow GitHub cannot
  run). Mutation table 53 → 54. Review P3 folded in: the one-caller
  `withoutTests` helper inlined at the lost-proof case.
- `tools/ci/workflow-staging.yaml`: the header's staged-placement
  paragraph deleted — stale history after the move, and `.github`
  edits are normal-session-only then.
- Design records updated to the landed placement mechanism
  (docs/design/ci-sharding.md §"Staged placement and hosted proof",
  docs/design/ci-failure-diagnostics.md §"The staged placement"):
  the move, the follow-up `readCIWorkflow` flip to the placed file
  alone, and the hosted proof obligations.

### Why
The placement increment's precondition was the origin/main merge
(main had moved 24 commits past the branch point). The merge-key
refusal closes the one guard gap the verify node named: the guard
must never stay green on a workflow GitHub cannot parse.

### How
The merge was clean apart from `docs/PLAN.md` (auto-merge kept both
sides). The merge-key check runs on the raw workflow bytes before
the decode so it fires even when yaml.v3 can parse the file — the
exact false-green shape.

### Testing / verification
Guard + 54 mutations, `make build test`, `go vet ./...`,
`make lint` — all observed green on the merged tree at this change
set. The hosted proof is still pending: it requires the placed
workflow.

### Follow-ups
- Normal session (the handoff): `git mv -f
  tools/ci/workflow-staging.yaml .github/workflows/ci.yaml`, commit,
  push `ci-parallel`, open the PR as a draft.
- Follow-up dev pass on the branch: flip `readCIWorkflow` to the
  placed file alone (refusing a surviving or reintroduced staging
  copy), run the hosted red-path probes (a single-shard failure
  reddens all three required contexts; a force-cancel leaves merging
  blocked), record the green run URL and timings here, tick the
  PLAN.md increment.
- The `needs: []`-vs-"nonempty" wording nit from triage was not
  locatable in tracked files (it describes the round brief, which is
  untracked); not taken.

## 2026-12-16 — increment 2 review fixes: worker independence enforced, verdict defined once (run_00mxpzmxu4_4bb73c284022, branch ci-parallel)

**Status:** Committed on the round branch, local only — not pushed
(the increment-2 placement gate stands: the live workflow still runs
the deleted `make integration-core`).

### What
- `test/integration/ci_contract_test.go`: review P1 — no worker may
  carry `needs:`, and `strategy:` only on the shard job. The two
  probes that passed the old guard are refusal cases: `lint-unit`
  needing `core-shard` (lint skipped whenever a shard burns) and
  `integration-proofs` behind a matrix (both proofs run per leg).
  Review P2 — the missing-proof mutation now removes only the one
  proof from the oracle (the shard names stay) and asserts the
  proof-specific diagnostic, so it cannot pass on an unrelated shard
  refusal. Mutation table 51 → 53 (the increment-2 entry's "52" was
  off by one; corrected to the verify node's count).
- `tools/ci/workflow-staging.yaml`: review simplicity item — the
  three wrappers' identical step lists collapse to one anchored
  `steps: &verdict-steps`, aliased by `core-verdict` and
  `proofs-verdict`. GitHub Actions documents anchor/alias support
  ("Reusing workflow configurations" in the Actions docs); no
  context, dependency, or diagnostic changes.
- `docs/design/ci-sharding.md` §19: the guard-spec enumeration and
  the mutation list gain the two worker pins; the "one text" note
  now says the workflow file itself carries one anchored steps list;
  the proofs' 15.5 m is labeled start-to-ok-line, not job wall (the
  jobs-API wall is 15 m 52 s).

### Why
The guard decoded worker `needs` and `strategy` but never checked
them, so a workflow that gates lint on a shard or duplicates the
proofs behind a matrix passed green — breaking the
unconditional-lint and exact-once coverage contracts (§19) with the
guard silent.

### Testing / verification
- `go test ./test/integration/ -run 'TestCIContractHolds|
  TestReadCIWorkflowPaths'` under umask 0022: green — the guard
  accepts the anchored workflow, so yaml.v3 resolves the alias into
  three identical pinned verdict steps. PyYAML resolves it the same
  way independently.
- `TestCIContractMutations`: 53/53 subtests refuse their breaks with
  the intended messages (counted from the run output).
- `make build test` green under umask 0022; `go vet` untagged and
  `-tags integration` clean; gofmt clean; `make lint` 0 issues.

### Follow-ups
- Increment 3 (placement) unchanged and still the push point. While
  re-verifying against the merged tree, also consider verify's P3:
  cross-check the tagged binary's `go test -tags integration -list`
  against the guard's text scan, closing the narrower-build-tag gap.

## 2026-12-16 — increment 2: shard targets, staged workflow, guard extension (run_00mxpzmxu4_4bb73c284022, branch ci-parallel)

**Status:** Committed on the round branch, local only — not pushed.
The live workflow still runs `make integration-core`, which this
increment deletes, so the branch must not reach a hosted runner
before the placement (increment 3).

### What
- Makefile: `integration-core` (90m, `-skip`) replaced by
  `integration-core-1..4` (30m each, `-run` over `SHARD_1..4_TESTS`,
  the §19 LPT assignment), `.PHONY` updated, the PROOF_TESTS comment
  re-anchored to the new partition, and the run-49688400819 note
  corrected: the red run died two tests short, not one
  (`TestCreateWithDuplicatedWatchedNamespaces` killed at 23 s
  mid-run; `TestServiceCALayer` never started).
- `tools/ci/workflow-staging.yaml` (new): the six-job workflow —
  workers `lint-unit`, `core-shard` (4-leg matrix, `fail-fast:
  false`), `integration-proofs` (both minus their display names;
  core-shard keeps the pinned shard-numbered one) — and wrappers
  `lint-verdict` / `core-verdict` / `proofs-verdict` owning the three
  required contexts, each `if: always()` at job and step with the
  shared verdict script. Header keeps the posture block minus the
  dead `BRIEF §10.3` pointer.
- `test/integration/ci_contract_test.go`: the guard grows from three
  jobs to six. New pins: the whole matrix shape (exactly
  `shard: [1, 2, 3, 4]`, `fail-fast: false`, no exclude/include),
  the wrapper shape (exact display name, exact three-worker needs,
  the two `always()` literals, the verbatim verdict text, exactly one
  step, no actions), the worker name ban (lint-unit /
  integration-proofs carry no display name; core-shard's is pinned),
  `continue-on-error` banned at job and step, and the shard partition
  — the four `-run` filters are parsed anchored alternations checked
  against the package's real tests: union over shards plus proofs is
  every test, pairwise disjoint, no shard empty, every shard deadline
  ≥ the 21 m content floor. The mutation table grows from 31 to 51
  cases (every §19 case plus the matrix-exclusion,
  wrapper-dropped, and matrix-name cases the gates asked for).
- Docs: design §19 fixes from the gates (display-name conflict
  resolved by pinning the example's shard-numbered name and
  forbidding display names on the other two workers; one additive
  cold-start allowance — ~1 m node-image pull plus up to 3 m of
  re-pulls — putting the content floor at 21 m; the security section
  now says exactly what the guard enforces and what stays
  review-enforced; "worst upward movers"); §18's budget table and
  stale claims; PLAN §2 CI-cadence row and §5 duration mention; the
  lifecycle package comment names the shard targets.

### Why
Increment 2 of the §19 plan: the shard balance, job structure, and
verdict contract become executable and guarded before anything
touches the live workflow. The gates' P2s (display-name conflict,
cold-start arithmetic, the overstated guard claim) were folded in
while editing the same files.

### How
The staged file is what `readCIWorkflow` prefers while it exists, so
the extended guard validates the staged six-job shape against the
real Makefile in `make test` — the live `.github/workflows/ci.yaml`
is untouched and ignored until the orchestrator's `git mv`. Shard
contents live only in the Makefile's `SHARD_*_TESTS`; the guard
reads them through `make -n` expansion, so re-balancing stays a
one-file edit. The mutation fixtures are rebuilt for the six-job
shape with fixture-local shard names (TestShardOne…TestShardFour),
so the mutation test never goes stale when the real package gains a
test.

### Decisions & trade-offs
- 21 m content floor (review P2): the cold-start costs are additive
  (node-image pull + re-pulls), so the floor is 16.84 m + 4 m
  rounded to 21 m, not 20 m. The 30 m Go deadline clears either.
- core-shard keeps a pinned display name; lint-unit and
  integration-proofs must carry none (review P2): the shard-numbered
  name cannot collide with a required context, while a plain worker
  name could — refusing it wholesale is simpler than screening
  worker names against the context list.
- The matrix is pinned as a whole map, not just the values list:
  an `exclude:` removes a leg without changing the list, and a
  values-only pin would not see it (review P2 + security).
- Wrapper `needs` is pinned as a set: reordering the three workers
  is cosmetic and must not refuse.

### Testing / verification
- `go test ./test/integration/ -run 'TestCIContractHolds|
  TestCIContractMutations|TestReadCIWorkflowPaths'`: all green.
  TestCIContractHolds passes with the real Makefile and the staged
  workflow — the 48 package tests partition 4+11+22+9 across the
  shards plus the 2 proofs, each exactly once, every shard deadline
  30 m ≥ the 21 m floor, all six jobs matching their pins. All 51
  mutation subtests refuse their breaks with the intended messages.
- `go vet ./test/integration/` and `go vet -tags integration
  ./test/integration/` clean; `gofmt` clean; `golangci-lint run`
  reports 0 issues.
- `make test` green under umask 0022 (the CI umask). Under this
  VM's umask 0002, `internal/verify/stackrox` fails on
  group-writable `t.TempDir()` ancestors — pre-existing and
  unrelated to this diff (the package is untouched; the failure
  cites /tmp modes, and it reproduces without these changes).
- `make -n integration-core-N` expands to the exact pinned one-line
  recipe for all four shards.

### Follow-ups
- Increment 3 (orchestrator): merge `origin/main` into `ci-parallel`,
  re-verify the balance and guard against the merged tree, placement
  `git mv -f tools/ci/workflow-staging.yaml .github/workflows/ci.yaml`,
  push, PR, hosted green battery under ~25 m with run URL recorded
  here; verify a failing shard reddens all three required contexts
  and a force-cancelled run leaves merging blocked; explicitly
  review job-level permissions and `persist-credentials: false` on
  every checkout (the guard does not check those).

## 2026-12-16 — increment 1 revision: wrappers own all three required contexts, measurement corrections (run_00mxpzmxu4_4bb73c284022, branch ci-parallel)

**Status:** Committed on the round branch (review-fix pass; docs-only,
no workflow, Makefile, or test edit).

### What
- `docs/design/ci-sharding.md` (§19): all three required contexts
  become wrapper jobs over the workers — the shard matrix included —
  replacing increment 1's core-only wrapper. Worker/wrapper job split,
  budget table with a 20 m shard content floor, concurrency (9 job
  instances, 6 concurrent peak), wall clock, and the increment-2
  guard spec with its extended mutation list.
- Two measurement corrections, re-derived from the fetched hosted
  logs: the StackRox proof's cross-run max is 563.06 s (run
  49688400819's green proofs job), not 529.70 s; the worst cross-run
  movers are the green-sidecar create (+12.4 %) and the StackRox
  proof (+14.5 %), not the route-shim and machine-config creates.

### Why
The round's review (P1) and the round item in PLAN.md §7 require the
three exact context names to report from wrapper jobs that need the
matrix; increment 1's record wrapped only the core and left lint and
proofs as direct jobs holding their contexts. Direct jobs are
structurally unskippable, but the binding texts are explicit, so the
record moves to the uniform aggregate topology instead of the simpler
per-suite one.

### How
Six jobs: workers `lint-unit`, `core-shard` (matrix, 4 legs),
`integration-proofs` — today's jobs minus their display names — and
wrappers `lint-verdict`, `core-verdict`, `proofs-verdict` owning the
required context strings. Each wrapper needs all three workers, always
runs (`if: always()` at job and step), and its verdict step succeeds
only when all three `needs.*.result` are exactly `success`. Every
required context is therefore the whole battery's verdict.

### Decisions & trade-offs
- Uniform aggregation over per-suite wrappers: a wrapper over one
  unskippable worker guards nothing its worker does not, and a
  partial-needs wrapper can hold a context green while another worker
  burns. The guard pins each wrapper's `needs` to exactly the three
  workers.
- The lint context now reports at battery end (~18 m) instead of
  ~2 m. Merge latency is unchanged — the core was always the long
  pole.
- The 20 m shard content floor (16.84 m cross-run worst content plus
  the 3 m cold-start upper allowance): a 10 m Go deadline behind a
  35 m timeout passes the deadline hierarchy yet greens nothing; the
  guard must refuse it.

### Testing / verification
- Docs-only; nothing to run. The corrections were recomputed from the
  raw hosted logs fetched for increment 1: `TestStackRoxSensorRoleDiscovery`
  passed at 563.06 s in run 49688400819 vs 491.56 s in 49757584125;
  `TestImageOverridesGreenSidecarCreate` at 342.76 s vs 305.06 s; the
  red run's proofs `ok` line totals 923.379 s (15 m 49 s from job
  start to the ok line; the jobs API wall is 15 m 52 s).
- Concurrency recomputed for the 9-instance graph: wrappers cannot
  run alongside the workers they need, so a battery peaks at 6
  concurrent jobs (1 lint + 4 shards + 1 proofs), 18 for three
  overlapping batteries.

### Follow-ups
- Increment 2 implements §19 as revised: Makefile shard targets,
  staged 9-instance workflow, guard extension with the extended
  mutation list, plus the two standing-comment corrections §19 names
  (the Makefile's "one test short" note on run 49688400819 — two
  tests were unrun — and the staged header's dead `BRIEF §10.3`
  pointer).
- Increment 3 (orchestrator) unchanged; see §19's staged-placement
  section.

## 2026-12-16 — increment 1: per-test measurement, shard design record (run_00mxpzmxu4_4bb73c284022, branch ci-parallel)

**Status:** Committed on the round branch. No workflow, Makefile, or
test edit in this increment — the objective orders measurement and
design before any workflow change.

### What
- `docs/design/ci-sharding.md` (§19): the standing design — the
  measurement with its reconciliation, the four-shard balance and its
  assignment table, the job structure (shard matrix, wrapper, required
  contexts), the binding wrapper-verdict contract, the budget table,
  concurrency and wall-clock arithmetic, the Makefile/guard plan, and
  the staged-placement plan.
- `docs/PLAN.md` §7: the round's roadmap item with the
  three-increment checklist. Increment 1 is checked.

### Why
The green PR battery runs 64 minutes and `integration core (Docker)`
owns 64 m 12 s of it (run 49757584125). The suite inside that job is
serial. The battery must land in tens of minutes without dropping the
shift-left commitment.

### How
Measurement source: the baseline run's core-job `go test -v` log,
fetched through `gh` (already hosted, green, free). Parsed the 46
top-level per-test durations; the sum (3820.2 s = 63.67 m) is exact —
the run's `ok` line totals 3820.212 s — and reconciles with the test
step (3840.2 s) and the job wall clock (3852 s = 64 m 12 s). The ~20 s
gap is the tagged binary's compile plus framework overhead; ~12 s is
checkout and setup-go. Cross-checked against runs 49688400819 (red,
deadline overrun — it died with two of its 46 tests unrun, one killed
mid-run, one never started) and 49568429343 (green, older suite):
between the two runs of this suite, no cluster-bound test (≥ 30 s)
moved more than +18 %, and the 961 s floor test is stable in both runs
that ran it. The serial numbers hide per-shard cold-start costs
(node-image pull ~1 m, re-pulled layer families); §19 carries them as
allowances in the wall-clock estimate.

### Decisions & trade-offs
- N = 4: the 961 s floor test bounds every shard count from below, and
  63.67 m / 4 ≈ 16 m puts each shard at that floor. N = 3 balances at
  21.1–21.4 m of content per shard (LPT over the same durations) —
  23–25 m with overhead and cold start, the bar gone; N ≥ 5 cannot
  beat the floor (LPT still leaves the floor test's shard the maximum)
  and buys nothing per runner.
- `fail-fast: false`: a red battery reports every failing shard, not
  just the first. Bounded cost, paid only on red. must-4 holds either
  way.
- Shard map in Makefile variables, partition validated dynamically by
  the guard against the package's real test functions (single edit
  point for re-balancing), over guard-pinned shard tables (two edit
  points for every re-balance). The guard still pins structure: shard
  count, matrix values, job wiring, the wrapper shape.
- 30 m Go deadline / 35 m timeout per shard: covers the cross-run
  worst content (16.84 m) plus the cold-start allowances with slack,
  so pull variance cannot turn a green run red, and a hang still
  reports by Go's own deadline (§18's hierarchy).

### Testing / verification
- Docs-only increment; no code to run. The measurement parse itself was
  verified: the 46 parsed test names equal the package's test functions
  minus the two proofs (diff empty), the precomputed partition over all
  48 package tests is complete and pairwise disjoint (asserted in the
  parse script), and the run's commit (1d19b3e) carries a test set
  identical to main abcd4b7 (diff empty).
- Numbers as committed in §19: shards 16.02 / 15.89 / 15.87 / 15.89 m
  measured, 16.02 / 16.02 / 16.84 / 16.17 m cross-run max; proofs
  15.14 m content in a 15 m 32 s job; expected battery ~19 m, upper
  estimate ~22 m with the cold-start allowances — under the 25 m bar.
  All LPT figures (N = 3, 4, 5) were recomputed from the parsed
  durations and match the record.

### Follow-ups
- Increment 2: Makefile shard targets + staged workflow +
  guard extension, per design §19 (including the §18/§2/§5 doc
  updates the new shape stales).
- Increment 3 (orchestrator): merge `origin/main` into `ci-parallel`,
  placement `git mv`, PR, hosted green proof under ~25 m with run URL
  and timings recorded here; verify a force-cancelled run leaves
  merging blocked.
