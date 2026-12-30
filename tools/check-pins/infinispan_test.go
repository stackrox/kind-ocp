package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

func infinispanReleaseFiles(pages ...[]githubRelease) map[string]fakeResponse {
	files := map[string]fakeResponse{}
	for i, page := range pages {
		files[releasesListingURL(infinispanReleasesAPI, i+1)] = fakeResponse{status: 200, body: releaseListingJSON(page...)}
	}
	return files
}

// infinispanCurrentListing builds the Infinispan listing's first page
// from the enforcing pin: the pinned version, a pre-release and a
// draft above it the determination must skip, a v-prefixed tag above
// it (Infinispan tags carry no prefix, so it is not a release tag of
// the shape the walk reads), and an older stable release — every value
// derived from the pin, so the fixture survives a pin bump.
func infinispanCurrentListing() []githubRelease {
	pin := infinispanpins.OperatorVersion
	v, ok := parseReleaseVersion(pin)
	if !ok {
		panic("test bug: infinispanCurrentListing needs a plain X.Y.Z pin, got " + pin)
	}
	return []githubRelease{
		prereleaseTag(fmt.Sprintf("%d.%d.%d-rc.1", v[0], v[1], v[2]+1)),
		draftRelease(fmt.Sprintf("%d.%d.%d", v[0], v[1]+1, 0)),
		stableRelease(fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]+1)), // v prefix: not the plain tag shape
		stableRelease(pin),
		stableRelease(fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]-1)),
	}
}

func checkInfinispanResult(t *testing.T, tr *fakeTransport, version string) result {
	t.Helper()
	c := infinispanTestClient(tr)
	res, err := checkInfinispanAgainst(context.Background(), c, version)
	if err != nil {
		t.Fatalf("checkInfinispanAgainst: %v", err)
	}
	return res
}

// The all-clear: no Infinispan release newer than the pin — the decoys
// above it are excluded by their own disciplines.
func TestCheckInfinispanCurrent(t *testing.T) {
	tr := &fakeTransport{files: infinispanReleaseFiles(infinispanCurrentListing())}
	res := checkInfinispanResult(t, tr, infinispanpins.OperatorVersion)
	if res.state != stateCurrent {
		t.Fatalf("state = %v, want current; reason %q, details %+v", res.state, res.reason, res.details)
	}
	for _, want := range []string{
		"no Infinispan release newer than " + infinispanpins.OperatorVersion + " exists",
		"the listing's newest stable release is " + infinispanpins.OperatorVersion,
	} {
		if !strings.Contains(res.reason, want) {
			t.Errorf("the current reason does not name %q: %s", want, res.reason)
		}
	}
	if got := tr.requestCount(); got != 1 {
		t.Errorf("the check made %d requests, want 1 (the listing's single partial page)", got)
	}
	if !tr.requested(releasesListingURL(infinispanReleasesAPI, 1)) {
		t.Error("the check never consulted the listing's first page")
	}
}

// TestCheckInfinispanNewerReleaseDrift pins the newer-release signal:
// a stable Infinispan release above the pin is a newer-release drift
// naming the newest stable release, even when a pre-release, a draft,
// or a v-prefixed tag sits above it — those are skipped, not drift.
func TestCheckInfinispanNewerReleaseDrift(t *testing.T) {
	v, ok := parseReleaseVersion(infinispanpins.OperatorVersion)
	if !ok {
		t.Fatal("test bug: the Infinispan pin is not a plain X.Y.Z version")
	}
	newer := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]+1)
	listing := append([]githubRelease{
		prereleaseTag(fmt.Sprintf("%d.%d.%d-rc.1", v[0], v[1], v[2]+2)), // above the newer release; skipped
		draftRelease(fmt.Sprintf("%d.%d.%d", v[0], v[1]+1, 0)),          // above the newer release; skipped
		stableRelease(fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]+2)),     // v prefix; skipped
		stableRelease(newer),
	}, infinispanCurrentListing()...)
	res := checkInfinispanResult(t, &fakeTransport{files: infinispanReleaseFiles(listing)}, infinispanpins.OperatorVersion)
	if res.state != stateDrifted || len(res.details) != 1 || res.details[0].kind != driftNewerRelease {
		t.Fatalf("state %v, details %+v, want drifted with one newer-release detail", res.state, res.details)
	}
	for _, want := range []string{
		"Infinispan " + newer + " is the newest stable release",
		"the pin is " + infinispanpins.OperatorVersion,
	} {
		if !strings.Contains(res.details[0].text, want) {
			t.Errorf("the drift detail does not name %q: %s", want, res.details[0].text)
		}
	}
}

