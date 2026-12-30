# kind-ocp — N OCP-like kind clusters for CI and local development.
#
# Recipes run the real toolchain; none of them mask exit status (no tee without
# pipefail — a bug carried over from the original PoC must not return).
GO ?= go
GOLANGCI_LINT ?= golangci-lint
SHELLCHECK ?= shellcheck
BIN := bin/kind-ocp
DIST ?= dist
RELEASE_NAMES := kind-ocp-linux-amd64 kind-ocp-linux-arm64 kind-ocp-darwin-amd64 kind-ocp-darwin-arm64

# PROOF_1_TESTS / PROOF_2_TESTS are the proofs' half of the suite
# split, one product proof per leg. The ci contract test expands the
# recipes through `make -n` and enforces the partition against the
# package's real test functions: union over the seven SHARD_*_TESTS
# below plus the two proof patterns is every test, each exactly once.
# It also refuses a pattern that is not exactly the proof the guard
# pins to that leg — a new proof, a rename, or a swap between legs
# moves test/integration/ci_contract_test.go's proofLegs in the same
# commit.
PROOF_1_TESTS := ^TestComplianceOperatorFitness$$
PROOF_2_TESTS := ^TestStackRoxSensorRoleDiscovery$$

.PHONY: build test lint lint-shell integration integration-core-1 integration-core-2 integration-core-3 integration-core-4 integration-core-5 integration-core-6 integration-core-7 integration-proofs-1 integration-proofs-2 generate regenerate pin-compliance-catalog pin-strimzi-catalog pin-monitoring-catalog pin-infinispan-catalog check-pins release release-linux release-darwin release-checksums all
all: build test lint

## build: compile the kind-ocp binary to $(BIN)
build:
	$(GO) build -o $(BIN) ./cmd/kind-ocp

## test: unit tests (no Docker required). The explicit -timeout is
## Go's default made visible, so every go-test budget in this file is
## stated: a hung package dies by Go's own deadline naming the running
## test, never by the CI job's larger budget (test/integration's
## untagged ci contract test pins job timeout > Go timeout per job).
test:
	$(GO) test -timeout 10m ./...

## lint: golangci-lint with the committed config
lint:
	$(GOLANGCI_LINT) run

## lint-shell: ShellCheck over the local gate's ten bash files —
## the dispatcher, the harness, and every scenario. Advisory
## hardening for a harness CI never runs (the gate itself is not
## CI; the scenarios stay the real check): it catches shell
## mistakes, not wrong assertions. Every file is a lint root, so
## each is fully checked; -x plus the source directives on the
## dispatcher's source lines hand the linter the same source graph
## the dispatcher builds at run time, so a variable used only
## across files (REPO in the harness, say) counts as used.
lint-shell:
	$(SHELLCHECK) -x --source-path=SCRIPTDIR \
	  tools/local-gate.sh \
	  tools/local-gate/lib.sh \
	  tools/local-gate/yaml.sh \
	  tools/local-gate/tokenprobe.sh \
	  tools/local-gate/smoke.sh \
	  tools/local-gate/e2e.sh \
	  tools/local-gate/failure.sh \
	  tools/local-gate/verifykill.sh \
	  tools/local-gate/spaced.sh \
	  tools/local-gate/lb.sh

## integration: the full Docker-gated local suite (build tag
## "integration") — every test, one binary, one budget. CI runs the
## split targets below, not this one. -count=1 keeps the run real: the
## suite's outcome depends on Docker and cluster state outside the go
## test cache's key, so a cached "ok" is not evidence of a passing
## environment. -v keeps per-test progress visible: the suite runs for
## hours and includes the Compliance Operator fitness proof and the
## StackRox consumer proof, whose value is in what they printed along
## the way. The timeout covers both proofs' image pulls on top of the
## cluster lifecycle the rest of the suite pays for: the consumer
## proof alone runs two full-profile clusters through the stackrox
## example (Central, Sensor, the master-build image family), installs
## the Compliance Operator with its catalog, operator, scanner, and
## content images, and drives one ocp4-cis scan to results before the
## custom-pool lifecycle's bounded waits.

## integration-tls: the tagged Docker-CLI TLS regression in
## internal/provider/kind — the real CLI against a loopback TLS
## listener in an isolated DOCKER_CONFIG. No daemon, no cluster,
## seconds not hours; skipped where the docker CLI is missing. It
## stays a separate target because the ci contract pins the
## integration recipe to ./test/integration/... exactly, and the
## regression lives in the provider package.
integration:
	$(GO) test -tags integration -count=1 -v -timeout 180m ./test/integration/...
integration-tls:
	$(GO) test -tags integration -count=1 -v -timeout 10m ./internal/provider/kind

