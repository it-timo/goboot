#!/usr/bin/env bash
# Replace an installed baseline binary with the current candidate and smoke-test it.

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASELINE_REF="${1:-HEAD^}"
CANDIDATE_VERSION="$(cat "${REPO_ROOT}/.version")"
TEMP_ROOT="$(mktemp -d)"
BASELINE_ROOT="${TEMP_ROOT}/baseline"
INSTALL_ROOT="${TEMP_ROOT}/install"

cleanup() {
  git -C "${REPO_ROOT}" worktree remove --force "${BASELINE_ROOT}" >/dev/null 2>&1 || true
  rm -rf "${TEMP_ROOT}"
}
trap cleanup EXIT

mkdir -p "${INSTALL_ROOT}"
git -C "${REPO_ROOT}" worktree add --detach "${BASELINE_ROOT}" "${BASELINE_REF}" >/dev/null

go -C "${BASELINE_ROOT}" build -ldflags="-X main.version=baseline" -o "${INSTALL_ROOT}/goboot" ./cmd/goboot
test -x "${INSTALL_ROOT}/goboot"
BASELINE_DIGEST="$(sha256sum "${INSTALL_ROOT}/goboot" | cut -d ' ' -f 1)"

UPGRADE_CONFIG="${TEMP_ROOT}/goboot.yml"
OUTPUT_ROOT="${TEMP_ROOT}/generated"
awk -v target="${OUTPUT_ROOT}" '
  $1 == "targetPath:" {
    print "targetPath: \"" target "\""
    next
  }
  { print }
' "${BASELINE_ROOT}/configs/goboot.yml" >"${UPGRADE_CONFIG}"

(
  cd "${BASELINE_ROOT}"
  "${INSTALL_ROOT}/goboot" --config "${UPGRADE_CONFIG}" --skip-go-mod-tidy
)

PROJECT_README="${OUTPUT_ROOT}/IntroProject/README.md"
test -s "${PROJECT_README}"
printf '\nUser edit retained across upgrade.\n' >>"${PROJECT_README}"
cp "${PROJECT_README}" "${TEMP_ROOT}/expected-readme"

go -C "${REPO_ROOT}" build -ldflags="-X main.version=${CANDIDATE_VERSION}" -o "${TEMP_ROOT}/goboot" ./cmd/goboot
install -m 0755 "${TEMP_ROOT}/goboot" "${INSTALL_ROOT}/goboot"
CANDIDATE_DIGEST="$(sha256sum "${INSTALL_ROOT}/goboot" | cut -d ' ' -f 1)"

test "${BASELINE_DIGEST}" != "${CANDIDATE_DIGEST}"
VERSION_OUTPUT="$("${INSTALL_ROOT}/goboot" --version)"
test "${VERSION_OUTPUT}" = "goboot ${CANDIDATE_VERSION}"
"${INSTALL_ROOT}/goboot" --help >/dev/null

cd "${REPO_ROOT}"
VALIDATION_OUTPUT="$("${INSTALL_ROOT}/goboot" --config ./configs/goboot.yml --validate --output json)"
grep -q '"status":"success"' <<<"${VALIDATION_OUTPUT}"

upgrade_status=0
"${INSTALL_ROOT}/goboot" --config "${UPGRADE_CONFIG}" --skip-go-mod-tidy --output json \
  >"${TEMP_ROOT}/upgrade.json" || upgrade_status=$?
test "${upgrade_status}" -eq 5
grep -q '"category":"conflict"' "${TEMP_ROOT}/upgrade.json"
cmp "${TEMP_ROOT}/expected-readme" "${PROJECT_README}"

echo "Baseline-to-candidate installation upgrade and user-file protection passed."
