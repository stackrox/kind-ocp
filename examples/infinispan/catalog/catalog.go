// Package catalog holds the Infinispan example's committed OLM
// catalog: the pinned OperatorHub community-operators bundle's
// /manifests content, embedded here as committed files with the
// floating image references the pin table records closed to immutable
// digests, the one CSV validator the example's assembly and the
// regeneration tool (tools/pin-infinispan-catalog) share, and the
// assembly that renders the manifests into the file-based-catalog
// stream the example's catalog server exposes.
//
// The bundle entry the assembly emits embeds the manifests inline and
// carries no image reference at all, so OLM resolves the Subscription
// against exactly the bytes committed here. Unlike the Strimzi
// bundle, whose CSV pins every image by digest already, the
// Infinispan CSV ships floating tags: the operator image, its
// containerImage annotation, and the INFINISPAN_OPERAND_VERSIONS map
// of upstream-version → server image. The committed content therefore
// closes to digests what runs on this example's clusters — the
// operator slot and the server image the pinned ServerVersion
// selects — and the validator binds both to their named pins. The
// map's other entries never run here: the recipe's Infinispan CR
// pins spec.version, so those entries are inert content and keep the
// bundle's own spelling.
package catalog

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	goyaml "gopkg.in/yaml.v3"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
)

//go:embed manifests/*.yaml
var catalogManifests embed.FS

// The names of the catalog's published package and channel — the
// pinned bundle's own annotations, so the Subscription cannot drift
// from the catalog. Exported because the example's OLM install names
// them in its CatalogSource and Subscription; the assembly and the
// install read the same constants.
const (
	Package        = "infinispan"
	DefaultChannel = "stable"
)

// operandVersionsEnv is the CSV deployment env carrying the operator's
// upstream-version → server image map: a JSON array of objects, the
// one env whose values are image references. The value must be a
// literal — a valueFrom map is a shape the digest rule cannot read.
const operandVersionsEnv = "INFINISPAN_OPERAND_VERSIONS"

// digestRefPattern matches an exact digest-pinned image reference, the
// only shape a validated CSV may carry in the slots that run.
var digestRefPattern = regexp.MustCompile(`^[^,@=\s]+@sha256:[0-9a-f]{64}$`)

// operatorArgs are the pinned bundle's operator arguments, the shape
// the validator requires exactly: the operator binary's own entrypoint
// runs the container (no command override is declared, and one is
// refused), and every argument beyond this shape is an upstream
// change to revisit, not to forgive.
var operatorArgs = []string{"operator", "--leader-elect"}

// csv is the parsed shape of the bundle's ClusterServiceVersion — the
// fields the validator and the assembly read. The install deployments
// parse into the API's own types, the typed shape OLM renders the
// operator Deployment from; the webhook definitions carry the
// deployment names OLM provisions certificate Secrets for.
type csv struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Version string `json:"version"`
		Install struct {
			Spec struct {
				Deployments []DeploymentSpec `json:"deployments"`
			} `json:"spec"`
		} `json:"install"`
		CustomResourceDefinitions struct {
			Owned []CRD `json:"owned"`
		} `json:"customresourcedefinitions"`
		RelatedImages      []RelatedImage `json:"relatedImages"`
		WebhookDefinitions []struct {
			DeploymentName string `json:"deploymentName"`
		} `json:"webhookdefinitions"`
		APIServiceDefinitions struct {
			Owned []struct {
				DeploymentName string `json:"deploymentName"`
			} `json:"owned"`
		} `json:"apiservicedefinitions"`
	} `json:"spec"`
}

// CRD is one CustomResourceDefinition the CSV owns. The Infinispan
// CSV names each by its plural resource (for example
// "infinispans.infinispan.org"); Group derives from it, the part
// after the first label.
type CRD struct {
	Name    string `yaml:"name"`
	Kind    string `yaml:"kind"`
	Version string `yaml:"version"`
}

