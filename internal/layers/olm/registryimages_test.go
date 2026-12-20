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

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/stackrox/kind-ocp/internal/kube"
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

	operatorMirror := "registry.example.com/mirror/olm@sha256:" + refDigest(DefaultOperatorImage)
	images, err = Layer{}.PinnedImages(context.Background(), envWithSettings(t, "olm:\n  operatorImage: "+operatorMirror+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(images, []layers.PinnedImage{{Ref: operatorMirror}}) {
		t.Errorf("PinnedImages = %v, want the operator mirror %q", images, operatorMirror)
	}
}

// The operatorImage override answers to the release's own verified
// bytes wherever they are read: the preflight's override image lookup
// refuses a digest the verified olm.yaml does not carry, applies a
// matching one to the probe set, and refuses a release whose images
// do not share one digest. An unreadable release stays advisory.
func TestOverrideReleaseImagesApplyTheOperatorMirror(t *testing.T) {
	sharedDigest := strings.Repeat("a", 64)
	sharedImage := "quay.io/operator-framework/olm:v0.47.0@sha256:" + sharedDigest
	packageServerCSV := strings.Join([]string{
		"---",
		"apiVersion: operators.coreos.com/v1alpha1",
		"kind: ClusterServiceVersion",
		"metadata:",
		"  name: packageserver",
		"  namespace: olm",
		"spec:",
		"  install:",
		"    strategy: deployment",
		"    spec:",
		"      deployments:",
		"      - name: packageserver",
		"        spec:",
		"          template:",
		"            spec:",
		"              containers:",
		"              - name: packageserver",
		"                image: " + sharedImage,
		"                imagePullPolicy: Always",
	}, "\n")
	deploymentsBody := strings.Join([]string{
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
	}, "\n")
	singleImageBody := deploymentsBody + "\n" + packageServerCSV + "\n"
	splitCSVImage := "quay.io/operator-framework/olm:v0.47.0@sha256:" + strings.Repeat("c", 64)
	splitCSVBody := deploymentsBody + "\n" + strings.Replace(packageServerCSV, sharedImage, splitCSVImage, 1) + "\n"
	mirror := "registry.example.com/mirror/olm@sha256:" + sharedDigest

	t.Run("a matching digest replaces the probe set", func(t *testing.T) {
		tr := &fileTransport{bodies: map[string]string{olmManifest: singleImageBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(singleImageBody)))
		s.OperatorImage = mirror
		refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(refs, []string{mirror}) {
			t.Errorf("the override's probe set = %v, want the mirror alone", refs)
		}
	})

	t.Run("a different digest refuses naming both", func(t *testing.T) {
		other := "registry.example.com/mirror/olm@sha256:" + strings.Repeat("c", 64)
		tr := &fileTransport{bodies: map[string]string{olmManifest: singleImageBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(singleImageBody)))
		s.OperatorImage = other
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), operatorImageKey) ||
			!strings.Contains(err.Error(), sharedDigest) || !strings.Contains(err.Error(), strings.Repeat("c", 64)) {
			t.Fatalf("overrideReleaseImages(mirror, wrong digest) = %v, want the mirror refusal naming both digests", err)
		}
	})

	t.Run("a release whose CSV image carries a different digest refuses", func(t *testing.T) {
		// The one shape the mirror rule cannot forgive: the package
		// server's pod would run bytes the override never vouches for.
		tr := &fileTransport{bodies: map[string]string{olmManifest: splitCSVBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(splitCSVBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "single operator digest") {
			t.Fatalf("overrideReleaseImages(mirror, two digests) = %v, want the single-digest refusal", err)
		}
	})

	t.Run("a split CSV digest without the mirror stays out of the probe set", func(t *testing.T) {
		// Without a mirror the package server's digest neither grows
		// the probe set nor refuses the create.
		tr := &fileTransport{bodies: map[string]string{olmManifest: splitCSVBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(splitCSVBody)))
		s.OperatorImage = ""
		refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(refs, []string{sharedImage}) {
			t.Errorf("the probe set = %v, want the Deployment image alone — the CSV is ignored without a mirror", refs)
		}
	})

	t.Run("an unsupported kind refuses under the mirror and not without one", func(t *testing.T) {
		jobBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: batch/v1",
			"kind: Job",
			"metadata:",
			"  name: unpacker",
			"  namespace: olm",
			"spec:",
			"  template:",
			"    spec:",
			"      containers:",
			"      - name: unpacker",
			"        image: quay.io/operator-framework/opm:v1.47.0",
		}, "\n") + "\n"
		tr := &fileTransport{bodies: map[string]string{olmManifest: jobBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(jobBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "Job unpacker") {
			t.Fatalf("overrideReleaseImages(mirror, Job) = %v, want the unsupported-kind refusal", err)
		}
		s.OperatorImage = ""
		refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(refs, []string{sharedImage}) {
			t.Errorf("the probe set without a mirror = %v, want the Deployment image alone", refs)
		}
	})

	t.Run("a CatalogSource the pipeline does not drop refuses under the mirror", func(t *testing.T) {
		catalogBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: operators.coreos.com/v1alpha1",
			"kind: CatalogSource",
			"metadata:",
			"  name: community",
			"  namespace: olm",
			"spec:",
			"  sourceType: grpc",
			"  image: quay.io/community/catalog:v1",
		}, "\n") + "\n"
		tr := &fileTransport{bodies: map[string]string{olmManifest: catalogBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(catalogBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "CatalogSource community") {
			t.Fatalf("overrideReleaseImages(mirror, undropped catalog) = %v, want the undropped-catalog refusal", err)
		}
	})

	t.Run("an ephemeral container refuses under the mirror", func(t *testing.T) {
		ephemeralBody := singleImageBody + strings.Join([]string{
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
			"      - name: packageserver",
			"        image: " + sharedImage,
			"      ephemeralContainers:",
			"      - name: debugger",
			"        image: quay.io/operator-framework/olm:v0.47.0",
		}, "\n") + "\n"
		tr := &fileTransport{bodies: map[string]string{olmManifest: ephemeralBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(ephemeralBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "ephemeralContainers") {
			t.Fatalf("overrideReleaseImages(mirror, ephemeral) = %v, want the unsupported-slot refusal", err)
		}
	})

	t.Run("an image-backed volume refuses under the mirror", func(t *testing.T) {
		deploymentVolumeBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: apps/v1",
			"kind: Deployment",
			"metadata:",
			"  name: tools-server",
			"  namespace: olm",
			"spec:",
			"  template:",
			"    spec:",
			"      containers:",
			"      - name: tools-server",
			"        image: " + sharedImage,
			"      volumes:",
			"      - name: tools",
			"        image:",
			"          reference: quay.io/operator-framework/opm:v1.47.0",
		}, "\n") + "\n"
		csvVolumeBody := deploymentsBody + "\n" + strings.Replace(packageServerCSV,
			"                imagePullPolicy: Always",
			"                imagePullPolicy: Always\n              volumes:\n              - name: tools\n                image:\n                  reference: quay.io/operator-framework/opm:v1.47.0", 1) + "\n"
		for _, tc := range []struct{ name, body string }{
			{"in a Deployment", deploymentVolumeBody},
			{"in a CSV install deployment", csvVolumeBody},
		} {
			tr := &fileTransport{bodies: map[string]string{olmManifest: tc.body}}
			s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(tc.body)))
			s.OperatorImage = mirror
			_, err := overrideReleaseImages(context.Background(), nil, tr, s)
			if err == nil || !strings.Contains(err.Error(), "image-backed volume") {
				t.Fatalf("overrideReleaseImages(mirror, image volume %s) = %v, want the image-volume refusal", tc.name, err)
			}
		}
	})

	t.Run("malformed volume lists and entries refuse under the mirror", func(t *testing.T) {
		notAListBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: apps/v1",
			"kind: Deployment",
			"metadata:",
			"  name: tools-server",
			"  namespace: olm",
			"spec:",
			"  template:",
			"    spec:",
			"      containers:",
			"      - name: tools-server",
			"        image: " + sharedImage,
			"      volumes: not-a-list",
		}, "\n") + "\n"
		scalarEntryBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: apps/v1",
			"kind: Deployment",
			"metadata:",
			"  name: tools-server",
			"  namespace: olm",
			"spec:",
			"  template:",
			"    spec:",
			"      containers:",
			"      - name: tools-server",
			"        image: " + sharedImage,
			"      volumes:",
			"      - just-a-string",
		}, "\n") + "\n"
		for _, tc := range []struct{ name, want, body string }{
			{"volumes not a list", "volumes that are not a list", notAListBody},
			{"a volume entry not a mapping", "a volume that is not a mapping", scalarEntryBody},
		} {
			tr := &fileTransport{bodies: map[string]string{olmManifest: tc.body}}
			s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(tc.body)))
			s.OperatorImage = mirror
			_, err := overrideReleaseImages(context.Background(), nil, tr, s)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("overrideReleaseImages(mirror, %s) = %v, want the %q refusal", tc.name, err, tc.want)
			}
		}
	})

	t.Run("an ordinary volume passes under the mirror", func(t *testing.T) {
		ordinaryBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: apps/v1",
			"kind: Deployment",
			"metadata:",
			"  name: tools-server",
			"  namespace: olm",
			"spec:",
			"  template:",
			"    spec:",
			"      containers:",
			"      - name: tools-server",
			"        image: " + sharedImage,
			"      volumes:",
			"      - name: config",
			"        configMap:",
			"          name: tools-config",
		}, "\n") + "\n"
		tr := &fileTransport{bodies: map[string]string{olmManifest: ordinaryBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(ordinaryBody)))
		s.OperatorImage = mirror
		refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(refs, []string{mirror}) {
			t.Errorf("the probe set = %v, want the mirror alone", refs)
		}
	})

	t.Run("a malformed CSV install strategy refuses under the mirror", func(t *testing.T) {
		badCSVBody := strings.Join([]string{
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
			"---",
			"apiVersion: operators.coreos.com/v1alpha1",
			"kind: ClusterServiceVersion",
			"metadata:",
			"  name: packageserver",
			"  namespace: olm",
			"spec:",
			"  install:",
			"    strategy: deployment",
			"    spec:",
			"      deployments: not-a-list",
		}, "\n") + "\n"
		tr := &fileTransport{bodies: map[string]string{olmManifest: badCSVBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(badCSVBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "not a list") {
			t.Fatalf("overrideReleaseImages(mirror, malformed CSV) = %v, want the malformed-install refusal", err)
		}
	})

	t.Run("the default release's kind inventory passes under the mirror", func(t *testing.T) {
		// The real v0.46.0 release's kinds, class for class: the walk
		// must not refuse the release it ships.
		inventoryBody := singleImageBody + strings.Join([]string{
			"---",
			"apiVersion: v1",
			"kind: Namespace",
			"metadata:",
			"  name: olm",
			"---",
			"apiVersion: networking.k8s.io/v1",
			"kind: NetworkPolicy",
			"metadata:",
			"  name: default",
			"  namespace: olm",
			"---",
			"apiVersion: v1",
			"kind: ServiceAccount",
			"metadata:",
			"  name: olm-operator",
			"  namespace: olm",
			"---",
			"apiVersion: rbac.authorization.k8s.io/v1",
			"kind: ClusterRole",
			"metadata:",
			"  name: system:controller:olm-operator",
			"---",
			"apiVersion: rbac.authorization.k8s.io/v1",
			"kind: ClusterRoleBinding",
			"metadata:",
			"  name: olm-operator",
			"---",
			"apiVersion: operators.coreos.com/v1",
			"kind: OLMConfig",
			"metadata:",
			"  name: cluster",
			"---",
			"apiVersion: operators.coreos.com/v1",
			"kind: OperatorGroup",
			"metadata:",
			"  name: global-operators",
			"  namespace: olm",
			"---",
			"apiVersion: operators.coreos.com/v1alpha1",
			"kind: CatalogSource",
			"metadata:",
			"  name: operatorhubio-catalog",
			"  namespace: olm",
			"spec:",
			"  sourceType: grpc",
			"  image: quay.io/operatorhubio/catalog:latest",
			"---",
			"apiVersion: apiextensions.k8s.io/v1",
			"kind: CustomResourceDefinition",
			"metadata:",
			"  name: clusterserviceversions.operators.coreos.com",
		}, "\n") + "\n"
		tr := &fileTransport{bodies: map[string]string{olmManifest: inventoryBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(inventoryBody)))
		s.OperatorImage = mirror
		refs, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(refs, []string{mirror}) {
			t.Errorf("the probe set = %v, want the mirror alone", refs)
		}
	})

	t.Run("a release whose deployment image floats refuses", func(t *testing.T) {
		floatingBody := strings.Join([]string{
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
			"          image: quay.io/operator-framework/olm:v0.47.0",
			"",
		}, "\n")
		tr := &fileTransport{bodies: map[string]string{olmManifest: floatingBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(floatingBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "floating image") {
			t.Fatalf("overrideReleaseImages(mirror, floating image) = %v, want the floating-slot refusal", err)
		}
	})

	t.Run("a release whose CSV image floats refuses beside the pinned operators", func(t *testing.T) {
		// Only the CSV's image floats: the two direct pins must not let
		// the walk miss the slot the package server pulls.
		mixedBody := strings.Replace(singleImageBody,
			"image: "+sharedImage+"\n                imagePullPolicy: Always",
			"image: quay.io/operator-framework/olm:v0.47.0\n                imagePullPolicy: Always", 1)
		tr := &fileTransport{bodies: map[string]string{olmManifest: mixedBody}}
		s := overrideSettings(sha256Hex([]byte("crd bytes unused here")), sha256Hex([]byte(mixedBody)))
		s.OperatorImage = mirror
		_, err := overrideReleaseImages(context.Background(), nil, tr, s)
		if err == nil || !strings.Contains(err.Error(), "floating image") || !strings.Contains(err.Error(), "packageserver") {
			t.Fatalf("overrideReleaseImages(mirror, floating CSV image) = %v, want the floating-slot refusal naming the CSV", err)
		}
	})
}

// rewriteOperatorImages carries a validated override into the objects
// Apply applies: every pod image with the override's digest — the two
// Deployments and the CSV install strategy OLM renders the package
// server from, the release's three pods sharing it — becomes the
// mirror reference, and nothing else moves.
func TestRewriteOperatorImages(t *testing.T) {
	sharedDigest := strings.Repeat("a", 64)
	sharedImage := "quay.io/operator-framework/olm@sha256:" + sharedDigest
	body := strings.Join([]string{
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
		"            - --util-image",
		"            - " + sharedImage,
		// The release's own shape: the package server is a CSV, its
		// Deployment created by OLM from the install strategy.
		"---",
		"apiVersion: operators.coreos.com/v1alpha1",
		"kind: ClusterServiceVersion",
		"metadata:",
		"  name: packageserver",
		"  namespace: olm",
		"spec:",
		"  install:",
		"    strategy: deployment",
		"    spec:",
		"      deployments:",
		"      - name: packageserver",
		"        spec:",
		"          template:",
		"            spec:",
		"              containers:",
		"              - name: packageserver",
		"                image: " + sharedImage,
		"                imagePullPolicy: Always",
		"---",
		"apiVersion: operators.coreos.com/v1alpha1",
		"kind: CatalogSource",
		"metadata:",
		"  name: operatorhubio-catalog",
		"spec:",
		"  image: operatorhubio/catalog:latest",
		"",
	}, "\n")
	objs, err := kube.DecodeManifests(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	mirror := "registry.example.com:5000/mirror/olm@sha256:" + sharedDigest
	objs, err = rewriteOperatorImages(objs, mirror)
	if err != nil {
		t.Fatal(err)
	}
	rewritten := 0
	for _, obj := range objs {
		switch obj.GetKind() {
		case "Deployment":
			rawContainers, _, err := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "containers")
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range rawContainers {
				container, ok := c.(map[string]any)
				if !ok {
					t.Fatal("container is not a map")
				}
				image, _, _ := unstructured.NestedString(container, "image")
				if image != mirror {
					t.Errorf("the %s Deployment's container image = %q, want the mirror %q", obj.GetName(), image, mirror)
				}
			}
			rewritten++
		case "ClusterServiceVersion":
			rawDeployments, _, err := unstructured.NestedSlice(obj.Object, "spec", "install", "spec", "deployments")
			if err != nil {
				t.Fatal(err)
			}
			if len(rawDeployments) != 1 {
				t.Fatalf("the CSV declares %d install deployments, want 1", len(rawDeployments))
			}
			deployment := rawDeployments[0].(map[string]any)
			rawContainers, _, err := unstructured.NestedSlice(deployment, "spec", "template", "spec", "containers")
			if err != nil {
				t.Fatal(err)
			}
			if len(rawContainers) != 1 {
				t.Fatalf("the install deployment declares %d containers, want 1", len(rawContainers))
			}
			container := rawContainers[0].(map[string]any)
			image, _, _ := unstructured.NestedString(container, "image")
			if image != mirror {
				t.Errorf("the CSV's package-server image = %q, want the mirror %q", image, mirror)
			}
			rewritten++
		}
	}
	if rewritten != 3 {
		t.Errorf("rewrote %d image-carrying objects, want the 2 Deployments and the CSV", rewritten)
	}
	// The override reaches image slots alone: the catalog-operator's
	// --util-image argument keeps the public reference.
	for _, obj := range objs {
		if obj.GetKind() != "Deployment" || obj.GetName() != "catalog-operator" {
			continue
		}
		rawContainers, _, err := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "containers")
		if err != nil {
			t.Fatal(err)
		}
		container := rawContainers[0].(map[string]any)
		utilArgs, _, err := unstructured.NestedStringSlice(container, "args")
		if err != nil {
			t.Fatal(err)
		}
		if utilArgs[2] != sharedImage {
			t.Errorf("the --util-image argument = %q, want it untouched at %q", utilArgs[2], sharedImage)
		}
	}
	// The CatalogSource keeps its own image: the override reaches the
	// operator image slots alone.
	for _, obj := range objs {
		if obj.GetKind() == "CatalogSource" {
			image, _, _ := unstructured.NestedString(obj.Object, "spec", "image")
			if image != "operatorhubio/catalog:latest" {
				t.Errorf("the CatalogSource's image = %q, want it untouched", image)
			}
		}
	}

	// An unset override changes nothing.
	untouched, err := rewriteOperatorImages(objs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(untouched) != len(objs) {
		t.Errorf("rewriteOperatorImages(no override) returned %d objects, want %d", len(untouched), len(objs))
	}
}

// An overridden release's probe set is its own verified bytes: the
// release's olm.yaml is fetched, verified against the settings'
// reviewed digest, and its pod images read out — the two Deployments
// and the CSV install strategy the package server rides. The fixture
// mirrors the release layout: those three pods sharing one image
// (deduplicated), an initContainer image, a floating tag (skipped —
// not a pin), the catalog-operator's --configmapServerImage arg (never
// an image field), and the CatalogSource Apply drops.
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
		// The release's own shape: the package server rides the CSV's
		// install strategy, not a top-level Deployment.
		"---",
		"apiVersion: operators.coreos.com/v1alpha1",
		"kind: ClusterServiceVersion",
		"metadata:",
		"  name: packageserver",
		"  namespace: olm",
		"spec:",
		"  install:",
		"    strategy: deployment",
		"    spec:",
		"      deployments:",
		"      - name: packageserver",
		"        spec:",
		"          template:",
		"            spec:",
		"              containers:",
		"              - name: packageserver",
		"                image: " + sharedImage,
		"                imagePullPolicy: Always",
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
		t.Errorf("the override's probe set = %v, want the manifest's pod images %v (deduplicated: the CSV's package-server image collapses into the operator image; the floating tag, the configmap-registry arg, and the CatalogSource excluded)", refs, want)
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
		// The mismatch names the expected digest and never the digest
		// of the bytes read.
		if want := sha256Hex([]byte("reviewed olm bytes")); !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to name the expected digest %s", err, want)
		}
		if got := sha256Hex([]byte("not the reviewed olm")); strings.Contains(err.Error(), got) {
			t.Errorf("error = %v, must not fingerprint the bytes read", err)
		}
	})
}
