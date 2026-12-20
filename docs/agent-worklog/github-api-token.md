# GitHub API token for api.github.com callers

The rate-limit round: every api.github.com caller in the repo gains an
optional credential, and nothing else changes. Standing design:
docs/design/pins-staleness-job.md (the job's workflow contract);
PLAN.md §7 holds the round's roadmap item.

## 2026-12-20 — the port: the round's gate work moves into main's split (run_00mxv55mwq_628e2eaabba5, branch github-api-token)

**Status:** forced port inside the landed round — main moved under the branch
**Commits:** the merge commit (origin/main `098681d` folded in, port carried by its resolution)

### What
- main's PR #43 (`098681d`) split `tools/local-gate.sh` into a
  dispatcher plus per-scenario files under `tools/local-gate/` while
  this round sat closed at `0f03e52`. The merge takes main's split
  wholesale and reapplies the round's token work on top:
  `gate_pins_resolve` (with its commentary) lands in
  `tools/local-gate/yaml.sh` beside `gate_yaml`'s call, and the
  tokenprobe scenario becomes its own
  `tools/local-gate/tokenprobe.sh` — the anticipated drop of
  `gate_tokenprobe` into yaml.sh became its own file, matching
  main's one-scenario-one-record shape.
- The dispatcher keeps main's short-gist usage text: the
  tokenprobe-excepted clause returns to the scenarios paragraph,
  the yaml gist gains the Authorization-header clause, and the
  tokenprobe gist joins the list; the `all` case line keeps main's
  shape, so tokenprobe stays out and the all run's output stays
  byte-identical to a token-free run.

### Why
- The 0fb021d precedent: keeping the branch monolith breaks the
  gate against main's state. main's files win per file; the round's
  diff goes back on top.

### How
- The ported regions are byte-identical to the branch monolith
  (`gate_pins_resolve`, `gate_tokenprobe` extracted and diffed
  against `git show 0f03e52`); lib.sh and the six untouched
  scenario files are byte-identical to `098681d`
  (`git diff --no-ext-diff --exit-code`); yaml.sh differs from
  `098681d` only by the record clause, `gate_pins_resolve`, and the
  call.

### Testing / verification
- `bash tools/local-gate.sh tokenprobe`, `smoke`, and `yaml` each
  ALL PASS on the merged tree (token-free environment, so the yaml
  pin resolution rode the anonymous curl). The full `all` run was
  not repeated here: its five docker scenarios are byte-identical to
  the files PR #43 gated, and the round's verify gate owns the full
  cycle on the final head.
- `go build` clean; `internal/ghtoken`, `tools/check-pins`,
  `tools/pin-openshift-api`, and `internal/digestcheck` test green.

### Follow-ups
- Push github-api-token and the chait kind-ocp announcement follow
  the full gate cycle on this head; PR #45 stays a draft.

## 2026-12-20 — round close: the branch pushed, draft PR #45 at the gate-approved head (run_00mxv05jzy_9e35fc593d75, branch github-api-token)

**Status:** Landed on the round branch  **Commits:** this change's
docs-only commit, on the pushed `fed19a5` and `451e819`

### What
The round's landing state, no code change (every gate approved
exactly `451e819`): the branch pushed, so draft PR #45 carries the
gate-approved head and stays a draft; the PR number announced in the
chait kind-ocp room; PLAN.md §7's round item checked off citing the
PR.

### Why
The round's landing criterion — origin carries the approved head, the
draft PR open, the room informed.

### How
Main moved after gate approval (#43 split local-gate.sh into
per-scenario files), so PR #45 reads CONFLICTING against main; the
merge-time integration — the round's gate_pins_resolve and
gate_tokenprobe into tools/local-gate/yaml.sh — belongs to the
owner's merge protocol, the same one that merged `0fb021d`.

### Testing / verification
- Docs-only; no suite re-run. PR #45 verified open, isDraft, head
  `451e819`.

