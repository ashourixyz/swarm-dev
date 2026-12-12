#!/usr/bin/env bash
# record.sh — run the bash's lead_bases on each case folder here and write what it gave into the
# folder's want.* files, for bases_test.go to hold the Go to. Run it from the repo's root, on a tree
# whose bin/lib still has the bash's lead_base, from before lead_bases ran the binary (37d3dca1 has it):
# bash internal/prqueue/testdata/bases/record.sh
#
# A case folder holds what one heads pass starts from: gh (the answer table, one `<exit> <answer
# file, or -> <gh's arguments>` a line, the file named from this folder), memory (the run's memory,
# its four values split by 0x1e), bases (LEAD_BASES), reds (red_mains' rows), branches (base_branches)
# and now (the epoch second). Each but gh may be missing. The project's clone has origin o/proj, and
# the repos folder holds svc (origin o/svc), other (origin o/other) and noorigin (no origin).
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd -P)"
root="$(pwd -P)"
[[ -f "${root}/bin/lib/lifecycle.sh" ]] || { echo "record.sh: run it from the repo's root" >&2; exit 1; }
# Since the switch, lead_bases is a wrapper of the binary's _lead-bases, which would record the Go against itself.
grep -q '^lead_base() {' "${root}/bin/lib/lifecycle.sh" \
  || { echo "record.sh: bin/lib/lifecycle.sh has no lead_base, so its lead_bases runs the Go: record on a checkout of 37d3dca1" >&2; exit 1; }
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
go build -o "${work}/swarm" ./cmd/swarm

# fn <file> <name> — the function <name> from <file>, a one-line one or one that ends at a line `}`.
fn() {
  awk -v n="$2" 'index($0, n "() {") == 1 { p = 1; print; if ($0 ~ /\}$/) p = 0; next } p { print } p && /^\}/ { p = 0 }' "$1"
}
{
  grep -E '^(CI_CONCLUSIONS|FIX_MAIN_LINE_CHARS)=' bin/lib/merge.sh
  grep -E '^LEAD_REF_BAD=' bin/lib/lifecycle.sh
  for f in within red_names_only ci_data; do fn bin/lib/merge.sh "${f}"; done
  for f in lead_nwo lead_base_failed lead_base_read lead_base lead_bases; do fn bin/lib/lifecycle.sh "${f}"; done
} > "${work}/funcs.sh"

mkdir -p "${work}/bin" "${work}/proj/.git" "${work}/repos/svc/.git" "${work}/repos/other/.git" "${work}/repos/noorigin/.git"
cat > "${work}/bin/gh" <<'GH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${CALLS}"
while read -r code file args; do
  if [[ "${args}" == "$*" ]]; then
    [[ "${file}" == - ]] || cat "${ANSWERS}/${file}"
    exit "${code}"
  fi
done < "${CASE}/gh"
exit 1
GH
chmod +x "${work}/bin/gh"

cat > "${work}/run.sh" <<'RUN'
set -uo pipefail
source "${WORK}/funcs.sh"
PROJ="${WORK}/proj"; REPOS="${WORK}/repos"
repo_dir() { if [[ -z "$1" ]]; then echo "${PROJ}"; elif [[ -d "${REPOS}/$1/.git" ]]; then echo "${REPOS}/$1"; else return 1; fi; }
git() {
  case "$2" in
    "${PROJ}") echo git@github.com:o/proj.git ;;
    "${REPOS}/svc") echo git@github.com:o/svc.git ;;
    "${REPOS}/other") echo git@github.com:o/other.git ;;
    *) return 2 ;;
  esac
}
gate_bin() { echo "${WORK}/swarm"; }
date() { cat "${CASE}/now" 2>/dev/null || echo 1765500000; }
red_mains() { cat "${CASE}/reds" 2>/dev/null || true; }
clear_red_main() { printf '%s|%s|%s\n' "$1" "$2" "$3" >> "${OUT}/clears"; }
LEAD_PRS_WAIT=30; LEAD_PRS_WARN_AFTER=3; BASE_HEAD_WAIT=30; BASE_CI_WAIT=60; LEAD_BASE_RECHECK=7200
LEAD_BASES="${OUT}/bases"
CFG_base_branches="$(cat "${CASE}/branches" 2>/dev/null || true)"
mem="$(printf '\036\036\036')"
[[ ! -f "${CASE}/memory" ]] || { mem="$(cat "${CASE}/memory"; printf x)"; mem="${mem%x}"; }
LEAD_REPOS="${mem%%$'\036'*}"; mem="${mem#*$'\036'}"
LEAD_PRS_FAILS="${mem%%$'\036'*}"; mem="${mem#*$'\036'}"
LEAD_BASE_OF="${mem%%$'\036'*}"; LEAD_BASE_FAILS="${mem#*$'\036'}"
lead_bases 2> "${OUT}/stderr"
printf '%s\036%s\036%s\036%s' "${LEAD_REPOS}" "${LEAD_PRS_FAILS}" "${LEAD_BASE_OF}" "${LEAD_BASE_FAILS}" > "${OUT}/memory"
RUN

for c in "${here}"/*/; do
  c="${c%/}"
  [[ -f "${c}/gh" ]] || continue
  out="${work}/out/$(basename "${c}")"
  mkdir -p "${out}"
  : > "${out}/calls"; : > "${out}/clears"
  [[ ! -f "${c}/bases" ]] || cp "${c}/bases" "${out}/bases"
  env -i PATH="${work}/bin:${PATH}" HOME="${HOME}" WORK="${work}" CASE="${c}" OUT="${out}" ANSWERS="${here}" \
    CALLS="${out}/calls" bash "${work}/run.sh"
  for f in calls clears stderr memory bases; do
    if [[ -f "${out}/${f}" ]]; then cp "${out}/${f}" "${c}/want.${f}"; else rm -f "${c}/want.${f}"; fi
  done
  [[ ! -e "${out}/bases.new" ]] || echo "record.sh: $(basename "${c}") left bases.new" >&2
  echo "recorded $(basename "${c}")"
done
