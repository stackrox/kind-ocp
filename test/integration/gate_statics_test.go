package integration

// No build tag: this file runs in `make test` (no Docker) and in the
// tagged suites alike. It holds the local gate's offline statics —
// the action-YAML file-level invariants and the per-step wiring
// preflights. Each check's why sits with the check itself, in
// checkGateStatics.
//
// The id/env/output tables here transcribe lib.sh's
// expected_step_id/expected_step_env/expected_action_outputs. A
// drift between the two copies is caught live, not here: lib.sh's
// check_step re-asserts them against the action.yml on every
// invocation, while this file only ever sees its own copy — the
// residual, recorded in docs/agent-worklog/local-gate-testinfra.md.
//
// What stays in bash: gate_pins_resolve (network resolution of every
// remote pin), the live scenarios in their entirety, and run_step's
// per-invocation check_step. tools/local-gate.sh's header documents
// the split.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// gateFileKey names one body the statics check reads. Each of the
// five YAML files is named individually (a directory scan could
// lose files); the sixth body is the operative lib.sh the actions
// source, the seventh the harness lib whose step arrays the
// drivers iterate, and the remaining nine the dispatcher and the
// scenario files it sources — every bash body that runs inside
// the gate's shell, so the step-array write scan below covers
// them all.
type gateFileKey string

const (
	gateCreateYML    gateFileKey = "../../.github/actions/create/action.yml"
	gateDeleteYML    gateFileKey = "../../.github/actions/delete/action.yml"
	gateStartYML     gateFileKey = "../../.github/actions/start-load-balancer/action.yml"
	gateStopYML      gateFileKey = "../../.github/actions/stop-load-balancer/action.yml"
	gateSelfTest     gateFileKey = "../../.github/workflows/action-self-test.yaml"
	gateActionLib    gateFileKey = "../../.github/actions/lib.sh"
	gateHarnessLib   gateFileKey = "../../tools/local-gate/lib.sh"
	gateDispatcher   gateFileKey = "../../tools/local-gate.sh"
	gateYaml         gateFileKey = "../../tools/local-gate/yaml.sh"
	gateTokenprobe   gateFileKey = "../../tools/local-gate/tokenprobe.sh"
	gateSmoke        gateFileKey = "../../tools/local-gate/smoke.sh"
	gateE2E          gateFileKey = "../../tools/local-gate/e2e.sh"
	gateFailure      gateFileKey = "../../tools/local-gate/failure.sh"
	gateVerifykill   gateFileKey = "../../tools/local-gate/verifykill.sh"
	gateSpaced       gateFileKey = "../../tools/local-gate/spaced.sh"
	gateLB           gateFileKey = "../../tools/local-gate/lb.sh"
	gateVersionRef               = "../../VERSION"
	gateInstallerRef             = "../../install.sh"
)

// gateBashFiles lists every gate bash body in the dispatcher's own
// source order. The step arrays are global to the gate's shell, so
// a write from any of these files would change the sequence the
// drivers iterate; the write scan reads them all.
var gateBashFiles = []gateFileKey{
	gateDispatcher,
	gateHarnessLib,
	gateYaml,
	gateTokenprobe,
	gateSmoke,
	gateE2E,
	gateFailure,
	gateVerifykill,
	gateSpaced,
	gateLB,
}

// gateStepArrayNames are the four harness step arrays, in
// declaration order; gateOfArray maps each to its gate.
var gateStepArrayNames = []string{
	"CREATE_RUN_STEPS",
	"DELETE_RUN_STEPS",
	"START_RUN_STEPS",
	"STOP_RUN_STEPS",
}

var gateOfArray = map[string]string{
	"CREATE_RUN_STEPS": "create",
	"DELETE_RUN_STEPS": "delete",
	"START_RUN_STEPS":  "start-load-balancer",
	"STOP_RUN_STEPS":   "stop-load-balancer",
}

// The only expression forms the recorded expectations carry (checked
// against the declared inputs and step ids, never resolved).
const (
	gatePInputs     = "${{ inputs."
	gatePSteps      = "${{ steps."
	gatePActionPath = "${{ github.action_path }}"
	gatePEnd        = " }}"
)

// The step arrays are parsed, not transcribed: these regexes read
// the blocks out of tools/local-gate/lib.sh — one opening line
// naming the array, then one quoted step name per line, then the
// closing paren, then the readonly marker. That shape is the
// contract; anything else is an error, never a vacuous pass.
var (
	gateArrayOpenRe = regexp.MustCompile(`^([A-Z_]+_RUN_STEPS)=\($`)
	gateArrayItemRe = regexp.MustCompile(`^  "(.*)"$`)
)

// gateLibRunSteps parses the four step arrays out of the harness
// lib body — the arrays the drivers iterate, so the check compares
// each action.yml against what actually drives the scenarios. The
// readonly marker after each block is part of the format: it is
// what makes the runtime arrays equal to the parsed declarations
// (a later write fails the gate instead of changing the sequence),
// and each array must be read back as "${NAME[@]}" somewhere in
// the body, or the drivers do not follow it. decl returns the
// verbatim declaration lines — opener, items, closing paren,
// marker — for the runtime immutability probe.
func gateLibRunSteps(body string) (map[string][]string, string, error) {
	lines := strings.Split(body, "\n")
	arrays := map[string][]string{}
	var decl []string
	for i := 0; i < len(lines); i++ {
		m := gateArrayOpenRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		gate, known := gateOfArray[m[1]]
		if !known {
			return nil, "", fmt.Errorf("unknown step array %s", m[1])
		}
		if _, dup := arrays[gate]; dup {
			return nil, "", fmt.Errorf("%s is declared more than once", m[1])
		}
		open := i
		var steps []string
		closed := false
		for i++; i < len(lines); i++ {
			if lines[i] == ")" {
				closed = true
				break
			}
			im := gateArrayItemRe.FindStringSubmatch(lines[i])
			if im == nil {
				return nil, "", fmt.Errorf("%s carries a line that is not one quoted step name: %q", m[1], lines[i])
			}
			steps = append(steps, im[1])
		}
		if !closed || len(steps) == 0 {
			return nil, "", fmt.Errorf("%s is empty or unterminated", m[1])
		}
		if i+1 >= len(lines) || lines[i+1] != "readonly "+m[1] {
			return nil, "", fmt.Errorf("%s is not followed by the line 'readonly %s' — without the marker a write past the declaration could change the sequence the drivers iterate while this check still reads the declaration", m[1], m[1])
		}
		decl = append(decl, lines[open:i+2]...)
		arrays[gate] = steps
	}
	for _, name := range gateStepArrayNames {
		if _, ok := arrays[gateOfArray[name]]; !ok {
			return nil, "", fmt.Errorf("%s is missing", name)
		}
		if !strings.Contains(body, `"${`+name+`[@]}"`) {
			return nil, "", fmt.Errorf("%s is never read as \"${%s[@]}\" — no driver iterates it, so the statics would pin a sequence nothing runs", name, name)
		}
	}
	return arrays, strings.Join(decl, "\n"), nil
}

