# OLM digest-map coverage guard

The nightly's released-tag scan maps a published tag's frozen reviewed
`olm.yaml` digest to the operator image those bytes deploy; this file
records the round that gave that table a canonical home, a carry rule,
and the coverage guard. Standing behavior lives in PLAN §7's round
item and the table's own comment (internal/layers/olm).

## 2026-12-21 — Round close: draft PR #49 at the gate-approved head, the gates' fold-ins landed (round run_00mxwpyq7f_8e3bde5c90ea, branch olm-digest-map-guard)

**Status:** Landed on the round branch  **Commits:** this change's
round-close commit, on the pushed `7cc42b3`

### What
The round's landing state, all gates having approved `7cc42b3`:
- internal/layers/olm/olm_test.go (review+security P2, concise
  P3): the both-paths test stages the local CRD fixture once and
  the refusal case replaces only olm.yaml; the fetch refusal's
  assert names olm.yaml and the reviewed digest, as the local leg
  already named its path and digest; the v0.45.0 fixture comment
  keeps only the version's why.
- This file: increment 3's entry cites 7cc42b3 (the verify gate's
  placeholder flag) and its Why keeps the security-gate framing
  alone (concise P3).
- The branch pushed through the stackrox remote's URL, so CI fires
  natively (the guzalv origin redirects and does not); draft PR
  #49 carries the gate-approved head plus this commit and stays a
  draft; PLAN §7's round item checked off citing the PR; the PR
  number announced in the chait kind-ocp room, queueing with #40
  (laptop), the commentary sweep last per the round's merge order.

### Why
The round's landing criterion — the remote carries the approved
head, the draft PR open, the room informed. Landing is not this
round's job.

### Testing / verification
- `go test -count=1 ./internal/layers/olm/ ./tools/check-pins/`
  green on the round-close tree; gofmt and vet clean.
- PR #49 verified open, isDraft, head `7cc42b3` plus this commit.

### Follow-ups
- Landing belongs to the owner's merge protocol, queued with #40
  (laptop); the commentary sweep stays last.

## 2026-12-21 — Increment 3: the both-paths verification test (round run_00mxwpyq7f_8e3bde5c90ea, branch olm-digest-map-guard)

**Status:** implemented; gate cycle approved
**Commits:** 7cc42b3; the rework entry below is 3dfb5bb

### What
- internal/layers/olm/olm_test.go:
  `TestSupersededDigestTableVerifiesBothDeliveryPaths` — one
  superseded-shaped digest table (a v0.45.0 override's settings
  digests, older than the compiled default) verifies the same bytes
  through `fetchRelease` under both delivery paths: the fetch leg
  against a `fileTransport`, the local leg from staged files over a
  request-refusing transport, the two legs decoding the same two
  objects. Changed-but-valid olm.yaml bytes — a decodable manifest,
  the reviewed digest pair kept fixed — refuse under both paths, and
  the compiled map keeps the compiled pair with the settings digest
  never landing in it; carried pairs are legitimate rows, so that
  assert is presence/absence, never the map's full contents. No
  olm-layer behavior change: the test is the package's only change.
- tools/check-pins/releasetags_test.go (review P2, riding this
  commit): TestDiscoverLatestReleaseTag pins its first two request
  URLs and its 100-row page size as literals, so a PageURL that
  dropped per_page reddens the test instead of following the change
  while GitHub serves a short default page and discovery ends early.
- Concise fold-ins riding this commit: releasetags.go's overlong
  header line is rewrapped and its tarball-URL const comment no
  longer repeats the releaselisting pointer; releaselisting.go's
  perPage const comment ends at the runaway bound, and "never the
  Git tags" lives in LatestPublishedTag's doc alone; PLAN's
  increment-2 line drops its duplicated green-today phrase.

### Why
The reviewed digest stays fixed while the bytes change, and the
changed bytes stay decodable, so the digest check alone can refuse
them; the local leg proves no HTTP request and no compiled-map
change.

