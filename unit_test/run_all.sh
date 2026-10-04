#!/usr/bin/env bash
# Runs every backend unit test in an isolated workspace and checks that every
# function is covered. See unit_test/README.md.
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

require_go
scrub_env
new_run_workspace all

echo "Report directory: $REPORT_DIR"
status=0
run_go_tests ./... || status=$?

if [[ -s "$REPORT_DIR/coverage.out" ]]; then
  check_function_coverage || status=1
fi

if [[ $status -eq 0 ]]; then
  echo "PASS: all backend unit tests passed. Report: $REPORT_DIR"
else
  echo "FAIL: see $REPORT_DIR/test.log" >&2
fi
exit $status