func TestCheckInfinispanUnknownOnUnexpectedShapes(t *testing.T) {
	fullPage := make([]githubRelease, releasesPerPage)
	for i := range fullPage {
		fullPage[i] = stableRelease(infinispanpins.OperatorVersion)
	}
	cases := []struct {
		name   string
		files  map[string]fakeResponse
		reason string
	}{
		{
			name: "listing fetch failing",
			files: map[string]fakeResponse{
				releasesListingURL(infinispanReleasesAPI, 1): {status: 503, body: "down"},
			},
			reason: "the newest-Infinispan-release determination failed",
		},
		{
			name: "listing page not a JSON array",
			files: map[string]fakeResponse{
				releasesListingURL(infinispanReleasesAPI, 1): {status: 200, body: "<html>maintenance</html>"},
			},
			reason: "the release listing page is not a JSON array",
		},
		{
			name: "listing longer than the page bound",
			files: infinispanReleaseFiles(
				fullPage, fullPage, fullPage, fullPage, fullPage,
			),
			reason: "longer than 5 pages",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := checkInfinispanResult(t, &fakeTransport{files: tc.files}, infinispanpins.OperatorVersion)
			if res.state != stateUnknown {
				t.Fatalf("state = %v, want unknown; details %+v", res.state, res.details)
			}
			if !strings.Contains(res.reason, tc.reason) {
				t.Errorf("the unknown reason %q does not name %q", res.reason, tc.reason)
			}
		})
	}
}

func TestCheckInfinispanRefusesBrokenPins(t *testing.T) {
	for _, version := range []string{
		infinispanpins.OperatorVersion + "-rc.1",
		"v" + infinispanpins.OperatorVersion,
		"latest",
	} {
		t.Run(version, func(t *testing.T) {
			tr := &fakeTransport{files: infinispanReleaseFiles(infinispanCurrentListing())}
			_, err := checkInfinispanAgainst(context.Background(), infinispanTestClient(tr), version)
			if err == nil {
				t.Fatalf("checkInfinispanAgainst accepted %q, want the fail-closed refusal", version)
			}
			if got := tr.requestCount(); got != 0 {
				t.Errorf("the refusal still made %d requests, want 0", got)
			}
		})
	}
}

func infinispanOPMManifestURL(t *testing.T, pin string) string {
	t.Helper()
	name, tag, _, err := splitPinnedImage(pin)
	if err != nil {
		t.Fatalf("the fixture pin %q does not parse: %v", pin, err)
	}
	url, err := registryManifestURL(name, tag)
	if err != nil {
		t.Fatalf("building the fixture pin %q manifest URL: %v", pin, err)
	}
	return url
}

func checkInfinispanOPMResult(t *testing.T, tr *fakeTransport, pin string) result {
	t.Helper()
	res, err := checkInfinispanOPMAgainst(context.Background(), infinispanOPMTestClient(tr), pin)
	if err != nil {
		t.Fatalf("checkInfinispanOPMAgainst: %v", err)
	}
	return res
}

func TestCheckInfinispanOPMCurrent(t *testing.T) {
	body := manifestWithLayers("infinispan opm current fixture body")
	pin := "quay.io/operator-framework/opm:v9.9.9@sha256:" + sha256Hex(body)
	tr := &fakeTransport{files: map[string]fakeResponse{
		infinispanOPMManifestURL(t, pin): {status: 200, body: body},
	}}
	res := checkInfinispanOPMResult(t, tr, pin)
	if res.state != stateCurrent {
		t.Fatalf("state = %v, want current; reason %q, details %+v", res.state, res.reason, res.details)
	}
	if !strings.Contains(res.reason, "still hashes to the pinned digest") {
		t.Errorf("the current reason does not name what was verified: %s", res.reason)
	}
	for _, auth := range tr.sentAuthorizations() {
		if auth != "" {
			t.Errorf("a directly-served manifest read carried an Authorization header: %q", auth)
		}
	}
}

