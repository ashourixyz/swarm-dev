# shellcheck shell=bash
# codex_unavailable_fixture.sh — sourced by codex_unavailable_test.sh and codex_unavailable_timeout_test.sh,
# so that neither runs long: codex, herdr and claude stubs on PATH (BIN), a project with story s1, and
# the helpers their cases use. A file that sources it first sets SWARM and ROOT, its own mktemp root,
# and exports CLAUDE_CONFIG_DIR under it (sleep_scale_test reads each test file for that).
# shellcheck disable=SC2034 # the files that source it use these variables
BIN="${ROOT}/stub-bin"; mkdir -p "${BIN}" "${ROOT}/done"; echo '[]' > "${ROOT}/claude.json"; : > "${ROOT}/agents"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${BIN}/claude"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
has() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo "no, got: $2"; fi; }
lacks() { if grep -qF -- "$1" <<< "$2"; then echo "no, got: $2"; else echo yes; fi; }
logged() { if grep -q -- "$1" "${ROOT}/herdr.log" 2>/dev/null; then echo yes; else echo no; fi; }
names() { if grep -qF -- "$1" <<< "$2"; then echo yes; else echo no; fi; }   # has, without the text: a brief is long

# codex <line>... — a codex stub: each argument is a shell line it runs, its output on stderr as codex's is.
# It writes the second it started to codex-start first. A hang is `sleep 120`, which codexreview's Stop ends.
codex() {
  { printf '#!/bin/sh\ndate +%%s > "%s/codex-start"\nexec 1>&2\n' "${ROOT}"; printf '%s\n' "$@"; } > "${BIN}/codex"
  chmod +x "${BIN}/codex"
}
say() { printf 'echo "%s"' "$1"; }
# herdr: as in codex_rate_limit_test.sh. agent prompt writes the findings file the brief names and marks
# the agent done; agent list and wait report it idle once done.
cat > "${BIN}/herdr" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
drop() { awk -v p="$1" '$2 != p' "$H/agents" > "$H/agents.tmp" && mv "$H/agents.tmp" "$H/agents"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"
                  echo "t:$n $(echo "$*" | sed 's/.*--label \([^ ]*\).*/\1/')" >> "$H/tabs"
                  echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "tab list")     awk 'BEGIN { printf "{\"result\":{\"tabs\":[" }
                    { printf "%s{\"tab_id\":\"%s\",\"label\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/tabs" ;;
  "tab close")    drop "w:${3#t:}" ;;
  "pane close")   drop "$3" ;;
  "agent start")  rm -f "$H/done/$3"
                  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/') $(echo "$*" | sed -n 's/.*--session-id \([^ ]*\).*/\1/p')" >> "$H/agents"
                  "$H/sessions" ;;
  "agent prompt") f=$(echo "$4" | grep -o '/[^ ]*/\.swarm/reviews/fallback/[a-z0-9-]*\.md' | head -1)
                  printf '%s\n' '- [P1] STUB FINDING — x.sh:3' '  drops the error' > "$f"
                  touch "$H/done/$(awk -v p="$3" '$2 == p { print $1 }' "$H/agents")"; "$H/sessions"
                  echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent wait")   echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list")   awk -v d="$H/done" 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { s = system("test -e " d "/" $1) == 0 ? "idle" : "working"
                      printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, s, $2 }
                    END { print "]}}" }' "$H/agents" ;;
esac
EOF
cat > "${ROOT}/sessions" <<EOF
#!/bin/sh
awk -v d="${ROOT}/done" 'BEGIN { printf "[" }
  { s = system("test -e " d "/" \$1) == 0 ? "idle" : "busy"
    printf "%s{\"sessionId\":\"%s\",\"status\":\"%s\"}", (NR > 1 ? "," : ""), \$3, s }
  END { print "]" }' "${ROOT}/agents" > "${ROOT}/claude.json"
EOF
chmod +x "${BIN}/herdr" "${ROOT}/sessions"

p="${ROOT}/proj"
mkdir -p "${p}/.claude/swarm" "${p}/docs/stories"
git -c init.defaultBranch=main init -q "${p}"
printf '%s\n' --- "status: ready" "kind: code" "touches: [x.sh]" --- "" "# s1" "" "**Done when:**" "- it holds" > "${p}/docs/stories/s1.md"
# review <codex seconds> [config line] — codex-review main for SWARM_STORY=s1 in herdr, with that config and
# that many seconds of codex's time, a fallback's least time 1 s and a 1 s wait before a rate limit's
# retry: sets out, rc and ran (seconds from codex's start to codex-review's exit, which
# leaves out swarm.sh's own start on a busy machine). A run past 150 s is KILLed, failing the checks instead of
# hanging the test.
review() {
  local pid i
  printf '%s\n' "${@:2}" > "${p}/.claude/swarm/config"; : > "${ROOT}/herdr.log"; rm -f "${ROOT}/codex-start"
  (cd "${p}" && exec env -u SWARM_PROJECT -u SWARM_PR HERDR_ENV=1 SWARM_STORY=s1 SWARM_FALLBACK_MIN_SECONDS=1 HERDR_WORKSPACE_ID=w \
    SWARM_CODEX_GRACE=1 SWARM_CODEX_RETRY_SECONDS=1 SWARM_CODEX_SECONDS="$1" PATH="${BIN}:${PATH}" bash "${SWARM}" codex-review main > "${ROOT}/out" 2>&1) &
  pid=$!
  for ((i = 0; i < 750; i++)); do kill -0 "${pid}" 2>/dev/null || break; sleep 0.2; done
  kill -0 "${pid}" 2>/dev/null && kill -KILL "${pid}"
  rc=0; wait "${pid}" || rc=$?
  ran=$(($(date +%s) - $(cat "${ROOT}/codex-start" 2>/dev/null || echo 0)))
  out="$(cat "${ROOT}/out")"
}
# events <kind> — that kind's lines in events.tsv as "target|outcome" (events_outcome's, without the tail).
events() {
  [[ -f "${p}/.swarm/events.tsv" ]] || return 0
  python3 -c 'import sys; sys.path.insert(0, sys.argv[1])
from events_outcome import outcome
for r in (l.rstrip("\n").split("\t") for l in open(sys.argv[2])):
    if r[1] == sys.argv[3]:
        print(r[2] + "|" + outcome(r))' "${SWARM%/*}/lib" "${p}/.swarm/events.tsv" "$1"
}
count() { events "$1" | wc -l | tr -d ' '; }
# ended — how the last codex-review line says the run ended: its codex= field (codexreview's Review's), with its slug=.
ended() {
  python3 -c 'import sys; sys.path.insert(0, sys.argv[1])
from events_outcome import fields
r = [l.rstrip("\n").split("\t") for l in open(sys.argv[2]) if l.split("\t")[1:2] == ["codex-review"]][-1]
print(fields(r).get("codex", "-") + " " + fields(r).get("slug", "-"))' "${SWARM%/*}/lib" "${p}/.swarm/events.tsv"
}
within() { if [[ "$2" -le "$1" ]]; then echo yes; else echo "no, $2 s"; fi; } # <most seconds> <seconds taken>
# used — the seconds codex used before it was stopped: its time less the budget codex-review gave the
# fallback ("within <N> s"), so the fallback's own start is not counted.
used() { local n; n="$(sed -n 's/.*fallback sonnet reviews in its place, within \([0-9]*\) s$/\1/p' <<< "${out}")"; echo $((HIGH - ${n:-0})); }
HIGH=120   # codex's time in the unreachable cases: far past the 30 s they must stop in
