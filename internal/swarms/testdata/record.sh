#!/usr/bin/env bash
# record.sh — rewrites expected.tsv and hashes.tsv from bin/lib/agents.sh's swarms, the bash the Go in
# swarms.go replaces. Run it from anywhere, with no argument: `bash internal/swarms/testdata/record.sh`.
# That bash is deleted now that the binary runs swarms, so run the script in a checkout of a commit
# that still has it (git worktree add <dir> <commit>), and copy the rows it writes back here.
#
# It builds the fixture root from tree.tsv in a new temp folder, made real (pwd -P), as swarms_test.go
# builds it, with HOME at <root>/home. Each @HASH:<path>@ in cases.tsv is the cksum path hash of
# <root>/<path>, as path_hash takes it (mod 2^24, six hex digits); hashes.tsv keeps each as
# <path>\t<hash>, so the Go test feeds the same labels and its hash func gives the same answers. For
# each case it runs swarms with herdr answering the three lists from the case's row, and @ROOT@ read
# as the root. within runs its command with no limit: a case never hangs.
#
# It prints one row per case to expected.tsv: <case> TAB <exit code> TAB <stdout> TAB <stderr>, with
# the root written back as @ROOT@ and each output Go-quoted without its quotes (\\ \" \t \n), as
# strconv.Unquote reads it.
#
# The recorded rows came from this script under bash 3.2 (macOS). Run it again only to add a case, and
# read the diff. The root is new on each run, so hashes.tsv and the rows that print a hash change every
# time, and still agree with each other.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
lib="$(cd "${here}/../../../bin/lib" && pwd)"
root="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "${root}"' EXIT

while IFS=$'\t' read -r path line; do
  [[ "${path}" != \#* ]] || continue
  mkdir -p "$(dirname "${root}/${path}")"
  if [[ "${line}" == "@LINK "* ]]; then
    ln -s "${line#@LINK }" "${root}/${path}"
  else
    printf '%s\n' "${line}" >> "${root}/${path}"
  fi
done < "${here}/tree.tsv"

# quote <file> — <file>'s bytes Go-quoted without the quotes, the root written back as @ROOT@.
quote() { ROOT="${root}" perl -0777 -pe 's/\Q$ENV{ROOT}\E/\@ROOT\@/g; s/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g; s/\n/\\n/g' "$1"; }

: > "${here}/hashes.tsv"
while IFS= read -r rel; do
  printf '%s\t%06x\n' "${rel}" "$(( $(printf '%s' "${root}/${rel}" | cksum | cut -d' ' -f1) % 16777216 ))" >> "${here}/hashes.tsv"
done < <(grep -v '^#' "${here}/cases.tsv" | grep -o '@HASH:[^@]*@' | sort -u | sed 's/^@HASH://; s/@$//')

: > "${here}/expected.tsv"
while IFS=$'\t' read -r name workspaces panes agents; do
  [[ "${name}" != \#* ]] || continue
  case_dir="${root}/.cases/${name}"
  mkdir -p "${case_dir}"
  for kind in workspace pane agent; do
    case "${kind}" in
      workspace) text="${workspaces}" ;;
      pane) text="${panes}" ;;
      agent) text="${agents}" ;;
    esac
    text="${text//@ROOT@/${root}}"
    while IFS=$'\t' read -r rel hash; do text="${text//@HASH:${rel}@/${hash}}"; done < "${here}/hashes.tsv"
    printf '%s' "${text}" > "${case_dir}/${kind}"
  done
  rc=0
  CASE_DIR="${case_dir}" HOME="${root}/home" bash -c '
    PROJECT_DIR=/nonexistent
    . "$1/agents.sh"
    eval "$(grep "^WORKSPACE_SEP=" "$1/build.sh")"
    REPORT_SECONDS=30
    die() { echo "swarm: $*" >&2; exit 1; }
    within() { shift; "$@"; }
    herdr() { cat "${CASE_DIR}/$1"; }
    swarms' _ "${lib}" < /dev/null > "${case_dir}/stdout" 2> "${case_dir}/stderr" || rc=$?
  printf '%s\t%s\t%s\t%s\n' "${name}" "${rc}" "$(quote "${case_dir}/stdout")" "$(quote "${case_dir}/stderr")" >> "${here}/expected.tsv"
done < "${here}/cases.tsv"
