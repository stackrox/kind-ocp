package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"strings"
	"testing"

	"github.com/stackrox/kind-ocp/config"
)

// TestParseFlagsCountPath pins the parse-to-validation path the
// single-cluster rule lives on: an omitted count is the recipe's own
// default (1 — the whole topology), and any other count is a real
// value the guard refuses — never the unset-default sentinel in
// disguise.
func TestParseFlagsCountPath(t *testing.T) {
	cfg, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatalf("parseFlags with no flags = %v", err)
	}
	if cfg.Count != 1 {
		t.Errorf("omitted count = %d, want the recipe's default 1", cfg.Count)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{args: []string{"--count", "0"}, want: "must be 1"},
		{args: []string{"--count", "2"}, want: "must be 1"},
		{args: []string{"--count=1"}, want: ""},
	} {
		cfg, err := parseFlags(tc.args, io.Discard)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("parseFlags %v: unexpected refusal: %v", tc.args, err)
		case tc.want == "" && cfg.Count != 1:
			t.Errorf("parseFlags %v: count = %d, want 1", tc.args, cfg.Count)
		case tc.want != "" && err == nil:
			t.Errorf("parseFlags %v: expected a refusal naming %q", tc.args, tc.want)
		case tc.want != "" && !strings.Contains(err.Error(), tc.want):
			t.Errorf("parseFlags %v: refusal %q does not name %q", tc.args, err, tc.want)
		}
	}
}

// TestRequireSingleCluster pins the topology's whole shape: the recipe
// proves one exposed cluster, so a prefix with any other count cannot
// carry it.
func TestRequireSingleCluster(t *testing.T) {
	for _, tc := range []struct {
		count int
		want  string
	}{
		{count: 0, want: "must be 1"},
		{count: 2, want: "must be 1"},
		{count: 1, want: ""},
	} {
		err := requireSingleCluster(&config.Config{Count: tc.count})
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("count %d: unexpected refusal: %v", tc.count, err)
		case tc.want != "" && err == nil:
			t.Errorf("count %d: expected a refusal naming %q", tc.count, tc.want)
		case tc.want != "" && !strings.Contains(err.Error(), tc.want):
			t.Errorf("count %d: refusal %q does not name %q", tc.count, err, tc.want)
		}
	}
}

func TestParseFlagsRejectsUnknownFlags(t *testing.T) {
	if _, err := parseFlags([]string{"--nope"}, io.Discard); err == nil {
		t.Error("parseFlags accepted an unknown flag")
	}
}

// TestParseFlagsHelpPrintsUsageAndReturnsHelp pins the help path:
// -h prints the usage to the writer the caller chooses and returns
// flag.ErrHelp — which main turns into a successful exit before
// anything deploys.
func TestParseFlagsHelpPrintsUsageAndReturnsHelp(t *testing.T) {
	var usage bytes.Buffer
	cfg, err := parseFlags([]string{"-h"}, &usage)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parseFlags -h = %v, want flag.ErrHelp (the signal main exits 0 on)", err)
	}
	if cfg != nil {
		t.Error("parseFlags -h returned a config — a help request must not reach deployment")
	}
	if !strings.Contains(usage.String(), "-count") || !strings.Contains(usage.String(), "-state-root") {
		t.Errorf("parseFlags -h printed no usage (got %q)", usage.String())
	}
	if strings.Contains(usage.String(), "flag: help requested") {
		t.Errorf("the help path leaked the flag set's error text: %q", usage.String())
	}
}

func TestResolveConfigUsesKindOCPDefaults(t *testing.T) {
	cfg, err := resolveConfig("", "", 1)
	if err != nil {
		t.Fatalf("resolveConfig with no flags = %v", err)
	}
	if cfg.Prefix != config.DefaultPrefix || cfg.Count != 1 || cfg.Profile != config.DefaultProfile {
		t.Errorf("defaults = %q/%d/%q, want kind-ocp's prefix and profile and the recipe's count", cfg.Prefix, cfg.Count, cfg.Profile)
	}
	if cfg.KindNodeImage != config.DefaultKindNodeImage {
		t.Error("the example does not run on the pinned node image")
	}
	if cfg.StateRoot == "" {
		t.Error("the state root did not resolve")
	}
}

func TestResolveConfigAppliesOverrides(t *testing.T) {
	cfg, err := resolveConfig("infinispan-demo", "/tmp/example-state", 1)
	if err != nil {
		t.Fatalf("resolveConfig = %v", err)
	}
	if cfg.Prefix != "infinispan-demo" || cfg.StateRoot != "/tmp/example-state" {
		t.Errorf("overrides not applied: %q/%q", cfg.Prefix, cfg.StateRoot)
	}
}

func TestDeleteCommandQuotesForCopyPaste(t *testing.T) {
	cfg := &config.Config{Prefix: "pre fix", StateRoot: "/tmp/state root"}
	command := deleteCommand(cfg)
	if !strings.Contains(command, "--config ''") {
		t.Errorf("the cleanup command does not pin --config against an ambient config: %s", command)
	}
	if !strings.Contains(command, "'pre fix'") || !strings.Contains(command, "'/tmp/state root'") {
		t.Errorf("the cleanup command does not quote its arguments: %s", command)
	}
}