### Follow-ups
- The gates' non-blocking findings stay deferred: review's
  non-ErrNotExist lookup-error coverage and increment-4 wording,
  concise's three comment tightenings, security's broader token-scope
  mutation.

## 2026-12-19 — concise-gate fix: the 0fb021d conflict resolution redone (run_00mxv05jzy_9e35fc593d75, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (the four files plus the PLAN.md P2s)

### What
- The merge had taken the branch side wholesale on
  `tools/local-gate.sh`, `tools/check-pins/httpclient.go`,
  `tools/check-pins/quaypins.go`, and
  `tools/pin-openshift-api/main.go`, reverting main's #38/#39
  cleanups while the tree kept #39's wired actions, so the gate's
  `yaml`/`smoke` assertions could not pass. The resolution is redone:
  main's `ea853dc` state plus the round's token changes, per file —
  local-gate.sh keeps main's OPERATIVE_ACTIONS/STAGED_ACTIONS
  leftover checks, VERSION machinery, and present-tense blocks, with
  the round's `gate_pins_resolve` and `gate_tokenprobe` reapplied;
  the three Go files keep main's trimmed commentary with the round's
  token wiring and token-rationale comments reapplied.
- `quaypins.go` lands identical to main: the round's only edit there
  corrected a clause main's trim had already removed (the
  no-credential-to-registries fact stays stated once, in
  httpclient.go's bounds list).
- PLAN.md P2s folded in: the increment-5 dated attribution sentence
  cut (this file is the dated record), and increment-4's staged-wins
  clause restated to the standing behavior.

### Verification
- `bash tools/local-gate.sh yaml`, `smoke`, and `tokenprobe` each ALL
  PASS on the redone tree — `yaml`/`smoke` were unrunnable at the
  pre-fix head (the reverted gate grepped pre-#39 `--version`
  shapes); `yaml` now covers the empty-`kind_ocp_version`
  VERSION-file resolution and `smoke` the fixture-VERSION branches.
- `go build`/`go vet` clean; `go test -count=1 -timeout 10m ./...`
  green (49 packages, zero failures); `make lint` 0 issues;
  `bash -n` clean; `gofmt` clean.
- `git diff ea853dc` still names exactly the round's 14 files.

### Follow-ups
- The standing cleanups stay: `/tmp/opencode/ghtoken-node-cleanup`
  (and the verify pass's 50M repro tree under it) plus this pass's
  `/tmp/opencode/ghtoken-mergefix` (three-way merge scratch) need a
  normal session's rm; the review gate's P2 and the concise gate's
  P3s stay deferred to a future touch, per their gates.

## 2026-12-19 — security-gate fix: the merge's scratch gate-mutation copies leave the tree (run_00mxv05jzy_9e35fc593d75, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (removal only)

### What
- The `0fb021d` merge's conflict resolution swept four gate-mutation
  copies into the tree (`scratch/gate-{anon,noq,notoken,xtrace}.sh`,
  3560 lines each). They were the verify pass's throwaway scaffolding
  for mutation-proving the tokenprobe assertions, meant to stay
  untracked; no checked-in file references them. `git rm` removes
  them.
- The security gate's blocker, on record: the variants carry the
  credential-unsafe shapes the real gate removed — xtrace expansion
  of `GITHUB_TOKEN`/`GH_TOKEN`, and an Authorization curl without
  `-q` — as executable files in the PR diff. Static finding; no live
  token was ever used with them.

### Verification
- `git diff ea853dc -- scratch/` empty: the base-to-head diff adds
  no scratch script.
- `go test -count=1 -timeout 10m ./...` green (49 packages, zero
  failures, `./test/...` included); `go build`/`go vet` clean;
  `make lint` 0 issues; `bash -n` clean.
- `bash tools/local-gate.sh tokenprobe` ALL PASS hermetically,
  including the no-staging-copy-shadow assertion.

### Follow-ups
- The earlier entries' scratch/ cleanup follow-up is closed for the
  tracked copies; `/tmp/opencode/ghtoken-node-cleanup` (the pass's
  throwaway mutation copies and run logs) still needs a normal
  session's rm — workflow nodes cannot run it.
- The review gate's P2 (a non-ErrNotExist staging lookup error, from
  a regular file on the staging parent path) and the concise gate's
  P3 tightenings stay deferred to a future touch, per their gates.

