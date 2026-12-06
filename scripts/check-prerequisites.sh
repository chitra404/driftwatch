#!/usr/bin/env bash
# Checks the tools used by the local DriftWatch workflow. It installs nothing.
set -uo pipefail

ok=1
for tool in go terraform conftest git make; do
  if command -v "$tool" >/dev/null 2>&1; then
    case "$tool" in
      go|terraform|conftest) version="$("$tool" version 2>/dev/null | head -1 || true)" ;;
      git|make) version="$("$tool" --version 2>/dev/null | head -1 || true)" ;;
    esac
    printf '  %-10s %s\n' "$tool" "${version:-installed}"
  else
    printf '  %-10s MISSING\n' "$tool"
    ok=0
  fi
done

echo
echo "Install guides:"
echo "  Go:        https://go.dev/dl/"
echo "  Terraform: https://developer.hashicorp.com/terraform/install"
echo "  Conftest:  https://www.conftest.dev/install/"
echo "  Make/Git:  install with your Rocky Linux package manager"

if [ "$ok" -eq 1 ]; then
  echo "All required tools found."
else
  echo "Some required tools are missing."
  exit 2
fi