// Group returns the API group a CRD entry's name carries.
func (c CRD) Group() string {
	_, group, _ := strings.Cut(c.Name, ".")
	return group
}

// RelatedImage is one named image reference the CSV carries.
type RelatedImage struct {
	Name  string `json:"name" yaml:"name"`
	Image string `json:"image" yaml:"image"`
}

// DeploymentSpec is one install-strategy deployment the CSV declares:
// the name OLM creates it under, and the pod template spec in the
// Kubernetes API's own types — the runtime inputs OLM renders from
// this declaration (its one fixed env addition aside), so a difference
// on the live operator Deployment is an injected override.
type DeploymentSpec struct {
	Name string `json:"name"`
	// Spec is the deployment spec exactly as the CSV declares it.
	Spec appsv1.DeploymentSpec `json:"spec"`
}

// Validated is the manifest set's single ClusterServiceVersion after
// validation: the identity the resolution wait requires, the image
// references the regeneration tool verifies multi-arch, the owned APIs
// the catalog assembly renders, the install-strategy deployment OLM
// creates — the name the rollout wait polls and the declared pod
// template spec whose runtime inputs the rollout proof compares
// against the live operator Deployment — and the deployment names the
// CSV's webhook and owned-API-service definitions target, for which
// OLM provisions certificate Secrets and injects their volumes and
// mounts. Every image reference it carries in a slot that runs is an
// exact digest reference.
type Validated struct {
	Name            string
	Version         string
	Images          []string
	Deployments     []DeploymentSpec
	OwnedCRDs       []CRD
	RelatedImages   []RelatedImage
	CertDeployments []string
}

// NeedsCertVolumes reports whether OLM provisions certificate volumes
// for one CSV-declared deployment: the pinned OLM appends its two
// fixed cert volumes and mounts to every deployment its webhook or
// owned-API-service definitions name.
func (v Validated) NeedsCertVolumes(deployment string) bool {
	for _, name := range v.CertDeployments {
		if name == deployment {
			return true
		}
	}
	return false
}