## 2026-12-19 — increment 5: the placed-only resolution (run_00mxv05jzy_9e35fc593d75, branch github-api-token)

**Status:** increment 5 closed — the placement plus the guard flip;
the round's draft PR follows the full gate cycle on the final head
**Commits:** this commit (the flip), on the orchestrator's placement
`1724914` and the main merge `0fb021d`

### What
- The placement half is the orchestrator's `1724914`:
  `workflow-staging/pins-stale.yaml` moved byte-identically to
  `.github/workflows/pins-stale.yaml`, `GITHUB_TOKEN: ${{ github.token }}`
  on the run step.
- `resolveWorkflow` (tools/check-pins/workflow_test.go) is
  placed-only now, parameterized like `readPlacedWorkflow`
  (test/integration/ci_contract_test.go): any entry at the retired
  staging path — a file, a directory, even a dangling symlink, which
  a read would report as absence — is a refusal naming both paths;
  the staged body is never returned or validated; only a clean
  ErrNotExist falls through to the operative file, and no workflow
  at all fails the same way.
- `TestPinsStaleWorkflowResolutionPaths` proves the resolution
  hermetically against temp directories: staged-alone,
  staged-beside-placed, dangling symlink, and directory each refuse
  naming both paths; placed-alone serves; neither refuses.
- The staged-wins commentary became placed-only: workflow_test.go's
  header, staged-path constant, and test docs;
  docs/design/pins-staleness-job.md's resolution bullet; PLAN.md §7
  increment 5 is checked off, and the `0fb021d` merge's leftover
  marker in PLAN.md is removed.

### Verification
- `go test -count=1 ./tools/check-pins/` green — the contract
  against the operative file, the mutation table, and the new
  resolution-paths test.
- Live leftover proof on the real tree: a planted
  `workflow-staging/pins-stale.yaml` fails
  `TestPinsStaleWorkflowContract` naming both paths (the staged body
  is never validated); removed after.
- `go test -timeout 10m ./...` green; `go build`/`go vet ./...`
  clean; `make lint` 0 issues.

## 2026-12-19 — the fourth review rework: no idle pool on the authenticated ride, the probe's argv claim narrowed to what it proves (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (review round on `7408aef`)

### What
The review gate found one P1 and one P2 on `7408aef`:

- **internal/ghtoken**: `Transport`'s clone now sets
  `DisableKeepAlives` — net/http prints bytes an idle pooled
  connection receives (`Unsolicited response received on idle HTTP
  channel`, log.Printf, before any caller error filtering), and a
  peer can echo what it was sent, credential included. No idle pool
  means no such log path can run. Anonymous requests never ride the
  clone, and check-pins swaps it in per api.github.com request only,
  so every other host keeps its keep-alives. The new
  `TestTransportLeavesNoIdlePooledConnections` pins both sides: two
  authenticated requests arrive on two server-side connections, two
  base-transport requests on one.
