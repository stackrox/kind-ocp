// Package olm implements the olm layer: it installs upstream OLM
// (operator-framework) from a pinned release onto the cluster.
//
// The release fetch is pinned twice: the version selects the release,
// and both of the release's manifest files are verified against
// reviewed SHA-256 digests before anything is decoded or applied —
// GitHub release assets are mutable under a tag, and these are the
// bytes applied with cluster-admin credentials. The default release is
// verified against a compiled table of reviewed digests; an overridden
// version has no compiled review, so its settings must carry the
// digests (crdManifestsDigest and olmManifestsDigest) — an override
// without them is a settings error, never an unverified install. The
// release ships two floating image references, which Apply closes: the
// catalog-operator's --configmapServerImage is replaced with the pinned
// configmapRegistryImage setting, and the operatorhubio-catalog
// CatalogSource (the public community catalog, which nothing kind-ocp
// targets consumes) is dropped rather than pinned. The release's other
// image-carrying arguments (--opmImage, --util-image) it pins itself,
// and only bundle-unpack jobs pull them — nothing kind-ocp targets
// runs one (the monitoring catalog serves its manifests inline), so no
// setting exists for them.
//
// Settings (`layers.olm`, all optional): version (default v0.46.0),
// configmapRegistryImage, operatorImage (a mirror override: host and
// repository changeable, the digest must stay the release's own
// operator image's — the compiled DefaultOperatorImage digest for the
// default version, the verified manifest's otherwise; the release runs
// that image in the two operator Deployments and in the packageserver
// CSV's install strategy, and the rewrite reaches all of them), and —
// for a non-default version only — the two manifest digests.
// crdManifestsFile/olmManifestsFile (both or neither, absolute paths)
// deliver the release's two manifests from local files instead of the
// release host — the air-gapped path: the bytes answer to the same
// digest table a fetch does, so a local file delivers reviewed bytes
// or fails closed. Waits are bounded by fixed budgets, not settings
// (AC-3.1).
package olm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes"

	"github.com/stackrox/kind-ocp/internal/kube"
	"github.com/stackrox/kind-ocp/layers"
)

// Name is the layer's stable identifier.
const Name = "olm"

const (
	// DefaultVersion is the OLM release kind-ocp installs by default.
	// Whichever release runs, its two manifest files are verified against
	// reviewed SHA-256 digests before anything is applied: the default
	// against the compiled table (ReviewedReleaseDigests), an override
	// against the crdManifestsDigest and olmManifestsDigest settings,
	// which the override must carry.
	DefaultVersion = "v0.46.0"

	// DefaultConfigmapRegistryImage is the pin for the one image
	// reference the OLM release leaves floating: the catalog-operator's
	// --configmapServerImage. The tag is the operator-registry version
	// this OLM release pins in its go.mod. Upstream publishes no arm64
	// build of this image at any tag, but nothing kind-ocp targets uses
	// ConfigMap-based CatalogSources.
	DefaultConfigmapRegistryImage = "quay.io/operator-framework/configmap-operator-registry:v1.73.0@sha256:c59709eaadcb33651b7753399532cc636788394023383b54dffc166631627f54"

	// DefaultOperatorImage is the operator image the default release's
	// olm.yaml pins in every Deployment Apply waits on. It is a compiled
	// mirror of the verified release's bytes: reviewedReleaseDigests
	// freezes the manifests, and this pin must name the image those
	// manifests carry — bump it together with DefaultVersion and the
	// reviewed digests.
	DefaultOperatorImage = "quay.io/operator-framework/olm@sha256:4404599eb7b7736bdbd0f36260a60599f32acb6edeaf7d0c54bb10b36619e5fe"

	crdsManifest = "crds.yaml"
	olmManifest  = "olm.yaml"
)

// defaultCatalogSource is the release's public community catalog, the
// CatalogSource Apply drops (see the package doc).
const defaultCatalogSource = "operatorhubio-catalog"

// releaseBaseURL is the GitHub release-asset prefix every OLM manifest
// fetch starts from; the fetch is then redirected to a release asset
// host, the only additional destination the redirect policy reviews.
const releaseBaseURL = "https://github.com/operator-framework/operator-lifecycle-manager/releases/download"

// releaseAssetHosts is the reviewed redirect set for the release fetch:
// github.com serves the asset from
// release-assets.githubusercontent.com, whose URLs carry a signed query —
// a hop anywhere else is refused before its request exists.
var releaseAssetHosts = []string{"release-assets.githubusercontent.com"}

// The release's operator Deployments, in the olm namespace: facts of the
// release, not configuration.
const (
	operatorNamespace     = "olm"
	olmOperatorDeployment = "olm-operator"
	catalogDeployment     = "catalog-operator"

	// OLM renders this Deployment from the release's CSV, never this
	// code; the operatorImage wait polls it (waitForPackageServerImage).
	packageServerDeployment = "packageserver"
)

// operatorsAPI is the API group/version installing OLM provides; Verify
// checks the server serves it.
const operatorsAPI = "operators.coreos.com/v1alpha1"

// fetchTimeout bounds one manifest download.
const fetchTimeout = 2 * time.Minute

// Wait budgets: fixed constants, not settings (AC-3.1).
const (
	// crdEstablishedTimeout bounds the wait for the release's CRDs to
	// reach Established after they are applied.
	crdEstablishedTimeout = 2 * time.Minute

	// rolloutTimeout bounds each operator Deployment's rollout wait in
	// Apply and each of Verify's reads.
	rolloutTimeout = 10 * time.Minute
)

// versionPattern matches an OLM release tag: v-prefixed semver with an
// optional pre-release suffix. Anything else — a floating "latest", a
// path-injecting "../x" — is rejected when the URL is built, instead of
// surfacing as a 404 or a URL pointing somewhere else at fetch time.
var versionPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

