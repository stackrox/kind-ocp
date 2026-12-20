# yaml scenario of the local gate, sourced by tools/local-gate.sh
# (which carries the harness design and the usage text); this
# file runs under that script's set -euo pipefail. Full record:
#
#   yaml    A: every remote pin resolves on GitHub — a token from
#             the environment rides the Authorization header; one
#             SHA per repo across the actions and the self-test.
#             The offline invariants this scenario used to assert
#             (parse, no-${{ }}-in-run, pin shape, step sequences,
#             the recorded per-step wiring, the create/delete
#             defaults) moved to test/integration/gate_statics_test.go,
#             untagged under make test — a floor no live scenario
#             run is needed for.
#
# Sourced under the dispatcher's bash — a shebang would invite
# direct runs. The disable: the check patterns quote ${{ }} (and
# the fixed strings the install step must carry) verbatim in single
# quotes; expansion is exactly what they must not do.
# shellcheck shell=bash disable=SC2016

# gate_pins_resolve — the remote-uses: pin resolution the yaml
# scenario runs. A correctly-shaped SHA can still name no commit
# (a typo), and such a pin loads nowhere on a runner;
# each repo must sit at ONE SHA, so the two setup-go pins cannot
# drift apart. A GitHub token in the environment (GITHUB_TOKEN, else
# GH_TOKEN; set-but-empty reads as absent) rides the Authorization
# header so the resolution cannot exhaust api.github.com's anonymous
# 60/hour-per-IP budget; without one the request stays anonymous —
# the curl invocation byte-identical to a run without a token.
# The presence check expands only a set/absent marker, never the
# value; the authenticated substitution turns xtrace off before the
# value is in scope (xtrace prints expanded values) — a subshell, so
# the caller's tracing survives. The header crosses to curl on
# stdin (never argv, where ps would see it), and -q — first
# argument — skips curlrc, whose config a --verbose or --trace
# entry could log the header from.
gate_pins_resolve() {
  local refs ref repo sha code repos
  refs="$( { grep -hoE 'uses: [^@[:space:]]+@[0-9a-f]{40}' \
      "$CREATE_YML" "$DELETE_YML" "$START_YML" "$STOP_YML" "$SELF_TEST_YML" || true; } \
    | awk '{print $2}' | sort -u)"
  [ -n "$refs" ] || die "no SHA-pinned uses: found (setup-go and checkout pins expected)"
  while read -r ref; do
    [ -n "$ref" ] || continue
    repo="${ref%@*}"; sha="${ref#*@}"
    if [[ -n ${GITHUB_TOKEN:+set}${GH_TOKEN:+set} ]]; then
      code="$(set +x; printf 'Authorization: Bearer %s\n' "${GITHUB_TOKEN:-${GH_TOKEN:-}}" \
        | curl -q -s -o /dev/null -w '%{http_code}' -H @- \
          "https://api.github.com/repos/$repo/commits/$sha")" \
        || die "could not reach api.github.com to resolve $ref (the pin check needs network)"
    else
      code="$(curl -s -o /dev/null -w '%{http_code}' "https://api.github.com/repos/$repo/commits/$sha")" \
        || die "could not reach api.github.com to resolve $ref (the pin check needs network)"
    fi
    [ "$code" = 200 ] \
      || die "uses: pin $ref does not resolve on GitHub (HTTP $code) — a runner could not load it"
  done <<<"$refs"
  repos="$(awk -F@ '{print $1}' <<<"$refs" | uniq -d)"
  [ -z "$repos" ] || die "one repo pinned at multiple SHAs across the actions and the self-test:
$repos"
  pass "every remote pin resolves on GitHub; one SHA per repo across the actions and the self-test"
}

gate_yaml() {
  echo "=== yaml: every remote pin resolves on GitHub (the offline statics live under make test: test/integration/gate_statics_test.go)"
  gate_pins_resolve
}

