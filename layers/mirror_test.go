package layers

import (
	"strings"
	"testing"
)

const (
	mirrorPinned  = "quay.io/example/pinned@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
	mirrorTagged  = "registry.example.com:5000/team/pinned:v1.2.3@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
	mirrorDigest2 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

func TestValidateMirrorImage(t *testing.T) {
	t.Run("a same-digest host/repository change passes", func(t *testing.T) {
		if err := ValidateMirrorImage("layers.example.image", mirrorPinned, mirrorPinned); err != nil {
			t.Errorf("the compiled pin itself refused: %v", err)
		}
		if err := ValidateMirrorImage("layers.example.image", mirrorTagged, mirrorPinned); err != nil {
			t.Errorf("a mirror carrying host, port, repository, and tag refused: %v", err)
		}
		// The grammar the preflight applies: a bracketed IPv6 registry
		// host is a pullable host.
		ipv6 := "[2001:db8::1]:5000/team/pinned@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280"
		if err := ValidateMirrorImage("layers.example.image", ipv6, mirrorPinned); err != nil {
			t.Errorf("an IPv6 mirror refused: %v", err)
		}
	})

	t.Run("a different digest refuses naming both digests", func(t *testing.T) {
		other := "registry.example.com/team/pinned@sha256:" + mirrorDigest2
		err := ValidateMirrorImage("layers.example.image", other, mirrorPinned)
		if err == nil {
			t.Fatal("a different digest passed the mirror rule")
		}
		for _, want := range []string{mirrorDigest2, "70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280", "layers.example.image"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not name %q", err, want)
			}
		}
	})

	for _, value := range []string{
		"",
		"quay.io/example/pinned:latest",
		"quay.io/example/pinned",
		"quay.io/example/pinned@sha256:70BD",
		"quay.io/example/pinned@sha256:" + strings.ToUpper(mirrorDigest2),
		"quay.io/example/pinned@sha256:" + mirrorDigest2 + " trailing",
		"quay.io/example/one@sha256:" + mirrorDigest2 + " quay.io/example/two@sha256:" + mirrorDigest2,
		"quay.io/example/pn\nged@sha256:" + mirrorDigest2,
		"Example/Pinned@sha256:" + mirrorDigest2,
		"-lead@sha256:" + mirrorDigest2,
		// The first segment carries a dot, so the pullers read it as
		// the host — and an underscore is not a registry-host
		// character. Plan time must refuse it here, not at the digest
		// preflight after the provider has provisioned.
		"reg_1.example/team/app@sha256:" + mirrorDigest2,
	} {
		if err := ValidateMirrorImage("layers.example.image", value, mirrorPinned); err == nil {
			t.Errorf("ValidateMirrorImage(%q) passed, want the shape refusal", value)
		}
		if err := ValidateDigestPinnedRef("layers.example.image", value); err == nil {
			t.Errorf("ValidateDigestPinnedRef(%q) passed, want the shape refusal", value)
		}
	}
}