// settings is the olm layer's resolved configuration: the two pins and,
// for an overridden version, the digests its manifests are verified
// against. Unset keys keep the defaults.
type settings struct {
	Version                string `yaml:"version"`
	ConfigmapRegistryImage string `yaml:"configmapRegistryImage"`
	OperatorImage          string `yaml:"operatorImage"`
	CrdManifestsDigest     string `yaml:"crdManifestsDigest"`
	OlmManifestsDigest     string `yaml:"olmManifestsDigest"`
	CrdManifestsFile       string `yaml:"crdManifestsFile"`
	OlmManifestsFile       string `yaml:"olmManifestsFile"`
}

func defaultSettings() settings {
	return settings{
		Version:                DefaultVersion,
		ConfigmapRegistryImage: DefaultConfigmapRegistryImage,
	}
}

func decodeSettings(env layers.Env) (settings, error) {
	s := defaultSettings()
	if err := env.DecodeSettings(Name, &s); err != nil {
		return settings{}, err
	}
	if _, err := releaseManifestURL(s.Version, crdsManifest); err != nil {
		return settings{}, err
	}
	if s.ConfigmapRegistryImage == "" {
		return settings{}, errors.New("configmapRegistryImage must be a non-empty image reference")
	}
	if err := s.validateOperatorImage(); err != nil {
		return settings{}, err
	}
	if err := s.validateDigests(); err != nil {
		return settings{}, err
	}
	if err := s.validateLocalManifests(); err != nil {
		return settings{}, err
	}
	return s, nil
}

const operatorImageKey = "layers.olm.operatorImage"

// validateOperatorImage checks the operatorImage override's shape at
// plan time, and — against the compiled mirror — its digest when the
// version is the default. A non-default release's operator digest is
// known only from its own verified manifest, so the digest comparison
// waits for the reads that verify those bytes: the preflight's
// override image lookup and Apply.
func (s settings) validateOperatorImage() error {
	if s.OperatorImage == "" {
		return nil
	}
	if s.Version == DefaultVersion {
		return layers.ValidateMirrorImage(operatorImageKey, s.OperatorImage, DefaultOperatorImage)
	}
	return layers.ValidateDigestPinnedRef(operatorImageKey, s.OperatorImage)
}

// digestPattern matches a bare SHA-256 digest: 64 lowercase hex
// characters, the shape the verification compares.
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// validateDigests keeps an explicitly selected version reproducible: a
// non-default release must carry reviewed digests for both manifest
// files, and the default release must not (it keeps the compiled,
// reviewed table). Plan-time validation, pure: the bytes are compared
// only when they are fetched at apply time.
func (s settings) validateDigests() error {
	if s.Version == DefaultVersion {
		if s.CrdManifestsDigest != "" || s.OlmManifestsDigest != "" {
			return fmt.Errorf("layers.olm.crdManifestsDigest/olmManifestsDigest are only valid with a non-default version: %s is verified against the compiled reviewed table — drop the digest settings or set version to a non-default release", DefaultVersion)
		}
		return nil
	}
	if s.CrdManifestsDigest == "" || s.OlmManifestsDigest == "" {
		return fmt.Errorf("OLM %s: an overridden version requires reviewed sha256 digests for both release manifests — set layers.olm.crdManifestsDigest and layers.olm.olmManifestsDigest to the digests of the release's %s and %s, or drop the version override (the default %s is verified against the compiled table)",
			s.Version, crdsManifest, olmManifest, DefaultVersion)
	}
	for _, d := range []struct{ key, digest string }{
		{"crdManifestsDigest", s.CrdManifestsDigest},
		{"olmManifestsDigest", s.OlmManifestsDigest},
	} {
		if !digestPattern.MatchString(d.digest) {
			return fmt.Errorf("layers.olm.%s must be a sha256 digest (64 lowercase hex characters), got %q", d.key, d.digest)
		}
	}
	return nil
}

// manifestDigests returns the digest table the fetched release bytes are
// verified against: the settings' reviewed digests for an overridden
// version, the compiled table for the default.
func (s settings) manifestDigests() map[string]string {
	if s.Version != DefaultVersion {
		return map[string]string{
			crdsManifest: s.CrdManifestsDigest,
			olmManifest:  s.OlmManifestsDigest,
		}
	}
	return reviewedReleaseDigests
}

// validateLocalManifests keeps the local-delivery override a pair and
// absolute: one file without the other would fetch the missing half
// from the public release host — the exact egress an air-gapped create
// must not make — and a relative path would resolve against whatever
// directory create runs in. Plan-time validation, pure: the bytes are
// read and verified at preflight and apply time.
func (s settings) validateLocalManifests() error {
	if (s.CrdManifestsFile == "") != (s.OlmManifestsFile == "") {
		return fmt.Errorf("layers.olm.crdManifestsFile/olmManifestsFile must be set together: the release's %s and %s come from one source — set both to local files, or drop both to fetch the pinned release", crdsManifest, olmManifest)
	}
	for _, f := range []struct{ key, path string }{
		{"crdManifestsFile", s.CrdManifestsFile},
		{"olmManifestsFile", s.OlmManifestsFile},
	} {
		if f.path != "" && !filepath.IsAbs(f.path) {
			return fmt.Errorf("layers.olm.%s must be an absolute path, got %q", f.key, f.path)
		}
	}
	return nil
}

// The OR is safe: decodeSettings refuses the one-key shape.
func (s settings) localManifests() bool {
	return s.CrdManifestsFile != "" || s.OlmManifestsFile != ""
}

func (s settings) localManifestPath(file string) string {
	switch file {
	case crdsManifest:
		return s.CrdManifestsFile
	case olmManifest:
		return s.OlmManifestsFile
	}
	return ""
}

