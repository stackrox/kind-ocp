# 9. Pins-staleness CI job — design record (§9)

History: docs/agent-worklog/pins-staleness-job.md. §9 numbering
kept for cross-references.

## Design

`tools/check-pins` (`make check-pins`) compares every pinned
external input against its upstream source and prints one report
into the job's log. Every pin is read from the code that enforces
it — never duplicated in the tool — so the report cannot drift
from the pins it reports on. Entries with no reviewed source
policy appear as excluded with the recorded reason; nothing is
silently absent.

Classification per entry: **current**, **drifted** (the pin no
longer matches its source — an upstream moved, not that anything
was updated), **unknown** (upstream trouble: an outage or an
unparseable answer is never classified as drift), **excluded**
(with reason), and **missing** / **not-anonymously-pullable** for
a pinned image digest that no longer resolves at its registry.

Exit status (docs/maintenance.md, "Defaults and pins", holds the
full semantics): 0 whenever the tool produced a complete report
whose pinned image digests all resolve — drift is advisory, a
bump is a human decision. Non-zero on structural failure and on a
dead pinned digest, which fails every create at rollout. The
report is pasted into CI logs, so every interpolated field is
sanitized (control characters escaped, `#` doubled) — inert
against both runner workflow-command parsers.

## Workflow contract

The workflow lives at `.github/workflows/pins-stale.yaml`.
`tools/check-pins/workflow_test.go` holds the contract against
the repository's real ci.yaml plus a mutation table over a fixed
fixture:

- One job on ubuntu-latest; `workflow_dispatch` plus one daily
  cron (`23 4 * * *`, 04:23 UTC — a literal minute that never
  shares ci.yaml's nightly 04:17 slot). Daily because a weekly
  cadence learns of a garbage-collected digest only when a create
  fails. No push or pull_request trigger.
- `permissions: contents: read` at the workflow level, no
  job-level grant. No secrets-store secret is referenced: the run
  step receives the job's own `github.token` (see below), bounded by
  that grant.
- Checkout and setup-go at ci.yaml's exact SHA pins, byte-equal
  including version comments; `persist-credentials: false`;
  `go-version-file: go.mod`; no other action, and no
  golangci-lint-action (this job is not a lint gate).
- One run step, `make check-pins`; a 20-minute timeout above the
  tool's 15-minute run budget, so a worst-case run completes with
  unknown results instead of being killed mid-report.
- The run step passes the job's own read-scoped `github.token` as
  `GITHUB_TOKEN`: api.github.com caps anonymous reads at 60 per hour
  per IP — a budget a hosted runner shares with whatever else its
  IP runs — and check-pins attaches the token to api.github.com
  requests only (`internal/ghtoken`; locally the same lift reads
  GITHUB_TOKEN, else GH_TOKEN). Without a token every request stays
  anonymous.
- Nothing in the file names its own location. The test resolves the
  workflow staged-wins: the copy at `workflow-staging/pins-stale.yaml`
  is the subject while it exists — the complete next workflow the
  owner session git-mv's into place byte-identically — else the
  operative file; neither existing fails. The placement commit flips
  the resolution to the placed file alone, where a staging leftover
  is a refusal naming both paths.

## Per-source choices

- **openshift/api** — the Cincinnati update graph's stable-<minor>
  channel (currently stable-5.0) names the newest stable payload;
  its image-references resolve the component commit. Never
  `release-X.Y` branch heads, never candidate or fast channels. On
  a commit difference, only the 33 consumed CRD manifests' content
  is compared: bare commit movement is noise.
- **kind node image and library** — the compatible kind release's
  own notes, never Docker Hub's newest tag; the go.mod library is
  tracked in the same entry because the two pins bump together.
- **OLM release and configmap registry image** — the pinned
  release's two manifest assets re-hashed against the reviewed
  digest table (assets are mutable; a body that does not decode as
  the release's manifests is an unknown). The registry image's
  version signal is the release's go.mod at the tag, never quay.io
  tag listings; a release/image version mismatch is its own drift
  kind.
- **StackRox charts** — charts.stackrox.io/index.yaml (the same
  document the bump procedure names): same-version digest change
  and newest version; tarballs are never fetched. Both charts must
  stay on one appVersion.
- **CO-proof Quay image pins** — same-tag digest change through
  the quay.io registry API (anonymous token handshake; no credential
  the tool may hold ever reaches a registry — the GitHub API token is
  attached to api.github.com requests only). The pins ride `:master`
  feeds with no "newer release" concept. One unreadable pin makes the
  whole entry unknown: an incomplete comparison never classifies.
- **CO-proof crane** — the newest stable go-containerregistry
  release, with the listing base derived from the pinned module's
  own repository so a moved pin refuses structurally.

## Decisions

- The opm server image is EXCLUDED, not checked: its repository's
  tags answer `latest` plus per-commit `sha-<40-hex>` tags only,
  so no same-tag comparison exists. The reason is enforced in
  inventory.go; the digest is re-derived when the CO-proof pins
  bump (`make pin-compliance-catalog`).
- Release listings go through the GitHub releases API (JSON), not
  the Atom feed, for every release-listing source: the bounded
  client already implements GitHub's rate-limit conventions, and the
  token-wired run cannot be starved by the shared per-IP anonymous
  budget. Locally, a GITHUB_TOKEN or GH_TOKEN in the environment
  serves the same lift; without one the reads stay anonymous and a
  throttled source classifies unknown, advisory.

## Non-goals

- No self-update: the tool edits nothing; bumps are human-merged.
- No auto-PR; not part of PR CI, which stays network-free.
- No issue writes. The recorded future policy: "issue writes only
  once the signal proves useful, one fixed serialized issue,
  edited only on material change, never closed on partial
  results."
