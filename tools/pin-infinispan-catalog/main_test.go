package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
	"github.com/stackrox/kind-ocp/internal/crane"
	"github.com/stackrox/kind-ocp/internal/crane/cranetest"
)

// The tool's tests are hermetic: the crane runner is an inline
// closure, and no network or Docker is touched. They pin the tool's
// own policy — the single-platform bundle read and the rewrite's
// same-pin closure — beside the offline coherence between the
// committed CSV and the pins package. The CSV validation itself is
// pinned in examples/infinispan/catalog, the crane read path in
// internal/crane.

// bundleFixture builds one manifest set and the crane runner that
// serves it: `manifest` answers the concrete image manifest whose
// bytes hash to ref, `pull` writes the export tarball carrying the
// manifests, and `export` passes the pulled archive through.
func bundleFixture(t *testing.T, files map[string][]byte) (ref string, runner crane.Runner) {
	t.Helper()
	manifest := cranetest.SingleManifestBody()
	ref = cranetest.DigestRefFor(manifest)
	content := map[string]string{}
	for name, body := range files {
		content["manifests/"+name] = string(body)
	}
	tarball := cranetest.ExportTarball(t, content)
	return ref, func(_ context.Context, stdin io.Reader, args ...string) ([]byte, error) {
		switch {
		case len(args) == 2 && args[0] == "manifest":
			return manifest, nil
		case len(args) == 3 && args[0] == "pull":
			return nil, os.WriteFile(args[2], tarball, 0o600)
		case len(args) == 3 && args[0] == "export" && args[1] == "-" && args[2] == "-":
			return io.ReadAll(stdin)
		}
		return nil, fmt.Errorf("unexpected crane call: %q", args)
	}
}

func TestExportBundleManifestsPullsThePinnedDigest(t *testing.T) {
	files := map[string][]byte{
		"a.clusterserviceversion.yaml": []byte("apiVersion: v1\nkind: ClusterServiceVersion\n"),
		"b.crd.yaml":                   []byte("apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\n"),
	}
	ref, runner := bundleFixture(t, files)
	got, err := exportBundleManifests(context.Background(), runner, ref)
	if err != nil {
		t.Fatalf("exportBundleManifests: %v", err)
	}
	if len(got) != len(files) {
		t.Fatalf("extracted %d files, want %d", len(got), len(files))
	}
	for name, body := range files {
		if !bytes.Equal(got[name], body) {
			t.Errorf("file %s did not survive the extraction byte-for-byte", name)
		}
	}
}

func TestExportBundleManifestsRefusesUnverifiedBytes(t *testing.T) {
	manifest := cranetest.SingleManifestBody()
	ref := cranetest.DigestRefFor(manifest)
	tampered := append([]byte{}, manifest...)
	tampered[len(tampered)-1] = ' '
	var pulls int
	runner := func(_ context.Context, _ io.Reader, args ...string) ([]byte, error) {
		switch args[0] {
		case "manifest":
			return tampered, nil
		case "pull":
			pulls++
		}
		return nil, fmt.Errorf("unexpected crane call: %q", args)
	}
	if _, err := exportBundleManifests(context.Background(), runner, ref); err == nil {
		t.Error("exportBundleManifests accepted bytes the pin does not vouch for")
	}
	if pulls != 0 {
		t.Errorf("pulls = %d, want none before the verification", pulls)
	}
}

// The OperatorHub bundle feed's shape is a concrete image manifest;
// a nested index or schema-1 shape is refused.
func TestExportBundleManifestsRefusesNonImageManifests(t *testing.T) {
	for _, mediaType := range []string{
		"application/vnd.oci.image.index.v1+json",
		"application/vnd.docker.distribution.manifest.v1+prettyjws",
	} {
		body := []byte(`{"mediaType":"` + mediaType + `","manifests":[]}`)
		ref := cranetest.DigestRefFor(body)
		runner := func(_ context.Context, _ io.Reader, args ...string) ([]byte, error) {
			if len(args) == 2 && args[0] == "manifest" {
				return body, nil
			}
			return nil, fmt.Errorf("unexpected crane call: %q", args)
		}
		if _, err := exportBundleManifests(context.Background(), runner, ref); err == nil {
			t.Errorf("exportBundleManifests accepted media type %q", mediaType)
		}
	}
}

