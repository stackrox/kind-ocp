package monitoring

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/stackrox/kind-ocp/internal/digestcheck"
	"github.com/stackrox/kind-ocp/internal/layers/monitoring/monitoringpins"
	"github.com/stackrox/kind-ocp/layers"
)

// PinnedImages feeds create's digest preflight: the images the kind
// nodes pull plus the host-pulled builder. BundleImage stays outside:
// create never pulls it. Under mirror overrides the effective
// references are probed, never the compiled pins they replaced.
func TestPinnedImagesCarryTheDeployedPinsAndTheHostPulledBuilder(t *testing.T) {
	images, err := Layer{}.PinnedImages(context.Background(), layers.Env{})
	if err != nil {
		t.Fatal(err)
	}
	want := []layers.PinnedImage{
		{Ref: monitoringpins.CatalogServerImage},
		{Ref: monitoringpins.PrometheusImage},
		{Ref: monitoringpins.OperatorImagePin.DigestRef()},
		{Ref: monitoringpins.ReloaderImagePin.DigestRef()},
		{Ref: monitoringpins.BuilderImage, HostPulled: true},
	}
	if !slices.Equal(images, want) {
		t.Fatalf("PinnedImages = %v, want %v", images, want)
	}
	for _, img := range images {
		if _, _, _, err := digestcheck.PinnedDigestURL(img.Ref); err != nil {
			t.Errorf("the pinned ref %q does not resolve to a digest URL: %v", img.Ref, err)
		}
	}
	if slices.ContainsFunc(images, func(img layers.PinnedImage) bool {
		return img.Ref == monitoringpins.BundleImage
	}) {
		t.Error("PinnedImages carries BundleImage, which create never pulls")
	}

	settingsYAML := "monitoring:\n  images:\n"
	for _, pin := range []struct {
		key, value string
	}{
		{"catalogServer", monitoringpins.CatalogServerImage},
		{"prometheus", monitoringpins.PrometheusImage},
		{"operator", monitoringpins.OperatorImagePin.DigestRef()},
		{"reloader", monitoringpins.ReloaderImagePin.DigestRef()},
	} {
		_, digest, _ := strings.Cut(pin.value, "@sha256:")
		mirror := "registry.example.com/mirror/monitoring@sha256:" + digest
		settingsYAML += "    " + pin.key + ": " + mirror + "\n"
	}
	_, builderDigest, _ := strings.Cut(monitoringpins.BuilderImage, "@sha256:")
	builderMirror := "registry.example.com/mirror/golang@sha256:" + builderDigest
	settingsYAML += "  builderImage: " + builderMirror + "\n"

	images, err = Layer{}.PinnedImages(context.Background(), envWithSettings(t, settingsYAML))
	if err != nil {
		t.Fatal(err)
	}
	mirror := func(ref string) string {
		_, digest, _ := strings.Cut(ref, "@sha256:")
		return "registry.example.com/mirror/monitoring@sha256:" + digest
	}
	want = []layers.PinnedImage{
		{Ref: mirror(monitoringpins.CatalogServerImage)},
		{Ref: mirror(monitoringpins.PrometheusImage)},
		{Ref: mirror(monitoringpins.OperatorImagePin.DigestRef())},
		{Ref: mirror(monitoringpins.ReloaderImagePin.DigestRef())},
		{Ref: builderMirror, HostPulled: true},
	}
	if !slices.Equal(images, want) {
		t.Fatalf("PinnedImages(mirrors) = %v, want %v", images, want)
	}
}
