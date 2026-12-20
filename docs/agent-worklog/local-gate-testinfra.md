# Local-gate test infrastructure

The local gate's own hardening: lint discipline for its bash, the
offline statics moved under `make test`, and path-assert fidelity
under odd TMPDIRs. The gate gates the consumer actions
(docs/design/consumer-github-actions.md); this topic is about the
gate itself, which CI never runs.

## 2026-12-20 — ShellCheck target over the gate's ten bash files (increment 1)

**Status:** Landed on branch `local-gate-testinfra` (draft PR; run
run_00mxvi3hmm_d649f0c7d550)

### What
`make lint-shell` runs ShellCheck (verified 0.12.0,
`SHELLCHECK ?= shellcheck`) over all ten gate files:
`tools/local-gate.sh` plus
`tools/local-gate/{lib,yaml,smoke,e2e,failure,verifykill,spaced,lb,tokenprobe}.sh`.
Advisory only: not in `make lint` or `make all`, no CI wiring —
CI lints Go, and the gate's scenarios stay the real check.
maintenance.md's two bump procedures (consumer-actions VERSION,
LoadBalancer provider) run it beside the gate, and its Lint
toolchain section names the version.

### Why
~3800 lines of bash with no lint discipline: nothing catches a
shell mistake in the harness until a scenario run burns on it.
Ranked recommendation 1 of the 2026-12-18 architecture assessment
(kind-ocp-local-gate-split): keep bash for the action drivers, but
harden the harness. ShellCheck catches shell mistakes, not wrong
assertions — the assessment's own caveat.

### How
Every file is a lint root (followed files are parsed for
definitions but not checked, verified against 0.12.0), so each is
fully checked; `-x` plus `# shellcheck source=` directives on the
dispatcher's nine source lines hand the linter the same source
graph the dispatcher builds at run time, so a variable used only
across files (`REPO` in the harness) counts as used.
`--source-path=SCRIPTDIR` makes the directives resolve beside the
dispatcher regardless of the invocation directory. Directives carry
why-comments: the sourced files get `shell=bash` (never executed
standalone — a shebang would invite direct runs), `SC2016` is
disabled file-level where the content is deliberately verbatim
`${{ }}` literals, and the cross-file-only assignments
(`CURRENT_RUN_ID`, `GATE_PATH_PREPEND`, `START_YML`…) get per-line
`SC2034` disables naming lib.sh's run_step as the reader.

Three findings were real and fixed, not suppressed: the inline
`export PATH="$(…)"` in lib.sh's run_step, e2e.sh, and spaced.sh
masked a `gate_path` failure and would have handed steps a
half-built PATH; each now resolves into a variable first.

### Decisions & trade-offs
- Lint roots over follow-only: shellcheck 0.12.0 does not report
  issues inside files reached only through `source` directives, so
  "scenario files linted via the dispatcher's source graph" alone
  would check almost none of the gate's code. All ten files are
  inputs; the dispatcher's graph still feeds its own analysis.
- Explicit file list over a glob: an eleventh scenario must update
  the target loudly, matching the gate's named-file discipline.
- `tools/release/local-gate.sh` stays out of scope (it is the
  release workflow's smoke, a different owner).

### Testing / verification
`make lint-shell` green at shellcheck 0.12.0 (exit 0, no output);
`tools/local-gate.sh yaml` ALL PASS after the edits (the gate's
runtime behavior unchanged — directives are comments, the three
PATH fixes are behavior-identical on every reachable path).

### Follow-ups
- Increment 2 (offline YAML checks into untagged Go tests) and
  increment 3 (raw-path asserts under odd TMPDIRs) land in this
  same round and extend this entry.
