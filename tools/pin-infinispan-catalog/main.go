// Command pin-infinispan-catalog regenerates the Infinispan
// example's committed catalog manifests
// (examples/infinispan/catalog/manifests) from the pinned OperatorHub
// community-operators bundle image: the bundle's /manifests content
// with the floating image references the pin table records rewritten
// to immutable digests (the operator image and its containerImage
// annotation, and the server image the pinned ServerVersion selects),
// so what OLM installs through the example's catalog is exactly what
// is committed here.
//
// The registry reads go through the pinned crane (internal/crane):
// built per run into a private directory, run in an explicitly empty
// credential environment, with every trusted manifest bound to its
// pin by the tools' own hash of the exact bytes `crane manifest`
// printed. The CSV validation is the one the example's assembly
// shares (examples/infinispan/catalog), so the tool's output, the
// committed content, and the pin table cannot drift apart.
//
// The bundle image is a single-platform (linux/amd64) content source,
// never executed anywhere; what must run on clusters — the operator
// image, the pinned server image, and the example's catalog server
// image — is verified to be a manifest list carrying linux/amd64 and
// linux/arm64 before anything is written, so the example runs on
// Apple Silicon. Every floating tag the rewrite table records is
// re-resolved and compared against its recorded digest (the same-tag
// rule): a tag that moved under the pin is a refusal, not a silent
// rewrite.
//
// To bump the example's Infinispan: resolve the new operatorhub.io
// bundle digest (the infinispan package's stable channel head), edit
// the pins in examples/infinispan/infinispanpins, run `make
// pin-infinispan-catalog`, commit the regenerated manifests, then
// delete and re-create the clusters and re-run the example — the
// install's binding gate refuses a cluster whose catalog server was
// staged from the previous pin's bytes (a pin bump is
// delete-and-recreate by design). The tool refuses to write anything
// unless every check passes.
package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/stackrox/kind-ocp/examples/infinispan/catalog"
	"github.com/stackrox/kind-ocp/examples/infinispan/infinispanpins"
	"github.com/stackrox/kind-ocp/internal/crane"
)

// The crane pin and the bundle and image pins live in
// examples/infinispan/infinispanpins, so the tool, the example, and
// tools/check-pins read one source.
//
// runTimeout bounds one whole regeneration: the registry reads, and on
// first use the module download and build of the pinned crane.
const runTimeout = 30 * time.Minute

const outputDir = "examples/infinispan/catalog/manifests"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "pin-infinispan-catalog: %v\n", err)
		os.Exit(1)
	}
}

