# tokenprobe scenario of the local gate, sourced by tools/local-gate.sh
# (which carries the harness design and the usage text); this
# file runs under that script's set -euo pipefail. Full record:
#
#   tokenprobe  A: the pin resolution of the yaml scenario, hermetically
#             against a curl shim with xtrace forced on — a planted
#             marker token rides the stdin header into curl alone,
#             never argv, and reaches no captured output; token-free,
#             no Authorization is sent, the recorded argv keeps the
#             anonymous original's flags, and the curl's xtrace line
#             survives
#
# Sourced under the dispatcher's bash — a shebang would invite
# direct runs. The disable: the shim heredoc lines are shell source
# quoted verbatim in single quotes; expanding them at gate runtime
# would build a different shim than the probe pins.
# shellcheck shell=bash disable=SC2016

gate_tokenprobe() {
  local shimdir record stdin_record marker out with_auth total_calls with_q anon_open anon_urls anon_args
  shimdir="$GATE_ROOT/curl-shim"
  mkdir -p "$shimdir"
  printf '%s\n' \
    '#!/usr/bin/env bash' \
    'printf "first:%s\n" "$1" >>"${GATE_SHIM_RECORD:?GATE_SHIM_RECORD is not set}"' \
    'printf "%s\n" "$@" >>"${GATE_SHIM_RECORD:?GATE_SHIM_RECORD is not set}"' \
    '# -H @- feeds the header on stdin; stdin records separately,' \
    '# so the probe can demand the header there and nowhere else' \
    'for arg in "$@"; do' \
    '  [ "$arg" = "@-" ] || continue' \
    '  cat >>"${GATE_SHIM_STDIN:?GATE_SHIM_STDIN is not set}"' \
    '  break' \
    'done' \
    'echo 200' >"$shimdir/curl"
  chmod +x "$shimdir/curl"
  record="$GATE_ROOT/curl-argv.txt"
  stdin_record="$GATE_ROOT/curl-stdin.txt"
  marker="ko-gate-github-token-marker-$$${RANDOM}"
  : >"$record"; : >"$stdin_record"
  out="$GATE_ROOT/pins-with-token.out"
  ( export GITHUB_TOKEN="$marker" GH_TOKEN=""
    # The subshell confines the shim PATH — that is the point —
    # so the linter's lost-modification notes are read here, not fixed.
    # shellcheck disable=SC2030,SC2031
    export GATE_SHIM_RECORD="$record" GATE_SHIM_STDIN="$stdin_record" PATH="$shimdir:$PATH"
    set -x
    gate_pins_resolve
  ) >"$out" 2>&1 \
    || die "the pin resolution failed under the curl shim with a planted token (captured output kept at $out)"
  total_calls="$(grep -cF "https://api.github.com/repos/" "$record" || true)"
  with_auth="$(grep -cF "Authorization: Bearer $marker" "$stdin_record" || true)"
  [ "$with_auth" = "$total_calls" ] && [ "$with_auth" -gt 0 ] \
    || die "the pin resolution did not attach the planted GitHub token to every api.github.com curl's stdin header (argv kept at $record, stdin kept at $stdin_record)"
  if grep -Fq -- "$marker" "$record"; then
    die "the planted GitHub token crossed to curl's argv, where ps would see it (recorded argv kept at $record)"
  fi
  if grep -Fq -- "$marker" "$out"; then
    die "the planted GitHub token reached the gate's output, xtrace included (captured output kept at $out)"
  fi
  with_q="$(grep -c '^first:-q$' "$record" || true)"
  [ "$with_q" = "$total_calls" ] \
    || die "the authenticated curl calls did not open with -q, so curlrc tracing could log the header (recorded argv kept at $record)"
  pass "a planted GitHub token reaches every curl's stdin header only — never argv, never the gate's output, xtrace included — each authenticated call opening -q"
  : >"$record"; : >"$stdin_record"
  out="$GATE_ROOT/pins-without-token.out"
  ( export GITHUB_TOKEN="" GH_TOKEN=""
    # As above: the shim PATH stays inside the subshell by design.
    # shellcheck disable=SC2030,SC2031
    export GATE_SHIM_RECORD="$record" GATE_SHIM_STDIN="$stdin_record" PATH="$shimdir:$PATH"
    set -x
    gate_pins_resolve
  ) >"$out" 2>&1 \
    || die "the pin resolution failed under the curl shim without a token (captured output kept at $out)"
  # A bash -x run must trace the resolution: silencing xtrace
  # wholesale loses the tokenless curl's trace.
  grep -qF -- "curl -s -o /dev/null" "$out" \
    || die "the token-free pin resolution's curl is missing from the xtrace (captured output kept at $out)"
  # The argv record has no call boundaries, so these checks pin a
  # flag set, not per-call argv: every anonymous call opens -s and
  # draws its non-URL arguments from the original invocation's flags.
  anon_open="$(grep -c '^first:-s$' "$record" || true)"
  anon_urls="$(grep -cF "https://api.github.com/repos/" "$record" || true)"
  [ "$anon_open" -gt 0 ] && [ "$anon_open" = "$anon_urls" ] \
    || die "the token-free pin resolution did not run the original anonymous curl (recorded argv kept at $record)"
  anon_args="$(grep -v '^first:' "$record" | grep -vF 'https://api.github.com/repos/' | sort -u)"
  [ "$anon_args" = "$(printf '%s\n' '%{http_code}' -o -s -w /dev/null | sort)" ] \
    || die "the token-free pin resolution's curl argv drew outside the original invocation's flag set (recorded argv kept at $record)"
  pass "without a token the pin resolution stays anonymous — the original curl flags and trace"
}