func readLocalManifest(s settings, file string) ([]byte, error) {
	path := s.localManifestPath(file)
	want, ok := s.manifestDigests()[file]
	if !ok {
		return nil, fmt.Errorf("OLM %s has no reviewed digest for %s; the release layout changed — revisit the olm layer's release pins", s.Version, file)
	}
	body, err := readLocalFile(path)
	if err != nil {
		return nil, fmt.Errorf("OLM %s %s: reading the local file %s (want sha256:%s): %w", s.Version, file, path, want, err)
	}
	if sha256Hex(body) != want {
		// The digest of what was read stays out of the error: the
		// configured path may name any file the caller can read, and a
		// refusal in shared logs must not fingerprint it.
		return nil, fmt.Errorf("the local %s: OLM %s %s does not match its reviewed digest: want sha256:%s", path, s.Version, file, want)
	}
	return body, nil
}

// readLocalFile reads one configured manifest file under the fetch
// path's byte cap. The regular-file check runs against the opened file,
// not the path — the path could be swapped between a stat and the open;
// the opened file cannot.
func readLocalFile(path string) ([]byte, error) {
	f, err := openLocalFile(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file (mode %s)", path, info.Mode())
	}
	// One byte past the bound distinguishes "at the bound" from "over
	// it" without a second read.
	b, err := io.ReadAll(io.LimitReader(f, kube.MaxManifestBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > kube.MaxManifestBytes {
		return nil, fmt.Errorf("%s exceeds the %d-byte manifest cap", path, kube.MaxManifestBytes)
	}
	return b, nil
}

// releaseManifestURL builds the download URL for one file of an OLM
// release and validates the version (see versionPattern).
func releaseManifestURL(version, file string) (string, error) {
	if !versionPattern.MatchString(version) {
		return "", fmt.Errorf("invalid OLM version %q: must be a release tag like %q", version, DefaultVersion)
	}
	return fmt.Sprintf("%s/%s/%s", releaseBaseURL, version, file), nil
}

// Layer installs upstream OLM. It is stateless; construct once.
type Layer struct{}

// Name returns "olm".
func (Layer) Name() string { return Name }

// ValidateSettings checks the layer's section at plan time through the
// same decode Apply runs.
func (Layer) ValidateSettings(env layers.Env) error {
	_, err := decodeSettings(env)
	return err
}

// preflightFetchWindow bounds the preflight's fetch of an overridden
// release's manifest, alongside the caller's context. Shorter than
// Apply's fetchRetryWindow: a preflight that cannot read the release is
// advisory, while a healthy fetch is single-digit seconds.
const preflightFetchWindow = 30 * time.Second

// PinnedImages returns the layer's resolved registry images for
// create's digest preflight: the operator image the release's
// Deployments run — the operatorImage override where configured, the
// compiled mirror for the default release. A non-default release's
// images ride its own verified olm.yaml, fetched through the caller's
// context and verified against the settings' reviewed digest before
// the Deployment images are read out. The configmap-registry image
// stays out: no built-in target creates a ConfigMap-based
// CatalogSource, so a create never pulls it. Locally delivered
// manifests are verified here too: a configured file that is missing
// or fails its digest is a certain failure, and the preflight's job is
// refusing those before anything is provisioned — local reads, no
// egress.
func (Layer) PinnedImages(ctx context.Context, env layers.Env) ([]layers.PinnedImage, error) {
	s, err := decodeSettings(env)
	if err != nil {
		return nil, err
	}
	if s.localManifests() {
		// The non-default version's olm.yaml gets its one verified read
		// from the override image lookup below; the default release has
		// no such read, so this loop verifies both of its files.
		files := []string{crdsManifest}
		if s.Version == DefaultVersion {
			files = append(files, olmManifest)
		}
		for _, file := range files {
			if _, err := readLocalManifest(s, file); err != nil {
				return nil, err
			}
		}
	}
	if s.Version == DefaultVersion {
		ref := DefaultOperatorImage
		if s.OperatorImage != "" {
			ref = s.OperatorImage
		}
		return []layers.PinnedImage{{Ref: ref}}, nil
	}
	refs, err := overrideReleaseImages(ctx, env.Log, http.DefaultTransport, s)
	if err != nil {
		return nil, err
	}
	out := make([]layers.PinnedImage, 0, len(refs))
	for _, ref := range refs {
		out = append(out, layers.PinnedImage{Ref: ref})
	}
	return out, nil
}

// overrideReleaseImages reads the selected non-default release's
// Deployment images out of its own verified olm.yaml — the compiled
// mirror belongs to the default release alone — and applies the
// operatorImage override to them. A fetch failure is advisory (no
// probe targets; Apply refetches with its own bounds); a digest
// mismatch of the fetched bytes, a decode failure of verified bytes,
// or an operatorImage override that does not carry the release's own
// operator digest is a deterministic settings mistake and refuses the
// create. transport is the injection point the unit tests replay
// fixtures through.
func overrideReleaseImages(ctx context.Context, log *slog.Logger, transport http.RoundTripper, s settings) ([]string, error) {
	var body []byte
	var source string
	if path := s.localManifestPath(olmManifest); path != "" {
		b, err := readLocalManifest(s, olmManifest)
		if err != nil {
			return nil, err
		}
		body, source = b, path
	} else {
		url, err := releaseManifestURL(s.Version, olmManifest)
		if err != nil {
			// decodeSettings already validated the version; guard anyway.
			return nil, err
		}
		fetched, err := fetchManifestWithRetry(ctx, transport, url, preflightFetchWindow, fetchRetryInterval)
		if err != nil {
			if log != nil {
				log.Warn("could not read the selected OLM release's manifest at preflight; skipping its image probe (Apply refetches with its own bounds)",
					"version", s.Version, "reason", preflightFetchReason(err))
			}
			return nil, nil
		}
		if err := verifyReviewedDigest(s.manifestDigests(), s.Version, olmManifest, fetched); err != nil {
			return nil, err
		}
		body, source = fetched, url
	}
	objs, err := kube.DecodeManifests(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("manifest %s: %w", source, err)
	}
	refs, err := deploymentImages(objs, s.OperatorImage != "")
	if err != nil {
		return nil, err
	}
	return overrideOperatorImage(s.OperatorImage, refs)
}

// overrideOperatorImage validates the operatorImage override against a
// verified release's Deployment images and returns the effective probe
// set. The images must share one digest — the release's own operator
// digest, today's release shape (three Deployments sharing one image);
// anything else is a layout change to revisit, not to forgive — and
// the override must carry it.
func overrideOperatorImage(override string, refs []string) ([]string, error) {
	if override == "" {
		return refs, nil
	}
	digests := make([]string, 0, len(refs))
	for _, ref := range refs {
		if !slices.Contains(digests, refDigest(ref)) {
			digests = append(digests, refDigest(ref))
		}
	}
	switch {
	case len(digests) == 0:
		return nil, fmt.Errorf("%s: the verified olm.yaml carries no digest-pinned Deployment image — the override has nothing to replace; the release layout changed, revisit the olm layer's release pins", operatorImageKey)
	case len(digests) > 1:
		return nil, fmt.Errorf("%s: the verified olm.yaml carries %d distinct Deployment-image digests (%s), want the release's single operator digest — an upstream change to revisit, not to forgive", operatorImageKey, len(digests), strings.Join(digests, ", "))
	}
	if err := layers.ValidateMirrorImage(operatorImageKey, override, refs[0]); err != nil {
		return nil, err
	}
	return []string{override}, nil
}

// rewriteOperatorImages applies the operatorImage override to the
// verified release objects: every pod image carrying the override's
// digest is the operator image, wherever the release spells it, and
// becomes the override's reference. overrideOperatorImage has
// already validated the digest against these same objects, so the walk
// always finds its targets.
func rewriteOperatorImages(objs []*unstructured.Unstructured, override string) ([]*unstructured.Unstructured, error) {
	if override == "" {
		return objs, nil
	}
	digest := refDigest(override)
	for _, obj := range objs {
		lists, err := podImageContainers(obj)
		if err != nil {
			return nil, err
		}
		for _, containers := range lists {
			for _, c := range containers {
				container, ok := c.(map[string]any)
				if !ok {
					continue
				}
				image, _, _ := unstructured.NestedString(container, "image")
				if refDigest(image) != digest {
					continue
				}
				if err := unstructured.SetNestedField(container, override, "image"); err != nil {
					return nil, fmt.Errorf("rewriting the %s image slot: %w", obj.GetName(), err)
				}
			}
		}
	}
	return objs, nil
}

// podImageContainers returns the container lists the release's operator
// image can occupy in one object: a Deployment's own pod spec, and
// every install-strategy deployment a ClusterServiceVersion declares —
// the release ships its package server as a CSV, and OLM creates that
// pod from the declared spec, so a mirror that misses it leaves the
// package server pulling from the public registry. Image-carrying
// arguments stay out: an argument is not an image slot. The lists are
// the object's own nested values, so a rewrite through them lands in
// the object that gets applied.
func podImageContainers(obj *unstructured.Unstructured) ([][]any, error) {
	var lists [][]any
	switch obj.GetKind() {
	case "Deployment":
		l, err := containerLists(obj.Object)
		if err != nil {
			return nil, fmt.Errorf("reading the %s Deployment: %w", obj.GetName(), err)
		}
		lists = append(lists, l...)
	case "ClusterServiceVersion":
		deployments, err := installDeployments(obj)
		if err != nil {
			return nil, err
		}
		for _, deployment := range deployments {
			l, err := containerLists(deployment)
			if err != nil {
				return nil, fmt.Errorf("reading the %s CSV's install deployment: %w", obj.GetName(), err)
			}
			lists = append(lists, l...)
		}
	}
	return lists, nil
}

// installDeployments returns the CSV's install-strategy deployment
// mappings, failing on an entry that is not a mapping; a CSV with no
// install deployments returns none.
func installDeployments(obj *unstructured.Unstructured) ([]map[string]any, error) {
	raw, _, err := unstructured.NestedFieldNoCopy(obj.Object, "spec", "install", "spec", "deployments")
	if err != nil {
		return nil, fmt.Errorf("reading the %s CSV's install deployments: %w", obj.GetName(), err)
	}
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("reading the %s CSV's install deployments: not a list", obj.GetName())
	}
	deps := make([]map[string]any, 0, len(list))
	for _, d := range list {
		dep, ok := d.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("reading the %s CSV's install deployments: an entry is not a mapping", obj.GetName())
		}
		deps = append(deps, dep)
	}
	return deps, nil
}