- **local-gate.sh**: the tokenless probe's argv checks claimed more
  than they prove — the record carries no call boundaries, so they
  pin a flag set (every anonymous call opens -s and draws its
  non-URL arguments from the original invocation's flags), not
  per-call order. The block's comment, die message, pass line, and
  scenario-index entry now say exactly that. The three undeclared
  probe locals joined the `local` line.
- The concise gate's five fold-ins landed: the gate's history clause
  and argv restatement, PLAN's "became"/"pre-token" narration, and
  the security-posture-comment bullet.

### Testing / verification
- `go test -count=1 -race ./internal/ghtoken/` green — both
  transport tests, the new keep-alive one included, under the race
  detector; `go test -count=1 ./tools/check-pins/ ./tools/pin-openshift-api/` green.
- `bash tools/local-gate.sh tokenprobe` ALL PASS hermetically.
- gofmt and vet clean; `bash -n` clean.

### Follow-ups
- scratch/ and the /tmp throwaway copies still need a normal
  session's `git clean -f scratch/` and rm — workflow nodes cannot
  run them.

## 2026-12-19 — the third review rework: the tokenless trace restored, the probe splits argv from stdin (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (review round on `26fa748`)

### What
The review gate found the tokenless pin resolution losing its
xtrace — a `bash -x` yaml run stopped tracing the resolution curl —
and the probe's single shim record accepting a header planted on
curl's argv.

- `gate_pins_resolve` branches on a non-secret presence check
  (`[[ -n ${GITHUB_TOKEN:+set}${GH_TOKEN:+set} ]]` — the expansion
  prints a marker, never the value) and turns xtrace off only inside
  the authenticated curl's command substitution, a subshell, so the
  caller's tracing survives: a tokenless `bash -x` run traces the
  resolution curl exactly as the pre-token gate did.
- `gate_tokenprobe`'s shim records argv and stdin separately: the
  planted marker is demanded on stdin only, its presence on argv or
  in any captured output fails, and the tokenless leg asserts the
  recorded argv is exactly the original invocation's — plus a new
  assertion that the tokenless curl's xtrace line survives, the
  exact regression review caught.
- The concise gate's non-blocking findings are folded in: the
  package doc ends where Transport's doc takes over, the 60/hour
  elaboration keeps one home (internal/ghtoken) with pointers
  elsewhere, and the wiring tests keep only their own mechanics
  lines.

### Testing / verification
- `bash tools/local-gate.sh tokenprobe` ALL PASS, and every probe
  assertion is mutation-proven on a throwaway copy: silencing xtrace
  wholesale, moving the header to argv (duplicated and argv-only —
  the shape the old probe accepted), and adding `-q` or an extra
  flag to the tokenless curl each die with their targeted message.
- Live, anonymous: `bash -x tools/local-gate.sh yaml` exit 0 with
  both pin-resolution curls traced. Live, authenticated with a
  planted marker token: the run dies on the deliberate fixed 401
  (no anonymous fallback) and the marker appears in zero lines of
  the full xtrace output.
- `go test -count=1 ./internal/ghtoken/ ./tools/check-pins/ ./tools/pin-openshift-api/` green; gofmt and vet clean; `bash -n` clean.

### Follow-ups
- scratch/ still holds the verify pass's untracked gate-mutation
  copies; workflow nodes cannot run git clean — a normal session
  must run `git clean -f scratch/` and remove
  /tmp/opencode/ghtoken-node-cleanup (this pass's throwaway
  mutation copies and run logs).

## 2026-12-19 — the second review rework: the HTTP/1-only authenticated transport, and `all` keeps its output (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (review round on `3f385e0`)

### What
The review gate found the token reaching Go's bundled HTTP/2 tracer —
GODEBUG=http2debug prints every header value before any application
error filtering, and a live check-pins run counted seven
Authorization lines — and `gate_tokenprobe` in the `all` scenario
changing that run's output. Each finding is closed with its proof:

- **internal/ghtoken** gains `Transport(base)`: the base transport
  with HTTP/2 disabled — an empty `TLSNextProto` map plus the ALPN
  offer cleared, because `Clone` copies a configured base's offer
  and the server would otherwise upgrade a connection the stripped
  transport can no longer speak. Authenticated GitHub API requests
  ride it; anonymous requests keep base untouched (nil means
  http.DefaultTransport), and a non-`*http.Transport` test double
  passes through unchanged.
- **check-pins**: `getAuthorized` swaps the transport only inside
  the injection branch, so the quay handshake's explicit
  Authorization keeps both its copying semantics and its transport.
- **pin-openshift-api**: `resolveCommit` takes a RoundTripper (nil
  means http.DefaultTransport) and builds its one client inside; the
  authenticated branch rides `ghtoken.Transport`, the anonymous
  branch keeps the default following and verbose diagnostics.
- **local-gate.sh**: `gate_tokenprobe` runs standalone, outside
  `all`, whose output stays the listed scenarios' own; the curl shim
  records each call's first argument and the probe asserts every
  authenticated call opens with `-q`, so a regression that
  re-enables curlrc tracing fails the probe.

### Decisions & trade-offs
- The tracer regression runs the real transport in a subprocess
  (http2debug is read at package init, so only a fresh process can
  arm the tracer) against a local TLS server that offers h2. One leg
  rides `ghtoken.Transport`: the marker never appears in the
  process output and the request arrives HTTP/1.1. A control leg
  rides a default-shaped transport: the marker appears in the trace
  and the request arrives HTTP/2.0 — the tracer is proven armed, so
  the first leg's silence is not vacuous. The two tool-level wiring
  tests (dial override onto the local h2 server, URL kept on
  api.github.com so the injection branch runs) pin the swap where
  the ghtoken suite cannot: in `getAuthorized` and `resolveCommit`.
- `Transport` clones per call: check-pins makes roughly ten
  api.github.com requests inside a 15-minute-bounded run, so
  per-request connection churn beats a shared-transport cache
  nothing asked for.

### Verification
- `go test -count=1 ./internal/ghtoken/ ./tools/check-pins/
  ./tools/pin-openshift-api/` green, and `go test -timeout 10m ./...`
  green. Mutation runs each failed the asserting test before the
  restore: `Transport` returning base untouched (the probe leg saw
  the marker over HTTP/2.0), `getAuthorized` not swapping (its
  wiring test saw HTTP/2.0), `resolveCommit` not swapping (same).
- `bash tools/local-gate.sh tokenprobe` ALL PASS hermetically,
  including the new `-q` first-argument assertion.
- `make lint` 0 issues; `bash -n` and `gofmt` clean; `.github/`
  untouched by this pass.

## 2026-12-19 — the second concise pass: one description per scenario, present-tense comments (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (commentary only; no behavior change)

### What
The concise gate's second pass found narration and history clauses
the code or a single home already carries:

- local-gate: `gate_tokenprobe`'s seven-line function header is
  deleted — the scenario index is each scenario's one description,
  and no other scenario driver carries a header. One line at the
  curl shim's stdin capture keeps the non-obvious fact (`-H @-`
  feeds the header on stdin, so the shim records stdin beside argv
  for the probe to count). `gate_pins_resolve`'s header lost the
  curl-count narration and the "pre-token gate" history clause.