### Testing / verification
- `go test -count=1 ./internal/layers/olm/ ./tools/check-pins/`
  green, including the new test's three legs.
- Mutations, each reddening only its own leg: `verifyReviewedDigest`
  neutered fails the fetch leg's refusal assert;
  `readLocalManifest`'s digest check neutered fails the local leg's;
  the compiled table's row rekeyed fails the map assert; PageURL
  dropping per_page fails TestDiscoverLatestReleaseTag on its
  pinned fixture key.
- `make test` green (57 packages ok or without test files, no
  FAIL); `make lint` 0 issues; `go vet` clean with and without the
  integration tag; gofmt clean.

### Follow-ups
- Round close: push, DRAFT PR, chait posting — merge order queues
  with #40 (laptop) and the commentary sweep (last).

## 2026-12-21 — Increment 2 rework: the shared walk and the token-safe listing read (review, round run_00mxwpyq7f_8e3bde5c90ea, branch olm-digest-map-guard)

**Status:** implemented; gate cycle continues
**Commits:** 3dfb5bb

### What
- internal/releaselisting: the latest-published-tag selection walk,
  one home for the rule the released-tag scan and the OLM digest-map
  guard select through. It owns the listing's shape alone — URL
  spelling, page size and bound, the decode struct, the null-slice
  and missing-flag refusals, numeric semver selection, the page-bound
  error. The fetch is one URL-serving function, so the scan passes
  its `boundedClient.get` unchanged; retry, token injection, and
  advisory-versus-fail stay where they were.
- tools/check-pins/releasetags.go: `discoverLatestReleaseTag` is
  deleted; `checkReleaseTagPins` calls
  `releaselisting.LatestPublishedTag`. releasetags_test.go re-keys its
  fixture URLs to `releaselisting.PageURL` and its two direct walk
  calls to the shared function. The matrix itself is unchanged in
  meaning; no second fixture matrix exists.
- test/integration/olmdigestmapguard_test.go: the guard's ~70-line
  copy of the walk is gone. The listing read moves from
  `kube.FetchManifest` to `digestcheck.NewFetcher` over
  `ghtoken.Transport`: the environment token still rides api.github.com
  alone, but a failure now reaches the log as a fixed reason or a
  numeric status — never the status phrase or body excerpt
  `kube.FetchManifest` carries. codeload stays anonymous on a bare
  transport. The tarball walk strips the archive's one root component
  and compares the exact repository-relative path, so a nested
  fixture directory cannot answer for the real olm.go (the scan's own
  rule).
- docs: PLAN's increment-2 line names the shared walk and trims its
  Done marker to the two new facts; the entry below now cites 9e81c65.

### Why
Review P1: the authenticated listing rode `kube.FetchManifest`, whose
`StatusError` carries the raw status phrase and a body excerpt. An
authenticated endpoint can echo the credential it was sent, so the
test log could carry it. Review simplicity gate: the guard's
discovery copied the scan's walk, and the copies already decoded
different reply shapes — the scan rejected a non-string `body` field
through kind.go's struct while the guard ignored it. Two selectors
for the one release both must agree on is a drift class, not a
savings.

### Decisions & trade-offs
- A new one-repo package over a parameterized GitHub client: the walk
  serves exactly two callers and one repository, so it hardcodes the
  kind-ocp listing. `PageURL` is exported so the scan's fixtures key
  the same URL spelling the walk requests.
- The shared struct reads only the three fields the selection needs
  (pointer flags, absence refused). The scan's releasetags walk
  previously inherited kind.go's `Body string` field and rejected a
  non-string `body` incidentally; that strictness is gone. The kind,
  crane, and OLM walks keep their own struct and are untouched.
- The tarball read stays on `kube.FetchManifest`: it is anonymous, so
  no credential can echo, and its 2-minute timeout and 64 MiB cap fit
  a source tarball better than the preflight fetcher's 15 s / 4 MiB
  bounds.

