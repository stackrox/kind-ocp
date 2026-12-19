package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration wraps time.Duration so YAML accepts duration strings ("5m").
type Duration time.Duration

// UnmarshalYAML parses a duration string; an empty value leaves the duration
// unset (zero).
func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	s := strings.TrimSpace(node.Value)
	if s == "" {
		return nil
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// Flags carries explicitly-set command-line flags. Nil pointers mean the
// flag was not passed; the distinction matters for precedence.
type Flags struct {
	Prefix    *string
	Count     *int
	Profile   *string
	StateRoot *string
	// ConfigPath is the --config flag. A non-nil pointer to an empty
	// string ("--config ''") disables config-file lookup,
	// KIND_OCP_CONFIG included.
	ConfigPath *string
}

// Env carries kind-ocp environment variables. Empty strings mean unset.
type Env struct {
	Prefix     string
	Count      string
	Profile    string
	ConfigPath string
}

var prefixPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// ValidatePrefix checks that prefix can start generated cluster names.
// Enforced by Resolve and by consumers that receive a Config directly,
// so an unvalidated prefix never reaches a filesystem join.
func ValidatePrefix(prefix string) error {
	if !prefixPattern.MatchString(prefix) || len(prefix) > 40 {
		return fmt.Errorf("prefix %q is not a valid cluster name prefix (lowercase alphanumeric and '-', 1-40 chars)", prefix)
	}
	return nil
}

// LoadFile reads and strictly decodes a config file. Unknown keys are
// errors (a typo must not silently fall back to a default); so are a
// file with more than one YAML document and a float literal where an
// integer is required.
func LoadFile(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("config file %s: more than one YAML document", path)
	}
	if err := refuseFloatLiterals(b); err != nil {
		return nil, err
	}
	return &f, nil
}

// refuseFloatLiterals re-decodes the file through fileGate, raising
// the one defect the strict pass above cannot: yaml.v3 truncates float
// scalars silently into int fields, so count: 2.9 would build 2
// clusters and workers: 1.5 one worker node. It runs only after the
// strict pass succeeded, so the only error it can add is a float
// refusal; everything yaml itself raises keeps its message and
// precedence. The gate exists to refuse, not to read — nothing it
// decodes is kept. Its schema mirrors File in full because yaml.v3
// guards against alias bombs as a ratio over the nodes a decode
// visits: a partial gate visits fewer nodes and rejects alias-heavy
// files the strict pass accepts. TestFileGateMirrorsFileSchema pins
// the mirror.
func refuseFloatLiterals(b []byte) error {
	var gate fileGate
	return decodeLenient(b, &gate)
}

