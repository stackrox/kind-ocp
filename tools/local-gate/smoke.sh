# smoke scenario of the local gate, sourced by tools/local-gate.sh
# (which carries the harness design and the usage text); this
# file runs under that script's set -euo pipefail. Full record:
#
#   smoke   A: supplied and default inputs behave; the
#             default prefix is unique per invocation under one
#             run id, each allocation drawn AND reserved by one
#             mktemp -d call whose hex-encoded template suffix is
#             the published 16-hex component; a failing allocator
#             (mktemp PATH-shimmed, so the failure is scripted,
#             not awaited) fails with a fixed message and
#             publishes nothing; the Emit step's clusters-file
#             allocation fails the same fixed-message way with
#             mktemp's own stderr discarded; a CR/LF state_root, a
#             multiline prefix, a multiline config path, a
#             multiline or marker-carrying kind-ocp/go version,
#             and a multiline delete-side prefix or state_root are
#             refused without the raw value reaching the log; an
#             empty kind_ocp_version resolves the bundled VERSION
#             file — a missing, blank, multiline, NUL-carrying, or
#             extra-line file, and an explicit override ending in
#             LF, are fixed refusals in the validate step with the
#             file's bytes never reaching the log, and a fixture
#             VERSION drives both install branches end to end (go's
#             module@tag operand, install.sh's --version through
#             the checksum-verified fixture release); tool
#             diagnostics stay inert on both log boundaries —
#             harmless-marker probes against the real lib and
#             through the real create step, carrying the Unicode
#             whitespace the runner's TrimStart strips and sed's
#             POSIX classes miss plus the culture-ignorable legacy
#             shapes, compare byte-exact (cmp) against a
#             hand-authored expected log, a fixture that shares no
#             machinery with the sanitizer, with tool exit
#             statuses preserved; delete enforces its required
#             prefix
#
# The static wiring and outputs checks live in
# test/integration/gate_statics_test.go (untagged, make test).
#
# Sourced under the dispatcher's bash — a shebang would invite
# direct runs.
# shellcheck shell=bash