## integration-core-1 … integration-core-7: the every-PR share of the
## integration suite, sharded across seven CI runners — every
## Docker-gated test except the two product proofs (the Compliance
## Operator fitness proof and the StackRox consumer proof), each in
## exactly one shard: the same tests, never a weakened set. The
## shards balance at 6:58–9:35 of hosted-median content and the
## worst is shard 7; shard 6 carries the red machine-config
## override — its pool wait aborts fast at the stable provenance
## refusal, 125.7 s hosted median — plus the monitoring create.
## Re-balance by editing the
## SHARD_*_TESTS variables alone; new tests land in the least-loaded
## shard. The ci contract test expands each target through `make -n`
## and enforces the partition against the package's real test
## functions — union over the shards plus the proofs is every test,
## pairwise disjoint, no shard empty — so an unassigned or
## doubly-assigned test fails lint-unit in seconds naming the test.
## The Go budget is the deadline that reports: it fires before the CI
## job's timeout-minutes (35, with headroom) and names the running
## test, so a red shard says what broke instead of dying to a GitHub
## job kill. The 30 m covers the worst shard content — 9:35 of
## hosted-median content, shard 7 — plus each shard's
## cold-start costs (the node-image pull and re-pulled layer families
## its serial number never paid); the
## contract test refuses a deadline under the 21 m shard content
## floor — a green hosted run already spent 17.8 m in Go on one
## shard, and a deadline that would cut off a green run greens
## nothing.
SHARD_1_TESTS := ^TestAirGapLocalInputsFullProfileCreate$$|^TestMachineConfigLayer$$|^TestAirGapCRDLocalManifestCorruptionRefused$$
SHARD_2_TESTS := ^TestCreateCountThreeConcurrent$$|^TestCreateWithSCCAdmissionLayer$$|^TestCreateWithOLMLayer$$|^TestDeleteOutOfBandRemovalCleansRecords$$
SHARD_3_TESTS := ^TestImageOverridesGreenServiceCAOperatorCreate$$|^TestCreateDeleteLifecycleMinimal$$|^TestCreateWithConfigOpenshiftAndNodeLabels$$|^TestInterruptedCreateReplacementRejected$$|^TestLayerFailureRetryConvergesSameInstance$$
SHARD_4_TESTS := ^TestMachineConfigLayerWithWorkerNode$$|^TestSameNameReplacementRejected$$|^TestSecondCreateWithoutCacheAndNetwork$$|^TestCreateWithOpenshiftAPICRDsLayer$$|^TestDaemonPreflightBoundedQueryFailsClosed$$|^TestSelfTestLoadBalancerLegs$$|^TestAssertRuleGroupLoadedRetriesTransientFailure$$|^TestAssertRuleGroupLoadedBoundsStalledRead$$|^TestSelfTestContractMutations$$|^TestSelfTestDiagnosticsScript$$|^TestSelfTestContractHolds$$|^TestLocalGateStaticsHolds$$|^TestCIContractHolds$$|^TestTruncateCutsAndMarks$$|^TestSummarizePodsNamesPullProblems$$|^TestSummarizePodsCannotHidePullFailures$$|^TestSummarizeEventsBoundsAndTruncates$$|^TestSelfTestVerifyConfinement$$|^TestSelfTestFalseGreenRefusal$$|^TestPlacedWorkflowResolutionPaths$$|^TestParseDockerSize$$|^TestHostDiskHeadroomAdvisory$$|^TestGateStepArraysRefusePostDeclarationWrites$$|^TestDaemonPreflightWarnsOnLowHostDisk$$|^TestDaemonPreflightWarnsOnForeignSuiteToken$$|^TestDaemonPreflightShortCircuitsOnOrphan$$|^TestDaemonPreflightOrphanRemedyRejectsUnscopedDelete$$|^TestDaemonPreflightIgnoresForeignPrefixes$$|^TestDaemonPreflightFailedVerdictNeverMutates$$|^TestDaemonHeadroomNamesVolumeRemedy$$|^TestOLMDigestMapCoversLatestReleasedTag$$
SHARD_5_TESTS := ^TestImageOverridesGreenSidecarCreate$$|^TestCreateWithRouteShimLayer$$|^TestRouteShimWithoutPlatformObjects$$|^TestCreateWithPlatformObjectsLayer$$|^TestFailedCreateCleanupLeavesNothing$$
SHARD_6_TESTS := ^TestImageOverridesRedMachineConfigOperatorCreate$$|^TestCreateWithMonitoringLayer$$
SHARD_7_TESTS := ^TestCreateDefaultCountFullProfileAndVerify$$|^TestServiceCALayer$$|^TestDeleteOverACorruptCacheHandsKindAScratchPath$$|^TestCreateWithDuplicatedWatchedNamespaces$$|^TestDaemonPreflightWedgedStoreQueryWarnsOnly$$|^TestFailureDiagnosticsBoundsAndOrder$$|^TestAirGapOLMLocalManifestCorruptionRefused$$|^TestAssertRuleGroupLoadedDeadlineNamesReadError$$|^TestAssertRuleGroupLoadedDeadlineNamesLoadedGroups$$|^TestCIContractMutations$$|^TestLocalGateStaticsMutations$$
integration-core-1:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_1_TESTS)' ./test/integration/...
integration-core-2:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_2_TESTS)' ./test/integration/...
integration-core-3:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_3_TESTS)' ./test/integration/...
integration-core-4:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_4_TESTS)' ./test/integration/...
integration-core-5:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_5_TESTS)' ./test/integration/...
integration-core-6:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_6_TESTS)' ./test/integration/...
integration-core-7:
	$(GO) test -tags integration -count=1 -v -timeout 30m -run '$(SHARD_7_TESTS)' ./test/integration/...