// decodeLenient decodes the first YAML document of b without
// unknown-field strictness; an empty document is not an error.
func decodeLenient(b []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// fileGate mirrors File field-for-field, its two integer fields
// swapped for refusing gate types. The mirror must track File exactly;
// see refuseFloatLiterals for why a partial gate breaks.
type fileGate struct {
	Prefix        string                 `yaml:"prefix"`
	Count         *strictCount           `yaml:"count"`
	Profile       string                 `yaml:"profile"`
	KindNodeImage string                 `yaml:"kindNodeImage"`
	StateRoot     string                 `yaml:"stateRoot"`
	Timeouts      Timeouts               `yaml:"timeouts"`
	Clusters      map[string]clusterGate `yaml:"clusters"`
	Profiles      map[string]Profile     `yaml:"profiles"`
	Layers        map[string]yaml.Node   `yaml:"layers"`
}

// clusterGate mirrors ClusterOverride the same way.
type clusterGate struct {
	Profile string        `yaml:"profile"`
	Workers strictWorkers `yaml:"workers"`
}

// strictCount and strictWorkers refuse the one scalar class yaml.v3
// silently truncates into an int: anything resolving as a YAML float —
// decimal point, exponent, leading dot, explicit !!float tag. Every
// other node they accept untouched, because the strict pass has
// already type-checked it and the gate keeps nothing it decodes. One
// type per field: a single gate decode cannot tell an unmarshaler its
// path, so each type bakes its field name into the refusal message.
type strictCount struct{}

func (*strictCount) UnmarshalYAML(node *yaml.Node) error {
	return refuseFloat(node, "count")
}

type strictWorkers struct{}

func (*strictWorkers) UnmarshalYAML(node *yaml.Node) error {
	return refuseFloat(node, "clusters.*.workers")
}

func refuseFloat(node *yaml.Node, field string) error {
	if node.ShortTag() == "!!float" {
		return fmt.Errorf("%s: the literal %q resolves as a floating-point number, not an integer", field, node.Value)
	}
	return nil
}

// Resolve merges defaults, the config file (if any), environment
// variables, and flags into a Config; see the package comment for
// precedence. Resolve validates only the shared scope;
// Config.ValidateCreate the create-only semantics.
func Resolve(flags Flags, env Env) (*Config, error) {
	var file *File
	// An explicit --config wins outright; an explicitly empty one
	// disables file lookup entirely, KIND_OCP_CONFIG included — that is
	// what makes printed commands paste-safe.
	path := env.ConfigPath
	if flags.ConfigPath != nil {
		path = *flags.ConfigPath
	}
	if path != "" {
		var err error
		file, err = LoadFile(path)
		if err != nil {
			return nil, fmt.Errorf("config file %s: %w", path, err)
		}
	}

	cfg := &Config{
		Prefix:        DefaultPrefix,
		Count:         DefaultCount,
		Profile:       DefaultProfile,
		KindNodeImage: DefaultKindNodeImage,
		Timeouts:      TimeoutsConfig{NodeReady: defaultNodeReadyTimeout},
		Clusters:      map[string]ClusterOverride{},
		Profiles:      map[string]Profile{},
		Layers:        map[string]yaml.Node{},
	}

	if file != nil {
		overlayFile(cfg, file)
	}
	if err := overlayEnv(cfg, env, flags); err != nil {
		return nil, err
	}
	overlayFlags(cfg, flags)

	if cfg.StateRoot == "" {
		root, err := DefaultStateRoot()
		if err != nil {
			return nil, err
		}
		cfg.StateRoot = root
	}
	if abs, err := filepath.Abs(cfg.StateRoot); err == nil {
		cfg.StateRoot = abs
	}

	// Scope-only validation; create-only semantics are checked by
	// Config.ValidateCreate in the create path.
	if err := ValidatePrefix(cfg.Prefix); err != nil {
		return nil, err
	}
	return cfg, nil
}

func overlayFile(cfg *Config, file *File) {
	if file.Prefix != "" {
		cfg.Prefix = file.Prefix
	}
	if file.Count != nil {
		cfg.Count = *file.Count
	}
	if file.Profile != "" {
		cfg.Profile = file.Profile
	}
	if file.KindNodeImage != "" {
		cfg.KindNodeImage = file.KindNodeImage
	}
	if file.StateRoot != "" {
		cfg.StateRoot = file.StateRoot
	}
	if file.Timeouts.NodeReady != 0 {
		cfg.Timeouts.NodeReady = time.Duration(file.Timeouts.NodeReady)
	}
	for k, v := range file.Clusters {
		cfg.Clusters[k] = v
	}
	for k, v := range file.Profiles {
		cfg.Profiles[k] = v
	}
	for k, v := range file.Layers {
		cfg.Layers[k] = v
	}
}

// overlayEnv applies environment values that win over the file. Values
// whose flag counterpart was passed are skipped: only the winning
// value of a key is parsed, so a malformed KIND_OCP_COUNT never fails
// a run that passes a valid --count.
func overlayEnv(cfg *Config, env Env, flags Flags) error {
	if env.Prefix != "" && flags.Prefix == nil {
		cfg.Prefix = env.Prefix
	}
	if env.Count != "" && flags.Count == nil {
		n, err := strconv.Atoi(env.Count)
		if err != nil {
			return fmt.Errorf("KIND_OCP_COUNT=%q is not a number", env.Count)
		}
		cfg.Count = n
	}
	if env.Profile != "" && flags.Profile == nil {
		cfg.Profile = env.Profile
	}
	return nil
}

func overlayFlags(cfg *Config, flags Flags) {
	if flags.Prefix != nil {
		cfg.Prefix = *flags.Prefix
	}
	if flags.Count != nil {
		cfg.Count = *flags.Count
	}
	if flags.Profile != nil {
		cfg.Profile = *flags.Profile
	}
	if flags.StateRoot != nil {
		cfg.StateRoot = *flags.StateRoot
	}
}
