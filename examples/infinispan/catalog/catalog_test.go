package catalog

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

// TestPinsAreWellFormed pins the pin table's shapes; the exact
// server-version-to-image pair the CSV's operand map carries is the
// regeneration tool's enforcement, not this shape check.
func TestPinsAreWellFormed(t *testing.T) {
	for name, ref := range map[string]string{
		"BundleImage":        infinispanpins.BundleImage,
		"CatalogServerImage": infinispanpins.CatalogServerImage,
	} {
		if !digestRefPattern.MatchString(ref) {
			t.Errorf("%s = %q is not a full digest-pinned reference", name, ref)
		}
	}
	if infinispanpins.CatalogServerImage == infinispanpins.BundleImage {
		t.Error("the catalog server and bundle pins are the same reference")
	}
	for name, version := range map[string]string{
		"OperatorVersion": infinispanpins.OperatorVersion,
		"ServerVersion":   infinispanpins.ServerVersion,
	} {
		if len(strings.Split(version, ".")) != 3 || strings.HasPrefix(version, "v") {
			t.Errorf("%s = %q is not a plain X.Y.Z version", name, version)
		}
	}
	if !strings.HasPrefix(infinispanpins.CraneVersion, "v") || !strings.Contains(infinispanpins.CraneModule, "/cmd/crane") {
		t.Errorf("the crane pin %q %q is not a module version for the crane command", infinispanpins.CraneModule, infinispanpins.CraneVersion)
	}
	for _, pin := range infinispanpins.ImagePins {
		if !strings.Contains(pin.Floating, ":") || !strings.HasPrefix(pin.Digest, "sha256:") {
			t.Errorf("the rewrite pin %+v is not a floating tag closed to a sha256 digest", pin)
		}
		if !digestRefPattern.MatchString(pin.DigestRef()) {
			t.Errorf("the rewrite pin %s renders the non-digest reference %q", pin.Floating, pin.DigestRef())
		}
	}
	if infinispanpins.OperatorImagePin.DigestRef() == infinispanpins.ServerImagePin.DigestRef() {
		t.Error("the operator and server image pins are the same reference")
	}
}

// fixtureOperandMap is the pinned bundle's operand-version map shape:
// a JSON array of upstream-version/image objects, one entry per line.
// The pinned pair sits beside one entry the bundle ships floating —
// the inert content the validator leaves alone.
func fixtureOperandMap() string {
	return `[
  {"upstream-version": "15.0.0", "image": "quay.io/infinispan/server:15.0.0.Final"},
  {"upstream-version": "` + infinispanpins.ServerVersion + `", "image": "` + infinispanpins.ServerImagePin.DigestRef() + `"}
]`
}

// fixtureCSV is one bundle CSV that satisfies every validation rule,
// mirroring the committed CSV's own shapes: the one manager container
// running the operator pin under the pinned arguments, its
// operand-version map carrying the pinned server pair beside floating
// inert entries, and the two fieldRef configuration envs beside it.
func fixtureCSV() string {
	return `apiVersion: operators.coreos.com/v1alpha1
kind: ClusterServiceVersion
metadata:
  name: infinispan-operator.v` + infinispanpins.OperatorVersion + `
spec:
  version: ` + infinispanpins.OperatorVersion + `
  relatedImages:
  - name: operator
    image: ` + infinispanpins.OperatorImagePin.DigestRef() + `
  customresourcedefinitions:
    owned:
    - name: infinispans.infinispan.org
      kind: Infinispan
      version: v1
  install:
    strategy: deployment
    spec:
      deployments:
      - name: infinispan-operator-controller-manager
        spec:
          template:
            spec:
              serviceAccountName: infinispan-operator-controller-manager
              securityContext:
                runAsNonRoot: true
              containers:
              - name: manager
                image: ` + infinispanpins.OperatorImagePin.DigestRef() + `
                args:
                - operator
                - --leader-elect
                env:
                - name: WATCH_NAMESPACE
                  valueFrom:
                    fieldRef:
                      fieldPath: metadata.annotations['olm.targetNamespaces']
                - name: INFINISPAN_OPERAND_VERSIONS
                  value: |-
` + indentJSONMap(fixtureOperandMap()) + `                - name: POD_NAME
                  valueFrom:
                    fieldRef:
                      fieldPath: metadata.name
`
}

