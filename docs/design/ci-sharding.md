# 19. Parallelize the Docker-gated CI battery — design record (§19)

History: docs/agent-worklog/ci-sharding.md. §18 owns the deadline
hierarchy, the failure diagnostics, and the staged placement; this
record adds only the sharding.

## The problem

The battery's wall clock is the serial core job: one runner, one
Docker daemon, one test at a time. Full test signal on every PR
(shift-left) is the standing commitment; the serial execution is the
cost. The fix is to shard the core across GitHub-hosted runners
(public repo: hosted standard jobs are free, ~20 concurrent).
Lint-unit (2 m) and the proofs legs (~7–10 m) run beside the core;
the core's shard count is the lever that moves the battery's wall
clock, down to the floor the slowest lane sets.

Non-goals: sharding lint-unit; any suite change for speed
(caching, shared clusters, fewer installs); self-hosted or larger
runners; ruleset or required-context changes; edits to other
workflows; any change to the nightly cadence or the pinned-input
determinism signal.

## The measurement

Balance is measured from a green hosted run's `go test -v` logs: the
per-test `--- PASS` durations, summed per shard. The suite is serial
(no `t.Parallel`), so shard content is additive; the per-test sum
reconciles with the run's `ok` line, and the gap to the job wall is
the tagged binary's compile plus checkout and setup. The current
balance is measured on the live-fixture per-test medians across runs
51211725021, 51230750049, and 51245887160: 61 core tests, 75.3 m of
content.

One caveat the serial numbers carry: each shard's daemon starts cold
and pays costs its serial number does not include — the node-image
pull (~1 m hosted) in its first cluster-creating test, and re-pulls
of layer-image families another leg's tests pulled first.

One dead-fixture-era comparison: between nightlies 50580021703 and
50727352225, no cluster-bound test (≥ 30 s) moved more than +19 %;
live-era spreads run wider (the ordinary machine-config test:
232–407 s).

## The balance: seven shards

The red machine-config override test runs alone in shard 6; its pool
wait aborts at the stable provenance refusal, so its content is
create-to-refusal plus cleanup — 204.75 s locally, 109.01 s warm. The
other shards balance at 8:23–12:29 of hosted-median content, and the
slowest is shard 4. The split was balanced while this test burned its
full 15-minute pool budget (1032 s of live-median content, the
indivisible LPT floor), so the shape is stale: re-balance from a
fresh hosted run's `-v` log (the rule below) before acting on the
gap.

Re-balance the same way from a fresh hosted run's `-v` log whenever
tests are added: edit the shard variables (below), nothing else; new
tests land in the least-loaded shard.
TestOLMDigestMapCoversLatestReleasedTag carries no measured duration
(a network-bound release-side guard, no Docker); it lands in the
least-loaded shard.

| shard | tests | live-median content |
|---|---:|---:|
| 1 | 3 | 8:49 |
| 2 | 4 | 9:09 |
| 3 | 5 | 8:23 |
| 4 | 32 | 12:29 |
| 5 | 5 | 9:06 |
| 6 | 1 | 3:25 local (fast-fail) |
| 7 | 11 | 10:09 |

Shard 4's test count is large because LPT heaped the zero-cost
diagnostics tests onto the least-loaded leg of the 4→7 split; shard 1
is the lightest leg now. Union of the seven
shards plus the two proof legs is every test in
the package, each exactly once (asserted against the package's test
functions; the per-test table below records the assignment).

## The proofs split

The proofs job ran both product proofs serially in one binary:
15:46–22:23 across the live-fixture runs (51211725021, 51230750049,
51245887160), up to 24:50 in the dead era — above every dead-era
shard, second only to the live red-machine-config shard. Each proof
is one indivisible test, so the split is one proof per leg:

| leg | proof | live median | live worst |
|---|---|---:|---:|
| `integration-proofs-1` | `TestComplianceOperatorFitness` | 366.73 s | 490.16 s |
| `integration-proofs-2` | `TestStackRoxSensorRoleDiscovery` | 509.61 s | 953.45 s |