# gate_url_path PATH — PATH percent-encoded for a file:// URL's path
# part, the byte-safe way: a scratch root carrying '#' or a space
# must not end or split the fixture URL (curl reads '#' as a
# fragment delimiter), and curl decodes %xx back to the byte.
gate_url_path() {
  # LC_ALL=C: slice and encode BYTES. In a UTF-8 locale bash slices
  # ${1:i:1} per character and printf renders the codepoint, so a
  # multibyte scratch path would encode to %xx that names bytes the
  # real file does not carry and curl could not open the fixture.
  local LC_ALL=C out="" i c
  for ((i = 0; i < ${#1}; i++)); do
    c="${1:i:1}"
    case "$c" in
      [A-Za-z0-9._~/-]) out+="$c" ;;
      *)
        printf -v c '%%%02x' "'$c"
        out+="$c"
        ;;
    esac
  done
  printf '%s' "$out"
}

gate_smoke() {
  echo "=== smoke: supplied/default inputs; reserved default prefix; input refusals; inert tool diagnostics; the install step's branch contract"
  # Local mirrors of the harness constants; the misspelling heuristic
  # cannot see the convention.
  # shellcheck disable=SC2153
  local create_yml="$CREATE_YML" delete_yml="$DELETE_YML"

  # 2. Supplied inputs reach the script through the mappings.
  local sw="$GATE_ROOT/smoke-supplied"
  fresh_work "$sw"
  CURRENT_RUN_ID="${RUN_ID}5"
  run_step create "Resolve the scope" "$sw" "-supplied" \
    "INPUT_PREFIX=smokeprefix" "INPUT_STATE_ROOT=$sw/custom state root" \
    || die "the scope step failed under supplied inputs"
  [ "$(github_output_get "$sw/step-outputs/scope.output" prefix)" = "smokeprefix" ] \
    || die "the supplied prefix did not reach the scope step through its env mapping"
  [ "$(github_output_get "$sw/step-outputs/scope.output" state_root)" = "$sw/custom state root" ] \
    || die "the supplied state_root did not reach the scope step (a space must be kept)"
  pass "supplied inputs reach the scripts through the env mappings (space kept)"

  # 3. Empty inputs: the scripts derive the documented defaults.
  #    The default prefix is unique per INVOCATION, not per run:
  #    two resolutions under the same run id (two default creates
  #    in one job) must not share a scope — the second would reuse
  #    the first's clusters, and either delete would target both
  #    sets. Uniqueness is enforced by RESERVATION, not by
  #    entropy: each published prefix is the hex encoding of one
  #    mktemp -d reservation in the job-local reservation root
  #    (draw and O_EXCL reserve are one primitive), so the
  #    reservations root proves the published value cannot exist
  #    without its own directory. The state-root default stays
  #    deterministic (the delete action derives the same one, and
  #    the state store isolates scopes in per-prefix directories
  #    under it).
  local dw="$GATE_ROOT/smoke-default" rid="${RUN_ID}6" pa pb p e tok hex i
  fresh_work "$dw"
  CURRENT_RUN_ID="$rid"
  run_step create "Resolve the scope" "$dw" "-default-a" \
    "INPUT_PREFIX=" "INPUT_STATE_ROOT=" \
    || die "the scope step failed under empty inputs"
  pa="$(github_output_get "$dw/step-outputs/scope.output" prefix)"
  run_step create "Resolve the scope" "$dw" "-default-b" \
    "INPUT_PREFIX=" "INPUT_STATE_ROOT=" \
    || die "the scope step failed under empty inputs (second resolution)"
  pb="$(github_output_get "$dw/step-outputs/scope.output" prefix)"
  for p in "$pa" "$pb"; do
    [[ "$p" =~ ^ko-$rid-[0-9a-f]{16}$ ]] \
      || die "default prefix not derived from the run id plus 16 hex chars: '$p'"
  done
  [ "$pa" != "$pb" ] \
    || die "two scope resolutions under run id $rid derived the same prefix ($pa) — the default is not invocation-unique"
  # Exactly two reservations, and hex-encoding each one's template
  # suffix reproduces a published prefix: the published scopes and
  # the reservations are the same set.
  local entries
  entries="$(ls -A "$dw/runner-temp/kind-ocp-scope-reservations")"
  [ "$(wc -l <<<"$entries" | tr -d '[:space:]')" = 2 ] \
    || die "expected exactly 2 reservations after two default resolutions, saw:"$'\n'"$entries"
  while read -r e; do
    [ -n "$e" ] || continue
    tok="${e#scope.}"
    hex=""
    for ((i = 0; i < ${#tok}; i++)); do
      hex+="$(printf '%02x' "'${tok:i:1}")"
    done
    if [ "ko-$rid-$hex" != "$pa" ] && [ "ko-$rid-$hex" != "$pb" ]; then
      die "reservation '$e' does not correspond to a published prefix (it encodes to ko-$rid-$hex)"
    fi
  done <<<"$entries"
  [ "$(github_output_get "$dw/step-outputs/scope.output" state_root)" = "$dw/runner-temp/kind-ocp" ] \
    || die "default state_root not derived from RUNNER_TEMP"
  pass "empty inputs derive ko-<run id>-<16 hex> per invocation, each from its own mktemp reservation; the state root from RUNNER_TEMP"

  # 4. Deterministic allocator failure: mktemp is PATH-shimmed to
  #    fail, so the failure path is scripted, not awaited. The
  #    step must fail with the fixed message and publish NOTHING
  #    (no half-published scope for an if: always() delete to act
  #    on), and the reservation root must gain no entry.
  local fw="$GATE_ROOT/smoke-allocfail" fakes rc=0 left
  fresh_work "$fw"
  CURRENT_RUN_ID="$rid"
  fakes="$fw/fakebin"
  mkdir -p "$fakes"
  cat >"$fakes/mktemp" <<'FAKE_MKTEMP'
#!/usr/bin/env bash
# Deterministic mktemp stand-in: fails the way an exhausted
# allocator would, without creating anything.
exit 1
FAKE_MKTEMP
  chmod +x "$fakes/mktemp"
  GATE_PATH_PREPEND="$fakes"
  run_step create "Resolve the scope" "$fw" "-allocfail" \
    "INPUT_PREFIX=" "INPUT_STATE_ROOT=" || rc=$?
  unset GATE_PATH_PREPEND
  [ "$rc" -ne 0 ] || die "the scope step survived a failing allocator"
  grep -q 'could not reserve a unique default prefix' "$fw/logs/"*allocfail*Resolve*.log \
    || die "the allocator failure failed without the fixed message (see $fw/logs)"
  [ ! -s "$fw/step-outputs/scope.output" ] \
    || die "the failed allocation still published output directives:"$'\n'"$(cat "$fw/step-outputs/scope.output")"
  left="$(ls -A "$fw/runner-temp/kind-ocp-scope-reservations")"
  [ -z "$left" ] \
    || die "the failed allocation left reservations behind:"$'\n'"$left"
  pass "a failing default-prefix allocator fails the step with a fixed message and publishes nothing"

  # 5. Negative: a state_root carrying a newline is refused before
  #    any output directive is written (output injection).
  local nw="$GATE_ROOT/smoke-newline"
  fresh_work "$nw"
  CURRENT_RUN_ID="$rid"
  rc=0
  run_step create "Resolve the scope" "$nw" "-newline" \
    "INPUT_PREFIX=" "INPUT_STATE_ROOT=$nw/line1
line2" || rc=$?
  [ "$rc" -ne 0 ] || die "a state_root containing a newline was accepted"
  grep -q 'state_root must be a single line' "$nw/logs/"*Resolve*.log \
    || die "the scope step failed without the expected single-line refusal (see $nw/logs)"
  [ ! -s "$nw/step-outputs/scope.output" ] \
    || die "the refused scope step still wrote output directives:"$'\n'"$(cat "$nw/step-outputs/scope.output")"
  pass "state_root containing a newline is refused; no output directives are written"

  # 6. Negative: a prefix carrying a newline is refused the same
  #    way — and the refusal never echoes the raw value. The runner
  #    parses :: workflow commands from stderr too, so a rejected
  #    multiline prefix echoed back could inject a set-output past
  #    the GITHUB_OUTPUT guard (workflow-command injection).
  local pw="$GATE_ROOT/smoke-prefix-multiline"
  fresh_work "$pw"
  CURRENT_RUN_ID="$rid"
  rc=0
  run_step create "Resolve the scope" "$pw" "-prefix" \
    "INPUT_PREFIX=ko-inject
::set-output::prefix=pwned" "INPUT_STATE_ROOT=" || rc=$?
  [ "$rc" -ne 0 ] || die "a prefix containing a newline was accepted"
  grep -q 'prefix is not a valid cluster name prefix' "$pw/logs/"*Resolve*.log \
    || die "the scope step failed without the expected prefix refusal (see $pw/logs)"
  [ ! -s "$pw/step-outputs/scope.output" ] \
    || die "the refused scope step still wrote output directives:"$'\n'"$(cat "$pw/step-outputs/scope.output")"
  if grep -q 'pwned' "$pw/logs/"*Resolve*.log || grep -q 'ko-inject' "$pw/logs/"*Resolve*.log; then
    die "the refused prefix was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$pw/logs/"*Resolve*.log)"
  fi
  pass "prefix containing a newline is refused; no directives; the raw value never reaches the log"

  # 7. Negative: a multiline config path is refused by the create
  #    action's validation step — the single validation point that
  #    replaced the guards the Create/Emit/Verify steps each used
  #    to repeat (review round 6). kind-ocp renders the config path
  #    unquoted in its own diagnostics, so the refusal stays as
  #    defense in depth on top of the log sanitizer.
  local tw="$GATE_ROOT/smoke-toolguards"
  fresh_work "$tw"
  CURRENT_RUN_ID="$rid"
  rc=0
  run_step create "Validate the inputs" "$tw" "-cfg" \
    "INPUT_CONFIG=cfg-missing
::set-output::prefix=pwned" \
    "INPUT_KIND_OCP_VERSION=$(declared_default "$create_yml" kind_ocp_version)" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  [ "$rc" -ne 0 ] || die "a config containing a newline was accepted"
  grep -q 'config must be a single line' "$tw/logs/"*cfg*Validate*.log \
    || die "the validation step failed without the expected config refusal (see $tw/logs)"
  if grep -q 'pwned' "$tw/logs/"*cfg*Validate*.log || grep -q 'cfg-missing' "$tw/logs/"*cfg*Validate*.log; then
    die "the refused config path was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$tw/logs/"*cfg*Validate*.log)"
  fi
  pass "config containing a newline is refused by the validation step; the raw value never reaches the log"

  # 8. Negative: the version inputs are held to the version-token
  #    charset — go_version because setup-go logs the spec
  #    verbatim in its own (unsanitizable) step, kind_ocp_version
  #    because go renders the module@version operand unquoted. A
  #    CR/LF value and a value carrying the legacy mid-line
  #    introducer are both refused, with fixed messages that never
  #    echo the raw value.
  rc=0
  run_step create "Validate the inputs" "$tw" "-ver" \
    "INPUT_CONFIG=" \
    "INPUT_KIND_OCP_VERSION=v0.1.1
::set-output::prefix=pwned" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  [ "$rc" -ne 0 ] || die "a kind_ocp_version containing a newline was accepted"
  grep -q 'kind_ocp_version may contain only' "$tw/logs/"*ver*Validate*.log \
    || die "the validation step failed without the expected kind_ocp_version refusal (see $tw/logs)"
  if grep -q 'pwned' "$tw/logs/"*ver*Validate*.log || grep -q 'v0.1.1' "$tw/logs/"*ver*Validate*.log; then
    die "the refused kind-ocp version was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$tw/logs/"*ver*Validate*.log)"
  fi
  rc=0
  run_step create "Validate the inputs" "$tw" "-gover" \
    "INPUT_CONFIG=" \
    "INPUT_KIND_OCP_VERSION=$(declared_default "$create_yml" kind_ocp_version)" \
    "INPUT_GO_VERSION=1.27.4 ##[set-output name=pwned]x" || rc=$?
  [ "$rc" -ne 0 ] || die "a go_version carrying the legacy workflow-command introducer was accepted"
  grep -q 'go_version may contain only' "$tw/logs/"*gover*Validate*.log \
    || die "the validation step failed without the expected go_version refusal (see $tw/logs)"
  if grep -q 'pwned' "$tw/logs/"*gover*Validate*.log || grep -q '1.27.4' "$tw/logs/"*gover*Validate*.log; then
    die "the refused go_version was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$tw/logs/"*gover*Validate*.log)"
  fi
  pass "kind_ocp_version and go_version are refused unless single tokens of the safe charset; the raw values never reach the log"

  # 8b. Negative: a kind_ocp_version that is a safe token but not one
  #     URL path (the token charset allows '/') is refused — the
  #     binary installer interpolates the tag into install.sh's
  #     download URL, so traversal or empty segments would address a
  #     different path than the tag names. Fixed message, never the
  #     raw value.
  rc=0
  run_step create "Validate the inputs" "$tw" "-tagshape" \
    "INPUT_CONFIG=" \
    "INPUT_KIND_OCP_VERSION=v0.4.4/../../evil" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  [ "$rc" -ne 0 ] || die "a kind_ocp_version carrying path traversal was accepted"
  grep -q 'kind_ocp_version must be a release tag' "$tw/logs/"*tagshape*Validate*.log \
    || die "the validation step failed without the expected release-tag refusal (see $tw/logs)"
  if grep -q 'evil' "$tw/logs/"*tagshape*Validate*.log; then
    die "the refused tag was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$tw/logs/"*tagshape*Validate*.log)"
  fi
  pass "a kind_ocp_version that is not one URL path is refused; the raw value never reaches the log"

  # 8c. Negative: the VERSION-file default resolution. An empty
  #     kind_ocp_version input resolves the bundled VERSION file, and
  #     a malformed file — missing, unreadable, blank, multiline,
  #     NUL-carrying, or carrying a second line — is a fixed refusal
  #     that never echoes the file's bytes, the same injection
  #     discipline as every input refusal, fired in the validate step
  #     before any tool runs. The multiline fixture carries a
  #     workflow-command payload to prove the refusal stays inert.
  local vw="$GATE_ROOT/smoke-versionfile"
  fresh_work "$vw"
  CURRENT_RUN_ID="$rid"
  rc=0
  GATE_ACTION_VERSION_FILE="$vw/no-such-VERSION"
  run_step create "Validate the inputs" "$vw" "-verfile-missing" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "the validation step accepted an empty kind_ocp_version with no readable VERSION file"
  grep -q 'the VERSION file bundled with this action is missing or unreadable' "$vw/logs/"*verfile-missing*Validate*.log \
    || die "the missing-file refusal did not use its fixed message (see $vw/logs)"
  printf 'v9.9.9-gate\n::set-output::prefix=pwned\n' >"$vw/VERSION"
  rc=0
  GATE_ACTION_VERSION_FILE="$vw/VERSION"
  run_step create "Validate the inputs" "$vw" "-verfile-multi" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "a multiline VERSION file was accepted"
  grep -q 'the VERSION file bundled with this action must carry exactly one release tag' "$vw/logs/"*verfile-multi*Validate*.log \
    || die "the multiline refusal did not use its fixed message (see $vw/logs)"
  if grep -q 'pwned' "$vw/logs/"*verfile-multi*Validate*.log || grep -q 'v9.9.9-gate' "$vw/logs/"*verfile-multi*Validate*.log; then
    die "the refused VERSION file content reached the log — a workflow-command injection surface:"$'\n'"$(cat "$vw/logs/"*verfile-multi*Validate*.log)"
  fi
  : >"$vw/VERSION"
  rc=0
  GATE_ACTION_VERSION_FILE="$vw/VERSION"
  run_step create "Validate the inputs" "$vw" "-verfile-blank" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "a blank VERSION file was accepted"
  grep -q 'the VERSION file bundled with this action is blank' "$vw/logs/"*verfile-blank*Validate*.log \
    || die "the blank refusal did not use its fixed message (see $vw/logs)"

  # A NUL byte the command substitution would silently drop.
  printf 'v9.9.9-nul\0\n' >"$vw/VERSION"
  rc=0
  GATE_ACTION_VERSION_FILE="$vw/VERSION"
  run_step create "Validate the inputs" "$vw" "-verfile-nul" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "a NUL-carrying VERSION file was accepted"
  grep -q 'a NUL byte is not part of one' "$vw/logs/"*verfile-nul*Validate*.log \
    || die "the NUL refusal did not use its fixed message (see $vw/logs)"

  # A second line the command substitution would silently strip.
  printf 'v9.9.9-extra\n\n' >"$vw/VERSION"
  rc=0
  GATE_ACTION_VERSION_FILE="$vw/VERSION"
  run_step create "Validate the inputs" "$vw" "-verfile-extraline" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "a VERSION file with a trailing blank line was accepted"
  grep -q 'no extra lines' "$vw/logs/"*verfile-extraline*Validate*.log \
    || die "the extra-line refusal did not use its fixed message (see $vw/logs)"

  # A CR the trailing-LF trim would hide behind.
  printf 'v9.9.9-cr\r\n' >"$vw/VERSION"
  rc=0
  GATE_ACTION_VERSION_FILE="$vw/VERSION"
  run_step create "Validate the inputs" "$vw" "-verfile-crlf" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "a CRLF VERSION file was accepted"
  grep -q 'no CR or LF inside' "$vw/logs/"*verfile-crlf*Validate*.log \
    || die "the CR refusal did not use its fixed message (see $vw/logs)"
  if grep -q 'v9.9.9' "$vw/logs/"*verfile-nul*Validate*.log "$vw/logs/"*verfile-extraline*Validate*.log "$vw/logs/"*verfile-crlf*Validate*.log; then
    die "the refused VERSION file content reached the log — a workflow-command injection surface:"$'\n'"$(cat "$vw/logs/"*verfile-*.log)"
  fi

  # An explicit override ending in LF: the guards must see the raw
  # value before the command substitution strips it. The fixture
  # file is valid, so a fall-through to the file path would exit 0
  # and a stripped-LF acceptance would exit 0 — only the refusal on
  # the raw value fails the step.
  printf 'v9.8.7-resolve\n' >"$vw/VERSION"
  rc=0
  # Read by the harness's run_step.
  # shellcheck disable=SC2034
  GATE_ACTION_VERSION_FILE="$vw/VERSION"
  run_step create "Validate the inputs" "$vw" "-override-lf" \
    "INPUT_CONFIG=" "INPUT_KIND_OCP_VERSION=v9.9.9-override
