#!/usr/bin/env bash
# Checks the toolchain from docs/tools.md is installed and new enough. Run inside WSL2.
set -uo pipefail
fail=0

check() { # check <binary> <min version> <command printing version...>
  local name=$1 min=$2; shift 2
  if ! command -v "$name" >/dev/null; then echo "MISSING  $name (need >= $min)"; fail=1; return; fi
  local v; v=$("$@" 2>/dev/null | grep -oE '[0-9]+\.[0-9]+(\.[0-9]+)?' | head -1)
  if [ -z "$v" ]; then echo "FAIL     $name did not report a version"; fail=1; return; fi
  # sort -V puts the smaller version first; if that's $min, we're new enough
  if [ "$(printf '%s\n%s\n' "$min" "$v" | sort -V | head -1)" = "$min" ]; then
    echo "ok       $name $v"
  else
    echo "TOO OLD  $name $v (need >= $min)"; fail=1
  fi
}

check go          1.24 go version
check kubebuilder 4.0  kubebuilder version
check kind        0.27 kind version
check kubectl     1.30 kubectl version --client
check helm        3.12 helm version --short
check terraform   1.6  terraform version
check make        4.0  make --version
check docker      24.0 timeout 10 docker version --format '{{.Client.Version}}'
timeout 10 docker info >/dev/null 2>&1 || { echo "FAIL     docker daemon unreachable: start Docker Desktop and enable WSL integration in Docker Desktop"; fail=1; }

exit $fail
