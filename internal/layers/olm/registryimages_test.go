package olm

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stackrox/kind-ocp/layers"
)

// PinnedImages feeds create's digest preflight: the operator image the
// release's Deployments actually pull. The configmap-registry image is
// never a probe target: no built-in target creates a ConfigMap-based
// CatalogSource, so a create never pulls it.
func TestPinnedImagesCarryTheDeployedOperatorImage(t *testing.T) {
	images, err := Layer{}.PinnedImages(context.Background(), envWithSettings(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(images, []layers.PinnedImage{{Ref: DefaultOperatorImage}}) {
		t.Errorf("PinnedImages = %v, want the compiled operator pin %q", images, DefaultOperatorImage)
	}

	const mirror = "quay.io/example/mirror-configmap-registry@sha256:0000000000000000000000000000000000000000000000000000000000000000"
	images, err = Layer{}.PinnedImages(context.Background(), envWithSettings(t, "olm:\n  configmapRegistryImage: "+mirror+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(images, []layers.PinnedImage{{Ref: DefaultOperatorImage}}) {
		t.Errorf("PinnedImages = %v, want the operator pin alone (the configmap-registry override is never pulled)", images)
	}
}

// An overridden release's probe set is its own verified bytes: the
// release's olm.yaml is fetched, verified against the settings'
// reviewed digest, and its Deployment images read out. The fixture
// mirrors the release layout: three Deployments sharing one image
// (deduplicated), an initContainer image, a floating tag (skipped — not
// a pin), the catalog-operator's --configmapServerImage arg (never an
// image field), and the CatalogSource Apply drops.
func TestPinnedImagesCarryAnOverriddenReleaseDeploymentImages(t *testing.T) {
	sharedImage := "quay.io/operator-framework/olm:v0.47.0@sha256:" + strings.Repeat("a", 64)
	initImage := "quay.io/operator-framework/olm-init@sha256:" + strings.Repeat("b", 64)
	olmBody := strings.Join([]string{
		"apiVersion: v1",
		"kind: Namespace",
		"metadata:",
		"  name: olm",
		"---",
		"apiVersion: apps/v1",
		"kind: Deployment",
		"metadata:",
		"  name: olm-operator",
		"  namespace: olm",
		"spec:",
		"  template:",
		"    spec:",
		"      containers:",
		"        - name: olm-operator",
		"          image: " + sharedImage,
		"      initContainers:",
		"        - name: kopf",
		"          image: " + initImage,
		"---",
		"apiVersion: apps/v1",
		"kind: Deployment",
		"metadata:",
		"  name: catalog-operator",
		"  namespace: olm",
		"spec:",
		"  template:",
		"    spec:",
		"      containers:",
		"        - name: catalog-operator",
		"          image: " + sharedImage,
		"          args:",
		"            - --configmapServerImage=quay.io/operator-framework/configmap-operator-registry:v1.73.0",
		"        - name: floating",
		"          image: operatorhubio/catalog:latest",
		"---",
		"apiVersion: apps/v1",
		"kind: Deployment",
		"metadata:",
		"  name: packageserver",
		"  namespace: olm",
		"spec:",
		"  template:",
		"    spec:",
		"      containers:",
		"        - name: packageserver",
		"          image: " + sharedImage,
		"---",
		"apiVersion: operators.coreos.com/v1alpha1",
		"kind: CatalogSource",
		"metadata:",
		"  name: operatorhubio-catalog",
		"spec:",
		"  image: operatorhubio/catalog:latest",
		"",
	}, "\n")
	tr := &fileTransport{bodies: map[string]string{olmManifest: olmBody}}
	s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(olmBody)))
	refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{sharedImage, initImage}
	if !slices.Equal(refs, want) {
		t.Errorf("the override's probe set = %v, want the manifest's Deployment images %v (deduplicated; the floating tag, the configmap-registry arg, and the CatalogSource excluded)", refs, want)
	}
	// Only olm.yaml is fetched: the images live there, and a crds.yaml
	// fetch would double the preflight's release reads for nothing.
	if !slices.Equal(tr.requests, []string{
		"https://github.com/operator-framework/operator-lifecycle-manager/releases/download/v0.47.0/olm.yaml",
	}) {
		t.Errorf("requests = %v, want the release's olm.yaml alone", tr.requests)
	}
}

// A preflight that cannot read the selected release holds no verdict:
// the fetch failure is advisory, while a digest mismatch of fetched
// bytes is a deterministic settings mistake and refuses.
func TestOverrideReleaseImagesFetchFailureIsAdvisoryAndMismatchRefuses(t *testing.T) {
	// A permanent 404 from the release host: one attempt, then skip.
	tr := &flakyTransport{answers: map[string][]cannedAnswer{}}
	s := overrideSettings(strings.Repeat("c", 64), strings.Repeat("d", 64))
	refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
	if err != nil {
		t.Fatalf("an unreadable release refused the create: %v", err)
	}
	if len(refs) != 0 {
		t.Errorf("the unreadable release contributed probe targets %v, want none", refs)
	}

	// Fetched bytes that fail the reviewed digest: the settings are
	// wrong, and the preflight refuses before anything is provisioned.
	body := "apiVersion: v1\nkind: Namespace\nmetadata:\n  name: olm\n"
	ok := &fileTransport{bodies: map[string]string{olmManifest: body}}
	_, err = overrideReleaseImages(context.Background(), nil, ok, overrideSettings(strings.Repeat("c", 64), sha256Hex([]byte("different bytes"))))
	if err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("overrideReleaseImages(unreviewed bytes) = %v, want a digest mismatch refusal", err)
	}
}

// The preflight's release fetch honors the caller's context: a
// cancelled create aborts the in-flight request instead of waiting out
// the preflight window, and the abort is advisory like any other fetch
// failure. A regression here puts an uncancellable fetch back on the
// preflight's path.
func TestOverrideReleaseImagesHonorsCancellation(t *testing.T) {
	tr := &hangingTransport{started: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		s := overrideSettings(strings.Repeat("c", 64), strings.Repeat("d", 64))
		refs, err := overrideReleaseImages(ctx, nil, tr, s)
		if err != nil {
			done <- err
			return
		}
		if len(refs) != 0 {
			done <- fmt.Errorf("the cancelled fetch contributed probe targets %v", refs)
			return
		}
		done <- nil
	}()
	<-tr.started
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the cancelled preflight fetch: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the cancelled preflight fetch did not return: the fetch ignores its context")
	}
}