// TestRewriteManifestsClosesThePinsWhereverTheyAppear pins the
// rewrite: every floating reference the table records is replaced
// wherever it appears — the operator image in both its annotation and
// its slot, the server image in the operand map — and a pin the
// content cannot reach is a refusal, not a silent no-op.
func TestRewriteManifestsClosesThePinsWhereverTheyAppear(t *testing.T) {
	manifests := map[string][]byte{
		"csv.yaml": []byte(
			"containerImage: " + infinispanpins.OperatorImagePin.Floating + "\n" +
				"image: " + infinispanpins.OperatorImagePin.Floating + "\n" +
				`"image": "` + infinispanpins.ServerImagePin.Floating + `"` + "\n"),
	}
	rewritten, err := rewriteManifests(manifests, infinispanpins.ImagePins)
	if err != nil {
		t.Fatalf("rewriteManifests: %v", err)
	}
	got := string(rewritten["csv.yaml"])
	for _, want := range []string{
		infinispanpins.OperatorImagePin.DigestRef(),
		infinispanpins.ServerImagePin.DigestRef(),
	} {
		if strings.Count(got, want) == 0 {
			t.Errorf("the rewrite does not carry %s", want)
		}
	}
	if strings.Contains(got, infinispanpins.OperatorImagePin.Floating) {
		t.Errorf("the rewrite left the operator's floating reference behind: %s", got)
	}

	// A pin the content cannot reach is a refusal.
	unreachable := map[string][]byte{
		"csv.yaml": []byte("image: " + infinispanpins.OperatorImagePin.Floating + "\n"),
	}
	if _, err := rewriteManifests(unreachable, infinispanpins.ImagePins); err == nil {
		t.Error("rewriteManifests accepted a pin the content cannot reach")
	}
}

// TestThePinsPackageAndTheCommittedManifestsAgree is the tool-side
// coherence test, resolved from the package directory: the committed
// CSV the Makefile target regenerated carries the pins package's
// version and its two named slots — the offline half of what
// `make pin-infinispan-catalog` re-proves against the registries.
func TestThePinsPackageAndTheCommittedManifestsAgree(t *testing.T) {
	committed, err := os.ReadFile(filepath.Join("..", "..", outputDir,
		"infinispan-operator.clusterserviceversion.yaml"))
	if err != nil {
		t.Fatalf("reading the committed CSV: %v (was make pin-infinispan-catalog run?)", err)
	}
	var doc struct {
		Kind string `yaml:"kind"`
	}
	if err := yaml.Unmarshal(committed, &doc); err != nil || doc.Kind != "ClusterServiceVersion" {
		t.Fatalf("the committed CSV does not parse: %v", err)
	}
	if !bytes.Contains(committed, []byte("version: "+infinispanpins.OperatorVersion)) {
		t.Errorf("the committed CSV does not carry version %s", infinispanpins.OperatorVersion)
	}
	if !bytes.Contains(committed, []byte("image: "+infinispanpins.OperatorImagePin.DigestRef())) {
		t.Errorf("the committed CSV's operator slot does not carry %s", infinispanpins.OperatorImagePin.DigestRef())
	}
	if !bytes.Contains(committed, []byte(`"image": "`+infinispanpins.ServerImagePin.DigestRef()+`"`)) {
		t.Errorf("the committed CSV's operand map does not carry the pinned server %s", infinispanpins.ServerImagePin.DigestRef())
	}
	// The operand map's inert entries keep the bundle's floating
	// spelling: the recipe pins spec.version, so no other entry is
	// ever pulled, and rewriting them would pin digests this example
	// neither runs nor re-verifies.
	if !bytes.Contains(committed, []byte(`"image": "quay.io/infinispan/server:`)) {
		t.Error("the committed CSV carries no floating inert operand-map entry — the shape the validator reads has changed")
	}
}
