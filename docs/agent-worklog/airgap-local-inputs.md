# Air-gap support — local manifest inputs and mirror configuration

Standing behavior lives in PLAN §3.2 (the override delivery rule) and
docs/reference.md (Configuration); this file records the change events.

## 2026-12-20 — round close: the branch pushed, draft PR #47 at the gate-approved head (run_00mxvfstoi, branch air-gap-local-inputs)

**Status:** Landed on the round branch  **Commits:** this change's
docs-only commit, on the pushed `69ebdab`

### What
The round's landing state, no code change (all four gates approved
exactly `69ebdab`): the branch pushed to the stackrox remote, so
draft PR #47 carries the gate-approved head and stays a draft; the PR
number announced in the chait kind-ocp room, queueing behind #45
(owner-greenlit, first) and #46 per the standing order; PLAN.md §7's
round item checked off citing the PR.

### Why
The round's landing criterion — the stackrox remote carries the
approved head, the draft PR open, the room informed. Landing is not
this round's job.

### How
The push went through the stackrox remote's URL, so CI fires natively
(the guzalv origin redirects and does not). main has moved to
`098681d` since the branch's base `ea853dc` with no file overlap, so
the merge-time integration is the owner's; docs/PLAN.md is the only
file the branch shares with #45's diff — coordinated via chait, not
this run.

### Testing / verification
- Docs-only; no suite re-run. PR #47 verified open, isDraft, head
`69ebdab` plus this commit.

### Follow-ups
- Landing belongs to the owner's merge protocol, queued behind
#45/#46.

## 2026-12-20 — Close-out gate rework: the mirror walk fails closed, the base probe set unchanged, the staging recipe fixed (run_00mxvfstoi, branch air-gap-local-inputs)

**Status:** implemented; the gate cycle re-runs on this head
**Commits:** this commit

