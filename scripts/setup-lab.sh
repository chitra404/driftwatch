#!/usr/bin/env bash
# One-time setup: build DriftWatch and create the baseline lab resource.
# Terraform shows the plan and asks YOU to type "yes" before anything is created.
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TF="$ROOT/examples/terraform"
cd "$ROOT"
command -v terraform >/dev/null || { echo "Terraform is required." >&2; exit 3; }
command -v go >/dev/null || { echo "Go is required." >&2; exit 3; }

go build -o driftwatch ./cmd/driftwatch
terraform -chdir="$TF" init -input=false
terraform -chdir="$TF" fmt -check -recursive
terraform -chdir="$TF" validate
echo
echo "Review the plan below. Terraform will ask for approval before applying."
terraform -chdir="$TF" apply
echo
echo "Baseline created. Now run: ./driftwatch check"
