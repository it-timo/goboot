#!/usr/bin/env bash
# Verify snapshot release archives, checksums, SBOMs, and generation from an extracted Linux bundle.

set -euo pipefail

DIST_ROOT="${1:-dist}"
TEMP_ROOT="$(mktemp -d)"

cleanup() {
  rm -rf "${TEMP_ROOT}"
}
trap cleanup EXIT

test -f "${DIST_ROOT}/checksums.txt"
(
  cd "${DIST_ROOT}"
  sha256sum --check checksums.txt
)

ARCHIVE_COUNT="$(find "${DIST_ROOT}" -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.zip' \) | wc -l)"
SBOM_COUNT="$(find "${DIST_ROOT}" -maxdepth 1 -type f -name '*.sbom.json' | wc -l)"
test "${ARCHIVE_COUNT}" -ge 6
test "${SBOM_COUNT}" -ge 6

LINUX_ARCHIVE="$(find "${DIST_ROOT}" -maxdepth 1 -type f -name '*_linux_amd64.tar.gz' | head -n 1)"
test -n "${LINUX_ARCHIVE}"
tar -xzf "${LINUX_ARCHIVE}" -C "${TEMP_ROOT}"
test -x "${TEMP_ROOT}/goboot"
VERSION_OUTPUT="$("${TEMP_ROOT}/goboot" --version)"
grep -q '^goboot ' <<<"${VERSION_OUTPUT}"
"${TEMP_ROOT}/goboot" --help >/dev/null

(
  cd "${TEMP_ROOT}"
  ./goboot --config ./configs/goboot.yml --validate
  ./goboot --config ./configs/goboot.yml --skip-go-mod-tidy
  test -s outputs/IntroProject/go.mod
  test -s outputs/IntroProject/.gitlab-ci.yml
  test -s outputs/IntroProject/.goboot-manifest.yml
)

echo "Release archives, checksums, SBOMs, and offline bundle generation passed."