### What
- olm: `deploymentImages` carries the mirror contract both ways.
  Without `operatorImage` the walk is the base's exactly — the
  release's own top-level Deployments, floating images skipped, read
  errors skipped — so a create that never asked for a mirror grows no
  probes and no refusals (review P1: the CSV-carried package-server
  image had entered a non-default release's probe set). With the
  mirror the walk is total and fail-closed: an object kind outside
  the default release's inventory, a CatalogSource `pinReleaseImages`
  does not drop, an ephemeral container, or an image-backed volume
  (core/v1's ImageVolumeSource — an object whose reference the
  kubelet pulls like a container image; the guard refuses the image
  key's presence, whatever shape it takes) refuses before anything is
  applied — those images would reach the kubelet neither rewritten
  nor verified (security medium). `volumes` or `ephemeralContainers`
  present but not a list refuse too, as does a CSV install strategy
  that is not a list of mappings (`installDeployments`);
  podImageContainers read errors propagate under the mirror instead
  of dropping an object from the walk.
- olm: a local manifest's digest mismatch reports the configured path
  and the expected digest alone — the digest of the bytes read stays
  out of the error, because the configured path may name any file the
  caller can read and a refusal in shared logs must not fingerprint
  it (security low). The fetch path keeps both digests — public
  bytes.
- docs/airgap.md: the staging fetch takes only the redirect the
  runtime fetcher allows (release-assets.githubusercontent.com,
  fetched through the explicit redirect URL and a host check, both
  curls `-q` first so a local `~/.curlrc` cannot follow the redirect
  before the check, the asset GET `--globoff` and requiring HTTP 200 —
  a further redirect is not success — the refusals naming no upstream
  URL and no curl error text, and `set +x` inside the block so a
  traced shell cannot echo the signed redirect URL) into a fresh
  `mkdir -m 700` directory, the block a `set -e` subshell that stops
  at the first failure — directory creation, a refused redirect, or a
  failed download (security medium: `curl -L` followed unreviewed
  redirects and wrote into a possibly pre-existing directory); the
  CRD cache-copy path includes the prefix —
  `<state-root>/<prefix>/cache/openshift-api-crds/<commit>` — with an
  explicit-prefix staging create and delete (review P1, security low:
  the documented `ls`/`cp` failed after a connected create because
  the cache lives under the prefix's state directory); the config
  section's delete-scope sentence points at the Clean up section
  instead of restating it, and the preflight's reviewed-registry
  scope points at reference.md instead of re-enumerating (concise
  folds).
- airgap_test.go: the green test's comment states the live coverage
  exactly — only operatorImage spells a reference its compiled
  default does not, so it alone carries a live-rewrite assertion; the
  other keys repeat their compiled defaults and prove decode, plan,
  and preflight acceptance (review P2; concise folds). The corrupt-
  olm test's comment points at the green test for the
  parallel-probes fact instead of restating it (concise fold).
- openshiftapicrds/cache.go: the hard-error clause the increment-2
  concise pass cut and the boundary rework re-grew is cut again —
  the package doc is its home. reference.md drops the diff-history
  "unchanged"; the Makefile balance note drops the work-unit
  "round's" (concise folds).

### Why
The close-out gate cycle on 99630bc: the review gate (two P1s — the
quickstart cache path, the no-mirror probe growth) and the security
gate (two mediums — unmirrored image-bearing shapes, the staging
fetch's unreviewed contact; one low — the local-read fingerprint)
returned CHANGES_REQUESTED; the concise gate approved with folds; the
acceptance gate approved the live battery. The gates' re-run on the
rework found two defects in the fix itself — the image-volume guard
read core/v1's object shape as a string, and the staging block
continued past a failed mkdir or a refused redirect — plus the
concise gate's folds; both are fixed here. A third pass closed the
staging download step: a redirect answered to the asset GET read as
success (`curl -f` exits zero on a 302), and a glob parse error
could print the signed redirect URL — the asset GET now requires
HTTP 200 with `--globoff` and fixed refusal messages; a fourth
disabled shell tracing inside the block (`set +x`) so a traced shell
cannot echo the signed URL. Do-not-reopen governs the
increments; these are defects the gates found.

### Testing / verification
- New unit subtests (registryimages_test.go): a split CSV digest
  without the mirror stays out of the probe set (one CSV fixture,
  its image replaced in place); an unsupported kind (a Job) refuses
  under the mirror and not without one; an undropped CatalogSource
  refuses; ephemeral containers refuse; an image-backed volume
  refuses in a Deployment and in a CSV install deployment, the real
  ImageVolumeSource shape; malformed volume lists and entries refuse
  while an ordinary configMap volume passes; a malformed CSV install
  strategy refuses; the default release's full kind inventory passes
  under the mirror and collapses to the mirror alone; the
  corrupt-local-olm refusal names the expected digest and never the
  read bytes' digest.
- `make test` green, `make lint` 0 issues, gofmt clean, darwin and
  windows cross-builds ok.
- `make integration-core-1` green on the live daemon (the air-gap
  trio included — the mirror walk's new refusals run against the real
  v0.46.0 release), daemon clean after; evidence:
  /tmp/opencode/airgap-rework2-shard.log.

### Follow-ups
- Deferred (review gate, non-blocking): refusePodSpecSlots and
  podImageContainers traverse the pod specs twice; one traversal with
  a mirror mode would fold them. Malformed `containers`/
  `initContainers` fields stay API-server-rejected rather than
  mirror-refused — no unverified pull is reachable through them.
- Deferred (review gate, P3): the three volume subtests repeat the
  Deployment fixture; share the prefix when they next change.
- The four gates re-run on this head, then the round's close-out:
  push, DRAFT PR, chait posting, records.

## 2026-12-20 — Increment 5 review rework: a bounded quickstart (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- docs/airgap.md: the config example uses the dedicated example prefix
  `kind-ocp-airgap` with an instruction to pick an unused prefix, and
  `delete` moved from the create/verify command block to its own
  optional "Clean up" section that names its scope — every
  `<prefix>-<n>` cluster (leftovers from a larger `count` included)
  plus the prefix's state directory (review P1: the default prefix
  plus an unconditional delete could remove kind-ocp-1/2 from other
  runs; `count: 1` does not bound Delete).
- docs/airgap.md: the mirror-trust prerequisite is stated — the mirror
  must be reachable and trusted by both the host Docker daemon and the
  kind nodes, because the node-side pulls (crictl pre-pulls, the
  kubelet's rollout pulls) run through each node's containerd with no
  credentials; no applied manifest carries imagePullSecrets (review
  P2).
- docs/airgap.md: the catalog-install advice is qualified — the
  applied olm.yaml references the release's bundle-unpack images
  publicly and no config key repoints them, so serving those locally
  takes registry routing this tool does not configure; the previous
  "mirror those separately" advice was wrong (review P2).
- Concise folds: the intro's where-not-what clause shrinks to the
  reference.md link, the pin-bump obligation clause is cut
  (maintenance.md's defaults section is its home), the same-config
  verify rule shrinks to a pointer, PLAN's increment-5 note states the
  config-block fact in the present, and the green test's comment
  drops its parenthetical assertion restatement.

### Why
Review gate on increment 5 at 6c83c26: one P1 (an unbounded delete in
a default-prefix quickstart) and two P2s (mirror trust, bundle-unpack
advice). The concise gate's five P3s folded in the same pass.

### Testing / verification
- Docs plus one test comment; no production code, so the prior gates'
  live evidence stands. gofmt clean, `make lint` 0 issues.
- Skip-contract re-run with an unreachable DOCKER_HOST socket and a
  dead HTTPS proxy: all three airgap tests SKIP at ~0.08 s each, no
  staging fetch (the dead proxy would fail any fetch loudly); the
  integration package compiles under its tag.
- No code reads docs/airgap.md (grep over the repo's Go, tools, and
  scripts): the prefix and section changes break nothing automated.

### Follow-ups
- Round-level push + DRAFT PR + chait posting stay queued behind
  ghtoken per the merge order.

## 2026-12-20 — Increment 5: the air-gapped quickstart (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- docs/airgap.md, linked from the README's Documentation list,
  docs/README.md, and reference.md's mirror-keys paragraph: the
  mirror inventory (11 rows — node image, the one builder digest
  behind three config keys, olm operator, configmapRegistryImage,
  machine-config operator and kube-rbac-proxy, service-ca operator,
  opm, prometheus, prometheus-operator, config-reloader — each with
  its config key, its puller, and its full pinned reference), the
  crane-copy mirroring recipe, the once-per-machine manifest staging
  (OLM release curl + sha256sum with both reviewed digests; the CRD
  cache-copy — the cache's names and bytes are the manifestsDir
  contract's), a complete config file spelling all thirteen image
  keys under a mirror host with the digest kept, and the
  create/verify/delete commands with the preflight's reviewed-hosts
  scope and the same-config verify rule.
- maintenance.md's defaults section: a pin bump updates the
  quickstart's inventory too.
- reference.md's config block cross-checked against the complete
  settings set: olm's configmapRegistryImage, scc-admission's
  builderImage, and route-shim's watchedNamespaces were missing from
  the block and are added; every code key now has its row.
- PLAN increment 3's done-note corrected: the shared validator covers
  seven mirror keys, not six (landed with the increment-4 rework
  commit).

### Why
The round objective's scope item 3: a consumer with no public egress
needs every override spelled in one place, with the digest discipline
visible — a mirror serves the compiled digest or the create fails
naming the reference.

### Testing / verification
- The quickstart's factual claims verified live: `crane copy` with a
  digest-pinned destination retains the digest (one real copy into a
  throwaway registry:2 container, digest re-read matching, container
  removed); both OLM manifest digests re-fetched from the release
  URLs and matching the compiled table; the CRD cache-copy recipe
  follows the cache's documented naming (the manifestsDir reader's
  own contract, unit-pinned by the increment-2 suite).
- `make test` green, `make lint` 0 issues; `go test ./tools/release/`
  green after the README edit (the install block stays pinned
  fail-closed); no runtime or test change, so no SHARD_N_TESTS
  obligation.

### Follow-ups
- Round-level push + DRAFT PR + chait posting stay queued behind
  ghtoken per the merge order.
- /tmp/opencode scratch cleanup done: the enumerated throwaways (the
  parked scratch tests, the staged manifests, the verify gate's qa-*
  files, and the increment-4 run logs) are removed by exact path;
  qa-inc4-trio-rerun.log stays as this entry's cited evidence, and
  shard1.log (unenumerated) is left for its owner.

## 2026-12-20 — Increment 4 review rework: skip contract, recovery cleanup, a distinguishable mirror (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- airgap_test.go: the green test checks Docker (requireDocker +
  requireCleanDaemon) before staging either manifest fixture — with
  no daemon and no egress all three airgap tests now skip, where the
  green one used to fail on the GitHub GET first (review P1 1; the
  local skip contract at lifecycle_test's requireDocker).
- overrideClient (image_overrides_test.go): the registered cleanup is
  the recovery delete (`DeleteOptions{Recover: true}`) and fails the
  test on error — a create that dies mid-run leaves a live cluster
  with an unbound record the plain proof-required delete refuses, so
  the old cleanup could strand a cluster and then lose its state tree
  to TempDir cleanup (review P1 2). All four overrideClient callers
  get the fix; production deletion is untouched.
- stageOLMReleaseManifests rides kube.FetchManifest with the olm
  layer's reviewed redirect host instead of a hand-rolled client
  (review P2): the body cap and the redirect policy are the fetch
  path's own.
- The operatorImage alias carries the release's tag ahead of the
  pinned digest (review P2): the digest is the pull spec, so the
  create pulls the same bytes, but the live assertions read back a
  spelling only the rewrite produces — an ignored rewrite would leave
  the release's untagged spelling and fail. The connected-alias
  limitation stays explicit in the test doc.
- Folds: PLAN increment 3's done-note says seven mirror keys (it said
  six); increment 4's diff-walkthrough sentence is cut; the
  package-server assertion comment keeps the why and drops the
  assertion enumeration; corruptManifest's narrating doc is gone; the
  Makefile balance note drops its "earlier balance" history words.

### Why
Review gate on increment 4 at 7936778: two P1 test-harness defects
(skip contract, stranded-cluster cleanup) plus the non-blocking
P2/P3 from the review, verify, and concise gates.

### Testing / verification
- No-daemon no-egress run (DOCKER_HOST at a nonexistent socket, dead
  HTTPS proxy): all three airgap tests SKIP, none fetches.
- Live trio green on the local daemon: 261.8 s green / 0.76 s
  red-olm / 35.1 s red-crd, daemon clean after (0 containers, 0
  kindocp networks); evidence: /tmp/opencode/qa-inc4-trio-rerun.log.
- `make test` green, `make lint` 0 issues, golangci-lint
  --build-tags integration reports only the 5 pre-existing findings
  in other files.

### Follow-ups
- Increment 5 (air-gapped quickstart) is next; round-level push +
  DRAFT PR + chait posting stay queued behind ghtoken per the merge
  order.

## 2026-12-20 — Increment 4: live integration proof from local inputs (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues (concise, review,
security to run)
**Commits:** see the branch

### What
- test/integration/airgap_test.go, three tests, all landing in
  SHARD_1_TESTS (the least-loaded shard — see the balance note below):
  - TestAirGapLocalInputsFullProfileCreate: one full-profile create
    whose olm manifests come from local files (staged by fetching the
    release once and verifying against the compiled digests — the
    connected-machine acquisition increment 5 documents), whose 33
    CRDs come from a local manifestsDir (staged from the pinned go
    module via `go list -m`, verified against ModuleDigests), and
    whose seven mirror keys are all spelled with their connected
    aliases (each key's compiled pin's own reference, on hosts the
    preflight probes). Asserts the complete record, verify green
    under the same config, the live packageserver Deployment rolled
    out with its pod template and running pods carrying exactly the
    configured ref, and the CRD cache untouched by the local path.
  - TestAirGapOLMLocalManifestCorruptionRefused: a corrupt crds.yaml
    refuses at the digest preflight — nothing provisioned (no record,
    no container) — naming the file and the reviewed digest.
  - TestAirGapCRDLocalManifestCorruptionRefused: a corrupt
    routes.route.openshift.io entry (the last source — all 32 before
    it verify first) refuses at Apply, after provisioning started:
    the failed create leaves the running pending cluster for the
    registered cleanup delete, and the cache stays untouched.
- Folded the approved P2/P3 from increment 3's gates: waits_test's
  mirror keeps DefaultOperatorImage's digest on another host (a wait
  regressed to digest-only equality now fails the old-image subtest),
  the narrating fixture/test docs are gone, the package-server
  "OLM renders it" comment lives once at the packageserverDeployment
  const, deploymentImages' doc drops its error-string restatement,
  Apply's three-refusal comment is unspliced, and reference.md's
  "overridden executable" wrap is joined.
- Makefile: the balance note's stale 961 s floor (the mco red test
  refuses at plan time now, 0.7 s) is refreshed to the 2026-12-19
  main-run shard measurements; the trio lands in shard 1 per the
  standing least-loaded rule.
- PLAN's increment-4 claim is scoped to what the tests prove: a
  corrupt local manifest refuses with no fetch fallback, not zero
  public requests (the preflight's probes run in parallel with its
  local reads — carry-forward from the review and security gates).

### Why
The increment's AC: the airgap plumbing proven end to end on a real
daemon — local manifest delivery, every mirror key, the mirror-gated
package-server wait, and the two layers' honest refusal points.

### Decisions & trade-offs
- Connected aliases for the mirror fixtures: the mirror grammar keeps
  the compiled digest, no second reviewed-host repo serves it (Docker
  Hub has no operatorframework/olm — probed, 401), and standing up a
  registry is explicitly out of the fixture strategy. The alias still
  exercises the full plumbing: every key decodes and validates at plan
  time, the preflight probes the configured refs, and the
  mirror-gated package-server wait runs against the live cluster.
  The rewrite itself is unit-pinned; the test comments keep the
  alias/no-egress distinction the gates demanded.
- CRD staging from the go module, not raw.githubusercontent.com: the
  module is the pin's own source of truth (pin_gen is generated from
  it), the module cache must exist wherever the test binary was built,
  and the staging verifies each file against ModuleDigests — the same
  discipline a mirroring consumer follows. OLM staging has no such
  local source, so it fetches the release once at test setup (CI
  runners must have egress anyway — every create pulls images).