- httpclient: `apiGitHubHost`'s doc keeps the ghtoken pointer and
  drops the credential restatement the file-header invariant bullet
  carries.
- workflow_test: the staged-path const doc drops its third
  statement of the staged-wins protocol; the env check points at
  internal/ghtoken instead of restating the 60/hour budget.
- pin-openshift-api: the "pre-token" clauses became present facts;
  the `http.NewRequest` comment now states why `%w` is safe there
  even authenticated (local text only); the fake transport's doc
  stops narrating net/http's redirect following.

### Verification
- `go test -count=1 ./tools/check-pins/ ./tools/pin-openshift-api/`
  green; `make lint` 0 issues; `bash -n` clean; `gofmt` clean.
- `bash tools/local-gate.sh tokenprobe` ALL PASS hermetically.

## 2026-12-19 — the review rework: fixed-reason authenticated diagnostics, the exact-origin redirect rule, and a standalone tokenprobe scenario (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (review round on `2498adf`)

### What
The review gate found the token could still escape in four places;
each P1 is closed with its proof:

- **pin-openshift-api**: an authenticated lookup now forwards the
  token only to the exact `https://api.github.com` origin — net/http
  would otherwise forward Authorization to subdomains and across
  same-host scheme changes (a custom CheckRedirect drops the header
  off-origin; the anonymous request keeps the passed client and its
  default following untouched). Authenticated failures report fixed
  reasons and the numeric status alone: a non-200 body, a reason
  phrase, a served SHA, or a wrapped Do error quoting a malformed
  Location are upstream text that can echo the token, so none is
  quoted; anonymous diagnostics keep their pre-round shape. Tests
  feed responses that echo the planted marker through each path, and
  the redirect assertions were mutation-proven to fail if the custom
  rule is removed (net/http's own copying would forward the token).
- **local-gate.sh**: the pin-resolution curl now suppresses xtrace
  while the token is in scope (xtrace prints expanded values), feeds
  the header on stdin via `-H @-` (never argv, where ps would see
  it), and puts `-q` first so a curlrc `--verbose`/`--trace` entry
  cannot log it; the anonymous curl stays the pre-round invocation.
  The hermetic probe no longer recurses into the whole yaml scenario
  on every run: it is the `tokenprobe` scenario (also part of `all`),
  running only `gate_pins_resolve` — the extracted pin-resolution
  function the yaml scenario itself calls — against a curl shim with
  xtrace forced on. A normal `yaml` run is byte-identical to the
  pre-round gate (diffed live).
- **check-pins**: `checkRedirect` derives the GitHub strip rule from
  the chain's first request (`via[0]`) instead of a threaded
  `injectedAuth` flag, per review; the redirect-strip test now uses
  an allowed subdomain of api.github.com — a hop net/http itself
  would forward to — so the assertion fails if the custom rule is
  removed (mutation-proven).
- **workflow contract**: the location-independence ban now refuses
  both `tools/check-pins` and `workflow-staging`, with a mutation
  per string.

### Verification
- `go test ./tools/pin-openshift-api/ ./tools/check-pins/` green,
  including the marker-echo failure cases and the redirect-policy
  subtests; mutation runs (strip disabled, suppression removed, ban
  narrowed) each failed the asserting test before the restore.
- `bash tools/local-gate.sh tokenprobe` ALL PASS hermetically;
  `bash tools/local-gate.sh yaml` (token-free) ALL PASS and its
  output diffs empty against the 35c85e1 gate script run side by
  side; a live `bash -x` run with a planted fake token dies on the
  expected HTTP 401 with the marker in neither output nor trace.
- `make test` and `make lint` green.

## 2026-12-19 — the concise pass: one home per commentary fact (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** gate-feedback remediation inside the round's increments
**Commits:** this commit (commentary only; no behavior change)

### What
The concise gate found the round's commentary restating facts a
single home already carries; one pass cut the duplicates. The staged
workflow's env comment restated the file-header security bullet (the
header is canonical), and its checkout comment pointed at it. The
local gate's scenario header and probe block each restated the
probe's invariants, and its resolution comment retold the pre-token
history. httpclient's getAuthorized doc narrated the injection
mechanics its code and the apiGitHubHost const show, and
apiGitHubHost re-derived the rate-limit rationale internal/ghtoken
states. The token tests' doc comments enumerated their subtests.
The placement-flip plan was cut from workflow_test.go and
pins-staleness-job.md — PLAN.md §7 increment 5 is its home.