// run is one whole regeneration: it owns the pinned crane's private
// workspace for the run — created first, removed by a deferred cleanup.
func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()

	root, err := os.MkdirTemp("", "pin-infinispan-catalog-crane-")
	if err != nil {
		return fmt.Errorf("creating the pinned crane's private directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(root) }()
	ws, err := crane.NewWorkspace(root)
	if err != nil {
		return err
	}
	// Built once per run; every invocation goes through the one bound
	// runner.
	if err := crane.Build(ctx, ws, infinispanpins.CraneModule, infinispanpins.CraneVersion); err != nil {
		return err
	}
	runner := crane.RunnerFor(ws)

	// Every rewrite pin first, both ways: the digest must still be a
	// manifest list on both platforms, and the floating tag must still
	// resolve to it — a tag that moved under the pin is a respin the
	// recorded digest no longer describes, and the bump must
	// re-resolve it, not rewrite against a moved tag.
	for _, pin := range infinispanpins.ImagePins {
		if err := crane.VerifyManifestList(ctx, runner, pin.DigestRef()); err != nil {
			return err
		}
		if err := verifyExactTagDigest(ctx, runner, pin.Floating, pin.Digest); err != nil {
			return err
		}
		fmt.Printf("verified %s -> %s (linux/amd64 and linux/arm64 present, the tag resolves to the pin)\n", pin.Floating, pin.Digest)
	}

	// The example's catalog server image: the one image the example
	// runs outside the CSV's own set, verified through the example's
	// pin so the tool and the example cannot drift apart.
	if err := crane.VerifyManifestList(ctx, runner, infinispanpins.CatalogServerImage); err != nil {
		return err
	}
	fmt.Printf("verified the example's catalog server %s (linux/amd64 and linux/arm64 present)\n", infinispanpins.CatalogServerImage)

	// The bundle: a single-platform content source, proven by the
	// tool's own hash to be the pinned manifest, then pulled by that
	// exact digest and unpacked.
	manifests, err := exportBundleManifests(ctx, runner, infinispanpins.BundleImage)
	if err != nil {
		return err
	}
	fmt.Printf("verified %s carries %d manifest files\n", infinispanpins.BundleImage, len(manifests))

	// The rewrite: every floating reference the pin table records,
	// closed to its digest.
	rewritten, err := rewriteManifests(manifests, infinispanpins.ImagePins)
	if err != nil {
		return err
	}

	// The CSV validation the example's assembly shares: version, the
	// process shape, and the two named image slots.
	validated, err := catalog.ValidateManifests(rewritten)
	if err != nil {
		return err
	}
	fmt.Printf("validated the CSV %s (version %s): the operator slot carries the operator pin, and server %s maps to the pinned digest\n", validated.Name, validated.Version, infinispanpins.ServerVersion)

	// The effective workload references — what the rewritten CSV
	// carries, not what the pin table says — verified the same way: a
	// reference that is not a manifest list on both platforms must
	// fail here, not on a single-platform host at run time.
	for _, ref := range crane.Dedupe(validated.Images) {
		if err := crane.VerifyManifestList(ctx, runner, ref); err != nil {
			return err
		}
	}
	fmt.Printf("verified all %d image references the CSV runs are manifest lists on linux/amd64 and linux/arm64\n", len(crane.Dedupe(validated.Images)))

	written, err := crane.WriteManifests(outputDir, rewritten)
	if err != nil {
		return err
	}
	fmt.Printf("wrote %d manifest files (%d bytes) to %s\n", written.Files, written.Bytes, outputDir)
	fmt.Println("commit the result together with the pin bump; run the example on its single cluster")
	return nil
}

// Re-resolves one floating tag and requires it to resolve to the given
// digest.
func verifyExactTagDigest(ctx context.Context, runner crane.Runner, floating, digest string) error {
	body, err := runner(ctx, nil, "digest", floating)
	if err != nil {
		return fmt.Errorf("resolving the current digest of %s: %w", floating, err)
	}
	current := strings.TrimSpace(string(body))
	if current != digest {
		return fmt.Errorf("the tag %s now resolves to %s, but the pin table records %s — the tag moved under the pin (a same-version respin); re-resolve the digest, edit the pin, and re-run this tool", floating, current, digest)
	}
	return nil
}

// The OperatorHub bundle feed publishes single-platform images, so
// unlike the CO proof's bundle there is no cross-platform comparison to
// make: the manifest is hash-bound to the pin, its media type must be
// one of the concrete image-manifest types, and the image is pulled by
// the exact pinned digest — the bundle is a content source, and its
// YAML manifests are platform-independent bytes.
func exportBundleManifests(ctx context.Context, runner crane.Runner, image string) (map[string][]byte, error) {
	if err := crane.VerifyImageManifest(ctx, runner, image); err != nil {
		return nil, err
	}
	files, err := crane.PullAndExportBundle(ctx, runner, image)
	if err != nil {
		return nil, fmt.Errorf("reading the bundle image %s: %w", image, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s carries no files under /manifests", image)
	}
	return files, nil
}

// Replaces every floating reference the rewrite table records with its
// digest, wherever it appears in the bundle manifests. A floating
// reference the table does not record is left as it is — the validator
// refuses it in every slot that runs, and the operand map's other
// entries are inert for this recipe, so an upstream shape change fails
// loudly instead of silently half-rewritten.
func rewriteManifests(manifests map[string][]byte, pins []infinispanpins.ImagePin) (map[string][]byte, error) {
	rewritten := make(map[string][]byte, len(manifests))
	for name, content := range manifests {
		rewritten[name] = content
		for _, pin := range pins {
			if !bytes.Contains(content, []byte(pin.Floating)) {
				continue
			}
			rewritten[name] = bytes.ReplaceAll(rewritten[name], []byte(pin.Floating), []byte(pin.DigestRef()))
		}
	}
	// Every pin must have matched somewhere: keeping a pin the content
	// cannot reach would let the table and the content drift apart
	// silently.
	for _, pin := range pins {
		matched := false
		for _, content := range rewritten {
			if bytes.Contains(content, []byte(pin.DigestRef())) {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("the rewrite pin %s matched nothing in the bundle — the pinned bundle does not carry the floating reference the table records; move the pin with the bundle", pin.Floating)
		}
	}
	return rewritten, nil
}