### Testing / verification
- `go test ./tools/check-pins/` green: the existing hermetic matrix
  covers the moved walk through both entry points.
- Live, anonymous: `TestOLMDigestMapCoversLatestReleasedTag` green
  (0.97 s, rerun 0.45 s; `-race` clean).
- P1 probe: bogus `GITHUB_TOKEN` fails hard at discovery with
  `fetching …releases?per_page=100&page=1: unexpected status 401` —
  URL and numeric status alone. GitHub's 401 body ("Bad credentials",
  confirmed on the wire with curl) never appears in the log.
- Mutation: the walk's `semver.IsValid` conjunct dropped reddens
  `TestDiscoverLatestReleaseTagComparison` (direct) and
  `TestCheckReleaseTagPinsSelectsCanonicalLatest` (through the scan)
  — the existing matrix bites through the shared seam.
- `make test` exit 0 (49 packages, partition contract included);
  `make lint` 0 issues; vet clean with and without the integration
  tag; gofmt clean.

### Follow-ups
- Increment 3: the both-paths verification test in the olm suite.
- Round close: push, DRAFT PR, chait posting — merge order queues
  with #40 (laptop) and the commentary sweep (last).

## 2026-12-21 — Increment 2: the live coverage guard (round run_00mxwpyq7f_8e3bde5c90ea, branch olm-digest-map-guard)

**Status:** implemented; gate cycle continues
**Commits:** 9e81c65

### What
- test/integration/olmdigestmapguard_test.go:
  `TestOLMDigestMapCoversLatestReleasedTag` — the guard's live leg. It
  discovers the latest published tag from the GitHub API with the
  released-tag scan's own selection rule (highest plain vX.Y.Z among
  non-draft, non-prerelease releases; the walk assumes nothing about
  the listing's order, per_page 100, page bound 5), reads the tag's
  codeload tarball, extracts the frozen `olm.yaml` digest and the
  tag's own `DefaultOperatorImage` from its olm.go, and fails unless
  the compiled table maps that digest to exactly that image, the
  mapping parsing digest-pinned (`digestcheck.CanonicalRef`, never a
  registry resolution — the nightly scan resolves what the table
  maps). No Docker: the repository is under proof, not the cluster.
- Makefile: the test lands in SHARD_1_TESTS (least-loaded); the
  partition contract covers it.

### Why
The unit complements pin the mapping mechanism hermetically, but the
window itself is live: when `DefaultVersion` moves, the latest
published tag still freezes the old digest, and a dropped carry pair
ends its nightly coverage silently until the next release ships. The
guard reddens in the bump PR instead — but only if it reads the real
published tag, so discovery and the tarball read fail hard (the
TestAirGap convention), never skip.

### How
- Review+security fold-in: the assertion is the exact pair — the
  table's mapped image must equal the tag's own `DefaultOperatorImage`
  literal. A shape-only check would pass a carry row keyed right but
  pointing at the wrong image (v0.5.2's olm.go carries both literals,
  so both are extracted independently from the tag).
- Exactly-one-match extraction: a reshaped olm.go fails loudly with
  the count, instead of guarding the wrong literal.
- The token rule: `ghtoken.Authorization()` rides the listing request
  alone, injected below net/http's redirect handling over
  `ghtoken.Transport`; `kube.FetchManifest` refuses any hop off
  api.github.com, and the codeload fetch rides a bare transport — the
  token has no path off api.github.com.

### Decisions & trade-offs
- The guard duplicates the scan's discovery rule (~40 lines) instead
  of sharing it: tools/check-pins is package main, not importable, and
  moving the discovery out would reshuffle the tool for a test-only
  need. The rule's constants (endpoints, page size, page bound) mirror
  the scan's, and drift between them reddens the guard itself.
- Fetches ride `kube.FetchManifest` (https-only, redirect refusal,
  64 MiB body cap) plus a 256 MiB gzip bound mirroring the scan's
  decompression limit.