// ValidateManifests finds a manifest set's single
// ClusterServiceVersion, parses it, and validates it against the pins
// package: one without identity or version, one whose version
// disagrees with the pins package (the committed content and the pin
// table must move together), one that owns no
// CustomResourceDefinitions (OLM's resolver needs the provided APIs),
// one whose operator deployment is not exactly the pinned bundle's
// process shape (a nonempty deployment list, no init containers, the
// one operator container, the image's own entrypoint, the pinned
// arguments, and the operator slot carrying exactly the operator
// pin's digest), one whose operand-version map does not carry the
// pins package's server pair, or one whose running image references
// are not exact digest references. The example's assembly and the
// regeneration tool call the same function, so the committed catalog,
// the tool's output, and the pin table cannot drift apart.
func ValidateManifests(manifests map[string][]byte) (*Validated, error) {
	var csvName string
	for name, content := range manifests {
		var doc struct {
			Kind string `yaml:"kind"`
		}
		if err := goyaml.Unmarshal(content, &doc); err != nil {
			return nil, fmt.Errorf("parsing %s as YAML: %w", name, err)
		}
		if doc.Kind == "ClusterServiceVersion" {
			if csvName != "" {
				return nil, fmt.Errorf("the manifest set carries two ClusterServiceVersions: %s and %s", csvName, name)
			}
			csvName = name
		}
	}
	if csvName == "" {
		return nil, errors.New("the manifest set carries no ClusterServiceVersion")
	}
	var parsed csv
	if err := sigsyaml.Unmarshal(manifests[csvName], &parsed); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", csvName, err)
	}
	if parsed.Metadata.Name == "" || parsed.Spec.Version == "" {
		return nil, fmt.Errorf("%s carries no metadata.name or no spec.version", csvName)
	}
	if parsed.Spec.Version != infinispanpins.OperatorVersion {
		return nil, fmt.Errorf("%s is version %s, but the pins package records %s — the pin table and the bundle must move together (make pin-infinispan-catalog regenerates the committed manifests)", csvName, parsed.Spec.Version, infinispanpins.OperatorVersion)
	}
	if len(parsed.Spec.CustomResourceDefinitions.Owned) == 0 {
		return nil, fmt.Errorf("%s owns no CustomResourceDefinitions — OLM's resolver needs the provided APIs", csvName)
	}

	images, err := pinnedOperatorDeployment(parsed)
	if err != nil {
		return nil, err
	}
	for _, ri := range parsed.Spec.RelatedImages {
		if !digestRefPattern.MatchString(ri.Image) {
			return nil, fmt.Errorf("%s names the related image %q, not an exact digest-pinned image reference", csvName, ri.Image)
		}
		images = append(images, ri.Image)
	}

	// The deployment names OLM provisions certificate Secrets for: the
	// webhooks and owned API services name them, and the rollout
	// proof's expected side models OLM's fixed cert-volume injections
	// for exactly these. A definition naming a deployment the CSV does
	// not declare is a broken bundle — OLM would never resolve it.
	declared := make(map[string]bool, len(parsed.Spec.Install.Spec.Deployments))
	for _, d := range parsed.Spec.Install.Spec.Deployments {
		declared[d.Name] = true
	}
	var certDeployments []string
	for _, wd := range parsed.Spec.WebhookDefinitions {
		if wd.DeploymentName == "" {
			return nil, fmt.Errorf("%s declares a webhook definition with no deploymentName — OLM would never resolve it", csvName)
		}
		if !declared[wd.DeploymentName] {
			return nil, fmt.Errorf("%s declares a webhook definition targeting the deployment %q it does not declare", csvName, wd.DeploymentName)
		}
		certDeployments = append(certDeployments, wd.DeploymentName)
	}
	for _, ad := range parsed.Spec.APIServiceDefinitions.Owned {
		if ad.DeploymentName == "" {
			return nil, fmt.Errorf("%s declares an owned API service with no deploymentName — OLM would never resolve it", csvName)
		}
		if !declared[ad.DeploymentName] {
			return nil, fmt.Errorf("%s declares an owned API service targeting the deployment %q it does not declare", csvName, ad.DeploymentName)
		}
		certDeployments = append(certDeployments, ad.DeploymentName)
	}

	return &Validated{
		Name:            parsed.Metadata.Name,
		Version:         parsed.Spec.Version,
		Images:          images,
		Deployments:     parsed.Spec.Install.Spec.Deployments,
		OwnedCRDs:       parsed.Spec.CustomResourceDefinitions.Owned,
		RelatedImages:   parsed.Spec.RelatedImages,
		CertDeployments: certDeployments,
	}, nil
}

