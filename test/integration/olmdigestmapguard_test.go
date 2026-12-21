//go:build integration

package integration

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/semver"

	"github.com/stackrox/kind-ocp/internal/digestcheck"
	"github.com/stackrox/kind-ocp/internal/ghtoken"
	"github.com/stackrox/kind-ocp/internal/kube"
	"github.com/stackrox/kind-ocp/internal/layers/olm"
)

// The released-tag scan's own two endpoints (tools/check-pins/
// releasetags.go): the listing names the PUBLISHED releases, and
// codeload serves the selected tag's source. The page size and bound
// mirror the scan's walk.
const (
	kindOCPReleasesURL = "https://api.github.com/repos/stackrox/kind-ocp/releases?per_page=100&page=%d"
	kindOCPTarballURL  = "https://codeload.github.com/stackrox/kind-ocp/tar.gz/refs/tags/"
	olmGoSourcePath    = "/internal/layers/olm/olm.go"
	listingPagesBound  = 5
)

// plainReleaseTag admits the vX.Y.Z spellings the released-tag scan
// admits; semver.IsValid then rejects the zero-padded spellings the
// regex alone would admit (v00.4.4).
var plainReleaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// listingTransport carries the environment's GitHub API token
// (internal/ghtoken) on the listing request. The header is injected
// below net/http's redirect handling and kube.FetchManifest refuses
// any hop off api.github.com, so the token has no path to another
// host; the tarball fetch below rides a bare transport, so the token
// never reaches codeload.github.com.
type listingTransport struct {
	base          http.RoundTripper
	authorization string
}

func (t listingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", t.authorization)
	return t.base.RoundTrip(r)
}

type listedRelease struct {
	TagName    string `json:"tag_name"`
	Draft      *bool  `json:"draft"`
	Prerelease *bool  `json:"prerelease"`
}

// latestPublishedTag selects the highest plain vX.Y.Z tag_name among
// the published releases — the released-tag scan's own selection rule
// (tools/check-pins/releasetags.go): drafts and prereleases are
// excluded, the walk assumes nothing about the listing's order, and a
// listing still full at the page bound cannot prove the latest.
func latestPublishedTag(ctx context.Context) (string, error) {
	transport := http.DefaultTransport
	if auth := ghtoken.Authorization(); auth != "" {
		transport = listingTransport{base: ghtoken.Transport(http.DefaultTransport), authorization: auth}
	}
	latest := ""
	for page := 1; page <= listingPagesBound; page++ {
		body, err := kube.FetchManifest(ctx, transport, 2*time.Minute, fmt.Sprintf(kindOCPReleasesURL, page))
		if err != nil {
			return "", err
		}
		// The JSON literal null decodes into a nil slice without an
		// error; reading that as an empty listing would end the walk
		// on a broken answer.
		var listed []listedRelease
		if err := json.Unmarshal(body, &listed); err != nil || listed == nil {
			return "", fmt.Errorf("release listing page %d is not a JSON array", page)
		}
		for _, release := range listed {
			// An entry omitting a flag is not the reviewed shape
			// either: reading the omission as false would fabricate a
			// published release.
			if release.TagName == "" || release.Draft == nil || release.Prerelease == nil {
				return "", fmt.Errorf("release listing page %d carries an entry without tag_name, draft, or prerelease", page)
			}
			if *release.Draft || *release.Prerelease || !plainReleaseTag.MatchString(release.TagName) || !semver.IsValid(release.TagName) {
				continue
			}
			if latest == "" || semver.Compare(release.TagName, latest) > 0 {
				latest = release.TagName
			}
		}
		if len(listed) < 100 {
			return latest, nil
		}
	}
	return "", fmt.Errorf("the release listing is longer than %d pages of 100 releases: a truncated listing cannot prove the latest", listingPagesBound)
}

// FetchManifest caps the compressed tarball; gzip expansion needs its
// own bound (the scan's releasetags.go holds the same rule).
const tagTarballDecompressLimit = 256 << 20

// The frozen pair's shapes as the tag's own olm.go compiles them: the
// reviewed olm.yaml digest as a bare hex map value, the operator image
// as a digest-pinned literal.
var (
	tagOLMManifestDigest = regexp.MustCompile(`(?m)^\s*olmManifest:\s+"([0-9a-f]{64})"`)
	tagOperatorImage     = regexp.MustCompile(`(?m)^\s*DefaultOperatorImage\s+=\s+"([^"]+)"`)
)