- Green today because v0.5.2 freezes the compiled digest and image;
  the first bump after the merge carries the superseded pair or fails
  here.

### Testing / verification
- Live: `go test -tags integration -count=1 -run
  '^TestOLMDigestMapCoversLatestReleasedTag$' ./test/integration/`
  green against v0.5.2 (listing + tarball fetched live, frozen pair
  extracted, all three assertions held).
- Mutation M1 (carry pair dropped from the compiled table): the guard
  fails on the coverage assertion naming the tag, digest, and the
  carry rule's home.
- Mutation M2 (table row pointed at a wrong-but-valid image): the
  guard fails on the exact-image assertion.
- `make test` green (partition contract included), `make lint` 0
  issues, gofmt clean; tools/check-pins and internal/layers/olm
  suites unchanged.

### Follow-ups
- Increment 3: the both-paths verification test in the olm suite.
- Round close: push, DRAFT PR, chait posting — merge order queues
  with #40 (laptop) and the commentary sweep (last).

## 2026-12-21 — Increment 1 rework: the lookup-only table file (review P1, round run_00mxwpyq7f_8e3bde5c90ea, branch olm-digest-map-guard)

**Status:** implemented; gate cycle continues
**Commits:** 01a225a

### What
- internal/layers/olm: the digest→image table moves from olm.go into
  manifestimagepins.go, a lookup-only file — its superseded rows are
  lookup data for tags that freeze older releases, never pins of the
  tree that carries them.
- tools/check-pins: the released-tag scan excludes that one file by
  exact path (`olmManifestImagePinsFile`); everything else stays in
  the scan, olm.go included.
- releasetags_test.go: `TestCheckReleaseTagPinsOLMLookupFileExcluded`
  — the bump's newer-tag side (a tag holding the table never requests
  the old image; its pin lines carry the new operator image alone),
  with the exclusion constant pinned to the real file's path (a
  rename that misses it fails the stat). The previous tag's side is
  `TestCheckReleaseTagPinsOLMCarriedDigest`'s carried leg, unchanged.
- Comment corrections (review P2): the table and scan comments no
  longer claim the tag's source never names the image — v0.5.2's
  olm.go:74 carries the full `DefaultOperatorImage` literal, so the
  guard enforces the mapping's coverage, never a dropped probe; the
  override fact now separates delivery from digest choice (only a
  non-default version's settings digests steer verification; a
  default version's local files still verify against the compiled
  review).
- docs/PLAN.md: the round item drops the deleted shortcut comment's
  mention, describes the guard as mapping coverage, and records the
  rework on the increment's Done line.

### Why
Review P1: following the carry rule in olm.go would make a newer tag
report and resolve an older OLM image it does not deploy — the scan
reads all non-test Go files, and a historical row is matched both by
the full image literal and by the bare digest lookup. When that image
is later removed, the nightly would fail the new tag instead of ending
old-image coverage when the next release ships.

### Decisions & trade-offs
- A dedicated file plus an exact-path exclusion over any content-based
  rule: the scan reads tarballs of released tags, so the table's home
  path is the only stable contract; content matching would drag every
  future lookup-shaped literal into the scan's semantics.
- The exclusion is one file, not a pattern: a second lookup-only file
  would need its own constant and its own stat assert.

### Testing / verification
- `go test -count=1 ./tools/check-pins/ ./internal/layers/olm/` green;
  `go test -count=1 -timeout 10m ./...` green; `make lint` 0 issues;
  gofmt and vet clean.
- Mutation M1 (exclusion removed): the newer tag's scan picks up the
  carried pair — the pin lines name
  `quay.io/fixture/olm-carried@… (internal/layers/olm/manifestimagepins.go)`
  and the test fails on all three asserts.
- Mutation M2 (constant pointed at a nonexistent path): the stat
  assert fails before any request is made.