- Dropped the parked scratch files rather than adopting:
  airgap_mirror_scratch_test.go's plan-time mirror refusals (wrong
  digest, floating, role swap) are the layers validator's and each
  layer's decode matrices (increment 3), its happy path is the live
  green create, and its validation-precedes-provisioning shape is
  pinned live by TestCreateWithOLMLayer's version-rejection subtest;
  scratch_null_semantics_test.go only logged what the decode matrices
  already assert; olm-v0.46.0.yaml is superseded by the staging fetch.

### Testing / verification
- All three green on the local daemon (Docker available, node image
  cached): 336 s green / 1.2 s red-olm / 42 s red-crd, then the whole
  `make integration-core-1` target green end to end (288 s, 13 tests,
  daemon clean after). Local runs need umask 022 — the ambient 002
  makes Go's t.TempDir() group-writable and the state boundary
  refuses it, the same ambient fact internal/testscratch exists for;
  CI runners run 022 (the 2026-12-19 main run is green).
- `make test` green (47 packages), `make lint` 0 issues,
  golangci-lint with --build-tags integration reports nothing in the
  new file (5 pre-existing findings elsewhere in the tagged suite,
  unlinted by the committed config). TestCIContract validates the new
  shard partition.
- Evidence: /tmp/opencode/green-run.log, /tmp/opencode/shard1-run.log
  (local run logs).

