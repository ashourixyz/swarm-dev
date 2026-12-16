#!/usr/bin/env bash
# record.sh <build.sh> — rewrites expected.tsv from the bash the Go in workspaces.go replaces:
# herdr_workspaces, project_label and epic_workspace, read out of <build.sh>, a bin/lib/build.sh from a
# commit that still has them (`git show ce25cb38:bin/lib/build.sh > <file>`). path_hash is cksum's, as
# the binary's _path-hash gives it, and json is swarm.sh's. A herdr stub on PATH answers each case's
# row of cases.tsv, and logs each call.
#
# It prints one row per case to expected.tsv: <case>, then for herdr_workspaces, project_label,
# project_label given herdr_workspaces' lines, and epic_workspace <label>, each call's exit code and its
# stdout, then the herdr calls epic_workspace made, one per line. Each output is Go-quoted without its
# quotes (\\ \" \t \n), as strconv.Unquote reads it.
#
# The recorded rows came from this script under bash 3.2 (macOS). Run it again only to add a case.
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
src="${1:?usage: record.sh <build.sh>}"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/herdr" <<'EOF'
#!/usr/bin/env bash
# The stub herdr: workspace list, pane list and workspace create answer from the case's files.
echo "$*" >> "${CASE_DIR}/calls"
case "$1 $2" in
  "workspace list") f=ws ;;
  "pane list") f=panes ;;
  "workspace create") f=create ;;
  *) exit 1 ;;
esac
v="$(cat "${CASE_DIR}/${f}")"
[[ "${v}" != @fail ]] || exit 1
[[ "${v}" == - ]] || printf '%s\n' "${v}"
EOF
chmod +x "${tmp}/bin/herdr"

fns="$(sed -n '/^WORKSPACE_SEP=/p; /^herdr_workspaces() {/,/^}/p; /^project_label() {/,/^}/p; /^epic_workspace() {/,/^}/p' "${src}")"
eval "${fns}"
json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }
path_hash() { printf '%06x' $(( $(printf '%s' "${PROJECT_DIR}" | cksum | cut -d' ' -f1) % 16777216 )); }
export PATH="${tmp}/bin:${PATH}" CASE_DIR="${tmp}/case"

# quote — stdin's bytes Go-quoted without the quotes.
quote() { perl -0777 -pe 's/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g; s/\n/\\n/g'; }

# run <fn> [args] — "<exit code>\t<quoted stdout>" of one call.
run() {
  local rc=0
  "$@" > "${tmp}/out" 2>/dev/null || rc=$?
  printf '%s\t%s' "${rc}" "$(quote < "${tmp}/out")"
}

{
  echo "# expected.tsv: record.sh's rows, from the bash before the port. One row a case: <case>, then the exit"
  echo "# code and Go-quoted stdout of herdr_workspaces, project_label, project_label <herdr_workspaces' lines>"
  echo "# and epic_workspace <label>, then epic_workspace's herdr calls, Go-quoted, one a line."
  while IFS=$'\t' read -r name dir label ws panes create; do
    [[ "${name}" != \#* ]] || continue
    rm -rf "${CASE_DIR}"; mkdir -p "${CASE_DIR}"
    printf '%s' "${ws}" > "${CASE_DIR}/ws"; printf '%s' "${panes}" > "${CASE_DIR}/panes"; printf '%s' "${create}" > "${CASE_DIR}/create"
    PROJECT_DIR="${dir}"
    given="$(herdr_workspaces 2>/dev/null)" || true
    printf '%s\t%s\t%s\t%s\t' "${name}" "$(run herdr_workspaces)" "$(run project_label)" "$(run project_label "${given}")"
    : > "${CASE_DIR}/calls"
    printf '%s\t' "$(run epic_workspace "${label}")"
    quote < "${CASE_DIR}/calls"; echo
  done < "${here}/cases.tsv"
} > "${here}/expected.tsv"
