//go:build integration

package integration

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stackrox/kind-ocp/internal/digestcheck"
	"github.com/stackrox/kind-ocp/internal/ghtoken"
	"github.com/stackrox/kind-ocp/internal/kube"
	"github.com/stackrox/kind-ocp/internal/layers/olm"
	"github.com/stackrox/kind-ocp/internal/releaselisting"
)

// The released-tag scan's own tarball endpoint (tools/check-pins/
// releasetags.go); the listing walk discovery shares with the scan
// lives in internal/releaselisting.
const (
	kindOCPTarballURL = "https://codeload.github.com/stackrox/kind-ocp/tar.gz/refs/tags/"
	olmGoSourcePath   = "internal/layers/olm/olm.go"
)

// latestPublishedTag reads the listing through the digestcheck
// fetcher: the environment token rides api.github.com alone, and a
// failure reaches the test log as a fixed reason or a numeric
// status, never upstream response text — an authenticated endpoint
// can echo the credential it was sent. codeload stays anonymous: the
// tarball fetch below rides a bare transport.
func latestPublishedTag(ctx context.Context) (string, error) {
	transport := http.DefaultTransport
	auth := ghtoken.Authorization()
	if auth != "" {
		transport = ghtoken.Transport(http.DefaultTransport)
	}
	listing := digestcheck.NewFetcher(transport)
	return releaselisting.LatestPublishedTag(ctx, func(ctx context.Context, rawURL string) ([]byte, error) {
		return listing.Get(ctx, rawURL, "", auth)
	})
}

// kube.FetchManifest caps the compressed tarball; gzip expansion needs
// its own bound (the scan's releasetags.go holds the same rule).
const tagTarballDecompressLimit = 256 << 20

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
		// The exact repository-relative path (the "<repo>-<version>/"
		// root stripped) keeps a nested fixture directory from
		// answering for the real file.
		file := hdr.Name
		if i := strings.IndexByte(file, '/'); i >= 0 {
			file = file[i+1:]
		}
		if hdr.Typeflag != tar.TypeReg || file != olmGoSourcePath {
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
	return "", "", fmt.Errorf("the tag tarball carries no %s", olmGoSourcePath)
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