## integration-proofs-1 / integration-proofs-2: the two product proofs,
## one per leg in its own binary and budget, split from the core so the
## core lifecycle contract reports first and cheap while the proofs'
## image pulls proceed in parallel — and split from each other so the
## two proofs run in parallel instead of serially in one job (the
## measured per-leg content and expectation live in
## docs/design/ci-sharding.md).
## The ci contract test pins each recipe's filter to the proof its leg
## carries and enforces the partition — union over the seven shards
## plus the two proof legs is every test in the package, each exactly
## once — so the nightly (which runs every job) still covers the full
## suite. The budget keeps each proof's local worst case under Go's
## deadline: the stackrox proof alone is budgeted 120 m locally (its
## test file documents the standalone run), the CO proof adds its own
## pulls, and each CI job's timeout-minutes (155) stays strictly above
## its leg's deadline plus headroom.
integration-proofs-1:
	$(GO) test -tags integration -count=1 -v -timeout 150m -run '$(PROOF_1_TESTS)' ./test/integration/...
integration-proofs-2:
	$(GO) test -tags integration -count=1 -v -timeout 150m -run '$(PROOF_2_TESTS)' ./test/integration/...

## generate: regenerate build-time generated files (the openshift/api pin
## the openshift-api-crds layer fetches; needs network for the commit lookup)
generate:
	$(GO) generate ./...

## regenerate: refresh the platform-objects layer's upstream-derived asset
## content (sccs.yaml, and two fields in objects.yaml) from the pinned
## upstream commits, and record the fetched bytes as the offline test
## fixtures (needs network; commit the result together with a pin bump)
regenerate:
	$(GO) run ./tools/regenerate

## pin-compliance-catalog: regenerate the CO fitness proof's committed
## catalog manifests (internal/verify/compliance/catalog/manifests)
## from the pinned bundle and image digests (needs network: the
## registries, and on first use the pinned crane's module download —
## the tool requests digests only, hashes every manifest it reads
## against its pin, pulls each platform's image by the concrete child
## digest the verified index names into a digest-verified local
## archive before unpacking it, and verifies that every pinned index
## advertises linux/amd64 and linux/arm64 entries — only the bundle's
## child manifests and layers are pulled — before writing anything;
## commit the result together with a pin bump)
pin-compliance-catalog:
	$(GO) run ./tools/pin-compliance-catalog

## pin-strimzi-catalog: regenerate the Strimzi example's committed
## catalog manifests (examples/strimzi/catalog/manifests) from the
## pinned OperatorHub community-operators bundle (needs network: the
## registries, and on first use the pinned crane's module download —
## the tool hash-verifies the bundle's manifest against its pin, pulls
## the exact pinned digest, and verifies that every image the bundle's
## CSV carries plus the example's catalog server image is a manifest
## list advertising linux/amd64 and linux/arm64 before writing
## anything; commit the result together with a pin bump)
pin-strimzi-catalog:
	$(GO) run ./tools/pin-strimzi-catalog

## pin-monitoring-catalog: regenerate the monitoring layer's committed
## catalog manifests (internal/layers/monitoring/catalog/manifests)
## from the pinned operatorhub.io bundle (needs network: the
## registries, and on first use the pinned crane's module download —
## the tool hash-verifies the bundle's manifest against its pin, pulls
## the exact pinned digest, rewrites every floating image reference
## the pin table records to its digest — re-resolving each floating
## tag and refusing one that moved under the pin — and verifies that
## every image the rewritten CSV carries plus the catalog server, the
## Prometheus operand, and the proof exporter's builder is a manifest
## list advertising linux/amd64 and linux/arm64 before writing
## anything; commit the result together with a pin bump)
pin-monitoring-catalog:
	$(GO) run ./tools/pin-monitoring-catalog

