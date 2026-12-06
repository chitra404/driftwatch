#!/usr/bin/env bash
# Practice drift by changing the managed lab file OUTSIDE Terraform.
#   scripts/simulate-drift.sh          delete the file (default, predictable)
#   scripts/simulate-drift.sh edit     append a line to it
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FILE="$ROOT/examples/terraform/lab/generated-config.txt"
[ -f "$FILE" ] || { echo "Run scripts/setup-lab.sh first (the lab file does not exist yet)." >&2; exit 1; }
case "${1:-delete}" in
  delete)
    rm -f "$FILE"
    echo "Deleted $FILE"
    echo "Now run: ./driftwatch check   (expect exit 2: Terraform wants to re-create it)" ;;
  edit)
    echo "tampered-by=manual-edit" >> "$FILE"
    echo "Edited $FILE"
    echo "Now run: ./driftwatch check"
    echo "Note: this provider may treat a content change as a REPLACE (delete+create)."
    echo "If so, the policy denies it and you get exit 1, which is a good guardrail demo." ;;
  *) echo "Usage: $0 [delete|edit]" >&2; exit 2 ;;
esac
