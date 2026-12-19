package config

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The fail-closed rule: a scalar that resolves as a YAML float is
// refused, never truncated, in every integer field.
func TestLoadFileRefusesFloatLiterals(t *testing.T) {
	cases := []struct {
		name    string
		content string
		field   string
		literal string
	}{
		{"count fraction", "count: 1.5\n", "count", "1.5"},
		{"count fraction 2.9", "count: 2.9\n", "count", "2.9"},
		{"count exponent", "count: 1e1\n", "count", "1e1"},
		{"count exponent with mantissa", "count: 1.5e3\n", "count", "1.5e3"},
		{"count whole-number float", "count: 1.0\n", "count", "1.0"},
		{"count leading dot", "count: .5\n", "count", ".5"},
		{"count plus-signed fraction", "count: +.5\n", "count", "+.5"},
		{"count explicit float tag", "count: !!float 2\n", "count", "2"},
		{"count float via alias", "layers:\n  a: &x 1.5\ncount: *x\n", "count", "1.5"},
		{"count float via merge key", "layers:\n  d: &d\n    count: 1.5\nprefix: p\n<<: *d\n", "count", "1.5"},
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
			if !strings.Contains(err.Error(), `"`+tc.literal+`"`) {
				t.Errorf("error %q does not show the literal %q as typed", err, tc.literal)
			}
		})
	}
}

// Integer-resolving scalars are unaffected by the gate.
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

// The compatibility boundary the review round found: an alias-heavy
// but valid config must decode with every integer intact. yaml.v3
// guards against alias bombs as a ratio over the nodes a decode
// visits, so a gate schema that skipped the profiles and layers
// subtrees rejected this file with "excessive aliasing" while the
// strict decode accepted it.
func TestLoadFileAcceptsAliasHeavyConfig(t *testing.T) {
	var b strings.Builder
	b.WriteString("prefix: p\ncount: 64\nprofiles:\n")
	for i := 1; i <= 16; i++ {
		fmt.Fprintf(&b, "  p%02d: {layers: [olm]}\n", i)
	}
	b.WriteString("layers:\n  m0: &m0\n    profile: minimal\n    workers: 2\n")
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&b, "  m%d: &m%d\n    <<: *m%d\n", i, i, i-1)
	}
	b.WriteString("clusters:\n")
	for i := 1; i <= 64; i++ {
		fmt.Fprintf(&b, "  p-%d: {<<: *m300}\n", i)
	}

	f, err := LoadFile(writeConfig(t, b.String()))
	if err != nil {
		t.Fatalf("LoadFile rejected a valid alias-heavy config: %v", err)
	}
	if f.Count == nil || *f.Count != 64 {
		t.Errorf("count = %v, want 64", f.Count)
	}
	for i := 1; i <= 64; i++ {
		o := f.Clusters[fmt.Sprintf("p-%d", i)]
		if o.Workers != 2 || o.Profile != "minimal" {
			t.Errorf("clusters[p-%d] = %+v, want profile minimal and workers 2", i, o)
		}
	}
	if len(f.Layers) != 301 {
		t.Errorf("len(layers) = %d, want 301", len(f.Layers))
	}
}

// Pinned decision: a quoted integer stays refused. It is a !!str — a
// wrong type for an int field — not something the float gate
// re-interprets.
func TestLoadFileRefusesQuotedInteger(t *testing.T) {
	_, err := LoadFile(writeConfig(t, "count: \"2\"\n"))
	if err == nil {
		t.Fatal(`count: "2" must stay refused: a quoted integer is a string, not an integer scalar`)
	}
	if !strings.Contains(err.Error(), "!!str") {
		t.Errorf("error %q should be yaml's wrong-type refusal, not the float gate", err)
	}
}

// Resolve wraps the refusal with the file path.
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

// One valid config exercising every field decodes with every value
// intact.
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

// fileGate must decode the same node tree File does: yaml.v3's alias
// guard counts the nodes a decode visits, so a field the mirror skips
// would change which files LoadFile accepts (the review round's
// regression). This walk fails as soon as File grows a field the
// mirror forgets.
func TestFileGateMirrorsFileSchema(t *testing.T) {
	assertMirror(t, reflect.TypeOf(File{}), reflect.TypeOf(fileGate{}), "File")
}

// assertMirror requires gate to decode the same yaml keys into the
// same shapes as want, allowing only the gated integer fields to
// differ.
func assertMirror(t *testing.T, want, gate reflect.Type, path string) {
	t.Helper()
	if want == gate {
		return
	}
	if want.Kind() == reflect.Int &&
		(gate == reflect.TypeOf(strictCount{}) || gate == reflect.TypeOf(strictWorkers{})) {
		return
	}
	if want.Kind() != gate.Kind() {
		t.Errorf("%s: gate kind %s does not mirror %s", path, gate.Kind(), want.Kind())
		return
	}
	switch want.Kind() {
	case reflect.Pointer, reflect.Slice:
		assertMirror(t, want.Elem(), gate.Elem(), path+".elem")
	case reflect.Map:
		assertMirror(t, want.Key(), gate.Key(), path+".key")
		assertMirror(t, want.Elem(), gate.Elem(), path+".elem")
	case reflect.Struct:
		wantFields := yamlFields(t, want)
		gateFields := yamlFields(t, gate)
		if len(wantFields) != len(gateFields) {
			t.Errorf("%s: gate has %d yaml fields, want %d", path, len(gateFields), len(wantFields))
		}
		for key, wt := range wantFields {
			gt, ok := gateFields[key]
			if !ok {
				t.Errorf("%s: gate lacks yaml field %q", path, key)
				continue
			}
			assertMirror(t, wt, gt, path+"."+key)
		}
	default:
		t.Errorf("%s: gate type %s does not mirror %s", path, gate, want)
	}
}

// yamlFields maps a struct's yaml keys to field types, following
// gopkg.in/yaml.v3's field rules. Inline fields change key visibility
// in ways this walk does not model, so they are refused outright.
func yamlFields(t *testing.T, st reflect.Type) map[string]reflect.Type {
	t.Helper()
	fields := make(map[string]reflect.Type)
	for i := 0; i < st.NumField(); i++ {
		f := st.Field(i)
		if f.PkgPath != "" && !f.Anonymous {
			continue
		}
		tag := f.Tag.Get("yaml")
		if strings.Contains(tag, ",inline") {
			t.Fatalf("%s uses ,inline; extend this walk before relying on it", st)
		}
		if tag == "-" {
			continue
		}
		key := strings.Split(tag, ",")[0]
		if key == "" {
			key = strings.ToLower(f.Name)
		}
		fields[key] = f.Type
	}
	return fields
}
