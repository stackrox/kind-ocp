// Package infinispanpins holds the Infinispan example's pins, in
// their own package so tools/check-pins and tools/pin-infinispan-catalog
// read the same values the example enforces — the chartpins precedent.
// All pins are immutable digests or exact versions; the regeneration
// tool verifies every image that runs on a cluster carries
// linux/amd64 and linux/arm64 before it writes anything.
//
// Bump: resolve the new OperatorHub community-operators bundle digest
// (the infinispan package's stable channel head in the operatorhub.io
// catalog), edit the constants below, run `make
// pin-infinispan-catalog`, commit the regenerated manifests, then
// delete and re-create the clusters before running the example: the
// install's binding gate refuses a cluster whose catalog server was
// staged from different bytes, so a pin bump is delete-and-recreate
// by design. The CSV version, the operator image, and the server
// version and image must move together: the tool refuses a bundle
// whose CSV version disagrees with OperatorVersion, the committed
// CSV's operator slot must carry exactly OperatorImagePin, and its
// operand map must map ServerVersion to exactly ServerImagePin.
package infinispanpins

import "strings"

const (
	// CraneModule and CraneVersion pin the one external tool the
	// regeneration reads the registries through. `go install` with
	// GOBIN pointed at a private directory resolves exactly that
	// version and verifies its checksums against the module proxy's
	// database. The values match the CO proof's and the Strimzi
	// example's crane pins (same tool, same GO-2026-6865 advisory, no
	// reachable path in this use); the example carries its own copy so
	// the pins can bump independently.
	CraneModule  = "github.com/google/go-containerregistry/cmd/crane"
	CraneVersion = "v0.22.1"

	// BundleImage is the digest-pinned OperatorHub community-operators
	// bundle the committed catalog manifests are extracted from — the
	// digest the operatorhub.io catalog itself records for the
	// infinispan package's stable channel head. The bundle is a
	// single-platform (linux/amd64) image: it is a content source the
	// regeneration tool reads, never an image a cluster runs, and its
	// /manifests content is platform-independent YAML. The extraction
	// hash-verifies the manifest bytes against this digest before
	// anything is pulled.
	BundleImage = "quay.io/operatorhubio/infinispan@sha256:a3c74831c3a842a85e16278ca87c15976a82ab27c1b4ea07b286709080b0b1fb"

	// OperatorVersion is the CSV version inside the pinned bundle.
	// The regeneration tool refuses a bundle whose CSV version
	// disagrees with it, so the pin table cannot drift from the
	// committed content.
	OperatorVersion = "2.5.20"

	// CatalogServerImage is the digest-pinned image the example's
	// catalog server runs: the operator-registry release the pinned
	// OLM release's own configmap-registry image rides (the plain opm
	// image — multi-arch where the configmap-operator-registry image
	// publishes no arm64), carrying /usr/bin/opm and
	// /usr/bin/grpc_health_probe as a non-root user. Same pin the
	// Strimzi example runs; this example's own constant, bumpable
	// alone.
	CatalogServerImage = "quay.io/operator-framework/opm:v1.73.0@sha256:e5a6220603fb4504d58c6e3e488386b817e3695c906a62ee0370b5faedc3799a"

	// ServerVersion is the Infinispan server version the example
	// runs, pinned through the Infinispan CR's spec.version. It must
	// be one of the versions the pinned CSV's
	// INFINISPAN_OPERAND_VERSIONS map carries.
	ServerVersion = "16.3.3"
)

// ImagePin rewrites one floating image reference, wherever it appears
// in the bundle manifests, to an immutable digest.
type ImagePin struct {
	Floating string
	Digest   string
}

// DigestRef renders one pin as the immutable reference it rewrites to.
func (p ImagePin) DigestRef() string {
	rest, _, _ := strings.Cut(p.Floating, "@")
	rest, _, _ = strings.Cut(rest, ":")
	return rest + "@" + p.Digest
}

// OperatorImagePin is the operator Deployment's own image — the CSV's
// containerImage annotation and its manager container's image slot,
// both rewritten to the digest. Named, not only a row of the rewrite
// table, because the catalog validator requires the committed CSV's
// operator slot to carry exactly this digest — a role swap (the
// server image's digest in the operator slot) is a refusal at
// assembly time, not a silently wrong binary.
var OperatorImagePin = ImagePin{
	Floating: "quay.io/infinispan/operator:2.5.20",
	Digest:   "sha256:6355c7fad8863a4198f8bd8bf4576084f5eae7283d8197efddb47f1d77fd0dca",
}

// ServerImagePin is the server image the example's Infinispan CR runs
// through spec.version: the INFINISPAN_OPERAND_VERSIONS entry the
// pinned ServerVersion selects, rewritten to the digest. The map's
// other entries are inert for this recipe — the CR pins the version —
// and stay as the bundle ships them; the regeneration re-verifies
// each floating tag the table records still resolves to its digest
// (same-tag drift is a refusal, not a silent rewrite).
var ServerImagePin = ImagePin{
	Floating: "quay.io/infinispan/server:16.3.3",
	Digest:   "sha256:fa558bab7c2f83d9a6bcc0ed88281f45850d4bf66b4aa5fa1051dbd12e23c52c",
}

// ImagePins is the rewrite table: the bundle's floating image
// references that run on this example's clusters, closed to immutable
// digests in the committed manifests before anything is applied.
var ImagePins = []ImagePin{OperatorImagePin, ServerImagePin}