### Verification
- `make test` green; `make lint` 0 issues; `bash
  tools/local-gate.sh yaml` ALL PASS, including both hermetic probe
  legs against the edited script.

## 2026-12-19 — the round: check-pins, the local gate, pin-openshift-api, and the staged pins-stale wiring (run_00mxu1etrj_a19df1822bd7, branch github-api-token)

**Status:** increments 1-4 implemented and verified; increment 5 (the
owner placement of the staged workflow) blocked; draft PR to follow
the round's gates
**Commits:** `f3a2b95` (check-pins), `32ef2a8` (pin-openshift-api),
`7fa498c` (local-gate), `9d17064` (staged workflow + guard), plus this
docs commit

### What
GitHub caps unauthenticated api.github.com reads at 60 per hour per
IP — a budget a hosted runner shares with whatever else its IP runs.
Every api.github.com caller now attaches a token read from the
environment (GITHUB_TOKEN, else GH_TOKEN, the name the gh CLI
exports; a set-but-empty value reads as absent) as `Authorization:
Bearer <token>`, through one shared package (`internal/ghtoken`):

- **check-pins**: host-keyed injection inside
  `boundedClient.getAuthorized` — one code path covers every
  checker's api.github.com fetches (kind, Strimzi, OLM, crane, the
  release-tag discovery) with no per-checker plumbing — and a per-hop
  strip in `checkRedirect` keeps the injected header on
  api.github.com. The quay handshake's explicit Authorization and
  every registry, chart, and cincinnati fetch keep their exact
  anonymous semantics; the stale "the tool holds none" comments were
  corrected.