// gateStepArrayWrites returns each line of a gate bash body that
// references a step array outside the shapes the format contract
// allows: a comment line; a "${NAME[@]}" read; and, in the harness
// lib alone, the declaration opener and the readonly marker (the
// parser owns those there). Everything else — an assignment, an
// unset, a declare, a re-declaration block in another file — is
// reported: the arrays are global to the gate's shell, readonly
// makes the live gate refuse the write, and this scan refuses the
// same text under make test, where nothing runs. A new legitimate
// shape must extend the allowlist deliberately; an unrecognized
// line is never passed over silently.
func gateStepArrayWrites(harnessLib bool, body string) []string {
	var bad []string
	for i, line := range strings.Split(body, "\n") {
		refs := false
		residue := line
		for _, name := range gateStepArrayNames {
			if strings.Contains(line, name) {
				refs = true
			}
			residue = strings.ReplaceAll(residue, `"${`+name+`[@]}"`, "")
		}
		if !refs {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if harnessLib {
			marker := false
			for _, name := range gateStepArrayNames {
				if trimmed == "readonly "+name {
					marker = true
					break
				}
			}
			if gateArrayOpenRe.MatchString(line) || marker {
				continue
			}
		}
		for _, name := range gateStepArrayNames {
			if strings.Contains(residue, name) {
				bad = append(bad, fmt.Sprintf("line %d references the step array %s outside a \"${%s[@]}\" read — the arrays are readonly and global to the gate's shell, so this line would fail the live gate; refuse it here too", i+1, name, name))
				break
			}
		}
	}
	return bad
}

// gateStepIDs transcribes expected_step_id: the id the named run step
// must declare. The later steps' env and the create action's outputs
// reference steps.scope / steps.clusters, so the ids are part of the
// wiring.
var gateStepIDs = map[string]string{
	"create/Resolve the scope":        "scope",
	"create/Emit the clusters output": "clusters",
}

// gateStepEnv transcribes expected_step_env: the exact env mapping
// the named run step must declare, one KEY=VALUE line per entry, the
// VALUE verbatim from the action.yml. No expression is ever
// resolved; ACTION_LIB/ACTION_VERSION_FILE/ACTION_INSTALLER are the
// non-input mappings.
var gateStepEnv = map[string][]string{
	"create/Validate the inputs": {
		"INPUT_CONFIG=${{ inputs.config }}",
		"INPUT_KIND_OCP_VERSION=${{ inputs.kind_ocp_version }}",
		"INPUT_GO_VERSION=${{ inputs.go_version }}",
		"INPUT_USE_RELEASE_BINARY=${{ inputs.use_release_binary }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
		"ACTION_VERSION_FILE=${{ github.action_path }}/../../../VERSION",
	},
	"create/Resolve the scope": {
		"INPUT_PREFIX=${{ inputs.prefix }}",
		"INPUT_STATE_ROOT=${{ inputs.state_root }}",
	},
	"create/Install kind-ocp": {
		"INPUT_KIND_OCP_VERSION=${{ inputs.kind_ocp_version }}",
		"INPUT_USE_RELEASE_BINARY=${{ inputs.use_release_binary }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
		"ACTION_VERSION_FILE=${{ github.action_path }}/../../../VERSION",
		"ACTION_INSTALLER=${{ github.action_path }}/../../../install.sh",
	},
	"create/Create the clusters": {
		"INPUT_COUNT=${{ inputs.count }}",
		"INPUT_PROFILE=${{ inputs.profile }}",
		"INPUT_CONFIG=${{ inputs.config }}",
		"KIND_OCP_ACTION_PREFIX=${{ steps.scope.outputs.prefix }}",
		"KIND_OCP_ACTION_STATE_ROOT=${{ steps.scope.outputs.state_root }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"create/Emit the clusters output": {
		"INPUT_CONFIG=${{ inputs.config }}",
		"KIND_OCP_ACTION_PREFIX=${{ steps.scope.outputs.prefix }}",
		"KIND_OCP_ACTION_STATE_ROOT=${{ steps.scope.outputs.state_root }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"create/Verify the clusters": {
		"INPUT_CONFIG=${{ inputs.config }}",
		"KIND_OCP_ACTION_PREFIX=${{ steps.scope.outputs.prefix }}",
		"KIND_OCP_ACTION_STATE_ROOT=${{ steps.scope.outputs.state_root }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"start-load-balancer/Validate the inputs and unexclude the cluster nodes": {
		"INPUT_CLUSTERS_FILE=${{ inputs.clusters_file }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"start-load-balancer/Install the cloud provider": {
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"start-load-balancer/Start the cloud provider": {
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"stop-load-balancer/Stop the cloud provider": {
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"stop-load-balancer/Clean up the load balancer containers": {
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
	"delete/Validate the inputs": {
		"INPUT_PREFIX=${{ inputs.prefix }}",
		"INPUT_STATE_ROOT=${{ inputs.state_root }}",
		"INPUT_KIND_OCP_VERSION=${{ inputs.kind_ocp_version }}",
		"INPUT_GO_VERSION=${{ inputs.go_version }}",
		"INPUT_USE_RELEASE_BINARY=${{ inputs.use_release_binary }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
		"ACTION_VERSION_FILE=${{ github.action_path }}/../../../VERSION",
	},
	"delete/Install kind-ocp": {
		"INPUT_KIND_OCP_VERSION=${{ inputs.kind_ocp_version }}",
		"INPUT_USE_RELEASE_BINARY=${{ inputs.use_release_binary }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
		"ACTION_VERSION_FILE=${{ github.action_path }}/../../../VERSION",
		"ACTION_INSTALLER=${{ github.action_path }}/../../../install.sh",
	},
	"delete/Delete the clusters": {
		"INPUT_PREFIX=${{ inputs.prefix }}",
		"INPUT_STATE_ROOT=${{ inputs.state_root }}",
		"ACTION_LIB=${{ github.action_path }}/../lib.sh",
	},
}

// gateActionOutputs transcribes expected_action_outputs: the exact
// outputs section each action must declare; the delete action and the
// LoadBalancer pair declare none.
var gateActionOutputs = map[string][]string{
	"create": {
		"prefix=${{ steps.scope.outputs.prefix }}",
		"state_root=${{ steps.scope.outputs.state_root }}",
		"clusters=${{ steps.clusters.outputs.clusters }}",
		"clusters_file=${{ steps.clusters.outputs.clusters_file }}",
	},
	"delete":              nil,
	"start-load-balancer": nil,
	"stop-load-balancer":  nil,
}

// gateInputShape/gateStepShape/gateActionShape are the subsets of an
// action document the check asserts. The forbidden overrides and the
// input default decode into yaml.Node so key PRESENCE is the
// refusal: a zero node means the key is absent, while `if: null` and
// `if: false` decode into nodes like any declared override — the gate
// runs every step unconditionally in its own scratch directory and
// takes every failure, so a decoded false must not read as absence
// either. Run is *string: nil covers a missing or null run key (not
// a run step); a declared empty run is still a run step. The
// default's node tag keeps the scalar's YAML type.
type gateInputShape struct {
	Default yaml.Node `yaml:"default"`
}

type gateStepShape struct {
	Name             string            `yaml:"name"`
	ID               string            `yaml:"id"`
	If               yaml.Node         `yaml:"if"`
	Shell            string            `yaml:"shell"`
	Run              *string           `yaml:"run"`
	WorkingDirectory yaml.Node         `yaml:"working-directory"`
	ContinueOnError  yaml.Node         `yaml:"continue-on-error"`
	Env              map[string]string `yaml:"env"`
}

type gateActionShape struct {
	Inputs  map[string]gateInputShape `yaml:"inputs"`
	Outputs map[string]struct {
		Value string `yaml:"value"`
	} `yaml:"outputs"`
	Runs struct {
		Steps []gateStepShape `yaml:"steps"`
	} `yaml:"runs"`
}

// gateEnvTokenRe finds every INPUT_*/ACTION_LIB/ACTION_INSTALLER a
// run script references — the transcription of check_step's grep,
// which is the contract: composite run steps get no automatic INPUT_*
// variables, so an unmapped reference is an unset variable on a real
// runner.
var gateEnvTokenRe = regexp.MustCompile(`(INPUT_[A-Z0-9_]+|ACTION_LIB|ACTION_INSTALLER)`)

var (
	gateUsesLineRe   = regexp.MustCompile(`^[[:space:]]*-?[[:space:]]*uses:`)
	gatePinnedRe     = regexp.MustCompile(`uses: [^@[:space:]]+@[0-9a-f]{40} # .+$`)
	gatePinCommentRe = regexp.MustCompile(` # .+$`)
	gateCommentRe    = regexp.MustCompile(`^[[:space:]]*#`)
)

// stripPinComment returns a mutation that removes the version
// comment from the first pinned uses: line of dep, selecting the
// line by dependency name — never by its current SHA or comment, so
// a routine pin bump cannot rot the fixture's anchor. It reports
// false when no pinned line for dep exists.
func stripPinComment(dep string) func(string) (string, bool) {
	return func(body string) (string, bool) {
		for _, line := range strings.Split(body, "\n") {
			if !strings.Contains(line, "uses: "+dep+"@") || !gatePinnedRe.MatchString(line) {
				continue
			}
			stripped := strings.TrimSuffix(line, gatePinCommentRe.FindString(line))
			return strings.Replace(body, line, stripped, 1), true
		}
		return "", false
	}
}

// gateActionFile pairs each action's yml body with its gate name (the
// key the recorded wiring tables use and the step arrays hang off).
var gateActionFiles = []struct {
	name string
	key  gateFileKey
}{
	{"create", gateCreateYML},
	{"delete", gateDeleteYML},
	{"start-load-balancer", gateStartYML},
	{"stop-load-balancer", gateStopYML},
}

// readGateStatics loads the sixteen bodies — the five action and
// workflow YAML files, the operative lib, and the ten gate bash
// files — fail-closed: a missing file is an error naming it, never
// a vacuous pass.
func readGateStatics(t *testing.T) map[gateFileKey]string {
	t.Helper()
	bodies := map[gateFileKey]string{}
	keys := []gateFileKey{gateCreateYML, gateDeleteYML, gateStartYML, gateStopYML, gateSelfTest, gateActionLib}
	keys = append(keys, gateBashFiles...)
	for _, key := range keys {
		body, err := os.ReadFile(string(key))
		if err != nil {
			t.Fatalf("reading %s: %v — the statics check must never pass vacuously", key, err)
		}
		bodies[key] = string(body)
	}
	return bodies
}

// gateUnmarshalStream parses a YAML stream the way the runner
// consumes these files: the first document decodes into dst, and
// nothing may follow it — a trailing document never runs on a
// runner, and its bytes would be invisible to every check below, so
// presence alone is a refusal. A parse failure anywhere in the
// stream is a refusal too.
func gateUnmarshalStream(body string, dst any) error {
	dec := yaml.NewDecoder(strings.NewReader(body))
	if err := dec.Decode(dst); err != nil {
		if err == io.EOF {
			return fmt.Errorf("no YAML document in the stream")
		}
		return err
	}
	var extra any
	err := dec.Decode(&extra)
	switch err {
	case nil:
		return fmt.Errorf("a trailing YAML document follows the first — one file, one action document")
	case io.EOF:
		return nil
	default:
		return err
	}
}

// gateYAMLScalar spells a scalar node the way its YAML source does —
// quoted only when it is a string — keeping the boolean false
// distinct from the string 'false' in violation text.
func gateYAMLScalar(n yaml.Node) string {
	switch {
	case n.IsZero():
		return "nothing"
	case n.Tag == "!!null":
		return "null"
	case n.Tag == "!!str":
		return "'" + n.Value + "'"
	default:
		return n.Value
	}
}

// checkGateStatics asserts every ported invariant and returns each
// violation it finds. It takes the bodies so the mutation test can
// feed deliberate breaks; the real-files test passes the tree's own.
func checkGateStatics(bodies map[gateFileKey]string) []string {
	var violations []string
	addf := func(format string, args ...any) {
		violations = append(violations, fmt.Sprintf(format, args...))
	}
	path := func(key gateFileKey) string { return strings.TrimPrefix(string(key), "../../") }

	// -- file-level invariants -------------------------------------
	var shapes []gateActionShape
	for _, af := range gateActionFiles {
		var shape gateActionShape
		if err := gateUnmarshalStream(bodies[af.key], &shape); err != nil {
			addf("%s must parse as YAML: %v", path(af.key), err)
			shapes = append(shapes, gateActionShape{})
			continue
		}
		shapes = append(shapes, shape)
	}
	var wf selfTestShape
	if err := gateUnmarshalStream(bodies[gateSelfTest], &wf); err != nil {
		addf("%s must parse as YAML: %v", path(gateSelfTest), err)
	}

	// No ${{ }} inside any run: script. By design the actions keep
	// ${{ }} out of run: scripts (values cross as environment
	// variables); the self-test keeps it out of run: too — its env:
	// blocks do use it, which is safe. The operative lib is sourced
	// into run: scripts, so the same rule covers it — and it must
	// parse under bash -n so a typo'd leg fails here, not at a
	// scenario run.
	for i, af := range gateActionFiles {
		for _, step := range shapes[i].Runs.Steps {
			if step.Run != nil && strings.Contains(*step.Run, "${{") {
				addf("%s: step '%s' carries a ${{ }} expression inside a run: script — values cross through env: mappings, never script language", path(af.key), step.Name)
			}
		}
	}
	if job, ok := wf.Jobs[selfTestJobName]; ok {
		for _, step := range job.Steps {
			if step.Run != "" && strings.Contains(step.Run, "${{") {
				addf("%s: step '%s' carries a ${{ }} expression inside a run: script — values cross through env: mappings, never script language", path(gateSelfTest), step.Name)
			}
		}
	}
	if strings.Contains(bodies[gateActionLib], "${{") {
		addf("%s carries a ${{ }} expression — it is sourced into run: scripts", path(gateActionLib))
	}
	if errText := bashSyntaxError(bodies[gateActionLib]); errText != "" {
		addf("%s: %s", path(gateActionLib), errText)
	}

	// The trigger and pin checks run over the five files
	// EXPLICITLY: the named files are the whole set a directory scan
	// could lose.
	for _, key := range []gateFileKey{gateCreateYML, gateDeleteYML, gateStartYML, gateStopYML, gateSelfTest} {
		for _, line := range strings.Split(bodies[key], "\n") {
			if strings.Contains(line, "pull_request_target") && !gateCommentRe.MatchString(line) {
				addf("pull_request_target in %s", path(key))
			}
		}
	}
	// Every non-local uses: is SHA-pinned with a version comment —
	// a text scan, because the version comment is a YAML comment the
	// decoded tree cannot see.
	for _, key := range []gateFileKey{gateCreateYML, gateDeleteYML, gateStartYML, gateStopYML, gateSelfTest} {
		var bad []string
		for _, line := range strings.Split(bodies[key], "\n") {
			if !gateUsesLineRe.MatchString(line) || strings.Contains(line, "uses: ./") {
				continue
			}
			if !gatePinnedRe.MatchString(line) {
				bad = append(bad, line)
			}
		}
		if len(bad) > 0 {
			addf("%s: uses: lines not SHA-pinned with a version comment:\n%s", path(key), strings.Join(bad, "\n"))
		}
	}

	// -- per-action: step arrays, per-step wiring, outputs ----------
	libArrays, _, arrErr := gateLibRunSteps(bodies[gateHarnessLib])
	if arrErr != nil {
		addf("tools/local-gate/lib.sh: %v — the step arrays are the drivers' call sequence and this check reads them from that file; it must never pass vacuously", arrErr)
	}
	for _, key := range gateBashFiles {
		for _, v := range gateStepArrayWrites(key == gateHarnessLib, bodies[key]) {
			addf("%s: %s", path(key), v)
		}
	}
	for i, af := range gateActionFiles {
		shape := shapes[i]
		yml := path(af.key)

		// Parsed out of lib.sh, not transcribed — see gateLibRunSteps.
		var declared []string
		for _, step := range shape.Runs.Steps {
			if step.Run != nil {
				declared = append(declared, step.Name)
			}
		}
		recorded := libArrays[af.name]
		if !equalStrings(declared, recorded) {
			addf("%s: the declared run steps and the gate's recorded step array for %s differ:\n%s", yml, af.name, strings.Join(declared, "\n"))
		}

		declaredInputs := map[string]bool{}
		for name := range shape.Inputs {
			declaredInputs[name] = true
		}
		declaredIDs := map[string]bool{}
		for _, step := range shape.Runs.Steps {
			if step.ID != "" {
				declaredIDs[step.ID] = true
			}
		}

		for _, step := range shape.Runs.Steps {
			if step.Run == nil {
				continue
			}
			gateCheckStep(af.name, step, yml, declaredInputs, declaredIDs, addf)
		}

		// The outputs section is the mapping a consumer's
		// steps.<id>.outputs.<name> reads, so a wrong step id or key
		// here breaks consumers while every step still runs green.
		var gotOutputs []string
		for name, out := range shape.Outputs {
			gotOutputs = append(gotOutputs, name+"="+out.Value)
		}
		sort.Strings(gotOutputs)
		wantOutputs := append([]string(nil), gateActionOutputs[af.name]...)
		sort.Strings(wantOutputs)
		if !equalStrings(gotOutputs, wantOutputs) {
			addf("%s: the outputs section differs from the gate's recorded expectation:\n--- recorded ---\n%s\n--- declared ---\n%s", yml, strings.Join(wantOutputs, "\n"), strings.Join(gotOutputs, "\n"))
		}
	}

	// -- create/delete defaults ------------------------------------
	for i, af := range gateActionFiles {
		if af.name != "create" && af.name != "delete" {
			continue
		}
		shape := shapes[i]
		yml := path(af.key)
		// The default must be the YAML string 'false': the node tag
		// refuses the boolean spelling, which a plain string field
		// would decode to the same text.
		if n := shape.Inputs["use_release_binary"].Default; n.Tag != "!!str" || n.Value != "false" {
			addf("%s: use_release_binary must default to the string 'false', got %s", yml, gateYAMLScalar(n))
		}
		// Exactly one Set up Go step, carrying this gate: every step
		// of that name contributes its if to the compare, so a second
		// such step fails it whatever its gate reads.
		var setupIfs []string
		for _, step := range shape.Runs.Steps {
			if step.Name == "Set up Go" {
				setupIfs = append(setupIfs, step.If.Value)
			}
		}
		if got := strings.Join(setupIfs, "\n"); got != "inputs.use_release_binary != 'true'" {
			addf("%s: setup-go must run only when release-binary installation is not selected, got '%s'", yml, got)
		}
		// Shape only: the executable branch contract (which installer
		// runs, and what a checksum failure does) is the smoke
		// scenario's install probe, which stays live.
		var installRun string
		for _, step := range shape.Runs.Steps {
			if step.Name == "Install kind-ocp" && step.Run != nil {
				installRun = *step.Run
			}
		}
		for _, want := range []string{
			`if [ "${INPUT_USE_RELEASE_BINARY:-false}" = true ]; then`,
			`ko_run_tool sh "${ACTION_INSTALLER:?ACTION_INSTALLER is not set}"`,
			`kind_ocp_version="$(ko_resolve_version kind_ocp_version "${INPUT_KIND_OCP_VERSION:-}" "${ACTION_VERSION_FILE:?ACTION_VERSION_FILE is not set}")"`,
			`--version "$kind_ocp_version"`,
			`ko_run_tool env GOBIN="$install_dir" go install`,
		} {
			if !strings.Contains(installRun, want) {
				addf("%s: the install step must carry the recorded branch-contract line %q", yml, want)
			}
		}
		// The single-source invariant: kind_ocp_version declares no
		// YAML default; the input stays (the explicit override).
		if n := shape.Inputs["kind_ocp_version"].Default; !n.IsZero() {
			addf("%s: the kind_ocp_version input must declare no default (got %s) — the repository-root VERSION file is the single source, and a YAML default would shadow it", yml, gateYAMLScalar(n))
		}
		if _, ok := shape.Inputs["kind_ocp_version"]; !ok {
			addf("%s: the kind_ocp_version input is missing — the explicit override is the action's contract", yml)
		}
	}

	return violations
}

// gateCheckStep ports lib.sh's check_step for ONE run step: the exact
// wiring the gate records, verbatim, before anything runs.
func gateCheckStep(action string, step gateStepShape, yml string, declaredInputs, declaredIDs map[string]bool, addf func(string, ...any)) {
	key := action + "/" + step.Name
	if step.Shell != "bash" {
		addf("%s: step '%s' must declare shell: bash (got '%s') — the gate runs scripts through bash", yml, step.Name, step.Shell)
	}
	if !step.If.IsZero() {
		addf("%s: step '%s' carries an if: condition — the gate runs every step unconditionally and would ignore it", yml, step.Name)
	}
	if !step.ContinueOnError.IsZero() {
		addf("%s: step '%s' carries continue-on-error: — the gate takes every failure and would ignore the override", yml, step.Name)
	}
	if !step.WorkingDirectory.IsZero() {
		addf("%s: step '%s' carries working-directory: — the gate runs every step in its own scratch directory and would ignore it", yml, step.Name)
	}
	recordedEnv, ok := gateStepEnv[key]
	if !ok {
		addf("%s: no recorded expectation for %s step '%s' — the recorded wiring is stale", yml, action, step.Name)
		return
	}
	wantID := gateStepIDs[key]
	if step.ID != wantID {
		addf("%s: step '%s' declares id '%s', expected '%s'", yml, step.Name, step.ID, wantID)
	}
	// YAML mappings are unordered, so both sides are sorted before
	// the compare.
	wantEnv := append([]string(nil), recordedEnv...)
	sort.Strings(wantEnv)
	var gotEnv []string
	for k, v := range step.Env {
		gotEnv = append(gotEnv, k+"="+v)
	}
	sort.Strings(gotEnv)
	if !equalStrings(gotEnv, wantEnv) {
		addf("%s: step '%s' env mapping differs from the gate's recorded expectation:\n--- recorded ---\n%s\n--- declared ---\n%s", yml, step.Name, strings.Join(wantEnv, "\n"), strings.Join(gotEnv, "\n"))
	}
	// Every INPUT_* the script references is a key of the recorded
	// env — an unmapped reference would be an unset variable on a
	// real runner.
	recordedKeys := map[string]bool{}
	for _, kv := range recordedEnv {
		recordedKeys[strings.SplitN(kv, "=", 2)[0]] = true
	}
	seen := map[string]bool{}
	for _, ref := range gateEnvTokenRe.FindAllString(*step.Run, -1) {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		if !recordedKeys[ref] {
			addf("%s: step '%s' references $%s, but its recorded env maps nothing onto it — composite run steps get no automatic INPUT_* variables, so the script would never see it on a real runner", yml, step.Name, ref)
		}
	}
	// Every recorded expression names a declared input / step id of
	// that action — a renamed input or id would leave the reference
	// empty on a real runner while still passing a literal compare.
	for _, kv := range recordedEnv {
		val := strings.SplitN(kv, "=", 2)[1]
		switch {
		case strings.HasPrefix(val, gatePInputs) && strings.HasSuffix(val, gatePEnd):
			iname := strings.TrimSuffix(strings.TrimPrefix(val, gatePInputs), gatePEnd)
			if !declaredInputs[iname] {
				addf("%s: the recorded env maps a value from inputs.%s, which is not a declared input", yml, iname)
			}
		case strings.HasPrefix(val, gatePSteps) && strings.HasSuffix(val, gatePEnd) && strings.Contains(val, ".outputs."):
			sid := val[len(gatePSteps):]
			if dot := strings.Index(sid, ".outputs."); dot >= 0 {
				sid = sid[:dot]
			}
			if !declaredIDs[sid] {
				addf("%s: the recorded env references %s, but no step declares the id '%s'", yml, val, sid)
			}
		case strings.HasPrefix(val, gatePActionPath):
			switch val {
			case gatePActionPath + "/../lib.sh", gatePActionPath + "/../../../VERSION", gatePActionPath + "/../../../install.sh":
				// The mapped files exist — readGateStatics fails
				// closed on lib.sh, and the two repository-root
				// files are checked once below.
			default:
				addf("%s: unsupported github.action_path reference '%s'", yml, val)
			}
		default:
			addf("%s: internal: recorded env value is neither an inputs, steps, nor action_path reference: %s", yml, val)
		}
	}
}

// equalStrings reports order-sensitive equality.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestLocalGateStaticsHolds pins the real tree to every ported
// static check.
func TestLocalGateStaticsHolds(t *testing.T) {
	for _, ref := range []string{gateVersionRef, gateInstallerRef} {
		fi, err := os.Stat(ref)
		if err != nil {
			t.Fatalf("stat %s: %v — the recorded ACTION_VERSION_FILE/ACTION_INSTALLER wiring points there", ref, err)
		}
		if !fi.Mode().IsRegular() {
			t.Fatalf("%s is not a regular file — the recorded ACTION_VERSION_FILE/ACTION_INSTALLER wiring points there", ref)
		}
	}
	if violations := checkGateStatics(readGateStatics(t)); len(violations) > 0 {
		t.Errorf("the local-gate statics are violated:\n  %s", strings.Join(violations, "\n  "))
	}
}

// TestGateStepArraysRefusePostDeclarationWrites executes the real
// declaration text from lib.sh in bash — the verbatim blocks the
// statics parse, never the live harness — and proves a write
// appended after the declarations cannot remove a step from the
// sequence the drivers iterate: readonly makes the write fail with
// the array intact, so a green statics run can never be followed
// by a driver silently skipping a step. The mutation matrix
// refuses the same write statically; this is the runtime leg. It
// runs PATH's bash, the interpreter the gate's shebang resolves,
// and refuses to pass on any bash that lets the write through.
func TestGateStepArraysRefusePostDeclarationWrites(t *testing.T) {
	bodies := readGateStatics(t)
	arrays, decl, err := gateLibRunSteps(bodies[gateHarnessLib])
	if err != nil {
		t.Fatalf("parsing the harness step arrays: %v", err)
	}
	var script strings.Builder
	script.WriteString(decl)
	script.WriteString("\n")
	for _, name := range gateStepArrayNames {
		steps := arrays[gateOfArray[name]]
		fmt.Fprintf(&script, `
rc=0
unset '%s[%d]' 2>/dev/null || rc=$?
if [ "$rc" -eq 0 ] || [ "${#%s[@]}" -ne %d ]; then
  echo "MUTATED %s: unset rc=$rc, ${#%s[@]} elements (wanted %d)"
  exit 1
fi
`, name, len(steps)-1, name, len(steps), name, name, len(steps))
	}
	script.WriteString("echo INTACT\n")
	out, err := exec.Command("bash", "-c", script.String()).CombinedOutput()
	if err != nil {
		t.Fatalf("the readonly probe over the real declaration text failed: %v\nprobe output:\n%s", err, out)
	}
	if !strings.Contains(string(out), "INTACT") {
		t.Fatalf("the probe did not report the arrays intact:\n%s", out)
	}
}

// gateStaticsMutations proves every ported check actually bites: each
// case is a deliberate break of the real files, and the check must
// refuse it naming the broken invariant — parity with the bash
// checks the statics replaced is recorded in
// docs/agent-worklog/local-gate-testinfra.md. A case whose anchor
// no longer matches the file is caught too, so the table's anchors
// cannot rot silently.
var gateStaticsMutations = []struct {
	name string
	file gateFileKey
	from string
	to   string
	// mutate replaces from/to for breaks a literal anchor cannot
	// express: it returns the mutated body, or false when its
	// selector no longer matches.
	mutate func(string) (string, bool)
	want   string // a substring of some violation the break must produce
}{
	{name: "create action does not parse", file: gateCreateYML, from: "runs:\n  using: composite\n", to: "runs:\n  using: [composite\n", want: "must parse as YAML"},
	{name: "self-test does not parse", file: gateSelfTest, from: "jobs:\n  self-test:\n", to: "jobs:\n  self-test: {\n", want: "must parse as YAML"},
	{name: "a malformed trailing YAML document", file: gateCreateYML, from: "        ko_run_tool kind-ocp verify \"${args[@]}\"\n", to: "        ko_run_tool kind-ocp verify \"${args[@]}\"\n---\n{\n", want: "must parse as YAML"},
	{name: "${{ }} inside a create run script", file: gateCreateYML, from: `ko_run_tool kind-ocp create "${args[@]}"`, to: `echo "${{ steps.scope.outputs.prefix }}"
        ko_run_tool kind-ocp create "${args[@]}"`, want: "inside a run: script"},
	{name: "${{ }} inside the self-test's run script", file: gateSelfTest, from: "        run: |\n          set -euo pipefail\n          # Drop node-role.kubernetes.io/master from the first\n", to: "        run: |\n          echo \"${{ steps.create.outputs.clusters }}\"\n          set -euo pipefail\n          # Drop node-role.kubernetes.io/master from the first\n", want: "inside a run: script"},
	{name: "${{ }} inside the operative lib", file: gateActionLib, from: "ko_neutralize_log() {\n", to: "ko_neutralize_log() {\n  echo '${{ inputs.x }}'\n", want: "sourced into run: scripts"},
	{name: "the operative lib stops parsing under bash -n", file: gateActionLib, from: "ko_run_tool() {\n  \"$@\" 2>&1 | ko_neutralize_log\n", to: "ko_run_tool() {\n  if [ -n \"unclosed\n", want: "does not parse under bash -n"},
	{name: "pull_request_target reaches the self-test", file: gateSelfTest, from: "on:\n  workflow_dispatch:", to: "on:\n  pull_request_target:\n  workflow_dispatch:", want: "pull_request_target in"},
	{name: "an action pin loses its version comment", file: gateCreateYML, mutate: stripPinComment("actions/setup-go"), want: "not SHA-pinned with a version comment"},
	{name: "the self-test's checkout pin loses its version comment", file: gateSelfTest, mutate: stripPinComment("actions/checkout"), want: "not SHA-pinned with a version comment"},
	{name: "a create run step renamed off the step array", file: gateCreateYML, from: "    - name: Verify the clusters\n", to: "    - name: Verify all the clusters\n", want: "recorded step array for create differ"},
	{name: "a stop run step renamed off the step array", file: gateStopYML, from: "    - name: Clean up the load balancer containers\n", to: "    - name: Clean up all the load balancer containers\n", want: "recorded step array for stop-load-balancer differ"},
	{name: "a create run step is added with an empty run", file: gateCreateYML, from: "    - name: Verify the clusters\n", to: "    - name: Do nothing\n      run: ''\n    - name: Verify the clusters\n", want: "recorded step array for create differ"},
	{name: "the harness's create array omits a declared run step", file: gateHarnessLib, from: "  \"Install kind-ocp\"\n  \"Create the clusters\"\n", to: "  \"Create the clusters\"\n", want: "recorded step array for create differ"},
	{name: "the harness's create array reorders two steps", file: gateHarnessLib, from: "  \"Install kind-ocp\"\n  \"Create the clusters\"\n", to: "  \"Create the clusters\"\n  \"Install kind-ocp\"\n", want: "recorded step array for create differ"},
	{name: "a step array element is unset after the declarations", file: gateHarnessLib, from: ")\nreadonly STOP_RUN_STEPS\n", to: ")\nreadonly STOP_RUN_STEPS\nunset 'CREATE_RUN_STEPS[5]'\n", want: "outside a \"${CREATE_RUN_STEPS[@]}\" read"},
	{name: "the create array loses its readonly marker", file: gateHarnessLib, from: ")\nreadonly CREATE_RUN_STEPS\n", to: ")\n", want: "is not followed by the line 'readonly CREATE_RUN_STEPS'"},
	{name: "the drivers stop iterating the create array", file: gateHarnessLib, from: "  for step in \"${CREATE_RUN_STEPS[@]}\"; do\n", to: "", want: "is never read as"},
	{name: "the dispatcher unsets a step array after sourcing the harness", file: gateDispatcher, from: "source \"$GATE_DIR/lib.sh\"\n", to: "source \"$GATE_DIR/lib.sh\"\nunset 'CREATE_RUN_STEPS[5]'\n", want: "outside a \"${CREATE_RUN_STEPS[@]}\" read"},
	{name: "a create run step stops declaring shell: bash", file: gateCreateYML, from: "      shell: bash\n      run: |\n        set -euo pipefail\n        source \"${ACTION_LIB:?ACTION_LIB is not set}\"\n        # The single validation point (review round 6): the guards\n", to: "      shell: sh\n      run: |\n        set -euo pipefail\n        source \"${ACTION_LIB:?ACTION_LIB is not set}\"\n        # The single validation point (review round 6): the guards\n", want: "must declare shell: bash"},
	{name: "a stop run step stops declaring shell: bash", file: gateStopYML, from: "    - name: Stop the cloud provider\n      env:\n        ACTION_LIB: ${{ github.action_path }}/../lib.sh\n      shell: bash\n", to: "    - name: Stop the cloud provider\n      env:\n        ACTION_LIB: ${{ github.action_path }}/../lib.sh\n      shell: zsh\n", want: "must declare shell: bash"},
	{name: "a create run step gains an if: condition", file: gateCreateYML, from: "    - name: Emit the clusters output\n      id: clusters\n", to: "    - name: Emit the clusters output\n      id: clusters\n      if: always()\n", want: "carries an if: condition"},
	{name: "a create run step carries if: null", file: gateCreateYML, from: "    - name: Resolve the scope\n      id: scope\n", to: "    - name: Resolve the scope\n      id: scope\n      if: null\n", want: "carries an if: condition"},
	{name: "a create run step gains continue-on-error", file: gateCreateYML, from: "    - name: Verify the clusters\n", to: "    - name: Verify the clusters\n      continue-on-error: true\n", want: "carries continue-on-error"},
	{name: "a create run step gains working-directory", file: gateCreateYML, from: "    - name: Resolve the scope\n      id: scope\n", to: "    - name: Resolve the scope\n      id: scope\n      working-directory: .\n", want: "carries working-directory"},
	{name: "the scope step's id renamed", file: gateCreateYML, from: "    - name: Resolve the scope\n      id: scope\n", to: "    - name: Resolve the scope\n      id: scope-renamed\n", want: "declares id 'scope-renamed', expected 'scope'"},
	{name: "the clusters step's id renamed", file: gateCreateYML, from: "    - name: Emit the clusters output\n      id: clusters\n", to: "    - name: Emit the clusters output\n      id: clusters-renamed\n", want: "declares id 'clusters-renamed', expected 'clusters'"},
	{name: "a create step's env drops ACTION_LIB", file: gateCreateYML, from: "    - name: Create the clusters\n      env:\n        INPUT_COUNT: ${{ inputs.count }}\n        INPUT_PROFILE: ${{ inputs.profile }}\n        INPUT_CONFIG: ${{ inputs.config }}\n        KIND_OCP_ACTION_PREFIX: ${{ steps.scope.outputs.prefix }}\n        KIND_OCP_ACTION_STATE_ROOT: ${{ steps.scope.outputs.state_root }}\n        ACTION_LIB: ${{ github.action_path }}/../lib.sh\n", to: "    - name: Create the clusters\n      env:\n        INPUT_COUNT: ${{ inputs.count }}\n        INPUT_PROFILE: ${{ inputs.profile }}\n        INPUT_CONFIG: ${{ inputs.config }}\n        KIND_OCP_ACTION_PREFIX: ${{ steps.scope.outputs.prefix }}\n        KIND_OCP_ACTION_STATE_ROOT: ${{ steps.scope.outputs.state_root }}\n", want: "env mapping differs from the gate's recorded expectation"},
	{name: "a start step's env drops ACTION_LIB", file: gateStartYML, from: "        INPUT_CLUSTERS_FILE: ${{ inputs.clusters_file }}\n        ACTION_LIB: ${{ github.action_path }}/../lib.sh\n      shell: bash\n", to: "        INPUT_CLUSTERS_FILE: ${{ inputs.clusters_file }}\n      shell: bash\n", want: "env mapping differs from the gate's recorded expectation"},
	{name: "a delete step's env drops ACTION_VERSION_FILE", file: gateDeleteYML, from: "        ACTION_LIB: ${{ github.action_path }}/../lib.sh\n        ACTION_VERSION_FILE: ${{ github.action_path }}/../../../VERSION\n      shell: bash\n      run: |\n        set -euo pipefail\n        source \"${ACTION_LIB:?ACTION_LIB is not set}\"\n        # The single validation point, ahead of every tool and\n", to: "        ACTION_LIB: ${{ github.action_path }}/../lib.sh\n      shell: bash\n      run: |\n        set -euo pipefail\n        source \"${ACTION_LIB:?ACTION_LIB is not set}\"\n        # The single validation point, ahead of every tool and\n", want: "env mapping differs from the gate's recorded expectation"},
	{name: "the count input removed while its env wiring stays", file: gateCreateYML, from: "  count:\n    description: >-\n      Number of clusters to create. Default 2, pinned here so the\n      action's behavior does not follow the kind-ocp release's\n      built-in default (1 since v0.2.1); set it to change the count.\n    default: '2'\n", to: "", want: "maps a value from inputs.count, which is not a declared input"},
	{name: "a run script references an unmapped INPUT_* variable", file: gateCreateYML, from: `ko_require_boolean use_release_binary "${INPUT_USE_RELEASE_BINARY:-false}"`, to: `ko_require_boolean use_release_binary "${INPUT_USE_RELEASE_BINARY:-false}"
        echo "${INPUT_BOGUS:-}"`, want: "references $INPUT_BOGUS"},
	{name: "the create outputs section loses an output", file: gateCreateYML, from: "  clusters_file:\n    description: >-\n      Path to the same single-line clusters JSON under RUNNER_TEMP.\n      Use this output with companion actions so raw JSON does not appear\n      in runner-visible with: or env: values.\n    value: ${{ steps.clusters.outputs.clusters_file }}\n", to: "", want: "the outputs section differs from the gate's recorded expectation"},
	{name: "the delete action declares an output", file: gateDeleteYML, from: "runs:\n  using: composite\n", to: "outputs:\n  stray:\n    description: stray\n    value: x\nruns:\n  using: composite\n", want: "the outputs section differs from the gate's recorded expectation"},
	{name: "use_release_binary defaults to true", file: gateCreateYML, from: "  use_release_binary:\n    description: >-\n      Install the checksum-verified binary attached to kind_ocp_version\n      instead of building that release from source with go install.\n      Defaults to false.\n    default: 'false'\n", to: "  use_release_binary:\n    description: >-\n      Install the checksum-verified binary attached to kind_ocp_version\n      instead of building that release from source with go install.\n      Defaults to false.\n    default: 'true'\n", want: "use_release_binary must default to the string 'false'"},
	{name: "use_release_binary's default loses its quotes", file: gateCreateYML, from: "    default: 'false'\n", to: "    default: false\n", want: "use_release_binary must default to the string 'false'"},
	{name: "setup-go loses its release-binary gate", file: gateCreateYML, from: "    - name: Set up Go\n      if: inputs.use_release_binary != 'true'\n", to: "    - name: Set up Go\n", want: "setup-go must run only when release-binary installation is not selected"},
	{name: "a second Set up Go step runs under always()", file: gateCreateYML, from: "    - name: Set up Go\n      if: inputs.use_release_binary != 'true'\n", to: "    - name: Set up Go\n      if: always()\n    - name: Set up Go\n      if: inputs.use_release_binary != 'true'\n", want: "setup-go must run only when release-binary installation is not selected"},
	{name: "the install step loses its opt-in branch", file: gateCreateYML, from: `if [ "${INPUT_USE_RELEASE_BINARY:-false}" = true ]; then`, to: `if [ "${INPUT_USE_RELEASE_BINARY:-false}" = maybe ]; then`, want: "the install step must carry the recorded branch-contract line"},
	{name: "kind_ocp_version gains a YAML default", file: gateCreateYML, from: "      the `uses:` ref's own tree decides which kind-ocp runs; unset\n      and empty are indistinguishable on a runner, so both resolve\n      the file (a missing, blank, or multiline file is a refusal,\n      never a fallback to the newest release). An explicit value\n      overrides the file and must be a single token of letters,\n      digits, and . _ ~ ^ + < > / = - that is also one URL path:\n      no '.', '..', or empty path segments (CR/LF and every\n      workflow-command byte refused).\n  go_version:\n", to: "      the `uses:` ref's own tree decides which kind-ocp runs; unset\n      and empty are indistinguishable on a runner, so both resolve\n      the file (a missing, blank, or multiline file is a refusal,\n      never a fallback to the newest release). An explicit value\n      overrides the file and must be a single token of letters,\n      digits, and . _ ~ ^ + < > / = - that is also one URL path:\n      no '.', '..', or empty path segments (CR/LF and every\n      workflow-command byte refused).\n    default: 'v0.5.2'\n  go_version:\n", want: "the kind_ocp_version input must declare no default"},
	{name: "the kind_ocp_version input removed", file: gateCreateYML, from: "  kind_ocp_version:\n    description: >-\n      Released kind-ocp version installed from source by default, or\n      from its verified release asset when use_release_binary is true.\n      Empty resolves the VERSION file bundled with this action's\n      repository root — the single source the release tags ship, so\n      the `uses:` ref's own tree decides which kind-ocp runs; unset\n      and empty are indistinguishable on a runner, so both resolve\n      the file (a missing, blank, or multiline file is a refusal,\n      never a fallback to the newest release). An explicit value\n      overrides the file and must be a single token of letters,\n      digits, and . _ ~ ^ + < > / = - that is also one URL path:\n      no '.', '..', or empty path segments (CR/LF and every\n      workflow-command byte refused).\n  go_version:\n", to: "  go_version:\n", want: "the kind_ocp_version input is missing"},
}

func TestLocalGateStaticsMutations(t *testing.T) {
	base := readGateStatics(t)
	if violations := checkGateStatics(base); len(violations) > 0 {
		t.Fatalf("the tree the mutations break must itself satisfy the statics:\n  %s", strings.Join(violations, "\n  "))
	}
	for _, tc := range gateStaticsMutations {
		t.Run(tc.name, func(t *testing.T) {
			mutated := map[gateFileKey]string{}
			for k, v := range base {
				mutated[k] = v
			}
			if tc.mutate != nil {
				changed, ok := tc.mutate(mutated[tc.file])
				if !ok {
					t.Fatalf("the mutation's selector no longer matches %s — update the mutation with the contract", tc.file)
				}
				mutated[tc.file] = changed
			} else {
				changed := strings.Replace(mutated[tc.file], tc.from, tc.to, 1)
				if changed == mutated[tc.file] {
					t.Fatalf("the mutation did not change %s — the anchor %q no longer matches the file; update the mutation with the contract", tc.file, tc.from)
				}
				mutated[tc.file] = changed
			}
			violations := checkGateStatics(mutated)
			if len(violations) == 0 {
				t.Fatal("the statics check accepted a deliberately broken tree — the invariant is not asserted")
			}
			if !strings.Contains(strings.Join(violations, "\n"), tc.want) {
				t.Fatalf("the check refused the break for the wrong reason:\nwant a violation containing %q\ngot:\n  %s", tc.want, strings.Join(violations, "\n  "))
			}
		})
	}
}