" \
    "INPUT_GO_VERSION=$(declared_default "$create_yml" go_version)" || rc=$?
  unset GATE_ACTION_VERSION_FILE
  [ "$rc" -ne 0 ] || die "an explicit kind_ocp_version ending in a newline was accepted"
  grep -q 'kind_ocp_version may contain only' "$vw/logs/"*override-lf*Validate*.log \
    || die "the trailing-LF override did not hit the version-token refusal (see $vw/logs)"
  if grep -q 'v9.9.9-override' "$vw/logs/"*override-lf*Validate*.log; then
    die "the refused override was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$vw/logs/"*override-lf*Validate*.log)"
  fi
  pass "an empty kind_ocp_version resolves the bundled VERSION file; missing, blank, multiline, NUL-carrying, and extra-line files and a trailing-LF override are refused without the raw bytes reaching the log"

  # 9. Negative: delete's validation step refuses a multiline
  #     prefix and a multiline state_root before kind-ocp runs.
  #     kind-ocp prints the state root unquoted (`state cleared
  #     under <root>`) and os errors carry paths verbatim.
  rc=0
  run_step delete "Validate the inputs" "$tw" "-delpfx" \
    "INPUT_PREFIX=ko-inject
::set-output::prefix=pwned" "INPUT_STATE_ROOT=" \
    "INPUT_KIND_OCP_VERSION=$(declared_default "$delete_yml" kind_ocp_version)" \
    "INPUT_GO_VERSION=$(declared_default "$delete_yml" go_version)" || rc=$?
  [ "$rc" -ne 0 ] || die "delete accepted a prefix containing a newline"
  grep -q 'prefix must be a single line' "$tw/logs/"*delpfx*Validate*.log \
    || die "delete failed without the expected prefix refusal (see $tw/logs)"
  if grep -q 'pwned' "$tw/logs/"*delpfx*Validate*.log || grep -q 'ko-inject' "$tw/logs/"*delpfx*Validate*.log; then
    die "the refused delete prefix was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$tw/logs/"*delpfx*Validate*.log)"
  fi
  rc=0
  run_step delete "Validate the inputs" "$tw" "-delroot" \
    "INPUT_PREFIX=delguard" "INPUT_STATE_ROOT=$tw/root-a
