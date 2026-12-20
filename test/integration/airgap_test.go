//go:build integration

package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/stackrox/kind-ocp/config"
	"github.com/stackrox/kind-ocp/internal/kube"
	"github.com/stackrox/kind-ocp/internal/layers/monitoring/monitoringpins"
	"github.com/stackrox/kind-ocp/internal/layers/olm"
	"github.com/stackrox/kind-ocp/internal/layers/openshiftapicrds"
	"github.com/stackrox/kind-ocp/internal/layers/routeshim"
	"github.com/stackrox/kind-ocp/kindocp"
)

// stageOLMReleaseManifests acquires the default release's two manifest
// files over HTTPS and verifies them against the compiled reviewed
// digests — the once-per-machine acquisition an air-gapped consumer
// runs on a connected host. The creates under proof then consume the
// staged files, never this fetch.
func stageOLMReleaseManifests(t *testing.T) (crdsPath, olmPath string) {
	t.Helper()
	want := olm.ReviewedReleaseDigests()
	client := &http.Client{Timeout: 2 * time.Minute}
	dir := t.TempDir()
	for _, file := range []string{"crds.yaml", "olm.yaml"} {
		url := fmt.Sprintf("https://github.com/operator-framework/operator-lifecycle-manager/releases/download/%s/%s", olm.DefaultVersion, file)
		resp, err := client.Get(url)
		if err != nil {
			t.Fatalf("acquiring the OLM release's %s: %v", file, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatalf("reading the OLM release's %s: %v", file, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("acquiring the OLM release's %s: http status %d", file, resp.StatusCode)
		}
		sum := sha256.Sum256(body)
		if got := hex.EncodeToString(sum[:]); got != want[file] {
			t.Fatalf("the fetched %s digests to sha256:%s, want the compiled reviewed sha256:%s — the release's bytes changed under the tag", file, got, want[file])
		}
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
		if file == "crds.yaml" {
			crdsPath = path
		} else {
			olmPath = path
		}
	}
	return crdsPath, olmPath
}

// stageCRDManifests stages the 33 pinned openshift/api manifests from
// the go module this repo pins — the module the digest table was
// generated from — verifying every file against the compiled digests,
// under the <crd name>.crd.yaml names the manifestsDir contract
// requires.
func stageCRDManifests(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/openshift/api").Output()
	if err != nil {
		t.Fatalf("locating the pinned openshift/api module: %v (%s)", err, out)
	}
	modDir := strings.TrimSpace(string(out))
	if modDir == "" {
		t.Fatal("go list reports no extracted directory for github.com/openshift/api — the module cache is required to stage the pinned manifests")
	}
	dir := t.TempDir()
	for _, src := range openshiftapicrds.CRDSources {
		b, err := os.ReadFile(filepath.Join(modDir, src.Path))
		if err != nil {
			t.Fatalf("reading %s from the pinned module: %v", src.Path, err)
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != openshiftapicrds.ModuleDigests[src.Name] {
			t.Fatalf("%s in the pinned module digests to sha256:%s, want the compiled sha256:%s — regenerate the pin file", src.Name, got, openshiftapicrds.ModuleDigests[src.Name])
		}
		if err := os.WriteFile(filepath.Join(dir, src.Name+".crd.yaml"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// corruptManifest flips one byte of a staged manifest in place: the
// digest comparison must refuse it wherever the file is read.
func corruptManifest(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[0] ^= 1
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestAirGapLocalInputsFullProfileCreate is the air-gap round's live
// proof: one full-profile create whose two pinned manifest sources are
// local files (acquired and digest-verified by the staging helpers)
// and whose image-ref configuration set is spelled in full. The image
// overrides are connected aliases — the compiled pins' own references
// spelled through the override keys, on hosts the preflight probes —
// so the create proves the end-to-end plumbing (every key decoded and
// validated, the package-server rollout waited on and carrying the
// configured reference) without standing up a second registry. That is
// not a no-public-egress proof: the preflight probes the reviewed
// hosts in parallel with its local reads, and the aliases resolve
// there. The corrupt-manifest companions below prove the local reads
// are load-bearing and that no fetch fallback exists.
func TestAirGapLocalInputsFullProfileCreate(t *testing.T) {
	crdManifests, olmManifests := stageOLMReleaseManifests(t)
	crdDir := stageCRDManifests(t)
	section := fmt.Sprintf(`olm:
  crdManifestsFile: %s
  olmManifestsFile: %s
  operatorImage: %s
openshift-api-crds:
  manifestsDir: %s
monitoring:
  images:
    catalogServer: %s
    prometheus: %s
    operator: %s
    reloader: %s
  builderImage: %s
route-shim:
  builderImage: %s
`, crdManifests, olmManifests, olm.DefaultOperatorImage, crdDir,
		monitoringpins.CatalogServerImage, monitoringpins.PrometheusImage,
		monitoringpins.OperatorImagePin.DigestRef(), monitoringpins.ReloaderImagePin.DigestRef(),
		monitoringpins.BuilderImage, routeshim.DefaultBuilderImage)

	stateRoot := filepath.Join(t.TempDir(), "state")
	client, reg, prefix, start := overrideClient(t, stateRoot, section)
	cluster := prefix + "-1"
	ctx := context.Background()

	records, err := client.Create(ctx)
	if err != nil {
		t.Fatalf("create from local inputs under spelled mirror overrides: %v", err)
	}
	t.Logf("airgap full-profile create wall time: %s", time.Since(start))
	if len(records) != 1 || records[0].Name != cluster {
		t.Fatalf("records = %+v, want one record for %s", records, cluster)
	}
	if records[0].Status != kindocp.RecordStatusComplete {
		t.Fatalf("record status = %s, want complete", records[0].Status)
	}
	if !slices.Equal(records[0].Layers, reg.Names()) {
		t.Fatalf("record layers = %v, want the full profile %v", records[0].Layers, reg.Names())
	}

	results, err := client.Verify(ctx, nil)
	if err != nil {
		t.Fatalf("verify under the airgap configuration: %v", err)
	}
	requireAllPassAndLayerChecks(t, results, reg.Names(), "under the airgap configuration")

	// The manifestsDir path never touches the cache; the fetch path
	// would have created it. The olm layer keeps no such marker — its
	// local read is proven load-bearing by the corrupt-manifest test.
	cacheDir := filepath.Join(client.StateRoot(), "cache", openshiftapicrds.Name, openshiftapicrds.ModuleCommit)
	if _, err := os.Stat(cacheDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the CRD cache %s exists after a manifestsDir create (stat err %v) — the local path must leave the cache untouched", cacheDir, err)
	}

	// The package server is rendered by OLM from the applied CSV, never
	// this code, so the live assertion reads what OLM rendered: the
	// Deployment's rollout state, its pod template, and the pods it
	// placed — template and running pods alike must carry exactly the
	// configured reference.
	kcPath, err := client.Kubeconfig(ctx, cluster)
	if err != nil {
		t.Fatalf("kubeconfig: %v", err)
	}
	apiClient, err := kube.NewClient(kcPath)
	if err != nil {
		t.Fatalf("building kube clients: %v", err)
	}
	deploy, err := apiClient.Clientset.AppsV1().Deployments("olm").Get(ctx, "packageserver", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("reading the packageserver Deployment: %v", err)
	}
	if rolled, why := kube.DeploymentRolledOut(deploy); !rolled {
		t.Fatalf("the packageserver Deployment is not rolled out: %s", why)
	}
	for _, c := range deploy.Spec.Template.Spec.Containers {
		if c.Image != olm.DefaultOperatorImage {
			t.Errorf("the packageserver pod template's %s image = %q, want the configured operatorImage %q", c.Name, c.Image, olm.DefaultOperatorImage)
		}
	}
	pods, err := apiClient.Clientset.CoreV1().Pods("olm").List(ctx, metav1.ListOptions{LabelSelector: metav1.FormatLabelSelector(deploy.Spec.Selector)})
	if err != nil {
		t.Fatalf("listing the packageserver pods: %v", err)
	}
	_, digest, _ := strings.Cut(olm.DefaultOperatorImage, "@sha256:")
	seen := 0
	for i := range pods.Items {
		pod := &pods.Items[i]
		if len(pod.Status.ContainerStatuses) == 0 {
			continue
		}
		seen++
		for j := range pod.Spec.Containers {
			if pod.Spec.Containers[j].Image != olm.DefaultOperatorImage {
				t.Errorf("the packageserver pod %s's %s spec image = %q, want the configured operatorImage %q", pod.Name, pod.Spec.Containers[j].Name, pod.Spec.Containers[j].Image, olm.DefaultOperatorImage)
			}
		}
		for j := range pod.Status.ContainerStatuses {
			if id := pod.Status.ContainerStatuses[j].ImageID; !strings.HasSuffix(id, "@sha256:"+digest) {
				t.Errorf("the packageserver pod %s's %s image ID = %q, want the configured reference's digest %q", pod.Name, pod.Status.ContainerStatuses[j].Name, id, digest)
			}
		}
	}
	if seen == 0 {
		t.Errorf("no packageserver pod reports a container status — the configured reference is not proven running")
	}
}

// TestAirGapOLMLocalManifestCorruptionRefused proves the olm layer's
// local delivery is load-bearing: a corrupt crds.yaml refuses the
// create at the digest preflight, before anything is provisioned, with
// an error naming the file and the reviewed digest. A layer that fell
// back to fetching on a bad local file would have proceeded, so the
// refusal is also the no-fetch-fallback proof. It is not a
// zero-public-requests proof: the preflight's registry probes run in
// parallel with its local reads.
func TestAirGapOLMLocalManifestCorruptionRefused(t *testing.T) {
	requireDocker(t)
	requireCleanDaemon(t)
	crdManifests, olmManifests := stageOLMReleaseManifests(t)
	corruptManifest(t, crdManifests)

	section := fmt.Sprintf("olm:\n  crdManifestsFile: %s\n  olmManifestsFile: %s\n", crdManifests, olmManifests)
	prefix := randomPrefix(t)
	stateRoot := filepath.Join(t.TempDir(), "state")
	client, _ := testClientAt(t, prefix, stateRoot, func(cfg *config.Config) {
		cfg.Profiles = map[string]config.Profile{"olm-local": {Layers: []string{"olm"}}}
		cfg.Profile = "olm-local"
		cfg.Layers = layerSettings(t, section)
	}, nil)
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := client.Delete(ctx, kindocp.DeleteOptions{Recover: true}); err != nil {
			t.Errorf("cleanup delete: %v", err)
		}
	})

	_, err := client.Create(ctx)
	if err == nil {
		t.Fatal("create with a corrupt local crds.yaml = nil, want the digest preflight's refusal")
	}
	for _, substr := range []string{
		"layer olm",
		crdManifests,
		"does not match its reviewed digest",
		olm.ReviewedReleaseDigests()["crds.yaml"],
	} {
		if !strings.Contains(err.Error(), substr) {
			t.Errorf("the refusal %q does not mention %q", err, substr)
		}
	}

	// The refusal preceded provisioning: no record, no container.
	infos, err := client.List(ctx)
	if err != nil {
		t.Fatalf("list after the refused create: %v", err)
	}
	if len(infos) != 0 {
		t.Errorf("list after the refused create = %+v, want nothing provisioned", infos)
	}
	out, err := dockerOutput(ctx, "ps", "-a", "--format", "{{.Names}}", "--filter", "name="+prefix)
	if err != nil {
		t.Fatalf("listing containers under %s: %v", prefix, err)
	}
	if live := strings.Fields(out); len(live) != 0 {
		t.Errorf("containers under %s after the refused create: %v — the preflight must refuse before provisioning", prefix, live)
	}
}

// TestAirGapCRDLocalManifestCorruptionRefused proves the
// openshift-api-crds layer's local delivery refuses a corrupt entry at
// Apply — the layer has no preflight hook, so node provisioning starts
// first, and the failed create leaves its running cluster and pending
// record for the registered cleanup to reclaim. The error names the
// corrupt entry and the pinned digest, never a fetch-and-replace: a
// fetch fallback would have healed the entry and proceeded.
func TestAirGapCRDLocalManifestCorruptionRefused(t *testing.T) {
	requireDocker(t)
	requireCleanDaemon(t)
	crdDir := stageCRDManifests(t)
	const corruptName = "routes.route.openshift.io"
	corruptPath := filepath.Join(crdDir, corruptName+".crd.yaml")
	corruptManifest(t, corruptPath)

	section := "openshift-api-crds:\n  manifestsDir: " + crdDir + "\n"
	prefix := randomPrefix(t)
	cluster := prefix + "-1"
	stateRoot := filepath.Join(t.TempDir(), "state")
	client, _ := testClientAt(t, prefix, stateRoot, func(cfg *config.Config) {
		cfg.Profiles = map[string]config.Profile{"crd-local": {Layers: []string{"config-openshift", "openshift-api-crds"}}}
		cfg.Profile = "crd-local"
		cfg.Layers = layerSettings(t, section)
	}, nil)
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := client.Delete(ctx, kindocp.DeleteOptions{Recover: true}); err != nil {
			t.Errorf("cleanup delete: %v", err)
		}
	})

	_, err := client.Create(ctx)
	if err == nil {
		t.Fatal("create with a corrupt local CRD entry = nil, want the Apply refusal")
	}
	for _, substr := range []string{
		"layer openshift-api-crds",
		corruptPath,
		"bytes do not match the pinned digest",
		openshiftapicrds.ModuleDigests[corruptName],
	} {
		if !strings.Contains(err.Error(), substr) {
			t.Errorf("the refusal %q does not mention %q", err, substr)
		}
	}

	// Provisioning started before the refusal: the running cluster and
	// its pending record are exactly what the cleanup delete reclaims.
	infos, err := client.List(ctx)
	if err != nil {
		t.Fatalf("list after the failed create: %v", err)
	}
	if len(infos) != 1 || infos[0].Name != cluster || infos[0].State != "running" || infos[0].Status != kindocp.RecordStatusPending {
		t.Fatalf("list after the failed create = %+v, want one running pending %s", infos, cluster)
	}
	// The local path leaves the cache untouched; a fetch would have
	// written the corrupt entry's replacement into it.
	cacheDir := filepath.Join(client.StateRoot(), "cache", openshiftapicrds.Name, openshiftapicrds.ModuleCommit)
	if _, err := os.Stat(cacheDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the CRD cache %s exists after a refused manifestsDir create (stat err %v)", cacheDir, err)
	}
}
