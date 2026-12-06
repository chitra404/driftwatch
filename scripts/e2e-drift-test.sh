#!/usr/bin/env bash
# End-to-end test with REAL Terraform + Conftest, on a throwaway copy of the example:
#   baseline -> clean(0) -> drift -> detected(2) -> remediate -> clean(0) -> policy denial(1)
# It only touches a temp directory. Used by CI; you can run it locally too.
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
for t in go terraform conftest; do
  command -v "$t" >/dev/null || { echo "Missing required tool: $t" >&2; exit 3; }
done

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
cp -r "$ROOT/examples/terraform" "$WORK/tf"
rm -rf "$WORK/tf/.terraform" "$WORK/tf/lab"
(cd "$ROOT" && go build -o "$WORK/driftwatch" ./cmd/driftwatch)
cd "$WORK"
DW="$WORK/driftwatch"
POL="$ROOT/policy"

expect() { # expect "<name>" <exit-code> <command...>
  local name="$1" want="$2"; shift 2
  local code=0
  "$@" || code=$?
  if [ "$code" -ne "$want" ]; then
    echo "FAIL: $name (expected exit $want, got $code)"; exit 1
  fi
  echo "PASS: $name (exit $code)"
}

terraform -chdir=tf init -input=false >/dev/null
terraform -chdir=tf apply -input=false -auto-approve >/dev/null

expect "baseline is clean"                 0 "$DW" check -dir tf -policy-dir "$POL"
rm -f tf/lab/generated-config.txt
expect "deleted file detected as drift"    2 "$DW" check -dir tf -policy-dir "$POL"
terraform -chdir=tf apply -input=false -auto-approve >/dev/null
expect "clean again after remediation"     0 "$DW" check -dir tf -policy-dir "$POL"
sed -i 's#${path.module}/lab/generated-config.txt#/tmp/driftwatch-outside.txt#' tf/main.tf
expect "path outside lab/ denied by policy" 1 "$DW" check -dir tf -policy-dir "$POL"
echo "All end-to-end checks passed."