// containerLists returns root's pod containers and initContainers, the
// image slots a Deployment-shaped spec carries.
func containerLists(root map[string]any) ([][]any, error) {
	var lists [][]any
	for _, field := range []string{"containers", "initContainers"} {
		raw, _, err := unstructured.NestedFieldNoCopy(root, "spec", "template", "spec", field)
		if err != nil {
			return nil, err
		}
		if l, ok := raw.([]any); ok {
			lists = append(lists, l)
		}
	}
	return lists, nil
}

func refDigest(ref string) string {
	_, digest, _ := strings.Cut(ref, "@sha256:")
	return digest
}

// preflightFetchReason renders one release-manifest fetch failure as a
// fixed class plus the numeric status — never the raw error. The shared
// downloader's failures quote upstream bytes (a body excerpt, a refused
// redirect's signed-query URL), and the preflight logs even on runs
// that never reach Apply; Apply keeps the full error, the advisory log
// must not relay upstream text.
func preflightFetchReason(err error) string {
	var status *kube.StatusError
	if errors.As(err, &status) {
		return fmt.Sprintf("http status %d", status.Code)
	}
	switch {
	case errors.Is(err, kube.ErrRedirectRefused):
		return "the fetch refused a redirect hop"
	case errors.Is(err, context.Canceled):
		return "the fetch was cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "the fetch timed out"
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Timeout() {
		return "the fetch timed out"
	}
	return "the fetch could not read the release asset"
}

// refuseUnsupportedImageSlots fails closed, under the mirror, on
// image-bearing shapes the rewrite does not reach. The pipeline knows
// the default release's kinds — pinReleaseImages drops the
// operatorhubio-catalog CatalogSource before anything is applied, and
// every other kind it applies is image-free or walked — so any other
// kind, a CatalogSource it does not drop, or a pod-spec slot beyond
// the walked containers may bring images to the kubelet that no
// override vouches for. An upstream change to revisit, not to
// forgive.
func refuseUnsupportedImageSlots(obj *unstructured.Unstructured) error {
	switch obj.GetKind() {
	case "Deployment":
		return refusePodSpecSlots(obj, obj.Object, "spec", "template", "spec")
	case "ClusterServiceVersion":
		deployments, err := installDeployments(obj)
		if err != nil {
			return err
		}
		for _, dep := range deployments {
			if err := refusePodSpecSlots(obj, dep, "spec", "template", "spec"); err != nil {
				return err
			}
		}
		return nil
	case "CatalogSource":
		if obj.GetName() == defaultCatalogSource {
			return nil
		}
		return fmt.Errorf("%s: the release carries the CatalogSource %s, which pinReleaseImages does not drop — its image would be applied where no override reaches it; an upstream change to revisit, not to forgive", operatorImageKey, obj.GetName())
	case "ClusterRole", "ClusterRoleBinding", "CustomResourceDefinition", "Namespace", "NetworkPolicy", "OLMConfig", "OperatorGroup", "ServiceAccount":
		return nil
	default:
		return fmt.Errorf("%s: the release carries a %s %s, a kind the mirror pipeline does not know — its image slots, if any, are neither rewritten nor verified; an upstream change to revisit, not to forgive", operatorImageKey, obj.GetKind(), obj.GetName())
	}
}

// refusePodSpecSlots refuses the image-bearing pod-spec slots the
// rewrite does not reach — ephemeral containers and image-backed
// volumes. The walked slots (containerLists's: containers,
// initContainers) are the only ones a mirror reaches.
func refusePodSpecSlots(owner *unstructured.Unstructured, root map[string]any, path ...string) error {
	kind, name := owner.GetKind(), owner.GetName()
	raw, _, err := unstructured.NestedFieldNoCopy(root, path...)
	if err != nil {
		return fmt.Errorf("reading the %s %s's pod spec: %w", kind, name, err)
	}
	spec, _ := raw.(map[string]any)
	if spec == nil {
		return nil
	}
	if raw, found, _ := unstructured.NestedFieldNoCopy(spec, "ephemeralContainers"); found && raw != nil {
		if list, ok := raw.([]any); !ok || len(list) > 0 {
			return fmt.Errorf("%s: the %s %s declares ephemeralContainers, an image-bearing slot the rewrite does not reach — the override must reach every image slot; an upstream change to revisit, not to forgive", operatorImageKey, kind, name)
		}
	}
	rawVolumes, found, _ := unstructured.NestedFieldNoCopy(spec, "volumes")
	if !found || rawVolumes == nil {
		return nil
	}
	volumes, ok := rawVolumes.([]any)
	if !ok {
		return fmt.Errorf("%s: the %s %s declares volumes that are not a list — the mirror cannot walk them; an upstream change to revisit, not to forgive", operatorImageKey, kind, name)
	}
	for _, v := range volumes {
		volume, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: the %s %s declares a volume that is not a mapping — the mirror cannot walk it; an upstream change to revisit, not to forgive", operatorImageKey, kind, name)
		}
		// core/v1's image volume source is an object whose reference
		// the kubelet pulls like a container image; the guard refuses
		// the image key's presence, whatever shape it takes.
		if image, found, _ := unstructured.NestedFieldNoCopy(volume, "image"); found && image != nil {
			volName, _, _ := unstructured.NestedString(volume, "name")
			return fmt.Errorf("%s: the %s %s mounts the image-backed volume %s, an image-bearing slot the rewrite does not reach — the override must reach every image slot; an upstream change to revisit, not to forgive", operatorImageKey, kind, name, volName)
		}
	}
	return nil
}