// hangingTransport never answers a request: it holds it until the
// request's context is cancelled — the shape of a stalled release host.
type hangingTransport struct {
	started chan struct{}
}

func (t *hangingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	close(t.started)
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestPinnedImagesWithLocalManifestFiles(t *testing.T) {
	t.Run("an overridden release's images come from the local olm.yaml", func(t *testing.T) {
		sharedImage := "quay.io/operator-framework/olm:v0.47.0@sha256:" + strings.Repeat("a", 64)
		crdBody := "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: clusterserviceversions.operators.coreos.com\n"
		olmBody := strings.Join([]string{
			"apiVersion: apps/v1",
			"kind: Deployment",
			"metadata:",
			"  name: olm-operator",
			"  namespace: olm",
			"spec:",
			"  template:",
			"    spec:",
			"      containers:",
			"        - name: olm-operator",
			"          image: " + sharedImage,
			"",
		}, "\n")
		dir := t.TempDir()
		crdPath := filepath.Join(dir, crdsManifest)
		olmPath := filepath.Join(dir, olmManifest)
		if err := os.WriteFile(crdPath, []byte(crdBody), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(olmPath, []byte(olmBody), 0o600); err != nil {
			t.Fatal(err)
		}
		settingsYAML := fmt.Sprintf("olm:\n  version: v0.47.0\n  crdManifestsDigest: %s\n  olmManifestsDigest: %s\n  crdManifestsFile: %s\n  olmManifestsFile: %s\n",
			sha256Hex([]byte(crdBody)), sha256Hex([]byte(olmBody)), crdPath, olmPath)
		images, err := Layer{}.PinnedImages(context.Background(), envWithSettings(t, settingsYAML))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(images, []layers.PinnedImage{{Ref: sharedImage}}) {
			t.Errorf("PinnedImages = %v, want the local manifest's operator image %q", images, sharedImage)
		}
	})

	t.Run("a corrupt local manifest refuses before any probe", func(t *testing.T) {
		dir := t.TempDir()
		crdPath := filepath.Join(dir, crdsManifest)
		if err := os.WriteFile(crdPath, []byte("not the reviewed default release"), 0o600); err != nil {
			t.Fatal(err)
		}
		settingsYAML := fmt.Sprintf("olm:\n  crdManifestsFile: %s\n  olmManifestsFile: %s\n",
			crdPath, filepath.Join(dir, olmManifest))
		_, err := Layer{}.PinnedImages(context.Background(), envWithSettings(t, settingsYAML))
		if err == nil || !strings.Contains(err.Error(), "digest") {
			t.Fatalf("PinnedImages(corrupt local crds.yaml, default version) = %v, want the digest mismatch to refuse before any probe", err)
		}
		if !strings.Contains(err.Error(), reviewedReleaseDigests[crdsManifest]) {
			t.Errorf("error = %v, want it to name the compiled reviewed digest", err)
		}
	})

	// The preflight reads each local file once, in the place that owns
	// it: crds.yaml in the loop here, a non-default version's olm.yaml
	// in the override image lookup. Corrupt bytes in either must still
	// refuse the create — the split must not drop a check.
	t.Run("a non-default version's corrupt local crds.yaml refuses", func(t *testing.T) {
		dir := t.TempDir()
		crdPath := filepath.Join(dir, crdsManifest)
		if err := os.WriteFile(crdPath, []byte("not the reviewed crds"), 0o600); err != nil {
			t.Fatal(err)
		}
		settingsYAML := fmt.Sprintf("olm:\n  version: v0.47.0\n  crdManifestsDigest: %s\n  olmManifestsDigest: %s\n  crdManifestsFile: %s\n  olmManifestsFile: %s\n",
			sha256Hex([]byte("reviewed crds bytes")), sha256Hex([]byte("unused")), crdPath, filepath.Join(dir, olmManifest))
		_, err := Layer{}.PinnedImages(context.Background(), envWithSettings(t, settingsYAML))
		if err == nil || !strings.Contains(err.Error(), "digest") {
			t.Fatalf("PinnedImages(corrupt local crds.yaml, override) = %v, want the digest mismatch to refuse", err)
		}
		if !strings.Contains(err.Error(), crdPath) {
			t.Errorf("error = %v, want it to name the configured path", err)
		}
	})

	t.Run("a non-default version's corrupt local olm.yaml refuses", func(t *testing.T) {
		dir := t.TempDir()
		crdPath := filepath.Join(dir, crdsManifest)
		olmPath := filepath.Join(dir, olmManifest)
		crdBody := "apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: clusterserviceversions.operators.coreos.com\n"
		if err := os.WriteFile(crdPath, []byte(crdBody), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(olmPath, []byte("not the reviewed olm"), 0o600); err != nil {
			t.Fatal(err)
		}
		settingsYAML := fmt.Sprintf("olm:\n  version: v0.47.0\n  crdManifestsDigest: %s\n  olmManifestsDigest: %s\n  crdManifestsFile: %s\n  olmManifestsFile: %s\n",
			sha256Hex([]byte(crdBody)), sha256Hex([]byte("reviewed olm bytes")), crdPath, olmPath)
		_, err := Layer{}.PinnedImages(context.Background(), envWithSettings(t, settingsYAML))
		if err == nil || !strings.Contains(err.Error(), "digest") {
			t.Fatalf("PinnedImages(corrupt local olm.yaml, override) = %v, want the digest mismatch to refuse", err)
		}
		if !strings.Contains(err.Error(), olmPath) {
			t.Errorf("error = %v, want it to name the configured path", err)
		}
	})
}
