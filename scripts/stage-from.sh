#!/usr/bin/env bash
# stage-from.sh — the one reader of the stage exit's two values: which stage, and the tag stable is on.
# Usage: stage-from.sh [--file <path>] [<stage> [<from>]]
# It prints `<stage> <tag>`: each typed value when given (an empty one counts as not given, as a
# workflow_dispatch input left blank is), else the one on the line of scripts/stage-from.txt beside
# this script, or of --file's, so a caller can hand it the base's copy. The file is read only when a
# value is missing from the command line.
# It fails, naming the file or the value, on anything but `<n> v<x>.<y>.<z>` with n from 1: an empty
# file, no file, `3 v0.47`, a from of `main`, one holding `/` and one starting with `-`.
set -euo pipefail

STAGE_RE='^[1-9][0-9]*$'
TAG_RE='^v[0-9]+\.[0-9]+\.[0-9]+$'
FILE_RE='^([1-9][0-9]*) (v[0-9]+\.[0-9]+\.[0-9]+)$'

die() { echo "stage-from: $1" >&2; exit 1; }

file="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/stage-from.txt"
if [[ "${1:-}" == "--file" ]]; then
  [[ $# -ge 2 ]] || die "--file needs a path"
  file="$2"
  shift 2
fi
[[ $# -le 2 ]] || die "usage: stage-from.sh [--file <path>] [<stage> [<from>]]"
stage="${1:-}"
from="${2:-}"

if [[ -n "${stage}" && ! "${stage}" =~ ${STAGE_RE} ]]; then
  die "stage '${stage}' is not a stage number such as 3"
fi
if [[ -n "${from}" && ! "${from}" =~ ${TAG_RE} ]]; then
  die "from '${from}' is not a tag name such as v0.45.0"
fi

if [[ -z "${stage}" || -z "${from}" ]]; then
  [[ -f "${file}" ]] || die "no file ${file}: name the stage and from, or add it"
  content="$(cat "${file}")"
  [[ -n "${content}" ]] || die "${file} is empty: it holds one line, such as '3 v0.47.2'"
  [[ "${content}" =~ ${FILE_RE} ]] || die "${file} does not hold one line '<n> v<x>.<y>.<z>', such as '3 v0.47.2'"
  [[ -n "${stage}" ]] || stage="${BASH_REMATCH[1]}"
  [[ -n "${from}" ]] || from="${BASH_REMATCH[2]}"
fi
echo "${stage} ${from}"
