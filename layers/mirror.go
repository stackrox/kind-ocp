package layers

import (
	"fmt"
	"regexp"
	"strings"
)

// The image-reference grammar of the pullers (docker's reference
// grammar): a lowercase repository path under an optional host (a port
// allowed), an optional tag, and the digest the pull resolves to. One
// whole-string match, so a value carrying whitespace, a second
// reference, or anything else a Dockerfile or manifest would misread
// is refused before it reaches one.
var (
	mirrorNameComponent = `[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*`
	mirrorDomain        = `(?:[a-zA-Z0-9]|[a-zA-Z0-9][a-zA-Z0-9-]*[a-zA-Z0-9])` +
		`(?:\.(?:[a-zA-Z0-9]|[a-zA-Z0-9][a-zA-Z0-9-]*[a-zA-Z0-9]))*(?::[0-9]+)?`
	mirrorName = `(?:` + mirrorDomain + `/)?` + mirrorNameComponent + `(?:/` + mirrorNameComponent + `)*`
	mirrorTag  = `[\w][\w.-]{0,127}`
	mirrorRef  = regexp.MustCompile(`^(?:` + mirrorName + `)(?::` + mirrorTag + `)?@sha256:[0-9a-f]{64}$`)
)

// ValidateDigestPinnedRef refuses a value that is not exactly one
// image reference carrying a sha256 digest — the shape every image
// override must have: a floating tag fails silently while a dead
// digest fails loudly (PLAN §3.2). key names the setting in the
// refusal.
func ValidateDigestPinnedRef(key, value string) error {
	if mirrorRef.MatchString(value) {
		return nil
	}
	return fmt.Errorf("%s must be exactly one digest-pinned image reference (name[:tag]@sha256:<64 lowercase hex digits>), got %q", key, value)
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