// deploymentImages reads the container images the release's pods pull
// at rollout. Without the mirror the walk stays the base's: the
// release's own top-level Deployments, a floating image (no sha256
// digest) skipped — it is not a pin — and a read error skipped, so a
// create that never asked for a mirror grows no probes and no
// refusals. With the mirror the walk is total and fail-closed: the
// top-level Deployments and the CSV install-strategy deployments
// alike (see podImageContainers), a floating image refused, a read
// error refused, and any image-bearing shape the rewrite does not
// reach refused (see refuseUnsupportedImageSlots). The
// configmap-registry reference never appears: it rides the
// catalog-operator's args, and Apply pins it separately. Duplicates
// (the release's three pods share one image) collapse to one ref.
func deploymentImages(objs []*unstructured.Unstructured, mirror bool) ([]string, error) {
	var refs []string
	seen := make(map[string]bool)
	for _, obj := range objs {
		if mirror {
			if err := refuseUnsupportedImageSlots(obj); err != nil {
				return nil, err
			}
		} else if obj.GetKind() != "Deployment" {
			continue
		}
		lists, err := podImageContainers(obj)
		if err != nil {
			if !mirror {
				continue
			}
			return nil, err
		}
		for _, containers := range lists {
			for _, c := range containers {
				container, ok := c.(map[string]any)
				if !ok {
					continue
				}
				image, _, err := unstructured.NestedString(container, "image")
				if err != nil || image == "" {
					continue
				}
				if !strings.Contains(image, "@sha256:") {
					if mirror {
						return nil, fmt.Errorf("%s: the %s %s carries the floating image %q — the mirror override must reach every image slot, and a slot with no digest keeps pulling from wherever its tag resolves; the release's images must be digest-pinned to be mirrored", operatorImageKey, obj.GetKind(), obj.GetName(), image)
					}
					continue
				}
				if seen[image] {
					continue
				}
				seen[image] = true
				refs = append(refs, image)
			}
		}
	}
	return refs, nil
}

