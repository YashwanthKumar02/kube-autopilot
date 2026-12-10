#!/usr/bin/env bash
# Inject or undo one failure on the checkout demo service.
#   scripts/demo.sh break|fix bad-image|readiness|errors|oom
set -euo pipefail
action=${1:-}; scenario=${2:-}
DEMO_IMG=${DEMO_IMG:-kube-autopilot-demo-app:dev}
deploy=(kubectl -n payments set env deploy/checkout)

case "$action/$scenario" in
  break/bad-image) kubectl patch platformservice checkout --type merge -p '{"spec":{"image":"kube-autopilot-demo-app:does-not-exist"}}' ;;
  fix/bad-image)   kubectl patch platformservice checkout --type merge -p "{\"spec\":{\"image\":\"$DEMO_IMG\"}}" ;;
  break/readiness) "${deploy[@]}" FAIL_READINESS=true ;;
  fix/readiness)   "${deploy[@]}" FAIL_READINESS- ;;
  break/errors)    "${deploy[@]}" ERROR_RATE=0.5 ;;
  fix/errors)      "${deploy[@]}" ERROR_RATE- ;;
  break/oom)       "${deploy[@]}" ALLOC_MB=200 ;;   # memory limit is 128Mi
  fix/oom)         "${deploy[@]}" ALLOC_MB- ;;
  *) echo "usage: $0 break|fix bad-image|readiness|errors|oom" >&2; exit 2 ;;
esac
