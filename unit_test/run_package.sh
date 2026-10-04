#!/usr/bin/env bash
# Runs the unit tests of one backend package in an isolated workspace.
# Usage: unit_test/run_package.sh <ai|apis|config|logs|storage|system|main>
set -euo pipefail

source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <ai|apis|config|logs|storage|system|main>" >&2
  exit 2
fi

pkg=$1
case "$pkg" in
  main) target="." ;;
  ai|apis|config|logs|storage|system) target="./$pkg" ;;
  *)
    echo "error: unknown package \"$pkg\"" >&2
    exit 2
    ;;
esac

require_go
scrub_env
new_run_workspace "$pkg"

echo "Report directory: $REPORT_DIR"
status=0
run_go_tests "$target" || status=$?

if [[ $status -eq 0 ]]; then
  echo "PASS: $pkg unit tests passed. Report: $REPORT_DIR"
else
  echo "FAIL: see $REPORT_DIR/test.log" >&2
fi
exit $status