// Apply converges the cluster to the pinned OLM release: fetch both
// release manifests, close the release's floating image references,
// server-side apply the CRDs, wait for them to be Established, apply the
// remaining objects, then wait for the operator Deployments' rollouts —
// and, when the operatorImage mirror is configured, the package
// server's rollout to the mirror image (waitForPackageServerImage).
// Re-running is a converge: server-side apply of the same
// content under the same field manager is a no-op, so a retry after a
// partial failure completes what is missing.
func (l Layer) Apply(ctx context.Context, env layers.Env) error {
	s, err := decodeSettings(env)
	if err != nil {
		return err
	}
	env.Log.Info("installing OLM", "version", s.Version)

	client, err := kube.NewClient(env.KubeconfigPath)
	if err != nil {
		return fmt.Errorf("building Kubernetes clients: %w", err)
	}
	objs, err := fetchRelease(ctx, http.DefaultTransport, s, fetchRetryWindow, fetchRetryInterval)
	if err != nil {
		return err
	}
	objs, err = pinReleaseImages(objs, s.ConfigmapRegistryImage)
	if err != nil {
		return fmt.Errorf("closing the OLM release's floating image references: %w", err)
	}
	// The mirror override answers to the same verified objects the
	// preflight read, and the shapes that refuse here, before anything
	// is applied, are: images that disagree with the override, images
	// that disagree with the compiled mirror the settings already
	// matched, an image slot left floating, and an image-bearing shape
	// the rewrite does not reach.
	refs, err := deploymentImages(objs, s.OperatorImage != "")
	if err != nil {
		return err
	}
	if _, err := overrideOperatorImage(s.OperatorImage, refs); err != nil {
		return err
	}
	if objs, err = rewriteOperatorImages(objs, s.OperatorImage); err != nil {
		return err
	}
	crds, rest := partitionCRDs(objs)
	manager := kube.LayerFieldManager(Name)

	if err := client.Apply(ctx, manager, crds); err != nil {
		return fmt.Errorf("applying OLM CRDs: %w", err)
	}
	// No object of the CRDs' kinds may be applied before this passes:
	// the apiserver rejects such objects until the CRD is established.
	if err := kube.WaitForCRDsEstablished(ctx, client.Dynamic, crdEstablishedTimeout, crdNames(crds)); err != nil {
		return fmt.Errorf("waiting for OLM CRDs: %w", err)
	}
	if err := client.Apply(ctx, manager, rest); err != nil {
		return fmt.Errorf("applying OLM resources: %w", err)
	}
	return waitOperatorRollouts(ctx, client.Clientset, s.OperatorImage, rolloutTimeout)
}

// waitOperatorRollouts waits the two operator Deployments' rollouts
// and, when the operatorImage mirror is configured, the package
// server's rollout to the mirror image (waitForPackageServerImage).
// Without the mirror the package server is not waited on: the release
// pulls the two operators IfNotPresent but the package server Always,
// so a create whose nodes cache the operator image while no registry
// is reachable succeeds on the operators alone, and an unconditional
// wait would turn it into a ten-minute failure.
func waitOperatorRollouts(ctx context.Context, cs kubernetes.Interface, operatorImage string, timeout time.Duration) error {
	for _, deployment := range []string{olmOperatorDeployment, catalogDeployment} {
		if err := kube.WaitForDeploymentRolledOut(ctx, cs, operatorNamespace, deployment, timeout); err != nil {
			return err
		}
	}
	if operatorImage == "" {
		return nil
	}
	return waitForPackageServerImage(ctx, cs, operatorImage, timeout)
}

// waitForPackageServerImage waits until the package server is rolled
// out running exactly the configured mirror reference. Rollout alone
// does not suffice: on a retry against an existing cluster a ready
// package server still pulling the old registry's image passes a
// rollout-only wait before OLM processes the rewritten CSV.
func waitForPackageServerImage(ctx context.Context, cs kubernetes.Interface, image string, timeout time.Duration) error {
	return kube.WaitForCondition(ctx, timeout,
		fmt.Sprintf("the %s Deployment rolling out with the configured operatorImage", packageServerDeployment),
		fmt.Sprintf("the %s Deployment did not roll out with the configured operatorImage — OLM renders it from the applied CSV; read the catalog-operator's logs and the Deployment's events", packageServerDeployment),
		func(ctx context.Context) (bool, string) {
			d, err := cs.AppsV1().Deployments(operatorNamespace).Get(ctx, packageServerDeployment, metav1.GetOptions{})
			if err != nil {
				return false, fmt.Sprintf("reading the %s Deployment: %v", packageServerDeployment, err)
			}
			if rolled, why := kube.DeploymentRolledOut(d); !rolled {
				return false, why
			}
			return podTemplateRunsImage(&d.Spec.Template.Spec, image)
		})
}

// podTemplateRunsImage reports whether every container the pod
// template declares runs exactly image — the rewritten CSV's slots, all
// of them: the pre-apply check refused any other spelling, so a
// mismatch here is OLM rendering from a CSV this code did not just
// apply.
func podTemplateRunsImage(spec *corev1.PodSpec, image string) (bool, string) {
	for i := range spec.Containers {
		if spec.Containers[i].Image != image {
			return false, fmt.Sprintf("the container %s runs an image other than the configured operatorImage", spec.Containers[i].Name)
		}
	}
	for i := range spec.InitContainers {
		if spec.InitContainers[i].Image != image {
			return false, fmt.Sprintf("the init container %s runs an image other than the configured operatorImage", spec.InitContainers[i].Name)
		}
	}
	return true, ""
}

