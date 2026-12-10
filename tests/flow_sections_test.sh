#!/usr/bin/env bash
# flow_sections_test.sh — flow runs every bin/lib/flow_*.py: a section file dropped into a copy of
# bin/lib prints its line in flow's output, under its own `## <name>` line and after the others in
# name order, with no other file changed. A section that raises prints its error under its heading,
# the sections after it still run, and flow exits 1. So does one that calls sys.exit(3); one that
# calls sys.exit(0) only ends itself. Each section sees SWARM_GH_STATE name an empty file under
# TMPDIR, which flow removes when it ends. A Go section, the fixture section given its marker
# bin/sections/flow/fixture, runs through the binary (SWARMDEV_BIN, which make test sets) in name
# order and prints the context a .py section gets; its exit 3 is its error, and so is its exit 2. The
# fail fixture, given its marker too, fails through Input.Fail: flow prints its own message under its
# heading and no exit line, runs the next section, and exits 1. With SWARMDEV_BIN naming a
# missing file it prints the binary's line as its error and the .py sections still run; with no marker
# (the copy's shipped ones removed) a binary gone after load_settings changes nothing, and section_bin looks up no binary,
# so a section sees SWARM_SECTION_BIN empty. A name that is both a .py file and a marker fails the run.
# The checks before the Go ones keep the shipped markers.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
mkdir -p "${dir}/plugin" "${dir}/repo/.swarm"
cp -R "${REPO}/bin" "${REPO}/docs" "${dir}/plugin/"
git -C "${dir}/repo" init -q
printf 'print(f"zz_test saw since {since}, until {until}, epic {epic!r}, {len(rows)} rows")\n' > "${dir}/plugin/bin/lib/flow_zz_test.py"

out="$(cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT bash "${dir}/plugin/bin/swarm.sh" flow --since 2026-10-01 --epic e1)" && code=0 || code=$?
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
check "with the shipped markers and every section passing, flow exits 0" "${code}" 0
check "the dropped-in section prints its line, with the window, under its name, last" "$(tail -2 <<< "${out}")" \
  "$(printf '%s\n' "## zz_test" "zz_test saw since 2026-10-01, until 9999-12-30, epic 'e1', 0 rows")"
check "each section in name order" "$(grep '^## ' <<< "${out}" | tr '\n' ' ')" "## ci_health ## conductor_wakes ## cost ## epic_totals ## features ## gh_calls ## holds ## idle_slots ## incidents ## lead_queue ## merge_ins ## merges ## model_fit ## panes ## predictions ## review_loops ## reviewers ## run_times ## start_failures ## tell_refusals ## test_runs ## throughput ## time_in_state ## zz_test "
check "the copy differs from bin/lib by that file alone" "$(diff -rq -x __pycache__ "${REPO}/bin" "${dir}/plugin/bin" || true)" \
  "Only in ${dir}/plugin/bin/lib: flow_zz_test.py"

printf 'raise RuntimeError("boom")\n' > "${dir}/plugin/bin/lib/flow_aa_boom.py"
printf 'import sys\nsys.exit(3)\n' > "${dir}/plugin/bin/lib/flow_ab_exit.py"
printf 'import sys\nprint("done early")\nsys.exit(0)\nprint("never")\n' > "${dir}/plugin/bin/lib/flow_ac_done.py"
out="$(cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT bash "${dir}/plugin/bin/swarm.sh" flow 2>/dev/null)" && code=0 || code=$?
check "a section that raises prints its error under its heading" "$(sed -n 1,2p <<< "${out}")" "$(printf '%s\n' "## aa_boom" "error: aa_boom: boom")"
check "the sections after it still run" "$(grep '^## ' <<< "${out}" | tr '\n' ' ')" "## aa_boom ## ab_exit ## ac_done ## ci_health ## conductor_wakes ## cost ## epic_totals ## features ## gh_calls ## holds ## idle_slots ## incidents ## lead_queue ## merge_ins ## merges ## model_fit ## panes ## predictions ## review_loops ## reviewers ## run_times ## start_failures ## tell_refusals ## test_runs ## throughput ## time_in_state ## zz_test "
check "a section's sys.exit(3) is its error, under its heading" "$(sed -n '/^## ab_exit$/,/^## /p' <<< "${out}")" "$(printf '%s\n' "## ab_exit" "error: ab_exit: exit 3" "" "## ac_done")"
check "a section's sys.exit(0) ends it with no error" "$(sed -n '/^## ac_done$/,/^## /p' <<< "${out}")" "$(printf '%s\n' "## ac_done" "done early" "" "## ci_health")"
check "flow exits 1 when a section raised" "${code}" 1

