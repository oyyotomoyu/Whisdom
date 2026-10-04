# Shared setup for the unit test scripts. Source it; don't execute it.
#
# Every run gets its own uniquely named workspace (removed on exit) and report
# directory (kept), and the environment is scrubbed of settings that would
# let the host's configuration leak into tests.

UNIT_TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$UNIT_TEST_DIR/.." && pwd)"
SERVER_DIR="$REPO_ROOT/server"
REPORTS_ROOT="$UNIT_TEST_DIR/reports"
EXEMPT_FILE="$UNIT_TEST_DIR/coverage_exempt.txt"
GO_MODULE="github.com/whisdom/server"

require_go() {
  if ! command -v go >/dev/null 2>&1; then
    echo "error: go is not installed or not in PATH" >&2
    exit 2
  fi
}

# new_run_workspace LABEL sets REPORT_DIR and WORK_DIR. mktemp guarantees both
# names are new, so repeated or concurrent runs can never collide.
new_run_workspace() {
  local label=$1
  mkdir -p "$REPORTS_ROOT"
  REPORT_DIR="$(mktemp -d "$REPORTS_ROOT/$(date +%Y%m%d-%H%M%S)-${label}-XXXXXX")"
  WORK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/whisdom-unit-${label}-XXXXXX")"
  trap 'rm -rf "$WORK_DIR"' EXIT

  # t.TempDir() and Go's own build scratch files land inside WORK_DIR.
  export TMPDIR="$WORK_DIR"
  export GOTMPDIR="$WORK_DIR"
}

# scrub_env removes every variable the server reads, so tests only see what
# they set themselves with t.Setenv.
scrub_env() {
  unset PORT ADDR LOG_DIR DATA_DIR \
    MODEL_PROVIDER MODEL_NAME MODEL_RUNTIME_URL MODEL_EMBEDDING_NAME \
    WHISDOM_JWT_SECRET WHISDOM_ADMIN_EMAIL WHISDOM_ADMIN_PASSWORD \
    GOFLAGS
}

# run_go_tests PACKAGE... runs the tests with the cache disabled, in random
# order, and writes test.log and coverage.out into REPORT_DIR.
run_go_tests() {
  local race_flags=(-race -covermode=atomic)
  if [[ "${NO_RACE:-0}" == "1" ]]; then
    race_flags=(-covermode=set)
  fi

  (
    cd "$SERVER_DIR"
    go test -v \
      -count="${REPEAT:-1}" \
      -shuffle=on \
      -timeout=10m \
      "${race_flags[@]}" \
      -coverprofile="$REPORT_DIR/coverage.out" \
      "$@"
  ) 2>&1 | tee "$REPORT_DIR/test.log"
  return "${PIPESTATUS[0]}"
}

# check_function_coverage fails when any function has 0% coverage and isn't
# listed in coverage_exempt.txt.
check_function_coverage() {
  if ! (cd "$SERVER_DIR" && go tool cover -func="$REPORT_DIR/coverage.out") > "$REPORT_DIR/coverage.txt"; then
    echo "FAIL: could not read coverage profile $REPORT_DIR/coverage.out" >&2
    return 1
  fi
  if [[ ! -f "$EXEMPT_FILE" ]]; then
    echo "FAIL: missing $EXEMPT_FILE" >&2
    return 1
  fi

  # Lines look like "github.com/whisdom/server/ai/rag.go:57:  Retrieve  100.0%".
  # Normalize to "ai/rag.go Retrieve" so the exempt list survives line moves.
  awk -v mod="$GO_MODULE/" '
    $1 == "total:" { next }
    $NF == "0.0%" {
      file = $1
      sub(mod, "", file)
      sub(/:[0-9]+:$/, "", file)
      print file " " $2
    }
  ' "$REPORT_DIR/coverage.txt" | sort > "$REPORT_DIR/zero.txt"

  grep -v '^[[:space:]]*#' "$EXEMPT_FILE" | sed 's/[[:space:]]*#.*$//' | awk 'NF' | sort > "$REPORT_DIR/exempt.txt"
  comm -23 "$REPORT_DIR/zero.txt" "$REPORT_DIR/exempt.txt" > "$REPORT_DIR/untested.txt"
  rm -f "$REPORT_DIR/zero.txt" "$REPORT_DIR/exempt.txt"

  echo
  echo "Total coverage: $(awk '$1 == "total:" { print $NF }' "$REPORT_DIR/coverage.txt")"
  if [[ -s "$REPORT_DIR/untested.txt" ]]; then
    echo "FAIL: these functions have no unit test:" >&2
    sed 's/^/  /' "$REPORT_DIR/untested.txt" >&2
    return 1
  fi
  echo "Every function has at least one unit test."
}
