#!/usr/bin/env bash
# lib_path_test.sh — swarm.sh's python never imports a file named like a bin/lib module it had (panes, stall,
# report, recurring, events_outcome) from the directory it runs from (a project root). close's archive (`_archive`),
# which the binary makes now, and outcomes, whose join and recurring block
# are the binary's now, run from a project root holding shadow modules, each of which records its import in shadowed.
# _archive with SWARMDEV_BIN naming a missing file fails naming it, as every ported command does, and copies nothing. The other
# python3 -c sites run only under herdr, so each is checked by its text: a site that imports from
# bin/lib runs under -I (no cwd on sys.path), sets SWARM_LIB, and puts it first on sys.path before its
# first import.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
R="${dir}/repo"; C="${dir}/projects"
mkdir -p "${R}/.swarm" "${C}/p"
git -C "${R}" init -q
echo '{"message":{"id":"m1","model":"claude-opus-5-5","usage":{"input_tokens":1}}}' > "${C}/p/s1.jsonl"
printf '2026-09-29\tcode\tstory-a\tclaude\topus\thigh\ts1\n' > "${R}/.swarm/agents.tsv"
for m in panes stall report recurring; do
  printf 'open("%s/shadowed", "a").write("%s\\n")\n' "${R}" "${m}" > "${R}/${m}.py"
done

fails=0
check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
run() { (cd "${R}" && env -u HERDR_ENV CLAUDE_PROJECTS_DIR="${C}" bash "${SWARM}" "$@"); }

# No binary: _archive runs in it, so the command dies with binary_find's line and copies nothing. A close or a
# handover goes on past a failing _archive all the same (archive_session; conductor_close_test.sh).
# load_only_bin's stand-in answers load_settings, which every call runs first, then is gone for the rest of the call.
load_only_bin "${dir}/no-such-binary"
code=0; out="$(SWARMDEV_BIN="${dir}/no-such-binary" run _archive story-a 2>&1)" || code=$?
check "_archive with no binary fails, naming it" "1|swarm: binary: SWARMDEV_BIN names '${dir}/no-such-binary', which is not a file" "${code}|${out}"
check "_archive with no binary copies nothing" 0 "$(find "${R}/.swarm" -name '*.jsonl.gz' | wc -l | tr -d ' ')"
run _archive story-a
check "_archive copies the session through the binary" 1 "$(find "${R}/.swarm/sessions" -name '*-s1.jsonl.gz' 2>/dev/null | wc -l | tr -d ' ')"
check "no module in the project root was imported" "" "$(cat "${R}/shadowed" 2>/dev/null || true)"
# A finding fixed on 3 PRs today, so outcomes prints recurring's block; gh fails, as outcomes' PR join allows.
mkdir -p "${dir}/bin"; printf '#!/bin/sh\nexit 1\n' > "${dir}/bin/gh"; chmod +x "${dir}/bin/gh"
for n in 1 2 3; do printf '%s\tvacuous-test\to/r#%s\tx\n' "$(date +%F)" "${n}"; done > "${R}/.swarm/findings.tsv"
check "outcomes prints the recurring block from a project root holding shadow modules" $'vacuous-test\t3\t\t\t\t' \
  "$(PATH="${dir}/bin:${PATH}" run outcomes | grep '^vacuous-test' || true)"
check "outcomes imported no module from the project root" "" "$(cat "${R}/shadowed" 2>/dev/null || true)"

# sites — one line per python3 -c '...' site in swarm.sh or bin/lib/*.sh that imports from bin/lib
# without the guard, naming its file, line and what it lacks; and any bin/lib import outside such a site.
sites() {
  python3 -I - "${SWARM}" "$(dirname "${SWARM}")"/lib/*.sh <<'PY'
import os, re, sys
LIB = re.compile(r"(?m)(^|; )from (panes|stall|report|recurring|events_outcome) import")
GUARD = 'sys.path.insert(0, os.environ["SWARM_LIB"]); '
for path in sys.argv[1:]:
    text = open(path).read()
    name = os.path.basename(path)
    seen = 0
    for m in re.finditer(r"(?m)^(.*?)python3((?: -[A-Za-z])*) -c '([^']*)'", text):
        body = m.group(3)
        first = LIB.search(body)
        if not first:
            continue
        seen += len(LIB.findall(body))
        line = text.count("\n", 0, m.start()) + 1
        if "-I" not in m.group(2).split():
            print(f"{name}:{line}: python3 -c without -I")
        if 'SWARM_LIB="${SWARM_HOME}/bin/lib"' not in m.group(1):
            print(f"{name}:{line}: no SWARM_LIB on the command")
        if not body[:first.start() + len(first.group(1))].endswith(GUARD):
            print(f"{name}:{line}: its first bin/lib import does not insert SWARM_LIB just before it")
    if seen != len(LIB.findall(text)):
        print(f"{name}: a bin/lib import outside a python3 -c site")
PY
}
check "each python3 -c site that imports bin/lib runs under -I with bin/lib first" "" "$(sites)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
