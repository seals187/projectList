# Sourced by the test-*.sh scripts: run_with_result <failure-pattern> <command…>
# runs the command (output shown as usual) and ends with one summary line:
# "RESULT: ok", or "RESULT: FAIL (exit N)" followed by the output lines that
# match the pattern (ANSI colors stripped, at most 30). Exits with the command's code.
run_with_result() {
  pattern=$1
  shift
  log=$(mktemp)
  rc=$(mktemp)
  set +e
  { MSYS_NO_PATHCONV=1 "$@" 2>&1; echo $? > "$rc"; } | tee "$log"
  code=$(cat "$rc")
  if [ "$code" = 0 ]; then
    echo "RESULT: ok"
  else
    echo "RESULT: FAIL (exit $code)"
    sed 's/\x1b\[[0-9;]*m//g' "$log" | grep -E "$pattern" | head -30 | sed 's/^/  /'
  fi
  rm -f "$log" "$rc"
  exit "$code"
}
