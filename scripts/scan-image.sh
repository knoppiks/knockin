#!/usr/bin/env bash
# Scans an image of the local Docker daemon with Trivy. Prints all HIGH and CRITICAL
# vulnerabilities, and fails if one of them has a fix.
#
# Usage: TRIVY_IMAGE=... scan-image.sh IMAGE [PLATFORM]
set -euo pipefail
: "${TRIVY_IMAGE:?TRIVY_IMAGE is not set (the Makefile sets it)}"
image=${1:?usage: $0 IMAGE [PLATFORM]}
platform=${2:-$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$image")}

work=$(mktemp -d "${TMPDIR:-/tmp}/scan-image.XXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work/cache"
docker save --platform "$platform" -o "$work/image.tar" "$image"

trivy() {
	docker run --rm --user "$(id -u):$(id -g)" -v "$work:/work" "$TRIVY_IMAGE" \
		--cache-dir /work/cache --quiet image --scanners vuln --severity HIGH,CRITICAL \
		--input /work/image.tar "$@"
}

trivy
trivy --skip-db-update --ignore-unfixed --exit-code 1 >/dev/null || {
	echo "$image ($platform) has a fixable HIGH or CRITICAL vulnerability" >&2
	exit 1
}
