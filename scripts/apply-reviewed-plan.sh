#!/usr/bin/env bash
# Human-approved remediation. DriftWatch itself never applies anything;
# this script runs a check first and blocks if policy denies the plan.
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TF="$ROOT/examples/terraform"
cd "$ROOT"
[ -x ./driftwatch ] || go build -o driftwatch ./cmd/driftwatch

code=0
./driftwatch check -dir examples/terraform || code=$?
case "$code" in
  0) echo "Nothing to remediate."; exit 0 ;;
  1) echo "Policy denied this plan. Remediation is blocked." >&2; exit 1 ;;
  2) echo; echo "Changes found and policy passed. Review the plan; Terraform will ask before applying." ;;
  *) echo "DriftWatch failed (exit $code)." >&2; exit "$code" ;;
esac
terraform -chdir="$TF" apply
echo "Done. Run ./driftwatch check again to confirm."