Medians over the three live-fixture runs above; the dead-fixture runs
(50905548016, 50918731877) measured 315.87–366.19 s and
475.10–480.81 s. Job overhead outside Go is 60–70 s, so expected
per-leg wall is ~7 m and ~10 m. The 150 m Go deadline and 155 m job
budget carry over unchanged: the StackRox proof alone is budgeted
120 m locally, and a deadline that would cut off a green run greens
nothing. The cost is a second proofs runner per PR.

## Job structure

Five workers run the battery — four battery workers plus the
non-required TLS lane; three wrappers own the required
contexts. PLAN.md §7 is binding: the three exact context names keep
"reporting from wrapper jobs over the shard matrix" — never from a
direct job, never from a worker.

```yaml
  core-shard:
    name: integration core shard ${{ matrix.shard }} (Docker)
    runs-on: ubuntu-latest
    timeout-minutes: 35
    strategy:
      fail-fast: false
      matrix:
        shard: [1, 2, 3, 4, 5, 6, 7]
    steps:                       # checkout + setup-go, SHA-pinned, as today
      - name: Run the integration core shard
        run: make integration-core-${{ matrix.shard }}

  lint-verdict:                  # core-verdict and proofs-verdict:
    name: lint and unit tests    # identical, except their name: lines
    needs: [lint-unit, core-shard, integration-proofs-1, integration-proofs-2]
    if: always()
    runs-on: ubuntu-latest
    timeout-minutes: 5
    steps:
      - name: Aggregate the battery verdict
        if: always()
        run: |
          if [ "${{ needs.lint-unit.result }}" != "success" ]; then
            echo "battery red: the lint and unit tests worker reported ${{ needs.lint-unit.result }}" >&2
            exit 1
          fi
          if [ "${{ needs.core-shard.result }}" != "success" ]; then
            echo "battery red: the integration core shards reported ${{ needs.core-shard.result }}" >&2
            exit 1
          fi
          if [ "${{ needs.integration-proofs-1.result }}" != "success" ]; then
            echo "battery red: the integration proofs worker reported ${{ needs.integration-proofs-1.result }}" >&2
            exit 1
          fi
          if [ "${{ needs.integration-proofs-2.result }}" != "success" ]; then
            echo "battery red: the integration proofs worker reported ${{ needs.integration-proofs-2.result }}" >&2
            exit 1
          fi
          echo "battery green: lint and unit tests, all seven core shards, both product proofs"
```

- The workers keep their ids, steps, and budgets exactly as today,
  minus their `name:` lines: no two jobs may own one required
  context. Each `core-shard` leg is a plain `make integration-core-N`
  on its own ephemeral runner and Docker daemon; its pinned display
  name carries the shard number, so no shard leg can collide with a
  required context.
- The wrappers — `lint-verdict`, `core-verdict`, `proofs-verdict` —
  own the required contexts `lint and unit tests`,
  `integration core (Docker)`, `integration proofs (Docker)`. They
  are identical except `name:`: each needs all four workers, always
  runs, and runs one verdict step that succeeds only when every
  worker's aggregate result is exactly `success`. Each checks out
  nothing, uses no actions, holds no secrets.
- Each required context is therefore the whole battery's verdict: no
  worker failure, cancellation, or unexpected skip can leave a
  required check green or unreported. Ruleset 29592739 keeps binding
  the three exact context names to the Actions app, so main
  protection stays satisfiable with no ruleset change. Every job
  inherits the workflow's three triggers (`pull_request`,
  `workflow_dispatch`, `schedule`), so the nightly runs the same
  sharded battery.

### The wrapper verdict (binding)

A wrapper must run a verdict step, never express the verdict as a
wrapper skip: GitHub accepts conditionally skipped required jobs, and
that false-greens. Hence the pinned `if: always()` at both the job and
the step — the step is the only thing that can set the context's
verdict.