::set-output::state_root=pwned" \
    "INPUT_KIND_OCP_VERSION=$(declared_default "$delete_yml" kind_ocp_version)" \
    "INPUT_GO_VERSION=$(declared_default "$delete_yml" go_version)" || rc=$?
  [ "$rc" -ne 0 ] || die "delete accepted a state_root containing a newline"
  grep -q 'state_root must be a single line' "$tw/logs/"*delroot*Validate*.log \
    || die "delete failed without the expected state_root refusal (see $tw/logs)"
  if grep -q 'pwned' "$tw/logs/"*delroot*Validate*.log || grep -q 'root-a' "$tw/logs/"*delroot*Validate*.log; then
    die "the refused delete state_root was echoed to the log — a workflow-command injection surface:"$'\n'"$(cat "$tw/logs/"*delroot*Validate*.log)"
  fi
  pass "delete's validation step refuses a multiline prefix and a multiline state_root; the raw values never reach the log"

  # 10. The log wrappers, unit level against the REAL lib. The
  #     marker payload carries every shape the old sanitizer
  #     missed: the Unicode whitespace the runner's TrimStart
  #     strips but sed's POSIX [[:space:]] does not match (U+0085
  #     NEL at a bare-CR boundary — the exact review-round-7
  #     finding — plus NBSP, U+2028, U+202F, and an ideographic
  #     space), ASCII leading whitespace, and the culture-sensitive
  #     legacy shapes (a soft hyphen U+00AD, ignorable in .NET's
  #     culture-sensitive IndexOf, joining the '#'s). The markers
  #     are harmless (set-output / add-mask text that would have
  #     to be parsed as commands to matter); the assertions are on
  #     shape, not on damage. The expected log is authored BY HAND
  #     from the payload — CR split into its own line, every '#'
  #     backslash-escaped, every line prefixed — and compared
  #     byte-exact (cmp), so the probe shares no machinery with
  #     the sanitizer: a gap inside the character classes either
  #     side uses cannot hide, and any deviation (a missed line, a
  #     dropped escape, one byte) fails. Both wrappers are held to
  #     it, with the tool's exit status surviving the pipe and
  #     ko_capture_tool keeping captured stdout raw.
  local payload="$GATE_ROOT/marker-payload" expected="$GATE_ROOT/marker-expected" lw="$GATE_ROOT/smoke-lib"
  write_marker_fixtures "$payload" "$expected"
  fresh_work "$lw"
  (
    # The operative lib the actions source, at its real path.
    # shellcheck source=../../.github/actions/lib.sh
    source "$OPERATIVE_ACTIONS/lib.sh"
    llog="$(mktemp "$lw/wrapped.XXXXXXXX")"
    lrc=0
    ko_run_tool bash -c 'cat "$1"; exit 3' bash "$payload" \
      >"$llog" 2>&1 || lrc=$?
    [ "$lrc" -eq 3 ] || { echo "FAIL: ko_run_tool lost the tool's exit status (got $lrc)"; exit 1; }
    cmp -s "$llog" "$expected" \
      || { echo "FAIL: the streamed log is not the exact neutralized payload: $(cmp "$llog" "$expected" 2>&1 || true)"; exit 1; }
    lcaperr="$(mktemp "$lw/capture-stderr.XXXXXXXX")"
    lrc=0
    lcap="$(ko_capture_tool bash -c 'printf "raw stdout line\n"; cat "$1" >&2; exit 4' bash "$payload" 2>"$lcaperr")" || lrc=$?
    [ "$lrc" -eq 4 ] || { echo "FAIL: ko_capture_tool lost the tool's exit status (got $lrc)"; exit 1; }
    [ "$lcap" = "raw stdout line" ] \
      || { echo "FAIL: ko_capture_tool mangled captured stdout (it is data, not log): $lcap"; exit 1; }
    cmp -s "$lcaperr" "$expected" \
      || { echo "FAIL: the replayed stderr is not the exact neutralized payload: $(cmp "$lcaperr" "$expected" 2>&1 || true)"; exit 1; }
  ) || die "the log wrappers failed their unit-level checks (messages above)"
  pass "log wrappers: the marker payload (Unicode whitespace, CR boundary, culture-ignorable legacy shapes) neutralizes to the hand-authored expected log byte-exact on both log paths; statuses preserved; captured stdout raw"

  # 11. The sanitizer, step level with harmless markers: a fake
  #     kind-ocp whose diagnostics emit the full marker payload
  #     (modeling a config-file parse error quoting
  #     attacker-controlled content — the Unicode-whitespace
  #     modern-introducer shapes, the bare-CR boundary, and the
  #     culture-ignorable legacy shapes) runs through the REAL
  #     create step; the step succeeds, its log is byte-exact the
  #     hand-authored neutralized payload, and nothing reaches
  #     GITHUB_OUTPUT. The fixture rides along under a fixed
  #     relative name in the step's working directory, and the
  #     fake's source is a QUOTED heredoc: no gate path is ever
  #     baked into shell source, so a scratch root whose own path
  #     contains a literal '$' cannot bend the fake at execution,
  #     and a failed cat fails the fake (exit 9) instead of
  #     hiding behind the scripted exit status.
  local mw="$GATE_ROOT/smoke-markers" fakekc mlog mout
  fresh_work "$mw"
  CURRENT_RUN_ID="$rid"
  fakekc="$mw/fakebin"
  mkdir -p "$fakekc"
  cp "$payload" "$mw/marker-payload"
  cat >"$fakekc/kind-ocp" <<'FAKE_KO'
