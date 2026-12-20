package layers

import (
	"fmt"
	"strings"

	"github.com/stackrox/kind-ocp/internal/digestcheck"
)

// ValidateDigestPinnedRef refuses a value that is not exactly one
// image reference carrying a sha256 digest — the shape every image
// override must have: a floating tag fails silently while a dead
// digest fails loudly (PLAN §3.2). The shape check is digestcheck's
// split of the pullers' reference grammar, the same one create's
// digest preflight applies, so plan time and preflight cannot accept
// different spellings; the value keeps its input spelling for the
// pull. key names the setting in the refusal.
func ValidateDigestPinnedRef(key, value string) error {
	if _, err := digestcheck.CanonicalRef(value); err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	return nil
}

// ValidateMirrorImage enforces the mirror rule on one image override:
// override must be exactly one digest-pinned reference carrying
// pinned's digest. An override changes where the verified bytes come
// from, never which bytes are accepted (PLAN §3.2), so a different
// digest is refused naming both. key names the setting in the refusal.
func ValidateMirrorImage(key, override, pinned string) error {
	if err := ValidateDigestPinnedRef(key, override); err != nil {
		return err
	}
	if got, want := mirrorDigest(override), mirrorDigest(pinned); got != want {
		return fmt.Errorf("%s carries sha256:%s, but the pinned %s carries sha256:%s — a mirror override changes where the verified bytes come from, never which bytes are accepted: keep the pinned digest under the new host/repository, or drop the override", key, got, pinned, want)
	}
	return nil
}

// mirrorDigest returns the sha256 hex a digest-pinned reference
// carries. Callers pass refs that passed the shape check or the
// compiled pins, so the cut always finds it.
func mirrorDigest(ref string) string {
	_, digest, _ := strings.Cut(ref, "@sha256:")
	return digest
}
