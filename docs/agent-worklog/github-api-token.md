# GitHub API token for api.github.com callers

The rate-limit round: every api.github.com caller in the repo gains an
optional credential, and nothing else changes. Standing design:
docs/design/pins-staleness-job.md (the job's workflow contract);
PLAN.md §7 holds the round's roadmap item.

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
