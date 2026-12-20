# Air-gap support — local manifest inputs and mirror configuration

Standing behavior lives in PLAN §3.2 (the override delivery rule) and
docs/reference.md (Configuration); this file records the change events.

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
