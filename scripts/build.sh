#!/usr/bin/env bash
# build.sh — build the release binaries of each cmd/<program> in PROGRAMS, one per platform in PLATFORMS,
# their checksum file, and one file of the licences of the modules they link. This script is the release
# contract: binary-fetch and release-ci read it, through --list, and keep no copy of it.
#
#   scripts/build.sh [--out <dir>]   build into <dir> (default dist/ under the repo root; a relative <dir>
#                                    is taken from the current directory)
#   scripts/build.sh --list          print the contract, one tab-separated line each, without running go:
#                                      asset<TAB><os>/<arch><TAB><program>-<os>-<arch>
#                                                      for each program, then each platform; a reader
#                                                      tells the program by the name up to its first -
#                                      checksums<TAB>SHA256SUMS<TAB>sha256
#                                      licences<TAB>THIRD-PARTY-LICENSES
#                                      signer<TAB>.github/workflows/release.yml
#
# A build makes <dir> if it is missing and first removes only the files it writes there (each
# <program>-<os>-<arch>, THIRD-PARTY-LICENSES and SHA256SUMS), leaving anything else in <dir>.
# THIRD-PARTY-LICENSES holds the whole text of each licence file of each module a binary links on any
# platform, under a line with the module, its version and the file's path in it. Each binary is built with
# CGO_ENABLED=0 go build -trimpath. SHA256SUMS is written last, in sha256sum's format, and only when the
# licences were all found and every build passed: a failed build exits non-zero and leaves no SHA256SUMS. It
# names the binaries alone, as bin/binary.sh and the release's attestation read it.
set -euo pipefail

PROGRAMS="swarm ghshim"   # swarm, and the gh shim's lean binary, which bin/gh-shim/gh runs beside it
PLATFORMS="darwin/arm64 darwin/amd64 linux/arm64 linux/amd64"
CHECKSUMS=SHA256SUMS
LICENCES=THIRD-PARTY-LICENSES
MODULE_PROGRAM=swarm   # the program that links modules (internal/layers/modules.txt), so none there is a failure
# What go list prints for a package of another module: the module's path, version and folder.
MODULE_LINE='{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Version}}{{"\t"}}{{.Dir}}{{end}}{{end}}'
SIGNER=.github/workflows/release.yml

usage() { echo "usage: scripts/build.sh [--out <dir>] | --list" >&2; exit 2; }

asset() { # <program> <os>/<arch> -> the binary's file name
  echo "$1-${2%/*}-${2#*/}"
}

list() {
  local c p
  for c in ${PROGRAMS}; do
    for p in ${PLATFORMS}; do printf 'asset\t%s\t%s\n' "${p}" "$(asset "${c}" "${p}")"; done
  done
  printf 'checksums\t%s\tsha256\n' "${CHECKSUMS}"
  printf 'licences\t%s\n' "${LICENCES}"
  printf 'signer\t%s\n' "${SIGNER}"
}

# The sha256 of a file: sha256sum where there is one (Linux), else shasum -a 256 (macOS).
sum() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi
}

# Each module a program links on a platform, once, as MODULE_LINE prints it. licences calls it where set -e
# does not hold, so each step here and there fails on its own.
modules() {
  local c p linked all=""
  for c in ${PROGRAMS}; do
    for p in ${PLATFORMS}; do
      linked="$(CGO_ENABLED=0 GOOS="${p%/*}" GOARCH="${p#*/}" go list -deps -f "${MODULE_LINE}" "./cmd/${c}")" ||
        { echo "build: licences failed: go list for ${c} ${p}" >&2; return 1; }
      if [ -n "${linked}" ]; then
        all="${all}${linked}"$'\n'
      elif [ "${c}" = "${MODULE_PROGRAM}" ]; then
        echo "build: licences failed: ${c} ${p} links no module" >&2
        return 1
      fi
    done
  done
  printf '%s' "${all}" | LC_ALL=C sort -u
}

# Writes <file>: each licence file of each of modules' modules, whole, under its heading.
licences() { # <file>
  local linked path version dir found name
  linked="$(modules)" || return 1
  while IFS=$'\t' read -r path version dir; do
    # go names no folder for a module in vendor/, and find would then read this repo.
    [ -n "${dir}" ] || { echo "build: licences failed: go list gives no folder for ${path} ${version}" >&2; return 1; }
    found="$(cd "${dir}" && find . -name testdata -prune -o -type f ! -name '*.go' \( -iname '*licen[sc]e*' \
      -o -iname '*copying*' -o -iname '*copyright*' -o -iname '*notice*' -o -iname '*patents*' \) -print |
      LC_ALL=C sort)" || { echo "build: licences failed: cannot list the files of ${path} ${version}" >&2; return 1; }
    [ -n "${found}" ] || { echo "build: licences failed: ${path} ${version} has no licence file" >&2; return 1; }
    while IFS= read -r name; do
      printf '===== %s %s %s =====\n\n' "${path}" "${version}" "${name#./}" || return 1
      cat "${dir}/${name}" ||
        { echo "build: licences failed: cannot copy ${name#./} of ${path} ${version}" >&2; return 1; }
      printf '\n\n' || return 1
    done <<< "${found}"
  done <<< "${linked}" > "$1"
}

build() { # <dir>
  local out="$1" c p name names=""
  mkdir -p "${out}"
  rm -f "${out}/${CHECKSUMS}" "${out}/${LICENCES}"
  for c in ${PROGRAMS}; do
    for p in ${PLATFORMS}; do rm -f "${out}/$(asset "${c}" "${p}")"; done
  done
  # Before the binaries, so a missing licence fails the build before the long part of it.
  echo "build: licences -> ${out}/${LICENCES}" >&2
  if ! licences "${out}/${LICENCES}"; then
    echo "build: no ${CHECKSUMS} written" >&2
    return 1
  fi
  for c in ${PROGRAMS}; do
    for p in ${PLATFORMS}; do
      name="$(asset "${c}" "${p}")"
      echo "build: ${c} ${p} -> ${out}/${name}" >&2
      if ! CGO_ENABLED=0 GOOS="${p%/*}" GOARCH="${p#*/}" go build -trimpath -o "${out}/${name}" "./cmd/${c}"; then
        echo "build: ${c} ${p} failed; no ${CHECKSUMS} written" >&2
        return 1
      fi
      names="${names} ${name}"
    done
  done
  # Summed from inside <dir>, so each line names the bare asset and shasum -c runs there. The sums are
  # gathered first and written in one step, so a failed sum leaves no SHA256SUMS and no other file is
  # touched. set -e does not hold in a command substitution left of ||, so each sum exits on its own failure.
  local sums
  sums="$(cd "${out}" || exit 1; for name in ${names}; do sum "${name}" || exit 1; done)" ||
    { echo "build: summing failed; no ${CHECKSUMS} written" >&2; return 1; }
  printf '%s\n' "${sums}" > "${out}/${CHECKSUMS}"
  echo "build: wrote ${out}/${CHECKSUMS}" >&2
}

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
out="${root}/dist"
case "${1:-}" in
  --list) [ "$#" -eq 1 ] || usage; list; exit 0 ;;
  # A relative <dir> is taken from where build.sh was run, before it moves to the repo root.
  --out) [ "$#" -eq 2 ] && [ -n "$2" ] || usage; case "$2" in /*) out="$2" ;; *) out="${PWD}/$2" ;; esac ;;
  "") [ "$#" -eq 0 ] || usage ;;
  *) usage ;;
esac
cd "${root}" || exit 1
build "${out}"