- Succeed only when every one of `needs.lint-unit.result`,
  `needs.core-shard.result`, `needs.integration-proofs-1.result`, and
  `needs.integration-proofs-2.result` is exactly `success` — GitHub's
  own aggregates (for the matrix, over all seven legs), not a matrix
  output (a last-written output is not proof of anything).
- Fail on `failure`, `cancelled`, or `skipped`, naming the worker and
  its result. A skipped aggregate is deliberately not accepted:
  sharding always runs all shards, so a skipped aggregate is
  unexpected and must fail.
- Each wrapper's `needs` is pinned to exactly the four workers — a
  shrunk `needs` would hold its context green while a worker burns.
- No `continue-on-error` anywhere; nothing may mask a worker failure.
- A force-cancel need not produce a wrapper verdict, but merging must
  stay blocked: the required contexts never report success on a
  cancelled run.
- `lint and unit tests` stays unconditional: its worker is a plain
  job (no `if:`, no `needs:`), and its wrapper's only condition is
  the pinned `always()` — never a skip condition.

`fail-fast: false` is a deliberate choice: a red battery reports every
failing shard, not just the first. The cost is bounded (at most seven
shards × their budgets) and paid only on red. must-4 holds either way —
each shard is a plain `go test` run whose Go deadline names the running
test.

## Budgets

| job | runs | Go deadline | timeout-minutes |
|---|---|---|---|
| lint-unit (worker) | `make build test` | 10m | 15 |
| core-shard (worker, ×7) | `make integration-core-N` | 30m | 35 |
| integration-proofs-1 (worker) | `make integration-proofs-1` | 150m | 155 |
| integration-proofs-2 (worker) | `make integration-proofs-2` | 150m | 155 |
| the wrappers (×3) | verdict step, no go test | — | 5 |