// indentJSONMap renders the operand map's YAML block literal: every
// line indented the twenty spaces the fixture's env block carries.
func indentJSONMap(m string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(m, "\n"), "\n") {
		b.WriteString("                    " + line + "\n")
	}
	return b.String()
}

func fixtureManifests() map[string][]byte {
	return map[string][]byte{
		"infinispan-operator.clusterserviceversion.yaml": []byte(fixtureCSV()),
		"infinispan.org_infinispans.yaml": []byte(`apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: infinispans.infinispan.org
`),
	}
}

func mutateCSV(manifests map[string][]byte, old, new string) {
	const csvName = "infinispan-operator.clusterserviceversion.yaml"
	manifests[csvName] = []byte(strings.Replace(string(manifests[csvName]), old, new, 1))
}

// TestValidateManifestsAcceptsPinnedManifests runs the shared
// validator against the fixture. The summary carries the two running
// references — the operator slot and the pinned server image — and
// nothing else: the map's floating entries are inert content, not
// images this example runs.
func TestValidateManifestsAcceptsPinnedManifests(t *testing.T) {
	validated, err := ValidateManifests(fixtureManifests())
	if err != nil {
		t.Fatalf("ValidateManifests: %v", err)
	}
	if validated.Version != infinispanpins.OperatorVersion {
		t.Errorf("version = %q, want the pinned %q", validated.Version, infinispanpins.OperatorVersion)
	}
	if validated.Name != "infinispan-operator.v"+infinispanpins.OperatorVersion {
		t.Errorf("name = %q, want the fixture's CSV name", validated.Name)
	}
	unique := map[string]bool{}
	for _, image := range validated.Images {
		if !digestRefPattern.MatchString(image) {
			t.Errorf("the summary carries the non-digest reference %q", image)
		}
		unique[image] = true
	}
	for _, want := range []string{
		infinispanpins.OperatorImagePin.DigestRef(),
		infinispanpins.ServerImagePin.DigestRef(),
	} {
		if !unique[want] {
			t.Errorf("the summary does not carry %s: %v", want, validated.Images)
		}
	}
	if len(validated.OwnedCRDs) != 1 || validated.OwnedCRDs[0].Group() != "infinispan.org" {
		t.Errorf("the owned CRDs = %+v, want the group derived from the fixture's plural name", validated.OwnedCRDs)
	}
}

// TestValidateManifestsCarriesTheDeclaredDeployments pins the pod's
// runtime inputs — the container name, the pinned arguments, the env
// entries — in the typed shape the rollout wait compares against the
// live operator Deployment.
func TestValidateManifestsCarriesTheDeclaredDeployments(t *testing.T) {
	validated, err := ValidateManifests(fixtureManifests())
	if err != nil {
		t.Fatalf("ValidateManifests: %v", err)
	}
	if len(validated.Deployments) != 1 {
		t.Fatalf("the fixture declares %d deployments, want 1", len(validated.Deployments))
	}
	deployment := validated.Deployments[0]
	if deployment.Name != "infinispan-operator-controller-manager" {
		t.Errorf("the declared deployment is named %q, want the fixture's own name", deployment.Name)
	}
	pod := deployment.Spec.Template.Spec
	if len(pod.Containers) != 1 || pod.Containers[0].Name != "manager" {
		t.Fatalf("the declared containers = %v, want the fixture's single manager", pod.Containers)
	}
	if len(pod.InitContainers) != 0 {
		t.Errorf("the declared init containers = %v, want none", pod.InitContainers)
	}
	container := pod.Containers[0]
	if !equalStrings(container.Args, operatorArgs) {
		t.Errorf("the declared arguments = %q, want the pinned %q", container.Args, operatorArgs)
	}
	env := map[string]string{}
	for _, e := range container.Env {
		env[e.Name] = e.Value
	}
	for _, want := range []string{"WATCH_NAMESPACE", operandVersionsEnv, "POD_NAME"} {
		if _, found := env[want]; !found {
			t.Errorf("the declared container env does not carry %s: %v", want, env)
		}
	}
}