#!/usr/bin/env bash
# Harmless-marker kind-ocp stand-in: cats the marker payload from
# the step's working directory (every Unicode-whitespace
# modern-introducer shape, the bare-CR boundary, and the
# culture-sensitive legacy shapes). Exit status is scriptable; a
# missing payload fails the fake instead of masquerading as
# success.
cat ./marker-payload || exit 9
exit "${KO_FAKE_KIND_OCP_EXIT:-0}"
FAKE_KO
  chmod +x "$fakekc/kind-ocp"
  GATE_PATH_PREPEND="$fakekc"
  run_step create "Create the clusters" "$mw" "-markers" \
    "INPUT_COUNT=" "INPUT_PROFILE=" "INPUT_CONFIG=" \
    "KIND_OCP_ACTION_PREFIX=markerprobe" \
    "KIND_OCP_ACTION_STATE_ROOT=$mw/runner-temp/kind-ocp" \
    || die "the create step failed while running the marker-emitting fake kind-ocp (see the step log above)"
  unset GATE_PATH_PREPEND
  mlog="$mw/logs/-markersCreate_the_clusters.log"
  mout="$mw/step-outputs/Create_the_clusters.output"
  cmp -s "$mlog" "$expected" \
    || die "the create step's log is not the exact neutralized payload: $(cmp "$mlog" "$expected" 2>&1 || true)"
  [ ! -s "$mout" ] \
    || die "the create step wrote output directives while running the fake kind-ocp:"$'\n'"$(cat "$mout")"
  pass "tool diagnostics stay inert through the create step: the step log is byte-exact the hand-authored neutralized payload; nothing written to GITHUB_OUTPUT"

  # 12. Tool exit statuses survive the sanitizer at step level: the
  #     fake kind-ocp exits 3, and the create step fails with 3.
  rc=0
  KO_FAKE_KIND_OCP_EXIT=3
  export KO_FAKE_KIND_OCP_EXIT
  GATE_PATH_PREPEND="$fakekc"
  run_step create "Create the clusters" "$mw" "-status" \
    "INPUT_COUNT=" "INPUT_PROFILE=" "INPUT_CONFIG=" \
    "KIND_OCP_ACTION_PREFIX=markerprobe" \
    "KIND_OCP_ACTION_STATE_ROOT=$mw/runner-temp/kind-ocp" || rc=$?
  unset GATE_PATH_PREPEND KO_FAKE_KIND_OCP_EXIT
  [ "$rc" -eq 3 ] \
    || die "the create step reported exit $rc for a tool exiting 3 — the sanitizer pipe swallowed the status"
  pass "a tool's non-zero exit survives the sanitizer (step exit 3 for a tool exiting 3)"

  # 13. Negative: the Emit step's clusters-file allocation fails the
  #     same fixed-message way, and its mktemp stand-in is REALISTIC:
  #     the real mktemp writes a path diagnostic to stderr before
  #     exiting non-zero, and the step must DISCARD that stderr
  #     (2>/dev/null in the action), so the log carries the fixed
  #     message only. A kind-ocp stand-in lists nothing, so the step
  #     reaches the allocation with json='{}' and the failure
  #     publishes no directive.
  local ew="$GATE_ROOT/smoke-emit-allocfail" ebin
  fresh_work "$ew"
  CURRENT_RUN_ID="$rid"
  ebin="$ew/fakebin"
  mkdir -p "$ebin"
  cat >"$ebin/kind-ocp" <<'FAKE_KO_LIST'