Per shard, modeled content is 8:23–12:29 of hosted-median content
plus shard 6's locally measured 204.75 s (the live runs whose medians
the other shards use, 16:55–17:26 on shard 6, predate the fast-fail).
The 30 m Go
deadline covers all of that plus the cold-start allowance (the ~1 m
node-image pull every shard makes plus up to 3 m of re-pulled layer
families where its tests overlap another leg's — 4 m at the top) and
the ≤2 m failure-diagnostics capture on a red run, while a hang still
reports by Go's own deadline at 30 m; the job's 35 m never fires first
(§18's hierarchy; the 5 m headroom is pinned by the contract test). A
deadline that would cut off a green run greens nothing, so the guard
holds a content floor for the shard targets at 21 m — above the 17.8 m
of Go a green hosted run already spent on one shard (run 50895051255;
per-test durations move between runs), below the 30 m deadline and
the 35 m job budget.
The wrappers run no go test, and their 5 m meets the guard's headroom
floor for a zero-Go-deadline job.

## Concurrency and wall clock

One battery is 14 job instances — ten battery workers (lint, seven
shard legs, two proofs legs) plus the TLS lane and the three wrappers — never
more than 11 concurrent: the wrappers need the battery's four
workers, never the TLS lane (a non-required lane), and run seconds
each. Two overlapping batteries peak at 22 — above the hosted
standard-job concurrency of 20, so an overlap queues two legs — and a
third queues. The nightly (04:17 UTC) rarely overlaps a human's PR.

The slowest shard is shard 4: 12:29 of content plus ~1.2 m of job
overhead (checkout, setup-go, compile, teardown) and the cold-start
allowance, projected ~14 m of wall; the other shards carry 8:23–12:29,
and shard 6's red test is 204.75 s locally. The proofs
legs run beside them (~7 m and ~10 m expected; the StackRox
leg's worst live run, 953.45 s, is ~17 m of wall), so the battery's
wall is set by shard 4 and the StackRox proof leg's worst case. These
are estimates over measured content; a
single test's hosted variance can move a run past them — run 50895051255
took 19 m on one shard and 25 m 08 s on the battery, run 50900401300
15 m 44 s (both in the worklog).
The release guard's unmeasured duration sits outside them. The three
contexts report together at battery end, so merge latency drops with
the battery; the long pole a faster core cannot move is now the
StackRox proof leg's worst case, not a designed wait.

## Nightly and determinism

The union of the seven shard patterns plus the two proof patterns is
every test in the package, each exactly once; every job inherits
every trigger, so the nightly covers the full suite. Its green remains
the determinism signal for the pinned inputs (node image, OLM release,
CO catalog), none of which sharding touches.

## Security posture

§18's standing constraints all hold: SHA-pinned actions only;
`permissions: contents: read` and no job grants more; plain
`pull_request`, never `pull_request_target`; no secrets on test jobs;
nothing uploads artifacts. The wrappers use no actions at all — no
checkout, no setup step, one shell verdict each.

The contract guard enforces the trigger set, the workflow-level
permission grant, the upload-artifact ban, and the job structure. It
does not check SHA pins, job-level permission grants, or secret
references — those are review-enforced: before placement, job-level
`permissions` on every job and `persist-credentials: false` on every
checkout are re-reviewed explicitly.

## The Makefile and the guard

- `SHARD_1_TESTS` … `SHARD_7_TESTS`: per-shard anchored alternations,
  the same make-escaped shape as `PROOF_1_TESTS`/`PROOF_2_TESTS`. Seven
  targets: `integration-core-1` … `integration-core-7`, each
  `go test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_N_TESTS)' ./test/integration/...`,
  and two proof-leg targets, each
  `go test -tags integration -count=1 -v -timeout 150m -run '$(PROOF_N_TESTS)' ./test/integration/...`.
  The old `integration-core` and `integration-proofs` targets are
  deleted: no wrapper job runs them, dead weight the guard cannot
  pin. `make integration` (the full local suite, 180 m) is unchanged.
  One command runs one shard locally: `make integration-core-2`.
- Re-balancing edits the shard variables alone. The guard does not pin
  shard contents: it expands each shard target through `make -n` and
  enforces the partition against the package's real test functions —
  union over shards plus proofs is every test, pairwise disjoint, no
  shard empty. An unassigned new test fails lint-unit in seconds
  naming the test; a doubly-assigned one names both shards.
- Structure pins: the matrix is exactly one key, `shard`, with values
  `[1, 2, 3, 4, 5, 6, 7]` — a dropped value strands a shard's tests,
  an eighth names a target that need not exist, an exclude entry
  removes a leg without changing the list; each shard leg runs exactly
  `make integration-core-${{ matrix.shard }}`; `fail-fast: false`
  pinned; the fixed job set is {lint-unit, core-shard,
  integration-proofs-1, integration-proofs-2, integration-tls,
  lint-verdict, core-verdict, proofs-verdict};
  `lint-unit` and both proofs legs carry no display `name:`, no
  `if:`, and no `strategy:` (a worker name can collide with a
  required context; a matrix on a plain worker runs its steps once
  per leg and breaks the exact-once partition), while `core-shard`'s
  display `name:` is pinned to the shard-numbered string above and
  its matrix `strategy:` carries the partition; no
  worker carries `needs:` (a worker that needs another is skipped when
  it burns, dropping its tests from a red run); each wrapper's
  display `name:` is pinned to its exact required context string, its
  `needs` to exactly the four workers, and its two `always()`
  literals and verdict-step text (one anchored `steps:` list,
  aliased by the other two wrappers); the no-`if:` rule holds
  everywhere except the wrappers' pinned `always()` literals;
  `continue-on-error` appears nowhere. The shard targets carry the
  21 m content floor beside §18's headroom rule.
- Mutation cases pin each refusal, including: a test in two shards or
  in none; an empty shard or a dropped shard target; a proofs leg
  dropped from either side, collapsed into the shard job, or
  collapsed into the other leg's step; matrix tampering
  (dropped value, eighth value, exclusion); a shard leg with a
  step-level `if:`; a wrapper's `if:` removed (the verdict-as-skip
  false-green shape); the verdict step replaced with an unconditional
  exit 0; a wrapper's `needs` reduced below the four workers (a
  green context over a burning battery); display names moved off
  their pinned strings; a shard's Go deadline set under the 21 m
  content floor while its timeout-minutes still clears deadline plus
  headroom; `continue-on-error` on any job; a worker that needs
  another worker; a plain worker behind a matrix; an unknown job; a
  dropped wrapper; and a YAML merge key in the workflow text
  (yaml.v3 folds `<<:` while GitHub's parser rejects it — without
  the refusal the guard would stay green on a workflow GitHub cannot
  run).

## Staged placement and hosted proof

Workflow nodes cannot edit `.github` — the session protection refuses
it — so new workflow content stages at an unprotected path and a
normal session places it byte-identical over the tracked file. The
guard refuses any entry at `tools/ci/workflow-staging.yaml`, naming
both paths — never a silent shadow of the file GitHub runs.

The hosted battery is the proof: green, run URL and actual timings
recorded in docs/agent-worklog/ci-sharding.md. Two red-path checks on hosted
runs: a failing shard must redden all three required contexts
(merging blocked, the failing shard still named by its own check),
and a force-cancelled run must leave merging blocked.

## Per-test durations (the assignment record)

`50727352225 (s)` is the 2026-12-21 nightly (main 43e051a3), 60 core
tests; `50580021703 (s)` is the 2026-12-20 nightly (54 tests — `—`
marks the six it predates). Both predate the live fixtures: the red
machine-config override's rows record its dead-fixture plan-time
refusal; live, its pool wait aborts at the stable provenance refusal
— 204.75 s locally, hosted median pending the re-split. Shard 4's
zero-cost rows are the
untagged contract and diagnostics tests lint-unit also runs. The two
product proofs run one per proofs leg.

| test | 50727352225 (s) | 50580021703 (s) | shard |
|---|---:|---:|---|
| `TestAirGapLocalInputsFullProfileCreate` | 459.59 | — | 1 |
| `TestCreateCountThreeConcurrent` | 372.67 | 386.38 | 2 |
| `TestImageOverridesGreenServiceCAOperatorCreate` | 306.18 | 276.06 | 3 |
| `TestCreateWithMonitoringLayer` | 294.98 | 294.78 | 4 |
| `TestImageOverridesGreenSidecarCreate` | 262.50 | 266.32 | 5 |
| `TestMachineConfigLayerWithWorkerNode` | 243.58 | 223.09 | 4 |
| `TestCreateDefaultCountFullProfileAndVerify` | 243.19 | 267.00 | 7 |
| `TestServiceCALayer` | 204.18 | 179.76 | 7 |
| `TestMachineConfigLayer` | 195.15 | 223.29 | 1 |
| `TestCreateWithRouteShimLayer` | 82.96 | 83.03 | 5 |
| `TestSameNameReplacementRejected` | 73.48 | 68.94 | 4 |
| `TestCreateDeleteLifecycleMinimal` | 67.73 | 68.83 | 3 |
| `TestRouteShimWithoutPlatformObjects` | 61.32 | 62.87 | 5 |
| `TestSecondCreateWithoutCacheAndNetwork` | 53.07 | 55.38 | 4 |
| `TestCreateWithSCCAdmissionLayer` | 50.87 | 49.40 | 2 |
| `TestCreateWithConfigOpenshiftAndNodeLabels` | 49.45 | 50.64 | 3 |
| `TestCreateWithPlatformObjectsLayer` | 48.32 | 45.70 | 5 |
| `TestCreateWithOpenshiftAPICRDsLayer` | 47.85 | 47.73 | 4 |
| `TestInterruptedCreateReplacementRejected` | 43.29 | 41.31 | 3 |
| `TestCreateWithOLMLayer` | 41.84 | 42.91 | 2 |
| `TestCreateWithDuplicatedWatchedNamespaces` | 39.17 | 36.63 | 7 |
| `TestDeleteOverACorruptCacheHandsKindAScratchPath` | 38.25 | 32.19 | 7 |
| `TestFailedCreateCleanupLeavesNothing` | 33.58 | 29.08 | 5 |
| `TestAirGapCRDLocalManifestCorruptionRefused` | 31.03 | — | 1 |
| `TestDeleteOutOfBandRemovalCleansRecords` | 30.27 | 29.83 | 2 |
| `TestLayerFailureRetryConvergesSameInstance` | 29.56 | 31.58 | 3 |
| `TestDaemonPreflightBoundedQueryFailsClosed` | 5.50 | 5.51 | 4 |
| `TestSelfTestLoadBalancerLegs` | 5.41 | 5.43 | 4 |
| `TestAssertRuleGroupLoadedRetriesTransientFailure` | 5.01 | 5.00 | 4 |
| `TestDaemonPreflightWedgedStoreQueryWarnsOnly` | 5.01 | 5.00 | 7 |
| `TestAssertRuleGroupLoadedBoundsStalledRead` | 2.00 | 2.00 | 4 |
| `TestAssertRuleGroupLoadedDeadlineNamesLoadedGroups` | 2.00 | 2.00 | 7 |
| `TestAssertRuleGroupLoadedDeadlineNamesReadError` | 2.00 | 2.00 | 7 |
| `TestFailureDiagnosticsBoundsAndOrder` | 1.53 | 1.52 | 7 |
| `TestCIContractMutations` | 0.69 | 0.67 | 7 |
| `TestAirGapOLMLocalManifestCorruptionRefused` | 0.48 | — | 7 |
| `TestSelfTestContractMutations` | 0.46 | 0.46 | 4 |
| `TestImageOverridesRedMachineConfigOperatorCreate` | 0.41 | 1.33 | 6 |
| `TestLocalGateStaticsMutations` | 0.39 | — | 7 |
| `TestCIContractHolds` | 0.01 | 0.01 | 4 |
| `TestLocalGateStaticsHolds` | 0.01 | — | 4 |
| `TestSelfTestContractHolds` | 0.01 | 0.02 | 4 |
| `TestSelfTestDiagnosticsScript` | 0.01 | 0.01 | 4 |
| `TestDaemonHeadroomNamesVolumeRemedy` | 0.00 | 0.00 | 4 |
| `TestDaemonPreflightFailedVerdictNeverMutates` | 0.00 | 0.00 | 4 |
| `TestDaemonPreflightIgnoresForeignPrefixes` | 0.00 | 0.00 | 4 |
| `TestDaemonPreflightOrphanRemedyRejectsUnscopedDelete` | 0.00 | 0.00 | 4 |
| `TestDaemonPreflightShortCircuitsOnOrphan` | 0.00 | 0.00 | 4 |
| `TestDaemonPreflightWarnsOnForeignSuiteToken` | 0.00 | 0.00 | 4 |
| `TestDaemonPreflightWarnsOnLowHostDisk` | 0.00 | 0.00 | 4 |
| `TestGateStepArraysRefusePostDeclarationWrites` | 0.00 | — | 4 |
| `TestHostDiskHeadroomAdvisory` | 0.00 | 0.00 | 4 |
| `TestParseDockerSize` | 0.00 | 0.00 | 4 |
| `TestPlacedWorkflowResolutionPaths` | 0.00 | 0.00 | 4 |
| `TestSelfTestFalseGreenRefusal` | 0.00 | 0.00 | 4 |
| `TestSelfTestVerifyConfinement` | 0.00 | 0.00 | 4 |
| `TestSummarizeEventsBoundsAndTruncates` | 0.00 | 0.00 | 4 |
| `TestSummarizePodsCannotHidePullFailures` | 0.00 | 0.00 | 4 |
| `TestSummarizePodsNamesPullProblems` | 0.00 | 0.00 | 4 |
| `TestTruncateCutsAndMarks` | 0.00 | 0.00 | 4 |
| `TestOLMDigestMapCoversLatestReleasedTag` | — | — | 4 |