// Verify checks the layer's postconditions and mutates nothing: both
// operator Deployments Available, and the operators.coreos.com/v1alpha1
// API served. Each read is bounded by rolloutTimeout.
func (l Layer) Verify(ctx context.Context, env layers.Env) error {
	return l.verify(ctx, env, rolloutTimeout)
}

// verify is Verify with an explicit read budget, so the bounded-read
// regression test can drive it short.
func (l Layer) verify(ctx context.Context, env layers.Env, readTimeout time.Duration) error {
	// Validate the same settings Apply does, so a configuration mistake
	// fails Verify with the mistake, not a cluster error.
	if _, err := decodeSettings(env); err != nil {
		return err
	}
	client, err := kube.NewClient(env.KubeconfigPath)
	if err != nil {
		return fmt.Errorf("building Kubernetes clients: %w", err)
	}
	for _, deployment := range []string{olmOperatorDeployment, catalogDeployment} {
		readCtx, cancel := context.WithTimeout(ctx, readTimeout)
		d, err := client.Clientset.AppsV1().Deployments(operatorNamespace).Get(readCtx, deployment, metav1.GetOptions{})
		cancel()
		if err != nil {
			return fmt.Errorf("reading deployment %s/%s: %w", operatorNamespace, deployment, err)
		}
		if available, why := kube.DeploymentAvailable(d); !available {
			return fmt.Errorf("deployment %s/%s is not Available: %s", operatorNamespace, deployment, why)
		}
	}
	// The discovery read gets the same bound: the caller's context can
	// be unbounded (the CLI passes context.Background).
	readCtx, cancel := context.WithTimeout(ctx, readTimeout)
	served, err := kube.GroupVersionServed(readCtx, client.Discovery, operatorsAPI)
	cancel()
	if err != nil {
		return err
	}
	if !served {
		return fmt.Errorf("API %s is not served (the OLM CRDs are missing or not established)", operatorsAPI)
	}
	return nil
}

// fetchRelease delivers both manifests of the pinned release, verifies
// them against the settings' effective digest table before decoding,
// and decodes them into objects, CRD manifest first. The retry
// budgets and the transport are parameters so the unit tests can
// shorten and replay.
func fetchRelease(ctx context.Context, transport http.RoundTripper, s settings, retryWindow, retryInterval time.Duration) ([]*unstructured.Unstructured, error) {
	var objs []*unstructured.Unstructured
	for _, file := range []string{crdsManifest, olmManifest} {
		var body []byte
		var source string
		if path := s.localManifestPath(file); path != "" {
			b, err := readLocalManifest(s, file)
			if err != nil {
				return nil, err
			}
			body, source = b, path
		} else {
			url, err := releaseManifestURL(s.Version, file)
			if err != nil {
				return nil, err
			}
			fetched, err := fetchManifestWithRetry(ctx, transport, url, retryWindow, retryInterval)
			if err != nil {
				return nil, err
			}
			if err := verifyReviewedDigest(s.manifestDigests(), s.Version, file, fetched); err != nil {
				return nil, err
			}
			body, source = fetched, url
		}
		fileObjs, err := kube.DecodeManifests(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("manifest %s: %w", source, err)
		}
		objs = append(objs, fileObjs...)
	}
	return objs, nil
}

// fetchRetryWindow bounds one manifest fetch's whole retry sequence —
// every attempt and every wait alike: a final attempt that starts just
// before the deadline cannot spend a request timeout beyond it, because
// the window's own deadline is the attempt's context.
const fetchRetryWindow = 2 * time.Minute

// fetchRetryInterval spaces the manifest fetch's retries.
const fetchRetryInterval = 5 * time.Second

// fetchManifestWithRetry performs one release-manifest GET with bounded
// retry. Retrying a delivered GET is safe here because the GET is
// idempotent and every 200 answer is verified against the reviewed
// digest before anything is applied: a corrupted or re-served body
// cannot pass as the reviewed bytes. The retry set: dial failures, 408
// and 429 (the server's own retry signals), the 5xx class, and 618 (the
// observed GitHub CDN `jwt:expired`, outside both classes). Everything
// else — 403, 404, a body over the cap, a decoding failure — fails
// exactly once.
func fetchManifestWithRetry(ctx context.Context, transport http.RoundTripper, url string, window, interval time.Duration) ([]byte, error) {
	retryCtx, cancel := context.WithTimeout(ctx, window)
	defer cancel()
	for {
		body, err := kube.FetchManifest(retryCtx, transport, fetchTimeout, url, releaseAssetHosts...)
		if err == nil {
			return body, nil
		}
		if !retryableFetchError(err) || retryCtx.Err() != nil {
			return nil, err
		}
		select {
		case <-retryCtx.Done():
			return nil, err
		case <-time.After(interval):
		}
	}
}

// retryableFetchError classifies one manifest-fetch failure for the
// bounded retry: the dial failures and transient statuses
// fetchManifestWithRetry documents, and nothing else.
func retryableFetchError(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var statusErr *kube.StatusError
	if !errors.As(err, &statusErr) {
		return false
	}
	switch {
	case statusErr.Code == http.StatusRequestTimeout,
		statusErr.Code == http.StatusTooManyRequests,
		statusErr.Code >= 500 && statusErr.Code <= 599,
		statusErr.Code == 618:
		return true
	}
	return false
}

// reviewedReleaseDigests maps the default release's manifest files to
// their reviewed SHA-256 digests — the table the fetched bytes are
// verified against, and tools/check-pins reads to compare the live
// assets against the review. Bump together with DefaultVersion.
var reviewedReleaseDigests = map[string]string{
	crdsManifest: "2ecd51a33dfa00a5abcae7bf47bcc4eea6c6d6b4212bb36d6b887aa6ef6d63c5",
	olmManifest:  "3a6cd5caea67bedc11464ad443fa0826d3777d7f1b4f2dfa00766a739f2ab44c",
}