## 2026-12-21 — Increment 1: the table's canonical home and the carry rule (round run_00mxwpyq7f_8e3bde5c90ea, branch olm-digest-map-guard)

**Status:** implemented; gate cycle continues
**Commits:** 77c6049

### What
- internal/layers/olm: `olmManifestImagePins` — every reviewed
  `olm.yaml` digest a published kind-ocp tag freezes, mapped to the
  operator image those verified bytes deploy — with `ManifestImagePins()`
  returning a copy. It sits beside `reviewedReleaseDigests`, the table
  its current pair derives from, and holds one pair today (the
  compiled default release's): no entries for OLM releases no
  released tag freezes.
- The table comment is the carry rule's one home: when `DefaultVersion`
  moves, the superseded digest→image pair stays beside the new one —
  published tags still freeze the old release, and dropping the pair
  silently ends their coverage. The shortcut comment that marked the
  gap in tools/check-pins is gone; the bump-time obligation now lives
  where the bumper edits (the release-review tables), not in the
  scanning tool.
- The override fact is fixed in the same comment (scope's correction of
  the objective's wording): version and local-file overrides verify
  their bytes against the effective table (`manifestDigests`), never
  the compiled review — the compiled review is what keys this table
  and what `checkOLM`'s live-asset check reads; wiring settings into
  it would break both.
- tools/check-pins: `olmManifestImagePins` is now a package-level copy
  of `olm.ManifestImagePins()` — the seam the tests inject fixture
  pairs into; the scan code and the phase's report text are unchanged.
- releasetags_test.go: `TestCheckReleaseTagPinsOLMCarriedDigest` — a
  fixture carried pair maps a tag's frozen bare-hex digest to its
  operator pin (pin line and current outcome asserted); a digest the
  table does not hold yields the none-found pin line, a current
  outcome, and no resolution of any operator image — the silent drop,
  pinned hermetically, that increment 2's live guard reddens at a
  real bump.
- docs/PLAN.md: the round item with its three-increment checklist;
  the stray `=======` line the #47 merge left between roadmap items
  (zero markers at f043df0, one at 2ee6769) is removed.

### Why
Wishlist-triage residue 1 (ledger kind-ocp-repo.md:3213, 2026-12-19):
the table mapped only the CURRENT default release's digest, nothing
could go red when `DefaultVersion` moved ahead of the next release,
and the latest tag's frozen digest would silently drop out of nightly
coverage — bounded by the next release, the blind-window class the
wishlist-1 round closed for the pin tables.

### Decisions & trade-offs
- The table lives in the olm package behind an exported accessor
  because increment 2's live guard must read the compiled table from
  test/integration and tools/check-pins is package main, not
  importable: the accessor is the smallest bridge. The alternative —
  the guard re-deriving the table from `ReviewedReleaseDigests` plus
  `DefaultOperatorImage` — cannot see carried pairs, which after a
  bump exist nowhere else, and the guard must catch exactly those.
  No create/verify/preflight code reads the table: no olm-layer
  behavior change.
- check-pins keeps a package-level copy rather than calling the
  accessor at scan time so the hermetic suite can inject fixture
  pairs; the nightly binary initializes once at startup.

### Testing / verification
- `go test ./tools/check-pins/` green, including the existing
  mapping test (the compiled pair through the copy) and both new legs.
- `make test` green (49 test-bearing packages), `make lint` 0 issues,
  gofmt clean.
- Mutation check for the guard's target: the unmapped leg IS the
  window — with the carried pair absent from the table, the tag's
  frozen digest produces no operator pin and no resolution, exactly
  the silent coverage loss the live guard must fail on.

### Follow-ups
- Increment 2: the live coverage guard in test/integration
  (SHARD_1_TESTS, partition contract, fail-hard discovery).
- Increment 3: the both-paths verification test in the olm suite.
- Round close: push, DRAFT PR, chait posting — merge order queues
  with #40 (laptop) and the commentary sweep (last).
