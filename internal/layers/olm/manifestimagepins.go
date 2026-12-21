package olm

import "maps"

// olmManifestImagePins binds every reviewed olm.yaml digest a published
// kind-ocp tag freezes to the operator image those verified bytes
// deploy: the released-tag scan resolves a tag's frozen digest — a bare
// hex literal, not an image reference — through this table, so the
// tag's OLM pin is covered as the image it deploys. When DefaultVersion
// moves, KEEP the superseded pair beside the new one: until the next
// release ships, the latest published tag still freezes the old digest,
// and dropping the pair ends its mapping. The carried rows are lookup
// data, never pins of the tree that carries them — tools/check-pins
// excludes this file from its tag scan by exact path, so a newer tag
// never probes the old image it does not deploy. The compiled review
// alone keys the table: a non-default version's settings digests steer
// verification (manifestDigests) and never land here, while local-file
// delivery changes where verified bytes come from, never the table — a
// default version's local files still verify against this review.
var olmManifestImagePins = map[string]string{
	reviewedReleaseDigests[olmManifest]: DefaultOperatorImage,
}

// ManifestImagePins returns a copy of the reviewed olm.yaml digests'
// operator-image pins, so callers cannot modify the table.
func ManifestImagePins() map[string]string {
	return maps.Clone(olmManifestImagePins)
}