// ReviewedReleaseDigests returns a copy of the default release's
// reviewed manifest digests, so an advisory reader cannot modify the
// verification table.
func ReviewedReleaseDigests() map[string]string {
	return maps.Clone(reviewedReleaseDigests)
}

// olmManifestImagePins maps every reviewed olm.yaml digest a published
// kind-ocp tag freezes to the operator image those verified bytes
// deploy: a tag pins its OLM release by manifest digest alone — the
// image its Deployments run appears as no literal in the tag's source
// — so the nightly's released-tag scan resolves the image through
// this table. When DefaultVersion moves, KEEP the superseded pair
// beside the new one: published tags still freeze the old release,
// and dropping the pair silently ends their coverage. Override
// digests never land here — a version or local-file override
// verifies its bytes against the effective table (manifestDigests),
// never the compiled review.
var olmManifestImagePins = map[string]string{
	reviewedReleaseDigests[olmManifest]: DefaultOperatorImage,
}

// ManifestImagePins returns a copy of the reviewed olm.yaml digests'
// operator-image pins, so the released-tag scan and its coverage
// guard read the table without being able to modify it.
func ManifestImagePins() map[string]string {
	return maps.Clone(olmManifestImagePins)
}

// verifyReviewedDigest refuses manifest bytes that are not the reviewed
// ones, against the caller's effective table — the compiled digests for
// the default release, the settings' digests for an override — so every
// fetched manifest is verified, whatever version it names. A file with
// no recorded digest fails closed: a changed release layout must not
// silently skip verification.
func verifyReviewedDigest(digests map[string]string, version, file string, body []byte) error {
	want, ok := digests[file]
	if !ok {
		return fmt.Errorf("OLM %s has no reviewed digest for %s; the release layout changed — revisit the olm layer's release pins",
			version, file)
	}
	if got := sha256Hex(body); got != want {
		return fmt.Errorf("OLM %s %s does not match its reviewed digest: got sha256:%s, want sha256:%s — the release's bytes are not what was reviewed",
			version, file, got, want)
	}
	return nil
}

// sha256Hex returns the hex-encoded SHA-256 of b.
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// partitionCRDs splits objects into CustomResourceDefinitions and
// everything else, preserving order in both: the CRDs must be applied
// and Established before any object of their kinds is applied.
func partitionCRDs(objs []*unstructured.Unstructured) (crds, rest []*unstructured.Unstructured) {
	for _, obj := range objs {
		if obj.GetKind() == "CustomResourceDefinition" {
			crds = append(crds, obj)
		} else {
			rest = append(rest, obj)
		}
	}
	return crds, rest
}

// crdNames returns the CRD object names — what the Established wait
// polls, in apply order.
func crdNames(crds []*unstructured.Unstructured) []string {
	names := make([]string, 0, len(crds))
	for _, obj := range crds {
		names = append(names, obj.GetName())
	}
	return names
}

// configmapServerImageArg is the catalog-operator flag whose value the
// OLM release leaves floating at :latest.
const configmapServerImageArg = "--configmapServerImage="

// pinReleaseImages closes the two floating image references the OLM
// release manifest ships (see the package doc), touching nothing else.
// The argument rewrite fails closed — a release whose catalog-operator
// Deployment is missing, or carries no --configmapServerImage argument,
// is an error rather than a silent pass-through: only an explicit
// version bump reaches a changed release layout, and that bump should
// hit this error, not a floating default.
func pinReleaseImages(objs []*unstructured.Unstructured, configmapRegistryImage string) ([]*unstructured.Unstructured, error) {
	pinned := make([]*unstructured.Unstructured, 0, len(objs))
	for _, obj := range objs {
		if obj.GetKind() == "CatalogSource" && obj.GetName() == defaultCatalogSource {
			continue
		}
		pinned = append(pinned, obj)
	}
	found := false
	for _, obj := range pinned {
		if obj.GetKind() != "Deployment" || obj.GetName() != catalogDeployment || obj.GetNamespace() != operatorNamespace {
			continue
		}
		found = true
		// NestedFieldNoCopy, not the Nested* accessors: those deep-copy,
		// and the rewritten arguments must land in the object that gets
		// applied.
		rawContainers, _, err := unstructured.NestedFieldNoCopy(obj.Object, "spec", "template", "spec", "containers")
		if err != nil {
			return nil, fmt.Errorf("reading the %s Deployment's containers: %w", catalogDeployment, err)
		}
		containers, ok := rawContainers.([]any)
		if !ok {
			return nil, fmt.Errorf("reading the %s Deployment's containers: not a list", catalogDeployment)
		}
		replaced := false
		for _, c := range containers {
			container, ok := c.(map[string]any)
			if !ok {
				continue
			}
			rawArgs, _, err := unstructured.NestedFieldNoCopy(container, "args")
			if err != nil {
				return nil, fmt.Errorf("reading the %s container's args: %w", catalogDeployment, err)
			}
			args, ok := rawArgs.([]any)
			if !ok {
				continue
			}
			for i, a := range args {
				if arg, ok := a.(string); ok && strings.HasPrefix(arg, configmapServerImageArg) {
					args[i] = configmapServerImageArg + configmapRegistryImage
					replaced = true
				}
			}
		}
		if !replaced {
			return nil, fmt.Errorf("the %s/%s Deployment carries no %s argument; the OLM release layout changed — revisit the olm layer's image pins",
				operatorNamespace, catalogDeployment, configmapServerImageArg)
		}
	}
	if !found {
		return nil, fmt.Errorf("the release manifest contains no %s/%s Deployment; the OLM release layout changed — revisit the olm layer's image pins",
			operatorNamespace, catalogDeployment)
	}
	return pinned, nil
}