// TestValidateManifestsRefusesDriftedPins pins every slot-and-pin
// binding: the operator slot, the operand map's server pair, the
// version, and the process shape the rollout wait depends on.
func TestValidateManifestsRefusesDriftedPins(t *testing.T) {
	const operatorSlot = "              - name: manager\n                image: "
	cases := []struct {
		name   string
		mutate func(manifests map[string][]byte)
		want   string
	}{
		{
			name: "the operator slot floats by tag",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, operatorSlot+infinispanpins.OperatorImagePin.DigestRef(), operatorSlot+infinispanpins.OperatorImagePin.Floating)
			},
			want: "want exactly the pinned operator image",
		},
		{
			name: "the operator slot carries the server pin's digest — a role swap",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, operatorSlot+infinispanpins.OperatorImagePin.DigestRef(), operatorSlot+infinispanpins.ServerImagePin.DigestRef())
			},
			want: "want exactly the pinned operator image",
		},
		{
			name: "the operand map maps the pinned server version to a foreign digest",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `"image": "`+infinispanpins.ServerImagePin.DigestRef()+`"`, `"image": "quay.io/infinispan/server@sha256:`+strings.Repeat("f", 64)+`"`)
			},
			want: "the pins package records",
		},
		{
			name: "the operand map maps the pinned server version to its floating tag",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `"image": "`+infinispanpins.ServerImagePin.DigestRef()+`"`, `"image": "`+infinispanpins.ServerImagePin.Floating+`"`)
			},
			want: "the pins package records",
		},
		{
			name: "the operand map carries no entry for the pinned server version",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `"upstream-version": "`+infinispanpins.ServerVersion+`"`, `"upstream-version": "0.0.0"`)
			},
			want: "carries no entry for server",
		},
		{
			name: "the operand map is unparseable JSON",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `"image": "`+infinispanpins.ServerImagePin.DigestRef()+`"`, `"image": `)
			},
			want: operandVersionsEnv,
		},
		{
			name: "the operand map resolves through valueFrom",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `                - name: INFINISPAN_OPERAND_VERSIONS
                  value: |-
`+indentJSONMap(fixtureOperandMap())+`                - name: POD_NAME`, `                - name: INFINISPAN_OPERAND_VERSIONS
                  valueFrom:
                    configMapKeyRef:
                      name: infinispan-images
                      key: operand-versions
                - name: POD_NAME`)
			},
			want: "must hold its references as a literal",
		},
		{
			name: "the CSV version drifts from the pin table",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, "version: "+infinispanpins.OperatorVersion, "version: 0.0.0")
			},
			want: "move together",
		},
		{
			name: "a relatedImage floats by tag",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, "  - name: operator\n    image: "+infinispanpins.OperatorImagePin.DigestRef(), "  - name: operator\n    image: "+infinispanpins.OperatorImagePin.Floating)
			},
			want: "not an exact digest-pinned image reference",
		},
		{
			name: "an extra argument rides the operator command line",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, "                - --leader-elect", "                - --leader-elect\n                - --watch-namespace=default")
			},
			want: "want exactly the pinned bundle's",
		},
		{
			name: "a second container rides the deployment",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `                - name: POD_NAME
                  valueFrom:
                    fieldRef:
                      fieldPath: metadata.name
`, `                - name: POD_NAME
                  valueFrom:
                    fieldRef:
                      fieldPath: metadata.name
              - name: sidecar
                image: quay.io/infinispan/operator@sha256:`+strings.Repeat("a", 64)+`
`)
			},
			want: "want exactly the one operator container",
		},
		{
			name: "an init container rides the deployment",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `              containers:
              - name: manager`, `              initContainers:
              - name: init
                image: quay.io/infinispan/operator@sha256:`+strings.Repeat("a", 64)+`
              containers:
              - name: manager`)
			},
			want: "init containers",
		},
		{
			name: "an explicit command overrides the entrypoint",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `                args:
                - operator`, `                command: ["/bin/sh"]
                args:
                - operator`)
			},
			want: "own entrypoint",
		},
		{
			name: "a webhook definition targets a deployment the CSV does not declare",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `  install:
    strategy: deployment`, `  webhookdefinitions:
  - deploymentName: someone-elses
    type: MutatingAdmissionWebhook
  install:
    strategy: deployment`)
			},
			want: "targeting the deployment",
		},
		{
			name: "a webhook definition carries no deploymentName",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `  install:
    strategy: deployment`, `  webhookdefinitions:
  - type: MutatingAdmissionWebhook
  install:
    strategy: deployment`)
			},
			want: "no deploymentName",
		},
		{
			name: "a second deployment rides the CSV",
			mutate: func(m map[string][]byte) {
				mutateCSV(m, `                - name: POD_NAME
                  valueFrom:
                    fieldRef:
                      fieldPath: metadata.name
`, `                - name: POD_NAME
                  valueFrom:
                    fieldRef:
                      fieldPath: metadata.name
      - name: second
        spec:
          template:
            spec:
              containers:
              - name: c
                image: quay.io/infinispan/operator@sha256:`+strings.Repeat("a", 64)+`
`)
			},
			want: "exactly the one operator deployment",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifests := fixtureManifests()
			tc.mutate(manifests)
			_, err := ValidateManifests(manifests)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ValidateManifests = %v, want the refusal naming %q", err, tc.want)
			}
		})
	}
}