## pin-infinispan-catalog: regenerate the Infinispan example's
## committed catalog manifests (examples/infinispan/catalog/manifests)
## from the pinned OperatorHub community-operators bundle (needs
## network: the registries, and on first use the pinned crane's module
## download — the tool hash-verifies the bundle's manifest against its
## pin, pulls the exact pinned digest, rewrites the floating image
## references the pin table records to their digests — re-resolving
## each floating tag and refusing one that moved under its pin — and
## verifies that every image the rewritten CSV runs plus the example's
## catalog server image is a manifest list advertising linux/amd64
## and linux/arm64 before writing anything; commit the result together
## with a pin bump)
pin-infinispan-catalog:
	$(GO) run ./tools/pin-infinispan-catalog

## check-pins: daily advisory staleness report for every pinned external
## input, compared against its upstream source (needs network; check-only —
## never edits anything; exits 0 on any complete report whose pinned image
## digests all resolve: drift is a staleness signal, not breakage, but a
## digest that no longer resolves is breakage — every create using it
## fails at rollout)
check-pins:
	$(GO) run ./tools/check-pins

## release: cross-build the release artifacts into dist/ (gitignored):
## kind-ocp-<os>-<arch> for linux/amd64, linux/arm64, darwin/amd64, and
## darwin/arm64, plus SHA256SUMS — the five files a tag's GitHub release
## attaches. The builds always run (the entry points are phony and Go's
## build cache makes a rebuild cheap), so no invocation is ever answered
## from a stale artifact. DIST=<dir> relocates the output (the local
## gate builds into its own scratch directory). Gated by
## tools/release/local-gate.sh. The checksums run through a sub-make so
## they follow both platform builds under make -j.
release: release-linux release-darwin
	$(MAKE) --no-print-directory release-checksums

## release-linux / release-darwin: one platform's pair — the entry
## points for a runner that can only build its own platform (the
## darwin builds need the macOS SDK), as the release workflow does.
## Phony by design: the builds run on every invocation, so a binary an
## earlier build left behind can never ride a later release. The linux
## builds use CGO_ENABLED=0 — the linux ACL path is pure Go, and the
## artifacts come out static ELF, needing no dynamic loader (they run
## on musl). The darwin builds keep cgo ON — the state tree's macOS
## extended-ACL checks fail closed in a CGO_ENABLED=0 darwin build
## (internal/fscheck/acl_darwin_nocgo.go), so plain cross-compilation
## from linux does not suffice. Either darwin arch builds on one
## darwin host through the universal SDK. Each recipe creates and
## quotes DIST itself, so a DIST containing spaces works.
release-linux:
	mkdir -p "$(DIST)"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -o "$(DIST)/kind-ocp-linux-amd64" ./cmd/kind-ocp
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -o "$(DIST)/kind-ocp-linux-arm64" ./cmd/kind-ocp

release-darwin:
	mkdir -p "$(DIST)"
	CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 $(GO) build -o "$(DIST)/kind-ocp-darwin-amd64" ./cmd/kind-ocp
	CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 $(GO) build -o "$(DIST)/kind-ocp-darwin-arm64" ./cmd/kind-ocp

## release-checksums: write dist/SHA256SUMS over the four release
## artifacts and nothing else — the explicit names, never a glob of
## whatever else dist/ happens to hold. Assembly-only: it invokes no
## build (the release workflow's assembly job regenerates the manifest
## over downloaded artifacts), it fails on a missing artifact rather
## than hashing a partial set, and it refuses a directory at the
## manifest path instead of silently filing the manifest inside it.
## The manifest is assembled under a mktemp-unique name in DIST and
## renamed into place only after the hashing succeeds (the temp name
## is removed on failure), so a failure never trades a valid SHA256SUMS
## for a partial one and never touches an unrelated file. sha256sum
## and shasum -a 256 print the same "<64 hex>  <name>" lines; linux
## ships the first, macOS the second.
release-checksums:
	for a in $(RELEASE_NAMES); do \
	  [ -f "$(DIST)/$$a" ] || { echo "release-checksums: $(DIST)/$$a is missing — build it (make release-linux / release-darwin) or download it first" >&2; exit 1; }; \
	done; \
	[ ! -d "$(DIST)/SHA256SUMS" ] || { echo "release-checksums: $(DIST)/SHA256SUMS is a directory — the manifest must be a file; remove it first" >&2; exit 1; }; \
	cd "$(DIST)" && tmp="$$(mktemp SHA256SUMS.XXXXXX)" && trap 'rm -f "$$tmp"' EXIT && { if command -v sha256sum >/dev/null 2>&1; then sha256sum $(RELEASE_NAMES); else shasum -a 256 $(RELEASE_NAMES); fi; } > "$$tmp" && mv -f "$$tmp" SHA256SUMS