// TestCheckInfinispanOPMDigestDrift pins the same-tag rule's drift:
// the pinned tag's manifest on the registry no longer hashes to the
// pinned digest — the tag was re-published. The real pin's digest
// binds registry bytes the unit suite does not embed, so the canned
// body classifies drifted, which is exactly the signal.
func TestCheckInfinispanOPMDigestDrift(t *testing.T) {
	tr := &fakeTransport{files: map[string]fakeResponse{
		infinispanOPMManifestURL(t, infinispanpins.CatalogServerImage): {status: 200, body: manifestWithLayers("canned infinispan opm fixture body")},
	}}
	res := checkInfinispanOPMResult(t, tr, infinispanpins.CatalogServerImage)
	if res.state != stateDrifted || len(res.details) != 1 || res.details[0].kind != driftSameTagDigest {
		t.Fatalf("state %v, details %+v, want drifted with one same-tag digest detail", res.state, res.details)
	}
	for _, want := range []string{
		"now resolves to sha256:",
		"not the pinned sha256:",
		"the tag was re-published",
	} {
		if !strings.Contains(res.details[0].text, want) {
			t.Errorf("the drift detail does not name %q: %s", res.details[0].text, want)
		}
	}
}

func TestCheckInfinispanOPMUnknownOnUnexpectedShapes(t *testing.T) {
	pin := infinispanpins.CatalogServerImage
	manifestURL := infinispanOPMManifestURL(t, pin)
	name, _, _, err := splitPinnedImage(pin)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		files  map[string]fakeResponse
		reason string
	}{
		{
			name: "manifest fetch failing",
			files: map[string]fakeResponse{
				manifestURL: {status: 503, body: "down"},
			},
			reason: "reading the pinned",
		},
		{
			name: "body not a registry manifest",
			files: map[string]fakeResponse{
				manifestURL: {status: 200, body: "<html>maintenance</html>"},
			},
			reason: "registry record",
		},
		{
			name: "anonymous token handshake failing",
			files: map[string]fakeResponse{
				manifestURL: {status: 401, body: "unauthorized"},
				quayTokenURL(strings.TrimPrefix(name, "quay.io/")): {status: 503, body: "down"},
			},
			reason: "obtaining the registry's anonymous read token",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := checkInfinispanOPMResult(t, &fakeTransport{files: tc.files}, pin)
			if res.state != stateUnknown {
				t.Fatalf("state = %v, want unknown; details %+v", res.state, res.details)
			}
			if !strings.Contains(res.reason, tc.reason) {
				t.Errorf("the unknown reason %q does not name %q", res.reason, tc.reason)
			}
		})
	}
}

func TestCheckInfinispanOPMRefusesBrokenPins(t *testing.T) {
	for _, pin := range []string{
		"quay.io/operator-framework/opm@sha256:" + strings.Repeat("a", 64), // no tag
		"quay.io/operator-framework/opm:v1.73.0",                           // no digest
		"ghcr.io/operator-framework/opm:v1.73.0@sha256:" + strings.Repeat("b", 64),
	} {
		t.Run(pin, func(t *testing.T) {
			tr := &fakeTransport{files: map[string]fakeResponse{
				infinispanOPMManifestURL(t, infinispanpins.CatalogServerImage): {status: 200, body: manifestWithLayers("unused")},
			}}
			_, err := checkInfinispanOPMAgainst(context.Background(), infinispanOPMTestClient(tr), pin)
			if err == nil {
				t.Fatalf("checkInfinispanOPMAgainst accepted %q, want the fail-closed refusal", pin)
			}
			if got := tr.requestCount(); got != 0 {
				t.Errorf("the refusal still made %d requests, want 0", got)
			}
		})
	}
}