func TestValidateManifestsRefusesAShapelessSet(t *testing.T) {
	crdsOnly := fixtureManifests()
	delete(crdsOnly, "infinispan-operator.clusterserviceversion.yaml")
	if _, err := ValidateManifests(crdsOnly); err == nil {
		t.Error("ValidateManifests accepted a manifest set with no ClusterServiceVersion")
	}

	two := fixtureManifests()
	two["second.clusterserviceversion.yaml"] = []byte(fixtureCSV())
	if _, err := ValidateManifests(two); err == nil {
		t.Error("ValidateManifests accepted a manifest set with two ClusterServiceVersions")
	}

	noCRDs := fixtureManifests()
	mutateCSV(noCRDs, `  customresourcedefinitions:
    owned:
    - name: infinispans.infinispan.org
      kind: Infinispan
      version: v1
`, "")
	if _, err := ValidateManifests(noCRDs); err == nil {
		t.Error("ValidateManifests accepted a CSV that owns no CustomResourceDefinitions")
	}

	if _, err := ValidateManifests(map[string][]byte{"broken.yaml": []byte("\t{not yaml")}); err == nil {
		t.Error("ValidateManifests accepted a manifest set whose YAML does not parse")
	}
}

// TestValidateManifestsAcceptsTheCommittedCatalog proves the
// committed content and the pin table are in sync through the whole
// shared validator — the same call the regeneration tool makes on the
// bundle it fetched.
func TestValidateManifestsAcceptsTheCommittedCatalog(t *testing.T) {
	names, raw, err := committedManifests()
	if err != nil {
		t.Fatalf("committedManifests: %v", err)
	}
	if len(names) != 8 {
		t.Fatalf("committed manifests = %d files, want the bundle's 8", len(names))
	}
	validated, err := ValidateManifests(raw)
	if err != nil {
		t.Fatalf("ValidateManifests on the committed catalog: %v", err)
	}
	if validated.Version != infinispanpins.OperatorVersion {
		t.Fatalf("the committed CSV is version %s, the pin records %s", validated.Version, infinispanpins.OperatorVersion)
	}
	if len(validated.Images) != 2 {
		t.Errorf("the committed CSV carries %d running image references, want the operator and server pins", len(validated.Images))
	}
}