#!/usr/bin/env bash
# Emit-step kind-ocp stand-in: list prints the table header only.
printf 'NAME READY STATUS\n'
FAKE_KO_LIST
  cat >"$ebin/mktemp" <<'FAKE_MKTEMP_EMIT'
#!/usr/bin/env bash
# Realistic mktemp stand-in: only the clusters-file allocation
# fails — with the path diagnostic the real mktemp writes to stderr
# before exiting non-zero — while every other mktemp call (the
# lib's stderr-capture files) delegates to the real binary, so the
# probe fails the step exactly where the action's own allocation
# sits.
case "${1:-}" in
  *kind-ocp-clusters*)
    echo "mktemp: mkstemp failed on $1: Permission denied" >&2
    exit 1
    ;;
esac
exec "${KO_REAL_MKTEMP:?KO_REAL_MKTEMP is not set}" "$@"
FAKE_MKTEMP_EMIT
  chmod +x "$ebin/kind-ocp" "$ebin/mktemp"
  rc=0
  KO_REAL_MKTEMP="$(command -v mktemp)"
  export KO_REAL_MKTEMP
  # shellcheck disable=SC2034
  GATE_PATH_PREPEND="$ebin"
  run_step create "Emit the clusters output" "$ew" "-emitalloc" \
    "INPUT_CONFIG=" \
    "KIND_OCP_ACTION_PREFIX=emitalloc" \
    "KIND_OCP_ACTION_STATE_ROOT=$ew/runner-temp/kind-ocp" || rc=$?
  unset GATE_PATH_PREPEND KO_REAL_MKTEMP
  [ "$rc" -ne 0 ] || die "the Emit step survived a failing clusters-file allocator"
  grep -q 'internal error: could not create the clusters file' "$ew/logs/"*emitalloc*Emit*.log \
    || die "the Emit-step allocation failure failed without the fixed message (see $ew/logs)"
  if grep -q 'mkstemp failed' "$ew/logs/"*emitalloc*Emit*.log; then
    die "mktemp's own stderr reached the Emit step's log — the step must discard it (see $ew/logs)"
  fi
  [ ! -s "$ew/step-outputs/clusters.output" ] \
    || die "the failed Emit step still published output directives:"$'\n'"$(cat "$ew/step-outputs/clusters.output")"
  pass "a failing clusters-file allocator fails the Emit step with the fixed message; mktemp's own stderr is discarded; nothing published"

  # 14. delete enforces its required prefix through its own mapping.
  local dlw="$GATE_ROOT/smoke-delete"
  fresh_work "$dlw"
  # shellcheck disable=SC2034
  CURRENT_RUN_ID="$rid"
  rc=0
  run_step delete "Delete the clusters" "$dlw" "-noprefix" \
    "INPUT_PREFIX=" "INPUT_STATE_ROOT=" || rc=$?
  [ "$rc" -ne 0 ] || die "delete ran without its required prefix"
  grep -q 'prefix input is required' "$dlw/logs/"*Delete*.log \
    || die "delete failed without the expected required-prefix error (see $dlw/logs)"
  pass "delete refuses a missing prefix (required input enforced through the mapping)"

  # Both actions run the real installer against local assets. The sh
  # shim redirects the fetch only after checking the action cleared
  # the ambient base. The Go shim records which version gets built.
  local fiw fdir fakes tag="v9.8.7" fpayload fos farch fasset fixture_base
  local iw bin source_version
  case "$(uname -s)" in Darwin) fos=darwin ;; Linux) fos=linux ;; *) die "the install probe needs Darwin or Linux" ;; esac
  case "$(uname -m)" in x86_64) farch=amd64 ;; arm64 | aarch64) farch=arm64 ;; *) die "the install probe needs a published architecture" ;; esac
  fasset="kind-ocp-$fos-$farch"
  fiw="$GATE_ROOT/smoke-install-branch"
  fdir="$fiw/releases/download/$tag"
  mkdir -p "$fdir"
  fpayload="install-fixture kind-ocp $tag $fasset"$'\n'
  printf '%s' "$fpayload" >"$fdir/$fasset"
  if command -v sha256sum >/dev/null 2>&1; then
    printf '%s  %s\n' "$(sha256sum "$fdir/$fasset" | awk '{print $1}')" "$fasset" >"$fdir/SHA256SUMS"
  else
    printf '%s  %s\n' "$(shasum -a 256 "$fdir/$fasset" | awk '{print $1}')" "$fasset" >"$fdir/SHA256SUMS"
  fi
  fakes="$fiw/fakebin"
  mkdir -p "$fakes"
  cat >"$fakes/go" <<'FAKE_GO'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"${KO_GO_STUB_MARKER:?KO_GO_STUB_MARKER is not set}"