### Follow-ups
- Increment 5 (air-gapped quickstart) remains; round-level push +
  DRAFT PR + chait posting stay queued behind ghtoken per the merge
  order.
- Scratch files in /tmp/opencode still await a session-permitted rm
  (airgap_mirror_scratch_test.go, airgap_scratch_mirror_test.go,
  scratch_null_semantics_test.go, olm-v0.46.0.yaml, plus this
  increment's crds.yaml, olm.yaml, modecheck/, and the two run logs).

## 2026-12-20 — Increment 3 second review rework: the package-server wait and the floating-slot refusal (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- olm: the package-server wait is image-aware and mirror-gated.
  `waitOperatorRollouts` keeps the two operator Deployment rollout
  waits unconditional and, with `operatorImage` set, runs
  `waitForPackageServerImage`: rollout and every pod-template image
  equal to the mirror ref, polled through `kube.WaitForCondition`
  after monitoring's operator-deployment wait. A ready package server
  on the old registry no longer passes before OLM processes the
  rewritten CSV. Without the mirror the package server is not waited
  on — the release pulls the operators IfNotPresent and the package
  server Always, so an unconditional wait would fail a cached-image
  create that succeeds today.
- olm: `deploymentImages` gained refuseFloating — with the mirror
  set, a pod image slot with no digest refuses before anything is
  applied (the preflight's override lookup and Apply share the walk);
  without the mirror the probe path keeps skipping floating images.
  The all-floating regression now expects the floating refusal; a
  mixed pinned-and-floating CSV regression is added beside it.
- reference.md: the mirror-keys paragraph states the empty-value
  semantics (`operatorImage`'s "" is its no-override; the other keys
  refuse ""), and the effective-image paragraph names the
  mirror-gated package-server wait. PLAN's increment-3 clause states
  the gated wait and the floating refusal. Folded the concise pass's
  packageserver const comment (now a pointer inside the const block)
  and the --util-image test-comment trim.

### Why
Review gate on the increment-3 fix at 80d59df, three P1s: the rollout
wait accepted a ready package server on the old image; the wait ran
without the mirror, contrary to PLAN's increment-3 clause; a mirrored
release could keep a floating CSV image the rewrite never reached.

### Testing / verification
- TestWaitOperatorRollouts (fake clientset): without the mirror a
  nonexistent package server does not hold the waits; with it an
  already-ready old-image package server does not pass (the error
  carries the image-difference observation) and the re-rendered
  mirror-image one passes.
- The mixed pinned-and-floating CSV and the all-floating release both
  refuse through the preflight's override lookup; mutation check: with
  the floating refusal disabled, the mixed case fails exactly as the
  review described (the probe set returns the mirror, no error).
- `go test ./... -count=1` green (47 packages, exit 0), `make lint`
  0 issues, gofmt clean, linux/darwin-arm64/windows-amd64 builds ok.
  The live mirror rollout stays increment 4's proof.

### Follow-ups
- The carried P3s on untouched files stay: monitoring's
  registryimages_test.go probe-behavior comment, catalog.go:308-311's
  narrating clause, the stale Dockerfile comment literals (deferred by
  the reviewer — changing them rolls default build tags).
- Scratch files in /tmp/opencode (the two airgap mirror scratch tests,
  olm-v0.46.0.yaml, scratch_null_semantics_test.go) still await a
  session permitted `rm`; increment 4 adopts the extended scratch
  test's coverage, corrected per the review (right digest, shape
  diagnostics asserted), not the parked file as written.
- Round-level push + DRAFT PR + chait posting stay queued behind
  ghtoken per the merge order.

## 2026-12-20 — Increment 3 review rework: the package server, one grammar, one pass (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- olm: the operatorImage mirror reaches the packageserver CSV's
  install-strategy pod spec — the release ships its package server as
  a CSV and OLM creates the Deployment from it, so the two applied
  Deployments and the CSV share one slot selection for validating
  (preflight probe set, Apply digest check) and rewriting. Apply waits
  the package server's rollout too, so a create can no longer report
  success while it pulls from the public registry. The release's
  --opmImage and --util-image arguments stay untouched: the release
  pins their digests itself and only bundle-unpack jobs pull them,
  which nothing kind-ocp targets runs.
- layers: `ValidateDigestPinnedRef` validates through
  `digestcheck.CanonicalRef` — the same grammar the digest preflight
  applies — keeping the input spelling for the pull; the separate
  digest-equality check is unchanged. Plan time now refuses what the
  preflight would refuse after the provider List (a dotted host with
  an underscore), and accepts what the pullers accept (a bracketed
  IPv6 host); the layers-local regex grammar is deleted.
- monitoring/catalog: `Assemble` takes the resolved operator/reloader
  references (the empty-string fallback is gone — both production
  callers already pass resolved values) and runs one pass: every
  manifest parsed and encoded once, the CSV — the one manifest the
  replacements touch — rewritten in that pass, the rollout
  expectations validated from the rewritten CSV against the effective
  pins. The second full-manifest map and the re-validation of
  unchanged inputs are gone; the CRDs keep their single encoding path.
- reference.md: the effective-image paragraph names the layers whose
  `verify` reads image state (machine-config, service-ca, route-shim,
  monitoring) for the same-config rule and states olm's verify scope
  (deployment availability and the served API) instead of claiming
  verify asserts the mirror ref everywhere.

### Why
Review gate on increment 3 at 8788ae1: P1 — the mirror missed the
CSV-carried package server, and plan validation and the preflight
applied two incompatible image grammars; simplicity gate — the
catalog assembly parsed and encoded every manifest twice and validated
unchanged inputs twice; P2 — reference.md overclaimed verify's mirror
drift detection.

### Testing / verification
- layers: the grammar cases — invalid dotted host refused, valid IPv6
  mirror accepted — beside the existing shape/digest matrix.
- olm: decode refuses the underscore host at plan time and accepts an
  IPv6 mirror; the rewrite and probe-set regressions model the real
  CSV (shared image rewritten in all three pods, --util-image
  argument and CatalogSource untouched, CSV image joining the
  digest-set refusal).
- catalog: the mirror-override assembly asserts the mirrors in all
  three slots, the validated deployments follow, and the committed
  stream identity is unchanged without overrides.
- `make test` green, `make lint` 0 issues, gofmt clean, darwin and
  windows builds ok. The live package-server rollout and mirror ref
  belong to increment 4.

### Follow-ups
- Increment 4 unchanged in scope; its fixture config spells real
  mirror refs (yaml null keeps the compiled pins, explicit "" is the
  refusal path). The parked kindocp plan-time mirror-key regression
  (/tmp/opencode/airgap_mirror_scratch_test.go) is adopt-or-drop
  there.
- /tmp/opencode/olm-v0.46.0.yaml and the two scratch test files in
  /tmp/opencode still await deletion by a session permitted `rm`.
- Round-level push + DRAFT PR + chait posting stay queued behind
  ghtoken per the merge order.

## 2026-12-20 — Increment 3 concise pass: one canonical home per rule (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** amended into the increment-3 commit (unpushed branch)

### What
- Comment and doc cuts on the increment-3 change, amended into its
  commit. The where-not-what sentence survives in layers/mirror.go
  (validator doc + runtime error) and reference.md's mirror-keys
  paragraph; the package docs, call sites, and test comments keep
  pointers (layers.ValidateMirrorImage) or local whys only. "Unset
  keeps the pins" is one statement per package doc. The per-key reach
  list merged into reference.md's pre-existing effective-image
  paragraph, keeping the one non-obvious instance (a builder override
  reaches the Dockerfile the built image's tag is hashed from).
  PLAN's increment-3 clause states the present rule without the gate
  history. Deleted WHAT-narration comments (catalog_test's restated
  assertions, olm's operatorImageKey const comment, refDigest's
  duplicate of mirrorDigest's doc, olm's "as before" clause) and
  rewrote the commit message to the repo's short convention.

### Why
Concise gate on increment 3: every restated fact had a canonical home.

### Testing / verification
No behavior change: gofmt clean, `make lint` 0 issues, the touched
packages' tests green.

## 2026-12-20 — Increment 3: image-ref set completion (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- Six mirror keys complete the image-ref configuration set:
  `layers.olm.operatorImage`, `layers.monitoring.images.{catalogServer,
  prometheus,operator,reloader}`, `layers.monitoring.builderImage`,
  `layers.route-shim.builderImage`. Host/repository changeable, the
  compiled pin's digest kept — one shared validator
  (`layers.ValidateMirrorImage`) enforces the pullers' reference
  grammar plus digest equality, refusing a different digest naming
  both. Unset keys keep today's behavior; scc-admission's own
  builderImage and the machine-config/service-ca any-digest knobs are
  untouched.
- olm: decode checks shape always and the compiled
  `DefaultOperatorImage` digest for the default version; a
  non-default version's comparison runs where its manifest is
  verified — the preflight's override image lookup and Apply — and an
  unreadable release stays advisory. Apply rewrites every Deployment
  image carrying the digest (the release's three Deployments share
  one) and refuses a manifest whose images disagree with the override.
- monitoring: `Assemble(overrides)` validates the committed content
  against the compiled pins first, rewrites the operator/reloader
  refs (image slot, reloader arg, containerImage annotation), and
  revalidates the rewritten stream against the effective pins through
  the same validator — the delivery, the rollout waits, and Verify
  read one set of effective refs. The rendered catalog server,
  Prometheus, and exporter Dockerfile take the effective refs.
- routeshim: the builder threads through the Dockerfile hash, so a
  mirror override rolls the locally built controller image.
- The gates' non-blocking cleanups from increments 1–2 landed in the
  same commit: cache.go's doc comment keeps only its local why,
  reference.md's CRD paragraph distinguishes the caller-/root-owned
  directory chain from the 33 private files, acl_darwin's managed-ACL
  error quotes its chmod operand and drops the recreate advice, and
  the openshiftapicrds race test's comment says "this load".

### Why
The objective's binding design note: an override changes where
verified bytes come from, never which bytes are accepted. PLAN's
increment-3 wording granted the two new builderImage keys
scc-admission's any-digest convention; the security gate flagged the
conflict, and the mirror rule won — the plan wording now matches the
implementation.

### Testing / verification
- Unit matrix green: layers (validator shape/digest cases), olm
  (decode matrix incl. the non-default deferral; preflight probe-set
  replacement, wrong-digest and multi-digest and no-pin refusals;
  Apply rewrite over the three-Deployment shape), monitoring (decode
  mirror matrix, imageRef rolls under a builder mirror, PinnedImages
  effective set), catalog (assembled stream carries the mirrors in
  all three slots, validated deployments follow, committed stream
  unchanged without overrides), routeshim (decode matrix, imageRef
  roll, PinnedImages).
- `make test` green, `make lint` 0 issues, gofmt clean. No integration
  test added, so no SHARD_N_TESTS change. acl_darwin is darwin+cgo
  and cannot compile on this VM; the change is the shell.Quote wrap
  the neighboring errors already use.
- The fetched default release was checked against the compiled mirror
  before writing the rewrite: v0.46.0's olm.yaml carries
  `quay.io/operator-framework/olm@sha256:4404…` in all three
  Deployments, no initContainers.

### Follow-ups
- Increment 4 (live integration proof) and increment 5 (air-gapped
  quickstart) unchanged; round-level push + DRAFT PR + chait posting
  stay queued behind ghtoken per the merge order.

## 2026-12-20 — Increment 2 review rework: boundary-verified local directory (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- `loadLocalCRDs` resolves the configured directory through
  `fscheck.ResolveDir` and reads from the verified path — the same
  no-substitution guarantee the cache branch gets from the
  walk-verified state tree. The requirement is documented with the
  key (package doc, reference.md); the substitutable-staging refusal
  is unit-pinned; PLAN's increment-4 red path names each layer's
  honest refusal point (olm at the digest preflight,
  openshift-api-crds at Apply — it has no preflight hook).
- fscheck's private-file mode error now advises `chmod go=` —
  local-input files are never recreated, so the deletion advice was
  false on this path.
- The openshiftapicrds suite runs under testscratch.Main: the local
  path now resolves the t.TempDir() chain, which the ambient umask
  (002) makes group-writable.

### Why
Review P1 on increment 2: the local path accepted any absolute
directory, so a substitutable chain could swap an entry between its
check and its open — a different file, or a named pipe blocking the
open before the byte cap. P2: the deletion remediation and the
"certain-failure" framing were both wrong for a layer whose refusal
lands at Apply, after provisioning starts.

### Decisions & trade-offs
- Directory verification over the olm layer's opened-file checks: the
  review named it the smallest fix, it reuses the cache branch's own
  guarantee, and one resolution covers all 33 configured paths.

### Testing / verification
- New subtest: fully valid staging below a world-writable non-sticky
  parent refuses with fscheck.ErrUnsafeAncestor, naming the
  configured directory; the request-refusing transport and
  test-failing cache provider prove no request and no cache touch.
- Existing local subtests build expected paths from the resolved
  spelling (ResolveDir in the staging helper), keeping error
  assertions exact on aliased temp roots.
- `-race` green on openshiftapicrds (including the full TestLoadCRDs
  defaults path), fscheck, testscratch, and olm; `make test` green
  (47 packages), `make lint` 0 issues, gofmt clean, darwin/windows
  builds ok.

### Follow-ups
- acl_darwin's managed-ACL error still carries the deletion clause —
  the same class as the fixed mode error, but darwin+cgo cannot
  compile on this VM; fix alongside the next darwin-touched change.

## 2026-12-20 — Increment 2 concise pass: one canonical home per rule (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- Four duplication cuts on 94188ac, comments and docs only. The
  loadLocalCRDs doc comment keeps only its certain-failure why (the
  package doc holds the contract); PLAN's increment-2 Done clause is
  trimmed to the increment-1 density, leaving the detail to the
  increment-2 entry below; reference.md's CRD paragraph keeps its two
  CRD-specific facts and points to PLAN §3.2's override-delivery
  rule; the digest-table comment loadLocalCRDs duplicated from load()
  is gone (the error string already carries the instruction).

### Why
Concise gate on increment 2: every restated fact had a canonical home.

### Testing / verification
No behavior change: gofmt clean, `make lint` 0 issues, the
openshiftapicrds package tests green.

## 2026-12-20 — Increment 2: openshift-api-crds local manifests directory (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- `layers.openshift-api-crds` gained `manifestsDir` (absolute path):
  the 33 CRD manifests are read from a local directory instead of the
  cache+fetch path. The directory carries the cache's
  `<crd name>.crd.yaml` names; every entry verifies against
  `ModuleDigests`.
- The local read shares the cache's own boundary: `readCacheFile` is
  renamed `readManifestFile` and serves both paths — fscheck's
  private-regular-file check plus the `ModuleMaxManifestBytes` bound.
  The layer's no-settings package-doc clause is gone; reference.md's
  layer row, config block, and prose document the key.

### Why
Air-gapped consumers cannot reach raw.githubusercontent.com. The
cache's contract is the binding shape for this directory (security
gate, increment 1 approval): private ownership and no symlinks,
enforced at the read boundary, with every error fatal — a missing,
mismatching, or unsafe entry never triggers the cache's
fetch-and-replace healing, and the state cache is never touched.

### Decisions & trade-offs
- `loadCRDs` is the router: it decodes settings and branches before
  the CacheDir nil check, so the local path needs no cache and makes
  no request — the unit proof drives the same entry Apply uses with a
  request-refusing transport and a test-failing cache provider.
- No preflight read: the layer pulls no images and has no preflight
  hook; a bad directory refuses at Apply (and at create's plan-time
  `ValidateSettings` for the path shape). Increment 4's red path
  decides whether an earlier refusal is needed.
- No build tags: the boundary check precedes the open, so a FIFO or
  directory at an entry name refuses before any blocking risk — the
  OLM layer's O_NONBLOCK split is unnecessary here.
- A symlink whose target carries the pinned bytes still refuses: the
  unit test pins that the boundary fires before the digest could
  pass.

### Testing / verification
- Decode matrix (unset, explicit empty, absolute, relative,
  unknown-key); local delivery, missing/mismatch refusals naming file
  + digests, symlink/non-private/directory/oversized refusals, and the
  empty-section cache+fetch regression — all through `loadCRDs`,
  green. Mutation check: a router that ignores the local branch fails
  the staged-directory test at the cache provider.
- Package `-race` green, `make test` green (47 packages), `make lint`
  0 issues, gofmt clean, darwin/windows builds ok. No integration
  test added, so no SHARD_N_TESTS change.

### Follow-ups
- Increments 3–5 (PLAN §7) unchanged.

## 2026-12-20 — Increment 1 simplicity rework: the source rides the bytes (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- `manifestSource` and `manifestBytes` are gone. `fetchRelease`
  selects the local path or the release URL in its per-file loop;
  `overrideReleaseImages` keeps the path or URL its branches already
  know; each decode error names that source — the same strings the
  tests pin.
- PLAN §3.2 states the regular-file check and byte cap without
  promising non-blocking reads; the increment-1 Done clause records
  the bounded-read rework; the `localManifests` comment keeps only
  the one non-obvious clause.

### Why
Review gate on increment 1 at 4d4be67 (blocking): Apply had a
one-caller delivery helper (`manifestBytes`) and a separate source
resolver (`manifestSource`) that repeated the delivery decision only
to label decode errors. Review P3: PLAN promised non-blocking reads.
Concise P3s: the Done clause understated the pinned refusals; the
`localManifests` comment restated `validateLocalManifests`'s
invariant.

### Testing / verification
- Full `go test ./...` green (47 packages), `-race` green on olm,
  `make lint` 0 issues, gofmt clean, linux/darwin/windows builds ok.
  No test changed: the decode-source, refusal, and no-HTTP tests
  still pin the same error strings.

### Follow-ups
- Increments 2–5 (PLAN §7) unchanged.

## 2026-12-20 — Increment 1 review-gate fixes: bounded, non-blocking local reads (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; gate cycle continues
**Commits:** see the branch

### What
- The local manifest read requires a regular file and reads at most
  the fetch path's cap: `kube.MaxManifestBytes` (64 MiB) is now
  exported and shared by the fetch and the local path.
- The open is non-blocking (`O_NONBLOCK`, build-tagged unix like the
  fscheck ownership stubs): a FIFO at the configured path refuses
  instead of stalling preflight despite cancellation.
- The preflight no longer reads and hashes a non-default version's
  local olm.yaml twice — the loop checks crds.yaml (plus the default
  release's olm.yaml), the override image lookup performs olm.yaml's
  one verified read.
- Manifest decode failures name their source: the URL for a fetch, the
  configured path for a local file.

### Why
Review-gate findings on increment 1 at e8d9a6c: P1 — `os.ReadFile`
could block on a FIFO and buffer a file past the fetch cap; P2 — the
duplicate local olm.yaml read; P3 — decode errors named only the
release filename.

### How
- `readLocalFile`: non-blocking open, fstat of the opened file (the
  type check covers what is actually read, not the racy path), bounded
  `LimitReader`+1 read — the openshift/api cache reader's shape.
- No private-ownership check on OLM inputs (review: read-only assets,
  not state credentials; increment 2's CRD entries carry that rule).

### Testing / verification
- New unit tests: FIFO refusal fast (mutation-proven: a plain open
  fails the test at its 5s bound), directory refusal, over-cap
  refusal, decode-source naming (URL and local path), non-default
  corrupt local crds.yaml/olm.yaml preflight refusals. Suite and lint
  re-run green.

### Follow-ups
- Increments 2–5 (PLAN §7) unchanged.

## 2026-12-19 — Increment 1: OLM local manifest files (round run_00mxv0z2ve_0e25e84bd7c5, branch air-gap-local-inputs)

**Status:** implemented; round continues (increments 2–5 pending), draft PR to follow the gate cycle
**Commits:** see the branch

### What
- `layers.olm` gained `crdManifestsFile`/`olmManifestsFile` (both or
  neither, absolute paths): the release's crds.yaml and olm.yaml are
  read from disk instead of fetched, verified against the same
  effective digest table the fetch answers to — the compiled table for
  the default version, the settings digests for an override.
- create's digest preflight verifies the configured files before
  anything is provisioned; the override-release image read takes its
  bytes locally too; Apply reads local bytes with no request.

### Why
Air-gapped consumers cannot reach the GitHub release host. The round's
binding constraint (scope brief, run_00mxv0z2ve): an override changes
where verified bytes come from, never what is accepted — defaults stay
byte-identical, the airgap path is opt-in, and a local file delivers
digest-verified bytes or fails closed.

### How
- `readLocalManifest` is the single local-read path (read + digest
  verify); `manifestBytes` routes each file to it or to the existing
  fetch+verify; `fetchRelease`, `overrideReleaseImages`, and
  `PinnedImages` all route through them, so no reader skips the table.
- Pair and absolute-path validation is plan-time (pure); file reads and
  verification happen at preflight and apply time, like the digests.
- PLAN §7 carries the round's increment checklist; §3.2 records the
  override delivery rule; reference.md documents the keys.

### Decisions & trade-offs
- Both keys or neither: one file without the other would fetch the
  missing half from the public host — the exact egress an air-gapped
  create must not make.
- Absolute paths only: a relative path would resolve against create's
  working directory (the config's no-CWD-magic rule).
- A missing or unreadable local file refuses, never advisory: the HTTP
  fetch failure stays advisory because an unreachable network may be
  transient; a configured file is deterministic.
- `os.ReadFile` without an fscheck boundary, matching `--config`'s own
  read: the digest table is the content boundary for these bytes.

### Testing / verification
- `go test ./internal/layers/olm/` green: decode matrix (pair,
  one-key, relative path), local delivery against a transport that
  fails the test on any request, missing-file and mismatch refusals
  naming path + file + expected digest, default-version verification
  against the compiled table, the preflight's local read for an
  overridden release, and the corrupt-file preflight refusal; existing
  suites unchanged in meaning.
- `make test` green; `make lint` 0 issues (this increment adds no
  integration test, so no SHARD_N_TESTS change).

### Follow-ups
- Increments 2–5 (PLAN §7): openshift-api-crds local directory,
  image-ref completion, live integration proof, air-gapped quickstart.