// pinnedOperatorDeployment refuses a CSV whose operator deployments
// are not exactly the pinned bundle's process shape, then checks and
// collects each deployment's running image references in the same
// pass. The whole shape is the check, not only the image slot's
// presence, because the pinned OLM renders the CSV's declared pod
// spec verbatim — every field the argument predicate never reads is a
// way to run unreviewed code that rolls out without failing the wait:
// a second container, an init container, an explicit command, an
// extra argument, or an env entry the pinned bundle does not declare.
// The operator slot carries the operator pin, not any digest the
// rewrite table records, so a role swap (the server image's digest in
// the operator slot) is a refusal here, not a silently wrong binary.
func pinnedOperatorDeployment(parsed csv) ([]string, error) {
	deployments := parsed.Spec.Install.Spec.Deployments
	if len(deployments) != 1 {
		return nil, fmt.Errorf("the CSV declares %d install deployments, want exactly the one operator deployment the pinned bundle carries — the operator process is the only process this example has reviewed, and the rollout proof compares that one deployment's runtime inputs; an upstream change to revisit, not to forgive (make pin-infinispan-catalog regenerates the committed manifests)", len(deployments))
	}
	d := deployments[0]
	if d.Name == "" {
		return nil, errors.New("the CSV declares a deployment with no name — the rollout wait would poll nothing")
	}
	pod := d.Spec.Template.Spec
	if len(pod.InitContainers) != 0 {
		return nil, fmt.Errorf("the CSV's deployment %s declares %d init containers, want none — a restartable one (restartPolicy Always) runs beside the operator without stalling the rollout; an upstream change to revisit, not to forgive (make pin-infinispan-catalog regenerates the committed manifests)", d.Name, len(pod.InitContainers))
	}
	if len(pod.Containers) != 1 {
		return nil, fmt.Errorf("the CSV's deployment %s declares %d containers, want exactly the one operator container the pinned bundle carries; an upstream change to revisit, not to forgive (make pin-infinispan-catalog regenerates the committed manifests)", d.Name, len(pod.Containers))
	}
	c := pod.Containers[0]
	if c.Name == "" {
		return nil, fmt.Errorf("the CSV's deployment %s declares a nameless container — the rollout proof keys containers by name", d.Name)
	}
	if len(c.Command) != 0 {
		return nil, fmt.Errorf("the %s container of the CSV's deployment %s carries an explicit command, want the pinned image's own entrypoint; an upstream change to revisit, not to forgive (make pin-infinispan-catalog regenerates the committed manifests)", c.Name, d.Name)
	}
	if len(c.Args) != len(operatorArgs) || !equalStrings(c.Args, operatorArgs) {
		return nil, fmt.Errorf("the %s container of the CSV's deployment %s carries the arguments %q, want exactly the pinned bundle's %q; an upstream change to revisit, not to forgive (make pin-infinispan-catalog regenerates the committed manifests)", c.Name, d.Name, c.Args, operatorArgs)
	}
	if c.Image != infinispanpins.OperatorImagePin.DigestRef() {
		return nil, fmt.Errorf("the %s container of the CSV's deployment %s carries %q, want exactly the pinned operator image %s — the slot carries the operator pin, not any digest the rewrite table records, so a server digest here would run the server as the operator", c.Name, d.Name, c.Image, infinispanpins.OperatorImagePin.DigestRef())
	}
	images := []string{c.Image}

	serverRef, err := operandVersions(c.Env)
	if err != nil {
		return nil, err
	}
	images = append(images, serverRef)
	return images, nil
}

// operandVersions reads and validates the operator's operand-version
// map — the one image-carrying env — and returns the server image the
// pins package's ServerVersion selects, the one entry this example's
// clusters ever pull. The map is the JSON array of
// {"upstream-version", "image"} objects the operator parses; a value
// resolved through valueFrom, an unparseable body, or a map missing
// the pinned pair is refused. The other entries stay as the bundle
// ships them (floating tags included): the recipe's Infinispan CR
// pins spec.version, so no other entry is ever pulled, and rewriting
// them would pin digests this example neither runs nor re-verifies.
func operandVersions(envs []corev1.EnvVar) (string, error) {
	for _, env := range envs {
		if env.Name != operandVersionsEnv {
			continue
		}
		if env.ValueFrom != nil {
			return "", fmt.Errorf("the %s env of the CSV's deployment resolves its value through valueFrom — the map must hold its references as a literal, where the pin rule can read them", operandVersionsEnv)
		}
		var entries []struct {
			Version string `json:"upstream-version"`
			Image   string `json:"image"`
		}
		if err := json.Unmarshal([]byte(env.Value), &entries); err != nil {
			return "", fmt.Errorf("parsing the %s env of the CSV's deployment as the operator's JSON map: %w", operandVersionsEnv, err)
		}
		for _, entry := range entries {
			if entry.Version == "" || entry.Image == "" {
				return "", fmt.Errorf("the %s env of the CSV's deployment carries an entry without an upstream-version or an image", operandVersionsEnv)
			}
			if entry.Version == infinispanpins.ServerVersion {
				if entry.Image != infinispanpins.ServerImagePin.DigestRef() {
					return "", fmt.Errorf("the %s env of the CSV's deployment maps server %s to %q, but the pins package records %s — move the server image pin with the bundle", operandVersionsEnv, infinispanpins.ServerVersion, entry.Image, infinispanpins.ServerImagePin.DigestRef())
				}
				return entry.Image, nil
			}
		}
		return "", fmt.Errorf("the %s env of the CSV's deployment carries no entry for server %s — move the server version pin with the bundle", operandVersionsEnv, infinispanpins.ServerVersion)
	}
	return "", fmt.Errorf("the CSV's deployment carries no %s env — the operator would have no server images to deploy", operandVersionsEnv)
}

