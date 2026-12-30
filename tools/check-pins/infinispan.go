package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

// The Infinispan example's checkable sources, two signals over the
// example's own pin package:
//
//   - the operator release: the GitHub release listing for
//     infinispan/infinispan-operator — the same plain-tag listing walk
//     the Strimzi checker runs (Infinispan tags its releases X.Y.Z, no
//     v prefix, like Strimzi). Newer release only; never a
//     latest-release pointer;
//   - the catalog server image: the quay.io registry API, read
//     through the same registry-manifest machinery the OLM and Strimzi
//     opm checkers use. Same-tag digest change only: the opm image's
//     tags are per-release version tags, and a newer release of the
//     OLM release's go.mod chain is the OLM entry's signal, not this
//     one's;
//   - the example's crane pin: the go-containerregistry listing walk
//     verbatim (checkCraneAgainst), over the example's own copy.
//
// The example's remaining pins — the OperatorHub bundle digest, and
// the operator and server image digests the rewrite table records —
// are digest-only references with no tag to compare (the floating
// forms the table carries are re-resolved against their digests by
// the regeneration tool), derived from sources the regeneration
// reads; they are recorded exclusions, not checkers.
const (
	// The repository's releases are tagged with the CSV version the
	// example pins.
	infinispanReleasesAPI = "https://api.github.com/repos/infinispan/infinispan-operator/releases"
)

var infinispanHosts = []string{"api.github.com"}

// Error return means broken repo-side pins; every upstream problem is
// an unknown result.
func checkInfinispan(ctx context.Context, c *boundedClient) (result, error) {
	return checkInfinispanAgainst(ctx, c, infinispanpins.OperatorVersion)
}

// checkInfinispan with the version as a parameter, so the tests pin
// the structural refusals against broken values.
func checkInfinispanAgainst(ctx context.Context, c *boundedClient, version string) (result, error) {
	pinned, ok := parseReleaseVersion(version)
	if !ok {
		return result{}, fmt.Errorf("the pinned Infinispan version %q is not a plain X.Y.Z version: Infinispan tags its releases that way, and the newest-release comparison is semantic", version)
	}

	newest, newestVersion, err := newestStablePlainRelease(ctx, c, infinispanReleasesAPI)
	if err != nil {
		return unknownResult("the newest-Infinispan-release determination failed: %v", err), nil
	}
	if newerRelease(newestVersion, pinned) {
		return result{
			state: stateDrifted,
			details: []driftDetail{{
				kind: driftNewerRelease,
				text: fmt.Sprintf("Infinispan %s is the newest stable release; the pin is %s", newest, version),
			}},
		}, nil
	}
	return result{
		state:  stateCurrent,
		reason: fmt.Sprintf("no Infinispan release newer than %s exists (the listing's newest stable release is %s)", version, newest),
	}, nil
}

func checkInfinispanOPM(ctx context.Context, c *boundedClient) (result, error) {
	return checkInfinispanOPMAgainst(ctx, c, infinispanpins.CatalogServerImage)
}

// checkInfinispanOPM with the pinned reference as a parameter, so the
// tests pin the structural refusals against broken values.
func checkInfinispanOPMAgainst(ctx context.Context, c *boundedClient, pin string) (result, error) {
	name, tag, digest, err := splitPinnedImage(pin)
	if err != nil {
		return result{}, err
	}
	manifestURL, err := registryManifestURL(name, tag)
	if err != nil {
		return result{}, err
	}
	// registryManifestURL already refused any host but quay.io, so
	// cutting here yields the repository path the token scope names.
	repository := strings.TrimPrefix(name, "quay.io/")

	manifest, err := fetchQuayManifest(ctx, c, manifestURL, repository)
	if err != nil {
		return unknownResult("reading the pinned %s tag on the registry: %v", name+":"+tag, err), nil
	}
	if err := validateRegistryManifest(manifest); err != nil {
		return unknownResult("the pinned %s tag's registry record: %v", name+":"+tag, err), nil
	}
	if got := sha256HexOf(manifest); got != digest {
		return result{
			state: stateDrifted,
			details: []driftDetail{{
				kind: driftSameTagDigest,
				text: fmt.Sprintf("the pinned tag %s:%s now resolves to sha256:%s, not the pinned sha256:%s — the tag was re-published", name, tag, got, digest),
			}},
		}, nil
	}
	return result{
		state:  stateCurrent,
		reason: fmt.Sprintf("the pinned tag %s:%s's manifest on the registry still hashes to the pinned digest", name, tag),
	}, nil
}
