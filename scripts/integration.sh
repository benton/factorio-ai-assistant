#!/bin/sh
# Run the integration suite against headless Factorio 2.1 in podman.
# Needs a running podman machine. FMCP_KEEP=1 leaves the container up.
set -eu
cd "$(dirname "$0")/.."
# FMCP_SOFTMOD=1 runs against an injected save with an empty mods dir.
exec go test -tags integration -count=1 -v ./integration/ "$@"
