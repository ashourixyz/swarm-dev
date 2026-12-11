# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/board.sh's next_step, the bash the Go in release.go
# replaces. Run it from anywhere, with no argument: `bash internal/next/testdata/release/record.sh`.
#
# It has release_test.go build every case's fixture (RELEASE_FIXTURE), so the fixtures are the ones
# the Go test builds. Then it sources board.sh as bin/swarm.sh does (with die, board_rel from
# bin/swarm.sh, board_paths from bin/lib/merge.sh, and a binary_run that runs a swarm binary built
# from this tree) and runs next_step's release arm, cut from next_step itself: from its
# `read -r n tag base <<< "$(release_due)"` line to the `fi` that closes it. Each fixture gets its
# PROJECT_DIR, BOARD and BOARD_IN_REPO as bin/swarm.sh works them out. It prints one row per case:
# <case name> TAB <origin/main's SHA> TAB <the arm's lines, joined by LF> TAB <RELEASE_HELD>, the
# last two Go-quoted without their quotes (\\ \" \t \n \r), as strconv.Unquote reads them, and the
# fixture's folder written as @ROOT@. release_test.go reads the rows, so it needs no bash.
#
# A gh on PATH fails every call and logs it: the fixtures' caches answer every gate read, and the run
# fails if any call reached gh.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# DIE_FILE, DIE_LEVEL, PROJECT_DIR, BOARD, BOARD_IN_REPO and REPORT_SECONDS are read by board.sh.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)
(cd "${root}" && RELEASE_FIXTURE="${tmp}/fx" go test -count=1 -run '^TestRelease$' ./internal/next/ > /dev/null)
mkdir "${tmp}/stub"
printf '#!/bin/sh\necho "$*" >> "%s/gh-calls"\nexit 1\n' "${tmp}" > "${tmp}/stub/gh"
chmod +x "${tmp}/stub/gh"
export PATH="${tmp}/stub:${PATH}"

die() { echo "swarm: $*" >&2; exit 1; }
binary_run() {
  SWARMDEV_HOME="${tmp}/home" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_REL="$(board_rel)" SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" "${tmp}/swarm" "$@"
}
DIE_FILE=""
DIE_LEVEL=-1
REPORT_SECONDS=30
# board.sh reads them as it loads; each fixture sets them again below.
PROJECT_DIR="${tmp}"
BOARD="${tmp}/board"
BOARD_IN_REPO=0
# shellcheck source=/dev/null
source "${root}/bin/lib/board.sh"
eval "$(grep -E '^board_rel\(\) ' "${root}/bin/swarm.sh")"
eval "$(sed -n '/^board_paths() {/,/^}/p' "${root}/bin/lib/merge.sh")"
arm="$(sed -n '/^next_step() {/,/^}/p' "${root}/bin/lib/board.sh" \
  | awk '/^  read -r n tag base <<< "\$\(release_due\)"$/ { on = 1 } on { print } on && /^  fi$/ { exit }')"
[[ "${arm}" == *'release_bare '* && "${arm}" == *$'\n  fi' ]] || die "next_step has no release arm to cut"
# release_arm — next_step's release arm, with next_step's locals; it returns where the arm returns.
eval "release_arm() {
  local n tag base stage since line
  RELEASE_HELD=''
${arm}
}"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

i=0
while [[ -d "${tmp}/fx/${i}" ]]; do
  dir="${tmp}/fx/${i}"
  PROJECT_DIR="${dir}/proj"
  BOARD="$(cat "${dir}/board-dir")"
  BOARD_IN_REPO=0; [[ "${BOARD}/" == "${PROJECT_DIR}/"* ]] && BOARD_IN_REPO=1
  RELEASE_HELD=""
  out="$(release_arm; printf '\001%s' "${RELEASE_HELD}")"
  lines="${out%$'\001'*}"; lines="${lines%$'\n'}"
  held="${out##*$'\001'}"
  printf '%s\t%s\t%s\t%s\n' "$(cat "${dir}/name")" "$(git -C "${PROJECT_DIR}" rev-parse origin/main)" \
    "$(q "${lines//"${dir}"/@ROOT@}")" "$(q "${held//"${dir}"/@ROOT@}")"
  i=$((i + 1))
done > "${tmp}/expected.tsv"
[[ ${i} -gt 0 ]] || die "release_test.go built no fixture"
[[ ! -e "${tmp}/gh-calls" ]] || die "the arm called gh: $(cat "${tmp}/gh-calls")"
mv "${tmp}/expected.tsv" "${here}/expected.tsv"