// tagFrozenOLMPair reads the tag's source tarball and returns the
// olm.yaml digest and DefaultOperatorImage the tag's own olm.go
// freezes.
func tagFrozenOLMPair(ctx context.Context, tag string) (digest, image string, err error) {
	body, err := kube.FetchManifest(ctx, http.DefaultTransport, 2*time.Minute, kindOCPTarballURL+tag)
	if err != nil {
		return "", "", err
	}
	gz, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return "", "", fmt.Errorf("the tag tarball is not gzip data: %w", err)
	}
	decompressed, err := io.ReadAll(io.LimitReader(gz, tagTarballDecompressLimit+1))
	if err != nil {
		return "", "", fmt.Errorf("the tag tarball did not decompress: %w", err)
	}
	if len(decompressed) > tagTarballDecompressLimit {
		return "", "", fmt.Errorf("the tag tarball expands past %d MiB", tagTarballDecompressLimit>>20)
	}
	tr := tar.NewReader(bytes.NewReader(decompressed))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", "", fmt.Errorf("walking the tag tarball: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasSuffix(hdr.Name, olmGoSourcePath) {
			continue
		}
		src, err := io.ReadAll(tr)
		if err != nil {
			return "", "", fmt.Errorf("reading %s from the tag tarball: %w", hdr.Name, err)
		}
		// Exactly one of each literal: a reshaped file fails the guard
		// loudly instead of guarding the wrong thing.
		digest, err = singleSubmatch(tagOLMManifestDigest, src, "olmManifest", tag)
		if err != nil {
			return "", "", err
		}
		image, err = singleSubmatch(tagOperatorImage, src, "DefaultOperatorImage", tag)
		if err != nil {
			return "", "", err
		}
		return digest, image, nil
	}
	return "", "", fmt.Errorf("the tag tarball carries no %s", strings.TrimPrefix(olmGoSourcePath, "/"))
}

func singleSubmatch(re *regexp.Regexp, src []byte, what, tag string) (string, error) {
	matches := re.FindAllStringSubmatch(string(src), -1)
	if len(matches) != 1 {
		return "", fmt.Errorf("released tag %s's olm.go carries %d %s literals, want exactly one", tag, len(matches), what)
	}
	return matches[0][1], nil
}

// TestOLMDigestMapCoversLatestReleasedTag holds the digest→image
// table's carry rule from the release side: the latest published tag
// freezes its OLM release's reviewed olm.yaml digest, and the compiled
// table must map that digest to the operator image the tag's own
// source deploys — a DefaultVersion bump that drops the superseded
// pair fails here, in the bump PR, instead of silently ending the
// tag's nightly coverage until the next release ships. Discovery and
// the tarball read fail hard (the TestAirGap convention): a guard that
// skips on network trouble is the blind window it exists to close.
// The mapped reference is parsed, never resolved — the nightly scan
// already resolves what the table maps. No Docker: the cluster is not
// under proof, the repository is.
func TestOLMDigestMapCoversLatestReleasedTag(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	tag, err := latestPublishedTag(ctx)
	if err != nil {
		t.Fatalf("discovering the latest published release: %v", err)
	}
	if tag == "" {
		t.Fatal("no published release carries a plain vX.Y.Z tag, so the guard cannot select a tag to cover")
	}
	digest, image, err := tagFrozenOLMPair(ctx, tag)
	if err != nil {
		t.Fatalf("reading released tag %s's frozen OLM pair: %v", tag, err)
	}
	mapped, covered := olm.ManifestImagePins()[digest]
	if !covered {
		t.Fatalf("the compiled table maps no operator image for released tag %s's frozen olm.yaml digest %s: a DefaultVersion bump must keep the superseded digest→image pair in internal/layers/olm/manifestimagepins.go until the next release ships", tag, digest)
	}
	if mapped != image {
		t.Fatalf("the compiled table maps released tag %s's frozen olm.yaml digest %s to %q, want the tag's own DefaultOperatorImage %q", tag, digest, mapped, image)
	}
	if _, err := digestcheck.CanonicalRef(mapped); err != nil {
		t.Fatalf("the table's mapping for released tag %s is not a digest-pinned reference: %v", tag, err)
	}
}