// equalStrings reports whether two argument slices are equal.
func equalStrings(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return len(a) == len(b)
}

// Assembled is the committed catalog after one assembly: the
// file-based-catalog stream the example's catalog server delivers,
// the stream's SHA-256 — the content identity the delivery binds into
// the catalog server pod's immutable spec and the install's binding
// gate compares against a reused server — and the validated CSV the
// same assembly validated: the identity the install's resolution wait
// requires and the Deployment names its rollout wait polls. One
// assembly carries all of them, so the delivery and the waits cannot
// drift apart.
type Assembled struct {
	Stream       string
	StreamSHA256 string
	CSV          Validated
}

// Assemble assembles the committed catalog once. The bundle entry
// embeds every manifest inline and carries no image: inline objects
// are what OLM installs, so nothing is pulled for the resolution. The
// output is deterministic, and the shared validator has already bound
// the CSV's version and image references to the pins package. The
// returned identity (the stream's SHA-256) is derived from the same
// bytes, so a cluster's delivery can be bound to exactly what this
// run assembled.
func Assemble() (*Assembled, error) {
	names, raw, err := committedManifests()
	if err != nil {
		return nil, err
	}
	validated, err := ValidateManifests(raw)
	if err != nil {
		return nil, err
	}

	// The properties OLM's resolver reads: package identity, one GVK
	// per owned API, one inline object per manifest file — each
	// manifest encoded as canonical JSON, the encoding the catalog
	// embeds.
	properties := []catalogProperty{{
		Type: "olm.package",
		Value: map[string]any{
			"packageName": Package,
			"version":     validated.Version,
		},
	}}
	for _, owned := range validated.OwnedCRDs {
		properties = append(properties, catalogProperty{
			Type: "olm.gvk",
			Value: map[string]any{
				"group":   owned.Group(),
				"kind":    owned.Kind,
				"version": owned.Version,
			},
		})
	}
	for _, name := range names {
		var value any
		if err := goyaml.Unmarshal(raw[name], &value); err != nil {
			return nil, fmt.Errorf("parsing the committed manifest %s: %w", name, err)
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("encoding the committed manifest %s as JSON: %w", name, err)
		}
		properties = append(properties, catalogProperty{
			Type:  "olm.bundle.object",
			Value: map[string]any{"data": base64.StdEncoding.EncodeToString(encoded)},
		})
	}

	catalog := []catalogDocument{
		{
			Schema:         "olm.package",
			Name:           Package,
			DefaultChannel: DefaultChannel,
		},
		{
			Schema:  "olm.channel",
			Name:    DefaultChannel,
			Package: Package,
			// One entry, no replaces: the entry is the channel's head
			// by construction, and a fresh resolution installs it.
			Entries: []catalogChannelEntry{{Name: validated.Name}},
		},
		{
			Schema:        "olm.bundle",
			Name:          validated.Name,
			Package:       Package,
			Properties:    properties,
			RelatedImages: bundleRelatedImages(validated),
		},
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	for _, doc := range catalog {
		if err := enc.Encode(doc); err != nil {
			return nil, fmt.Errorf("encoding the catalog's %s document: %w", doc.Schema, err)
		}
	}
	stream := b.String()
	// The delivery bound is part of the assembly, not only the tests:
	// a stream that cannot ride its ConfigMap fails here, before
	// anything is applied to a cluster.
	if err := catalogFitsItsConfigMap(stream); err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(stream))
	return &Assembled{Stream: stream, StreamSHA256: hex.EncodeToString(digest[:]), CSV: *validated}, nil
}