- **pin-openshift-api**: `resolveCommit`'s one commits-API request
  gains the header; the http.Client became a parameter so the
  contract is unit-tested without the network.
- **local-gate.sh**: the yaml scenario's uses: pin curl sends the
  header when a token resolves, and a hermetic probe re-runs the
  scenario against a curl shim — a planted marker token rides every
  api.github.com call and never reaches the captured output, and the
  no-token run sends no Authorization header at all.
- **pins-stale**: the complete next workflow is staged at
  `workflow-staging/pins-stale.yaml` with
  `GITHUB_TOKEN: ${{ github.token }}` on the run step (the job's own
  read-scoped token, bounded by the workflow-level contents: read
  grant; no secrets-store secret). The contract guard resolves
  staged-wins and pins the env wiring with three refusal mutations.

Absent a token, every request is byte-identical to today. The token
never appears in any log, error, drift detail, or cached artifact —
the existing fixed-reason classification already guarantees it, and
the new tests pin it with planted markers across the failure paths
(status, transport, redirect refusal, body cap). No change to what
the pin checks verify, to drift semantics, or to the digest policy.
An invalid or stale local token gets no anonymous fallback: the run
fails with today's fixed HTTP-401 classification (deliberate,
reversible if field pain appears).

### Why
The round objective: unauthenticated rate limits cannot be allowed to
fail the pin checks, the local gate, or CI.

### Testing / verification
- `go test ./tools/check-pins/` green, including the new
  `TestGitHubTokenInjection` (injection, GITHUB_TOKEN precedence,
  GH_TOKEN fallback, set-but-empty, host selectivity,
  explicit-auth non-displacement, redirect strip and keep, quay
  redirect semantics, marker-never-in-a-diagnostic across four
  failure paths) and the extended workflow contract (three new
  token-env mutations).
- `go test ./tools/pin-openshift-api/` green (header present with a
  token, absent without, marker never in errors).
- `bash tools/local-gate.sh yaml` ALL PASS on this VM: the real
  anonymous pin resolution over the network, plus both hermetic probe
  legs (marker attached and never in the output; no token means no
  header).
- Staged-wins proven negatively: with the staged copy moved aside the
  contract guard fails against the operative file (which lacks the
  env wiring); restored, it is green.
- `make test` and `make lint` green; `make check-pins` exits 0 with
  no token in the environment (the anonymous path unchanged).
- Live invalid-token run: with a fake marker token planted,
  `make check-pins` still exits 0 — the api.github.com entries read
  unknown under the fixed `unexpected status 401` classification (no
  anonymous fallback, the recorded deliberate behavior), the digest
  existence gate stays current (registries are never sent the token),
  and the marker appears nowhere in the report.

### Follow-ups
- Increment 5 blocked on the owner placement: git mv the staged
  workflow into .github/workflows/pins-stale.yaml and flip
  resolveWorkflow to refuse a staging leftover in the same commit.
- The PR queues behind #39 and #38; expect a rebase.