# The gh state file: flow_sections makes it empty under TMPDIR for the run and removes it after, here
# after a run a section failed.
printf 'import os\np = os.environ.get("SWARM_GH_STATE", "")\nprint(os.path.dirname(p), os.path.isfile(p), os.path.getsize(p) if p else "unset")\n' > "${dir}/plugin/bin/lib/flow_ad_state.py"
mkdir -p "${dir}/tmp"
out="$(cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT TMPDIR="${dir}/tmp" SWARM_FLOW_SECTIONS="aa_boom ad_state" bash "${dir}/plugin/bin/swarm.sh" flow 2>/dev/null)" && code=0 || code=$?
check "a section sees SWARM_GH_STATE name an empty file under TMPDIR" "$(sed -n '/^## ad_state$/{n;p;}' <<< "${out}")" "${dir}/tmp True 0"
check "flow removes the gh state file when the run ends, failed or not" "$(ls -A "${dir}/tmp")" ""
check "flow still exits 1 after removing it" "${code}" 1
rm -f "${dir}/plugin/bin/lib/flow_ad_state.py"

# Go sections. zz_test now prints the context as the fixture does, so the two blocks must match. The
# shipped Go sections' markers leave the copy first, so its checks with no marker have none.
[[ -n "${SWARMDEV_BIN:-}" && -x "${SWARMDEV_BIN}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this under make test"; exit 1; }
rm -f "${dir}/plugin/bin/sections/flow/"*
rm -f "${dir}/plugin/bin/lib/flow_aa_boom.py" "${dir}/plugin/bin/lib/flow_ab_exit.py" "${dir}/plugin/bin/lib/flow_ac_done.py"
cat > "${dir}/plugin/bin/lib/flow_zz_test.py" <<'SECTION'
for k in "since until epic agents events findings features roles projects archive lead own".split():
    print(f"{k} = {globals()[k]}")
print(f"rows = {len(rows)}")
for r in rows:
    print("row = " + "\t".join(f"{k}={v}" for k, v in r.items()))
for s, d in deps.items():
    print(f"dep {s} = {' '.join(d)}")
for s, (e, t) in stories.items():
    print(f"story {s} = {e}\t{t}")
SECTION
flow() { (cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT "$@" bash "${dir}/plugin/bin/swarm.sh" flow --since 2026-10-01 --epic "${epic}" 2>/dev/null); }
# flow_all: flow's stdout and stderr together, so a binary lookup that fails where none was needed shows.
flow_all() { (cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT "$@" bash "${dir}/plugin/bin/swarm.sh" flow --since 2026-10-01 --epic "${epic}" 2>&1); }
block() { sed -n "/^## $1\$/,/^\$/p" <<< "$2" | sed '1d;/^$/d'; }   # <name> <output>: the section's lines
missing="${dir}/no-such-binary"
epic=e1
# ae_bin prints the SWARM_SECTION_BIN it sees, the binary section_bin found for flow's Go sections.
printf 'import os\nprint(repr(os.environ.get("SWARM_SECTION_BIN")))\n' > "${dir}/plugin/bin/lib/flow_ae_bin.py"
nomarker="$(flow_all)" && code=0 || code=$?
check "with no marker, flow exits 0" "${code}" 0
# load_only_bin's stand-in answers load_settings, which every call runs first, then is gone for the rest of the call.
load_only_bin "${missing}"
nobin="$(flow_all SWARMDEV_BIN="${missing}")" && code=0 || code=$?
check "with no marker, a missing binary changes nothing, on stdout or stderr" "${nobin}" "${nomarker}"
check "with no marker, a missing binary still exits 0" "${code}" 0
check "with no marker, section_bin looks up no binary: SWARM_SECTION_BIN is empty" "$(block ae_bin "${nobin}")" "''"
rm -f "${dir}/plugin/bin/lib/flow_ae_bin.py"

mkdir -p "${dir}/plugin/bin/sections/flow"
: > "${dir}/plugin/bin/sections/flow/fixture"
out="$(flow)" && code=0 || code=$?
# The sections left are the copy's .py ones and the fixture: each port of a section to Go takes its name
# out of this list with its .py file, so no port edits the line.
left="$(cd "${dir}/plugin/bin/lib" && for f in flow_*.py; do n="${f#flow_}"; [[ "${n}" == report.py ]] || echo "## ${n%.py}"; done)"
check "the Go section runs in name order" "$(grep '^## ' <<< "${out}" | tr '\n' ' ')" "$(printf '%s\n' "${left}" "## fixture" | LC_ALL=C sort | tr '\n' ' ')"
check "the Go section prints the context a .py section gets" "$(block fixture "${out}")" "$(block zz_test "${out}")"
check "the Go section's context names the window" "$(block fixture "${out}" | sed -n 1,3p)" "$(printf '%s\n' "since = 2026-10-01" "until = 9999-12-30" "epic = e1")"
check "flow exits 0 with a Go section" "${code}" 0

epic=exit-3
out="$(flow)" && code=0 || code=$?
check "a Go section's exit 3 is its error, under its heading" "$(block fixture "${out}" | tail -1)" "error: fixture: exit 3"
check "the sections after a failing Go section still run" "$(block zz_test "${out}" | sed -n 3p)" "epic = exit-3"
check "flow exits 1 when a Go section failed" "${code}" 1

epic=exit-2
out="$(flow SWARM_FLOW_SECTIONS=fixture)" && code=0 || code=$?
check "a Go section's exit 2 is its error, under its heading" "$(block fixture "${out}" | tail -1)" "error: fixture: exit 2"
check "flow exits 1 when a Go section exited 2" "${code}" 1

epic=e1
: > "${dir}/plugin/bin/sections/flow/fail_fixture"
out="$(flow SWARM_FLOW_SECTIONS="fail_fixture fixture")" && code=0 || code=$?
check "a Go section that fails through Fail prints its message under its heading, then the next section runs" \
  "$(sed -n 1,6p <<< "${out}")" "$(printf '%s\n' "## fail_fixture" "error: fail_fixture: boom" "" "## fixture" "since = 2026-10-01" "until = 9999-12-30")"
check "flow exits 1 when a Go section failed through Fail" "${code}" 1
rm -f "${dir}/plugin/bin/sections/flow/fail_fixture"

epic=e1
load_only_bin "${missing}"
out="$(flow SWARMDEV_BIN="${missing}")" && code=0 || code=$?
check "with no binary, the Go section prints the binary's line as its error" "$(block fixture "${out}")" \
  "error: fixture: binary: SWARMDEV_BIN names '${missing}', which is not a file"
check "with no binary, the .py sections still run" "$(block zz_test "${out}" | sed -n 3p)" "epic = e1"
check "flow exits 1 with no binary for its Go section" "${code}" 1

printf 'print("py ran")\n' > "${dir}/plugin/bin/lib/flow_fixture.py"
out="$(cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT bash "${dir}/plugin/bin/swarm.sh" flow 2>&1)" && code=0 || code=$?
check "a name both a .py file and a marker fails the run, running no section" "${out}" \
  "flow: fixture: both bin/lib/flow_<name>.py and a Go section's marker bin/sections/flow/<name>; a section is one or the other"
check "flow exits 1 on a name both ways" "${code}" 1

[[ ${fails} -eq 0 ]] || { echo "${out}"; echo "${fails} failed"; exit 1; }
echo "all passed"