// bundleRelatedImages names every image the bundle entry records:
// the running references the validator collected, deduplicated, in
// order — all digest references.
func bundleRelatedImages(validated *Validated) []RelatedImage {
	var out []RelatedImage
	seen := map[string]bool{}
	for _, image := range validated.Images {
		if seen[image] {
			continue
		}
		seen[image] = true
		out = append(out, RelatedImage{Image: image})
	}
	return out
}

// committedManifests reads every committed manifest file and its
// bytes, keyed by file name in a stable order.
func committedManifests() (names []string, raw map[string][]byte, err error) {
	entries, err := catalogManifests.ReadDir("manifests")
	if err != nil {
		return nil, nil, fmt.Errorf("listing the committed catalog manifests: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		names = append(names, "manifests/"+entry.Name())
	}
	if len(names) == 0 {
		return nil, nil, errors.New("the committed catalog carries no manifests")
	}
	sort.Strings(names)
	raw = make(map[string][]byte, len(names))
	for _, name := range names {
		content, err := catalogManifests.ReadFile(name)
		if err != nil {
			return nil, nil, fmt.Errorf("reading the committed manifest %s: %w", name, err)
		}
		raw[name] = content
	}
	return names, raw, nil
}

// catalogConfigMapLimit is the delivery bound for the assembled
// catalog: the stream rides one ConfigMap (subPath-mounted as the
// single served file), and a ConfigMap object may not exceed 1 MiB.
// The size test fails a bump that approaches the cap, so the delivery
// design is revisited at the moment it matters, not mid-run (see the
// design record).
const catalogConfigMapLimit = 1024 * 1024

// catalogSizeHeadroom is how far from the ConfigMap limit the size
// test demands the assembled catalog stay: a bump that lands within
// this margin of the cap must redesign the delivery, not discover the
// API server's refusal on a cluster.
const catalogSizeHeadroom = 64 * 1024

// catalogFitsItsConfigMap reports whether the assembled stream stays
// inside one ConfigMap with the demanded headroom.
func catalogFitsItsConfigMap(catalog string) error {
	if len(catalog) >= catalogConfigMapLimit {
		return fmt.Errorf("the assembled catalog is %d bytes, at or beyond a ConfigMap's %d-byte limit — redesign the delivery", len(catalog), catalogConfigMapLimit)
	}
	if len(catalog) >= catalogConfigMapLimit-catalogSizeHeadroom {
		return fmt.Errorf("the assembled catalog is %d bytes, within %d bytes of a ConfigMap's %d-byte limit — leave headroom or redesign the delivery", len(catalog), catalogSizeHeadroom, catalogConfigMapLimit)
	}
	return nil
}

// catalogProperty is one FBC property: a type and its JSON value.
type catalogProperty struct {
	Type  string         `json:"type"`
	Value map[string]any `json:"value"`
}

// catalogChannelEntry is one channel entry.
type catalogChannelEntry struct {
	Name string `json:"name"`
}

// catalogDocument is one FBC document; the assembled catalog is the
// three of them concatenated, the format operator tooling reads.
type catalogDocument struct {
	Schema string `json:"schema"`

	// olm.package
	Name           string `json:"name,omitempty"`
	DefaultChannel string `json:"defaultChannel,omitempty"`

	// olm.channel
	Package string                `json:"package,omitempty"`
	Entries []catalogChannelEntry `json:"entries,omitempty"`

	// olm.bundle
	Properties    []catalogProperty `json:"properties,omitempty"`
	RelatedImages []RelatedImage    `json:"relatedImages,omitempty"`
}