func TestCatalogAssembly(t *testing.T) {
	assembled, err := Assemble()
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	docs := decodeJSONDocuments(t, assembled.Stream)
	if len(docs) != 3 {
		t.Fatalf("the catalog renders %d documents, want 3 (package, channel, bundle)", len(docs))
	}
	pkg, channel, bundle := docs[0], docs[1], docs[2]

	if pkg["schema"] != "olm.package" || pkg["name"] != Package || pkg["defaultChannel"] != DefaultChannel {
		t.Errorf("package document = %v, want %s on channel %s", pkg, Package, DefaultChannel)
	}
	if channel["schema"] != "olm.channel" || channel["package"] != Package || channel["name"] != DefaultChannel {
		t.Errorf("channel document = %v, want the %s channel of %s", channel, DefaultChannel, Package)
	}
	entries, _ := channel["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("channel entries = %v, want exactly one (the bundle)", entries)
	}
	entry, _ := entries[0].(map[string]any)

	if bundle["schema"] != "olm.bundle" || bundle["package"] != Package {
		t.Errorf("bundle document = %v, want the %s bundle", bundle, Package)
	}
	if _, carries := bundle["image"]; carries {
		t.Error("the bundle entry carries an image reference — the committed catalog's manifests are inline and nothing should be pulled for the resolution")
	}
	if entry["name"] != bundle["name"] {
		t.Errorf("the channel entry names %v but the bundle is %v — a Subscription resolving the channel head would find nothing", entry["name"], bundle["name"])
	}

	names, _, err := committedManifests()
	if err != nil {
		t.Fatalf("committedManifests: %v", err)
	}
	var gvk, objects int
	properties, _ := bundle["properties"].([]any)
	for _, p := range properties {
		property, _ := p.(map[string]any)
		switch property["type"] {
		case "olm.gvk":
			gvk++
		case "olm.bundle.object":
			objects++
			value, _ := property["value"].(map[string]any)
			data, _ := value["data"].(string)
			decoded, err := base64.StdEncoding.DecodeString(data)
			if err != nil {
				t.Errorf("an olm.bundle.object does not decode from base64: %v", err)
				continue
			}
			if !json.Valid(decoded) {
				t.Error("an olm.bundle.object does not decode as JSON — opm's loader would refuse the catalog")
			}
		}
	}
	if objects != len(names) {
		t.Errorf("inline objects = %d, committed manifests = %d, want one object per manifest", objects, len(names))
	}
	if gvk < 6 {
		t.Errorf("the bundle carries %d olm.gvk properties, want one per owned API the six CRDs publish", gvk)
	}

	related, _ := bundle["relatedImages"].([]any)
	if len(related) != 2 {
		t.Fatalf("the bundle carries %d relatedImages, want the operator and server pins", len(related))
	}
	for _, r := range related {
		image, _ := r.(map[string]any)["image"].(string)
		if !digestRefPattern.MatchString(image) {
			t.Errorf("relatedImage %v is not digest-pinned", r)
		}
	}
}

// The binding gate compares the derived identity across runs, so a
// digest that moved while the bytes stood still would strand every
// converged cluster.
func TestCatalogIsDeterministic(t *testing.T) {
	first, err := Assemble()
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	second, err := Assemble()
	if err != nil {
		t.Fatalf("Assemble (again): %v", err)
	}
	if first.Stream != second.Stream {
		t.Error("Assemble is not deterministic: the same manifests rendered to different bytes")
	}
	if first.StreamSHA256 != second.StreamSHA256 {
		t.Error("Assemble derived different identities from the same bytes")
	}
	digest := sha256.Sum256([]byte(first.Stream))
	if first.StreamSHA256 != hex.EncodeToString(digest[:]) {
		t.Errorf("the assembled identity %q is not the SHA-256 of the assembled stream", first.StreamSHA256)
	}
}

// TestCatalogFitsItsConfigMap pins the size budget: the catalog rides
// one ConfigMap (subPath-mounted as the single served file, the CO
// proof's shape), a ConfigMap object may not exceed 1MiB, and a bump
// that lands within the headroom margin must redesign the delivery —
// the failure belongs to the bump, not to a run on a cluster. The
// assembly itself refuses an oversize stream, so this test proves the
// committed content stays inside the bound.
func TestCatalogFitsItsConfigMap(t *testing.T) {
	assembled, err := Assemble()
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	if err := catalogFitsItsConfigMap(assembled.Stream); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{
		catalogConfigMapLimit,
		catalogConfigMapLimit + 1,
		catalogConfigMapLimit - catalogSizeHeadroom,
		catalogConfigMapLimit - catalogSizeHeadroom + 1,
	} {
		if err := catalogFitsItsConfigMap(strings.Repeat("x", size)); err == nil {
			t.Errorf("catalogFitsItsConfigMap accepted a %d-byte stream, want the refusal", size)
		}
	}
	if err := catalogFitsItsConfigMap(strings.Repeat("x", catalogConfigMapLimit-catalogSizeHeadroom-1)); err != nil {
		t.Errorf("catalogFitsItsConfigMap refused a stream inside the bound and headroom: %v", err)
	}
}

func decodeJSONDocuments(t *testing.T, stream string) []map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stream))
	var docs []map[string]any
	for dec.More() {
		var doc map[string]any
		if err := dec.Decode(&doc); err != nil {
			t.Fatalf("decoding the assembled catalog: %v", err)
		}
		docs = append(docs, doc)
	}
	return docs
}