if [ "${KO_GO_DRY_RUN:-}" != true ]; then
  printf '#!/bin/sh\n' >"$GOBIN/kind-ocp"
  chmod +x "$GOBIN/kind-ocp"
fi
FAKE_GO
  cat >"$fakes/sh" <<'FAKE_SH'
#!/bin/sh
[ -z "${KIND_OCP_INSTALL_BASE+x}" ] || exit 98
KIND_OCP_INSTALL_BASE="${STEP_TEST_FIXTURE_BASE:?STEP_TEST_FIXTURE_BASE is not set}" \
  exec /bin/sh "$@"
FAKE_SH
  cat >"$fakes/curl" <<'FAKE_CURL'
#!/usr/bin/env bash
case "${@: -1}" in
  */download/v9.8.6/kind-ocp-* | */download/latest/kind-ocp-*) printf '404 0'; exit 22 ;;
esac
exec "$KO_REAL_CURL" "$@"
FAKE_CURL
  chmod +x "$fakes/go" "$fakes/sh" "$fakes/curl"
  fixture_base="file://$(gate_url_path "$fiw/releases")"
  KO_REAL_CURL="$(command -v curl)"
  export STEP_TEST_FIXTURE_BASE="$fixture_base" KO_REAL_CURL
  printf '%s\n' "$tag" >"$fiw/VERSION-fixture"
  for action in create delete; do
    iw="$GATE_ROOT/smoke-install-$action-source"
    fresh_work "$iw"
    export KO_GO_STUB_MARKER="$iw/go-invoked"
    GATE_PATH_PREPEND="$fakes" GATE_ACTION_VERSION_FILE="$fiw/VERSION-fixture" \
      run_step "$action" "Try the kind-ocp release binary" "$iw" "" "INPUT_KIND_OCP_VERSION=v9.8.6" \
      || die "a missing binary should trigger source fallback"
    source_version="$(github_output_get "$iw/step-outputs/binary.output" source_version)"
    [ "$source_version" = v9.8.6 ] || die "source fallback did not carry the explicit version pin"
    GATE_PATH_PREPEND="$fakes" run_step "$action" "Install kind-ocp" "$iw" "" "SOURCE_VERSION=$source_version" \
      || die "source fallback failed"
    grep -Fxq 'install github.com/stackrox/kind-ocp/cmd/kind-ocp@v9.8.6' "$KO_GO_STUB_MARKER" \
      || die "source fallback did not build the pinned version"
    bin="$(cat "$iw/github-path")/kind-ocp"
    [ -x "$bin" ] || die "the source build did not publish its executable"

    if KO_GO_DRY_RUN=true GATE_PATH_PREPEND="$fakes" \
      run_step "$action" "Install kind-ocp" "$iw" "-dry-run" "SOURCE_VERSION=$source_version"; then
      die "source fallback succeeded without installing a new binary"
    fi
    [ "$(cat "$iw/github-path")/kind-ocp" = "$bin" ] \
      || die "the failed source build published a bin dir"

    iw="$GATE_ROOT/smoke-install-$action-floating"
    fresh_work "$iw"
    if GATE_PATH_PREPEND="$fakes" \
      run_step "$action" "Try the kind-ocp release binary" "$iw" "" "INPUT_KIND_OCP_VERSION=latest"; then
      die "source fallback accepted a floating version query"
    fi
    grep -q 'source fallback requires kind_ocp_version' "$iw/logs/"*.log \
      || die "expected a floating version refusal"
    [ ! -s "$iw/step-outputs/binary.output" ] || die "the floating version triggered source fallback"

    iw="$GATE_ROOT/smoke-install-$action-release"
    fresh_work "$iw"
    KO_GO_STUB_MARKER="$iw/go-invoked"
    KIND_OCP_INSTALL_BASE=ambient-poison-base GATE_PATH_PREPEND="$fakes" \
      GATE_ACTION_VERSION_FILE="$fiw/VERSION-fixture" \
      run_step "$action" "Try the kind-ocp release binary" "$iw" "" "INPUT_KIND_OCP_VERSION=" \
      || die "binary install failed for the version in VERSION"
    source_version="$(github_output_get "$iw/step-outputs/binary.output" source_version)"
    [ -z "$source_version" ] || die "the published binary triggered source fallback"
    GATE_PATH_PREPEND="$fakes" run_step "$action" "Install kind-ocp" "$iw" "" "SOURCE_VERSION=$source_version" \
      || die "publishing the installed binary failed"
    [ ! -e "$KO_GO_STUB_MARKER" ] || die "the binary install invoked go"
    [ "$(cat "$iw/github-path")" = "$iw/runner-temp/kind-ocp-bin" ] \
      || die "the binary install did not publish the bin dir"
    bin="$iw/runner-temp/kind-ocp-bin/kind-ocp"
    [ -x "$bin" ] || die "the verified binary was not installed executable"
    cmp -s "$bin" "$fdir/$fasset" || die "the binary differs from the verified fixture"

    printf 'tampered asset bytes that cannot verify\n' >"$fdir/$fasset"
    iw="$GATE_ROOT/smoke-install-$action-corrupt"
    fresh_work "$iw"
    if GATE_PATH_PREPEND="$fakes" \
      run_step "$action" "Try the kind-ocp release binary" "$iw" "" "INPUT_KIND_OCP_VERSION=$tag"; then
      die "a corrupted binary did not fail the action"
    fi
    grep -q 'checksum mismatch' "$iw/logs/"*.log || die "expected a checksum mismatch"
    [ ! -s "$iw/step-outputs/binary.output" ] || die "the failed verification triggered source fallback"
    [ ! -s "$iw/github-path" ] || die "the failed verification published GITHUB_PATH"
    [ ! -e "$iw/runner-temp/kind-ocp-bin/kind-ocp" ] \
      || die "a binary was installed despite the checksum mismatch"
    printf '%s' "$fpayload" >"$fdir/$fasset"
  done
  unset KO_GO_STUB_MARKER KO_REAL_CURL STEP_TEST_FIXTURE_BASE
  pass "both actions prefer verified binaries, build the pin on a missing asset, and refuse a checksum mismatch"
}

