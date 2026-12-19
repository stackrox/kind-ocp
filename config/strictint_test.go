package config

import (
	"strings"
	"testing"
	"time"
)

// The fail-closed rule: a scalar that resolves as a YAML float never
// truncates into an integer field. yaml.v3 would otherwise decode
// count: 2.9 as 2 and workers: 1.5 as 1.
func TestLoadFileRefusesFloatLiterals(t *testing.T) {
	cases := []struct {
		name    string
		content string
		field   string // the error must name the field
		literal string // and the literal exactly as typed
	}{
		{"count fraction", "count: 1.5\n", "count", "1.5"},
		{"count fraction 2.9", "count: 2.9\n", "count", "2.9"},
		{"count exponent", "count: 1e1\n", "count", "1e1"},
		{"count whole-number float", "count: 1.0\n", "count", "1.0"},
		{"count leading dot", "count: .5\n", "count", ".5"},
		{"count explicit float tag", "count: !!float 2\n", "count", "2"},
		{"count float via alias", "layers:\n  a: &x 1.5\ncount: *x\n", "count", "1.5"},
		{"workers fraction", "count: 1\nclusters:\n  kind-ocp-1:\n    workers: 1.5\n", "workers", "1.5"},
		{"workers exponent", "count: 1\nclusters:\n  kind-ocp-1:\n    workers: 2e1\n", "workers", "2e1"},
		{"workers explicit float tag", "count: 1\nclusters:\n  kind-ocp-1:\n    workers: !!float 3\n", "workers", "3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFile(writeConfig(t, tc.content))
			if err == nil {
				t.Fatalf("LoadFile accepted a float where an integer is required:\n%s", tc.content)
			}
			if !strings.Contains(err.Error(), tc.field) {
				t.Errorf("error %q does not name the field %q", err, tc.field)
			}
			if !strings.Contains(err.Error(), tc.literal) {
				t.Errorf("error %q does not show the literal as typed (%q)", err, tc.literal)
			}
		})
	}
}

// Integer-resolving scalars decode exactly as before the strict gate.
func TestLoadFileAcceptsIntegerLiterals(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{"count plain", "count: 2\n", 2},
		{"count explicit int tag", "count: !!int 2\n", 2},
		{"count hex", "count: 0x10\n", 16},
		{"count plus sign", "count: +2\n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := LoadFile(writeConfig(t, tc.content))
			if err != nil {
				t.Fatalf("LoadFile: %v", err)
			}
			if f.Count == nil || *f.Count != tc.want {
				t.Errorf("count = %v, want %d", f.Count, tc.want)
			}
		})
	}

	t.Run("workers plain", func(t *testing.T) {
		f, err := LoadFile(writeConfig(t, "count: 1\nclusters:\n  kind-ocp-1:\n    workers: 2\n"))
		if err != nil {
			t.Fatalf("LoadFile: %v", err)
		}
		if got := f.Clusters["kind-ocp-1"].Workers; got != 2 {
			t.Errorf("workers = %d, want 2", got)
		}
	})
}

// Pinned decision: a quoted integer stays refused. It is a !!str — a
// wrong type for an int field — exactly as before the strict gate.
func TestLoadFileRefusesQuotedInteger(t *testing.T) {
	_, err := LoadFile(writeConfig(t, "count: \"2\"\n"))
	if err == nil {
		t.Fatal(`count: "2" must stay refused: a quoted integer is a string, not an integer scalar`)
	}
	if !strings.Contains(err.Error(), "!!str") {
		t.Errorf("error %q should be yaml's wrong-type refusal, not the float gate", err)
	}
}

// The user-facing path: Resolve wraps the refusal with the file path.
func TestResolveRefusesFloatCount(t *testing.T) {
	file := writeConfig(t, "count: 2.9\n")
	_, err := Resolve(Flags{ConfigPath: strPtr(file)}, Env{})
	if err == nil {
		t.Fatal("expected Resolve to refuse count: 2.9")
	}
	for _, want := range []string{file, "count", "2.9"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

// One valid config exercising every field decodes to the exact values
// the pre-strict decode produced; this test was green against the
// truncating decode before the strict gate landed.
func TestLoadFileGoldenConfig(t *testing.T) {
	file := writeConfig(t, `
prefix: team-a
count: 2
profile: minimal
kindNodeImage: kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed
stateRoot: /tmp/kind-ocp-state
timeouts:
  nodeReady: 3m
clusters:
  team-a-1:
    profile: full
    workers: 2
profiles:
  olm-only:
    layers: [olm]
layers:
  olm:
    version: v0.99.0
`)
	f, err := LoadFile(file)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if f.Prefix != "team-a" ||
		f.Count == nil || *f.Count != 2 ||
		f.Profile != "minimal" ||
		f.KindNodeImage != "kindest/node:v1.36.4@sha256:099e049362a1526b2db71494e1947aae99bd16290d7c895f2b7ea312e3cbfaed" ||
		f.StateRoot != "/tmp/kind-ocp-state" ||
		time.Duration(f.Timeouts.NodeReady) != 3*time.Minute {
		t.Errorf("scalar fields = %+v", *f)
	}
	if o := f.Clusters["team-a-1"]; o.Profile != "full" || o.Workers != 2 {
		t.Errorf("clusters[team-a-1] = %+v, want profile full and workers 2", o)
	}
	if p := f.Profiles["olm-only"]; len(p.Layers) != 1 || p.Layers[0] != "olm" {
		t.Errorf("profiles[olm-only] = %+v, want layers [olm]", p)
	}
	var layer struct {
		Version string `yaml:"version"`
	}
	node := f.Layers["olm"]
	if err := node.Decode(&layer); err != nil || layer.Version != "v0.99.0" {
		t.Errorf("layers[olm] decodes to %+v, err %v; want version v0.99.0", layer, err)
	}
}
