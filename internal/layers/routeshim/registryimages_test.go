package routeshim

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stackrox/kind-ocp/layers"
)

// PinnedImages feeds create's digest preflight: the controller build's
// builder, pulled by the host's docker build.
func TestPinnedImagesCarryTheBuilder(t *testing.T) {
	images, err := Layer{}.PinnedImages(context.Background(), envWithSettings(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(images, []layers.PinnedImage{{Ref: DefaultBuilderImage, HostPulled: true}}) {
		t.Errorf("PinnedImages = %v, want the compiled pin host-pulled", images)
	}

	_, digest, _ := strings.Cut(DefaultBuilderImage, "@sha256:")
	mirror := "registry.example.com/mirror/golang@sha256:" + digest
	images, err = Layer{}.PinnedImages(context.Background(), envWithSettings(t, "route-shim:\n  builderImage: "+mirror+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(images, []layers.PinnedImage{{Ref: mirror, HostPulled: true}}) {
		t.Errorf("PinnedImages = %v, want the mirror %q host-pulled", images, mirror)
	}
}
