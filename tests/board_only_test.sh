#!/usr/bin/env bash
# board_only_test.sh — scripts/board-only.sh on a fixture git repo: board-only for board/ paths only
# (not a board README), fast-path for a version-only plugin.json bump on main's latest, green commit,
# and the full suite for anything else, a change to the gate's own files included. Only the PR's own
# changes count: when origin/main is a later main than the event's base, merged into the branch or under
# GitHub's merge commit, main's changes are not the PR's. Then the five
# workflows that run the gate (ci.yml, diff-run.yml, go.yml, macos.yml, speed.yml): the eight gated jobs
# are the only ones that run it or read checks and statuses, each one's checkout fetches the base, Go is
# set up once, before the gate, every step after the gate runs only when the gate says no (a conjunct,
# never under ||), the eight gate steps run the same commands, shellcheck covers the script (by name or
# by a glob, expanded from the repo root), and the test job passes only when every test-shard did. Last,
# the gate step run as ci.yml has it: the base's copy of the gate judges the PR, or the PR's when the base has none,
# and with this checkout's gate as the base's copy, a version-only release on a green main is fast-path. gh is
# a stub on PATH that logs each call to ${FX}/gh.log and answers main's latest commit from ${FX}/tip, the
# base's check runs from ${FX}/seq (one line a read, the last repeated; many-pending and many-green are
# 250 runs, which the stub's GraphQL read counts by state) and its check-run count from
# ${FX}/count; sleep is a stub that logs each wait. The version-only path reads main's CI with the swarm
# binary's `_ci-gate gate`: SWARMDEV_BIN, which make test builds, or a fake that exits 137, hangs, hangs
# deaf to TERM or exits 2 with no line. While that CI runs, the gate waits a bounded time and takes the
# fast path only on green with main's tip unmoved; each case checks its verdict, why, gh reads and
# sleeps. With no SWARMDEV_BIN and no go on PATH, or no timeout, it runs everything.
# Every other verdict starts neither: a SWARMDEV_BIN that logs each run stays unrun on them.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GATE="${REPO}/scripts/board-only.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
G="${tmp}/repo"; FX="${tmp}/fx"; SH="${GATE}"; fails=0
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

check() { # <name> <cond...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

mkdir -p "${tmp}/bin" "${tmp}/runner" "${FX}"
REAL_SLEEP="$(command -v sleep)"
cat > "${tmp}/bin/gh" <<STUB
#!/usr/bin/env bash
FX="${FX}"
STUB
cat >> "${tmp}/bin/gh" <<'STUB'
echo "$*" >> "${FX}/gh.log"
# nth <file> <call> — the line of <file> for this read, the nth in the log that names <call>, else its
# last line; a 502 line, or no line, fails the read.
nth() {
  local line
  line="$(sed -n "$(grep -cF -- "$2" "${FX}/gh.log")p" "$1" 2>/dev/null)"
  [[ -n "${line}" ]] || line="$(tail -n 1 "$1" 2>/dev/null)"
  [[ -n "${line}" && "${line}" != 502 ]] || { echo "gh: HTTP 502" >&2; exit 1; }
  echo "${line}"
}
run() { echo '{"total_count":'"${3:-1}"',"check_runs":[{"name":"test","status":"'"$1"'","conclusion":'"$2"'}]}'; }
# counts <n success> <n in progress> — the GraphQL rollup's counts by state for 250 check runs.
counts() {
  local states='[{"state":"SUCCESS","count":'"$1"'},{"state":"IN_PROGRESS","count":'"$2"'}]'
  echo '{"data":{"repository":{"object":{"statusCheckRollup":{"contexts":{"checkRunCount":250,"checkRunCountsByState":'"${states}"',"statusContextCount":0,"statusContextCountsByState":[]}}}}}}'
}
case "$*" in
  "api repos/o/r/commits/main --jq .sha") nth "${FX}/tip" "/commits/main " ;;
  "api repos/o/r/commits/"*"/check-runs?per_page=1 --jq .total_count") cat "${FX}/count" ;;
  "api repos/o/r/commits/"*"/status?per_page=1 --jq .total_count") echo 0 ;;
  "api repos/o/r/commits/"*"/check-runs?per_page=100")
    state="$(nth "${FX}/seq" "/check-runs?per_page=100")" || exit 1
    echo "${state}" > "${FX}/last"
    case "${state}" in
      pending) run in_progress null ;;
      green) run completed '"success"' ;;
      red) run completed '"failure"' ;;
      many-pending | many-green) run completed '"success"' 250 ;;
      *) echo "stub: no check runs state ${state}" >&2; exit 1 ;;
    esac ;;
  "api --paginate repos/o/r/commits/"*"/status?per_page=100") echo '{"total_count":0,"statuses":[]}' ;;
  "api graphql "*)
    case "$(cat "${FX}/last")" in
      many-pending) counts 248 2 ;;
      many-green) counts 250 0 ;;
      *) echo "stub: a GraphQL read after a check-runs read of one page" >&2; exit 1 ;;
    esac ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
# sleep logs each wait and returns at once, or after SLEEP_FOR seconds of real sleep when that is set.
cat > "${tmp}/bin/sleep" <<STUB
#!/usr/bin/env bash
FX="${FX}"; REAL_SLEEP="${REAL_SLEEP}"
STUB
cat >> "${tmp}/bin/sleep" <<'STUB'
echo "$*" >> "${FX}/sleeps"
[[ -z "${SLEEP_FOR:-}" ]] || exec "${REAL_SLEEP}" "${SLEEP_FOR}"
STUB
chmod +x "${tmp}/bin/gh" "${tmp}/bin/sleep"

# main: base0 has a story, a board README, a script and plugin.json; base adds the gate.
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this test through make test, which builds one"; exit 1; }
git init -q -b main "${G}"
mkdir -p "${G}/board/stories" "${G}/bin" "${G}/.claude-plugin" "${G}/scripts"
echo story > "${G}/board/stories/a.md"; echo readme > "${G}/board/stories/README.md"; echo 'echo x' > "${G}/bin/x.sh"
echo '{"name": "p", "version": "1.0.0", "description": "d"}' > "${G}/.claude-plugin/plugin.json"
git -C "${G}" add -A; git -C "${G}" commit -qm base0
BASE0="$(git -C "${G}" rev-parse HEAD)"
cp "${GATE}" "${G}/scripts/"
git -C "${G}" add -A; git -C "${G}" commit -qm base
BASE="$(git -C "${G}" rev-parse HEAD)"

# branch <name> <shell> [from] — a branch off [from] (the base) with <shell>'s changes committed (none
# is an empty commit).
branch() {
  git -C "${G}" checkout -q -B "$1" "${3:-${BASE}}"
  (cd "${G}" && eval "$2")
  git -C "${G}" add -A; git -C "${G}" commit -q --allow-empty -m "$1"
}
# gate [VAR=value]... — ${SH} (the gate) under bash -e on the checked-out branch, as a pull request on
# base ${BASE}; prints what it wrote to GITHUB_OUTPUT.
gate() {
  : > "${tmp}/out"; : > "${FX}/gh.log"; : > "${FX}/sleeps"; : > "${FX}/runs"
  (cd "${G}" && env PATH="${tmp}/bin:${PATH}" GITHUB_EVENT_NAME=pull_request BASE_SHA="${BASE}" GITHUB_REPOSITORY=o/r \
    GITHUB_OUTPUT="${tmp}/out" RUNNER_TEMP="${tmp}/runner" "$@" bash -e "${SH}" > "${tmp}/log" 2>&1) || echo "exit $?" >> "${tmp}/out"
  cat "${tmp}/out"
}
# shellcheck disable=SC2317,SC2329 # called through check
says() { [ "$(gate "${@:2}")" = "board_only=$1" ]; }
# shellcheck disable=SC2317,SC2329 # called through check
differ() { ! cmp -s "$1" "$2"; }
# shellcheck disable=SC2317,SC2329 # called through check
lines() { [ "$(wc -l < "$1" | tr -d ' ')" = "$2" ]; }

branch board 'echo more >> board/stories/a.md; echo new > board/stories/b.md'
check "a diff of board/ paths only is board-only" says true
check "a push event runs everything" says false GITHUB_EVENT_NAME=push
check "a failed git diff runs everything" says false BASE_SHA=dead000000000000000000000000000000000000
branch mixed 'echo more >> board/stories/a.md; echo more >> bin/x.sh'
check "a mixed diff runs everything" says false
branch out 'git mv board/stories/a.md bin/a.md'
check "a rename out of board/ runs everything" says false
branch in 'git mv bin/x.sh board/x.sh'
check "a rename into board/ runs everything" says false
branch empty ':'
check "an empty diff runs everything" says false
branch readme 'echo more >> board/stories/README.md'
check "a change to board/stories/README.md runs everything" says false
branch epics 'mkdir board/epics && echo readme > board/epics/README.md'
check "a change to board/epics/README.md runs everything" says false

# A gate whose case arm takes every path still runs everything for a PR that changes the gate's files.
# shellcheck disable=SC2016 # the sed pattern names the script's own ${p} and ${BOARD}
sed 's/\*) verdict false "${p} is outside ${BOARD}" ;;/*) ;;/' "${GATE}" > "${tmp}/loose.sh"
check "the loose gate's case arm takes every path" differ "${GATE}" "${tmp}/loose.sh"
branch loose 'echo more >> bin/x.sh'
SH="${tmp}/loose.sh" check "the loose gate takes bin/x.sh" says true
for f in scripts/board-only.sh .github/workflows/ci.yml tests/board_only_test.sh; do
  branch "own-${f//\//-}" "mkdir -p \"\$(dirname ${f})\" && echo '# more' >> ${f}"
  SH="${tmp}/loose.sh" check "the loose gate runs everything for a change to ${f}" says false
done

# Main moved on after the event's base: origin/main (as actions/checkout fetches it) is a later commit
# that changes bin/ or only board/. Only the PR's own changes count, so main's are not the PR's.
branch later-bin 'echo later >> bin/x.sh'
LATER_BIN="$(git -C "${G}" rev-parse HEAD)"
branch later-board 'echo later > board/stories/c.md'
# merged <name> <shell> <later> — a branch off the base with <shell>'s changes, then <later> merged in.
merged() {
  branch "$1" "$2"
  git -C "${G}" merge -q --no-edit --no-ff "$3"
}
git -C "${G}" update-ref "refs/remotes/origin/main" "${LATER_BIN}"
merged board-merged 'echo more >> board/stories/a.md' later-bin
check "a board-only PR with a later main merged in, which changes bin/, is board-only" says true
branch board-pr 'echo more >> board/stories/a.md'
git -C "${G}" checkout -q --detach later-bin; git -C "${G}" merge -q --no-edit --no-ff board-pr
check "a board-only PR checked out as GitHub's merge onto a later main is board-only" says true
for later in later-bin later-board; do
  git -C "${G}" update-ref "refs/remotes/origin/main" "$(git -C "${G}" rev-parse "${later}")"
  merged "bin-${later}" 'echo y > bin/y.sh' "${later}"
  check "a PR that changes bin/, with ${later} merged in, runs everything" says false
done
# A PR stacked on a branch main does not hold is judged against its own base, BASE_SHA.
branch stack-base 'echo stack >> bin/x.sh'
STACK="$(git -C "${G}" rev-parse HEAD)"
branch stacked 'echo more >> board/stories/a.md' "${STACK}"
check "a board-only PR on a base main does not hold is judged against that base" says true BASE_SHA="${STACK}"
git -C "${G}" update-ref -d "refs/remotes/origin/main"

# A release: main's tip is the base, its CI is green and it has one check run, unless a case says
# otherwise. ${FX}/tip and ${FX}/seq hold one answer a line, for main's tip and for the base's check
# runs, read by read; the last line answers every read after it, and a 502 line fails that read.
echo "${BASE}" > "${FX}/tip"; echo green > "${FX}/seq"; echo 1 > "${FX}/count"
bump='sed -i.bak "s/1.0.0/1.1.0/" .claude-plugin/plugin.json && rm .claude-plugin/plugin.json.bak && git rm -q board/stories/a.md'
branch release "${bump}"
# shellcheck disable=SC2317,SC2329 # called through check
reads() { [ "$1" -le 14 ] && lines "${FX}/gh.log" "$1"; }
# wait_case <name> <want> <reads> <sleeps> <why> [VAR=value]... — the gate on the checked-out release
# says board_only=<want> and names <why>, after <reads> gh calls, within the bound of 1 tip read,
# 2 count reads, 2 x GATE_TRIES (5) head reads and 1 tip re-read, and <sleeps> waits. A verdict ends
# the gate, so the exact count shows no read came after it.
wait_case() {
  local name="$1" want="$2" n="$3" s="$4" why="$5"; shift 5
  check "${name}: board_only=${want}" says "${want}" "$@"
  check "${name}: names why (${why})" grep -qF -- "${why}" "${tmp}/log"
  check "${name}: ${n} gh reads, within 14" reads "${n}"
  check "${name}: ${s} sleeps" lines "${FX}/sleeps" "${s}"
}
# fake <name> <body> — a SWARMDEV_BIN at ${tmp}/<name> that logs each run to ${FX}/runs, then runs <body>.
# It is run once here with no argument, which does nothing: macOS checks a new script on its first run, for
# seconds on a busy machine, and a read's GATE_READ_SECONDS is not to be spent on the check.
fake() {
  printf '#!/usr/bin/env bash\n[[ $# -gt 0 ]] || exit 0\necho "$*" >> "%s"\n%s\n' "${FX}/runs" "$2" > "${tmp}/$1"
  chmod +x "${tmp}/$1"; "${tmp}/$1"
}
wait_case "a version-only release on a green, current base" true 6 0 "green commit"
echo 1111111111111111111111111111111111111111 > "${FX}/tip"
wait_case "a base behind main" false 1 0 "is not main's latest commit"
rm "${FX}/tip"
wait_case "gh failing to read main's tip" false 1 0 "gh cannot read main's latest commit"
echo "${BASE}" > "${FX}/tip"; printf 'pending\ngreen\n' > "${FX}/seq"
wait_case "pending, then green, with main's tip still the base" true 8 1 "read 1 of 5, the next in 240 s"
printf '%s\n' "${BASE}" 1111111111111111111111111111111111111111 > "${FX}/tip"
wait_case "pending, then green, with main's tip moved during the wait" false 8 1 "main moved from"
printf '%s\n' "${BASE}" 502 > "${FX}/tip"
wait_case "(b) green after a wait, then the tip re-read fails" false 8 1 "cannot read main's latest commit again"
echo "${BASE}" > "${FX}/tip"; printf 'pending\nred\n' > "${FX}/seq"
wait_case "pending, then red" false 7 1 "CI on ${BASE:0:7} is red"
printf 'pending\n502\n' > "${FX}/seq"
wait_case "(a) pending, then a gh 502 on the check-runs read" false 6 1 "_ci-gate gate exited 3"
# Past 100 check runs, each read is a page of them and one GraphQL read of their counts, no more.
printf 'pending\nmany-pending\nmany-green\n' > "${FX}/seq"
wait_case "pending, then 250 check runs running, then green" true 10 2 "2 check runs (in_progress)"
check "pending, then 250 check runs running, then green: 2 GraphQL reads" \
  [ "$(grep -c '^api graphql ' "${FX}/gh.log")" = 2 ]
echo pending > "${FX}/seq"
wait_case "pending on every try" false 13 4 "after 5 reads 240 s apart, the cap"
wait_case "pending past the wait's time cap" false 5 1 "after the 4 s cap on the wait" \
  GATE_TRIES=2 GATE_POLL=1 GATE_READ_SECONDS=1 SLEEP_FOR=5
echo green > "${FX}/seq"
fake killed 'exit 137'
wait_case "(c) a SWARMDEV_BIN that exits 137" false 3 0 "_ci-gate gate exited 137" SWARMDEV_BIN="${tmp}/killed"
check "(c) a SWARMDEV_BIN that exits 137: run once" lines "${FX}/runs" 1
fake hangs "exec '${REAL_SLEEP}' 10"
wait_case "(d) a read that hangs past GATE_READ_SECONDS" false 3 0 "_ci-gate gate took over 1 s" \
  SWARMDEV_BIN="${tmp}/hangs" GATE_READ_SECONDS=1
fake deaf "trap '' TERM; exec '${REAL_SLEEP}' 10"
wait_case "(d) a read that ignores the timeout's TERM" false 3 0 "_ci-gate gate exited 137" \
  SWARMDEV_BIN="${tmp}/deaf" GATE_READ_SECONDS=1
fake crashes 'echo "panic: boom" >&2; exit 2'
wait_case "(f) an exit 2 with no verdict line" false 3 0 "exited 2 with no verdict line" SWARMDEV_BIN="${tmp}/crashes"
echo 81 > "${FX}/count"
wait_case "(e) a check-run count past GATE_MAX_ITEMS" false 2 0 "has 81 check-runs items, over GATE_MAX_ITEMS (80)"
echo null > "${FX}/count"
wait_case "a check-run count that is not a whole number" false 2 0 "'null', is not a whole number"
echo 1 > "${FX}/count"
wait_case "(g) a GATE_POLL that is not a whole number" false 0 0 "GATE_POLL is 'abc'" GATE_POLL=abc
wait_case "(g) a GATE_TRIES above its default" false 0 0 "GATE_TRIES is '6', not a whole number from 1 to 5" GATE_TRIES=6
branch describe "${bump}"' && sed -i.bak "s/\"d\"/\"e\"/" .claude-plugin/plugin.json && rm .claude-plugin/plugin.json.bak'
check "a plugin.json diff that also changes description runs everything" says false
branch semver "echo '{\"name\": \"p\", \"version\": \"1.2\", \"description\": \"d\"}' > .claude-plugin/plugin.json"
check "a version that is not MAJOR.MINOR.PATCH runs everything" says false
branch older "echo '{\"name\": \"p\", \"version\": \"0.9.0\", \"description\": \"d\"}' > .claude-plugin/plugin.json"
check "a version not greater than the base's runs everything" says false
branch invalid "echo '{' > .claude-plugin/plugin.json"
check "plugin.json that is not JSON on the PR runs everything" says false
branch missing 'git rm -q .claude-plugin/plugin.json'
check "plugin.json deleted on the PR runs everything" says false

# The workflows that run the gate: the gate step's id and the output key the gate really writes.
git -C "${G}" checkout -q board
key="$(gate)"; key="${key%%=*}"
check "the gate writes one output key" [ "${key}" = board_only ]
if python3 - "${REPO}" "${key}" "${tmp}/step.sh" <<'PY'
import glob, os, re, sys
repo, key, out = sys.argv[1:4]
fails = 0

# The jobs that run the gate, by workflow file. Every job in these files that runs it is listed here.
GATED = {
    "ci.yml": ("shellcheck", "test-shard", "plugin-validate"),
    "diff-run.yml": ("diff-run-shard", "diff-run-repeat"),
    "go.yml": ("go-checks",),
    "macos.yml": ("macos-tests",),
    "speed.yml": ("speed-shard",),
}
GATE_RUN = 'git show "${BASE_SHA}:scripts/board-only.sh"'

def parse(path):
    """A workflow's top-level sections and its jobs, each a head and a list of steps."""
    top, jobs, section, job = {}, {}, None, None
    for raw in open(path).read().split("\n"):
        if not raw.strip() or raw.lstrip().startswith("#"):
            continue
        if not raw.startswith(" "):
            section = raw.split(":")[0]
            top[section] = []
        elif section != "jobs":
            top[section].append(raw.strip())
        elif re.match(r"  \S", raw):
            job = jobs.setdefault(raw.strip().rstrip(":"), {"head": [], "steps": []})
        elif raw.startswith("      - "):
            job["steps"].append([raw[8:]])
        elif raw.startswith("        ") and job["steps"]:
            job["steps"][-1].append(raw[8:])
        else:
            job["head"].append(re.sub(r"\s+#.*$", "", raw.strip()))
    return top, jobs

def check(name, ok):
    global fails
    print(("ok   " if ok else "FAIL ") + name)
    fails += not ok

def field(step, k):
    """A step's key at its top level: the value, or a | block's lines."""
    for i, line in enumerate(step):
        if line.startswith(k + ":"):
            v = line[len(k) + 1:].strip()
            if v != "|":
                return v
            block = []
            for m in step[i + 1:]:
                if not m.startswith("  "):
                    break
                block.append(m[2:])
            return "\n".join(block)
    return None

def is_gate(step):
    return GATE_RUN in (field(step, "run") or "")

def sets_go(step):
    return (field(step, "uses") or "").startswith("actions/setup-go@")

def says_no(cond, want):
    """True when an if: runs only on the gate's no: <want> is one of its && conjuncts, and no || is in it."""
    m = re.fullmatch(r"\$\{\{\s*(.*?)\s*\}\}", cond or "")
    expr = m.group(1) if m else (cond or "")
    return "||" not in expr and want in [c.strip() for c in expr.split("&&")]

runs, wfs = [], {}
for wf, names in GATED.items():
    top, jobs = parse(os.path.join(repo, ".github", "workflows", wf))
    wfs[wf] = jobs
    check("%s: the workflow grants only contents: read" % wf, top.get("permissions") == ["contents: read"])
    check("%s: the jobs that run the gate are %s" % (wf, ", ".join(names)),
          sorted(n for n, j in jobs.items() if any(is_gate(s) for s in j["steps"])) == sorted(names))
    for name, job in jobs.items():
        if name not in names:
            check("%s %s: gets no checks or statuses" % (wf, name),
                  not {"checks: read", "statuses: read"} & set(job["head"]))
    for name in names:
        job, at = jobs.get(name, {"head": [], "steps": []}), "%s %s" % (wf, name)
        check("%s: grants contents, checks and statuses read" % at,
              {"contents: read", "checks: read", "statuses: read"} <= set(job["head"]))
        steps = job["steps"]
        gates = [i for i, s in enumerate(steps) if is_gate(s)]
        check("%s: one gate step runs the base's copy" % at, len(gates) == 1)
        if len(gates) != 1:
            continue
        g = gates[0]
        gid = field(steps[g], "id")
        runs.append(field(steps[g], "run"))
        check("%s: the gate step has an id" % at, bool(gid))
        check("%s: a checkout before the gate fetches the base" % at,
              any((field(s, "uses") or "").startswith("actions/checkout@")
                  and re.search(r"^\s*fetch-depth:\s*0\b", "\n".join(s), re.M) for s in steps[:g]))
        # Go before the gate, on every run the gate makes: the base's copy of the gate may build and run the binary.
        early = [s for s in steps[:g] if sets_go(s)]
        check("%s: one step before the gate sets Go up" % at, len(early) == 1)
        for s in early:
            body = "\n".join(s)
            check("%s: '%s' runs whenever the gate does, reads go.mod and pins setup-go by SHA with cache: false" % (at, field(s, "name")),
                  field(s, "if") == field(steps[g], "if") and re.match(r"actions/setup-go@[0-9a-f]{40}(\s|$)", field(s, "uses")) is not None
                  and re.search(r"^\s*go-version-file:\s*go\.mod\s*$", body, re.M) is not None
                  and re.search(r"^\s*cache:\s*false\s*$", body, re.M) is not None)
        late = ["'%s'" % field(s, "name") for s in steps[g + 1:] if sets_go(s)]
        check("%s: no step after the gate sets Go up%s" % (at, ": " + ", ".join(late) if late else ""), not late)
        want = "steps.%s.outputs.%s != 'true'" % (gid, key)
        rest = steps[g + 1:]
        check("%s: there are steps after the gate" % at, bool(rest))
        for s in rest:
            check("%s: '%s' runs only when %s, never under ||" % (at, field(s, "name"), want), says_no(field(s, "if"), want))
jobs = wfs["ci.yml"]
agg = jobs.get("test", {"head": [], "steps": []})
check("ci.yml test: needs every test-shard, runs whatever they did but on a cancelled PR run, and passes only on their success",
      {"needs: test-shard", "if: ${{ !cancelled() || github.event_name != 'pull_request' }}"} <= set(agg["head"])
      and any("${{ needs.test-shard.result }}" in "\n".join(s) and field(s, "run") == "'[ \"${RESULT}\" = success ]'"
              for s in agg["steps"]))
total = sum(len(n) for n in GATED.values())
check("the %d gate steps run the same commands" % total, len(runs) == total and len(set(runs)) == 1)
def shellchecked(run):
    """The repo paths a shellcheck step's command covers, its globs expanded from the repo root as bash would."""
    # The step lists its glob in all=(...) and checks a selection of it, so the glob is what the step covers.
    m = re.search(r"^all=\((.*)\)$", run or "", re.M)
    if not m or not re.search(r"^\s*shellcheck \"\$\{files\[@\]\}\"$", run, re.M):
        return set()
    words = ["shellcheck"] + m.group(1).split()
    return {os.path.relpath(f, repo) for w in words[1:] for f in glob.glob(os.path.join(repo, w))}
check("ci.yml shellcheck: the shellcheck step covers scripts/board-only.sh",
      any("scripts/board-only.sh" in shellchecked(field(s, "run")) for s in jobs.get("shellcheck", {}).get("steps", [])))
open(out, "w").write(runs[0] + "\n" if runs else "exit 1\n")
sys.exit(fails > 0)
PY
then :; else fails=$((fails + 1)); fi

# The gate step as ci.yml runs it, under bash -e as Actions does.
SH="${tmp}/step.sh"
branch broken "echo more >> board/stories/a.md; printf 'echo board_only=true >> \"\$GITHUB_OUTPUT\"\n' > scripts/board-only.sh"
check "the gate step judges a PR that breaks the gate with the base's copy" says false
branch first "echo more >> board/stories/a.md; mkdir -p scripts && cp '${GATE}' scripts/" "${BASE0}"
check "the gate step runs the PR's copy when the base has none" says false BASE_SHA="${BASE0}"
branch board2 'echo more >> board/stories/a.md'
check "the gate step says board-only for a board-only PR" says true
# The first release after this gate lands: the base holds it (as ${BASE} holds this checkout's copy), its
# CI is green, and the PR bumps the version alone.
echo "${BASE}" > "${FX}/tip"; echo green > "${FX}/seq"
branch release-step "${bump}"
check "the gate step, this checkout's gate as the base's copy, says fast-path for a version-only release on a green main" says true
SH="${GATE}"

# without <program> — PATH with each folder that holds <program> replaced by one with links to
# everything in it but <program>.
without() {
  local d s out="" i=0 dirs
  IFS=: read -r -a dirs <<< "${PATH}"
  for d in "${dirs[@]}"; do
    if [[ -n "${d}" && -e "${d}/$1" ]]; then
      i=$((i + 1)); s="${tmp}/no-$1-${i}"; mkdir -p "${s}"
      ln -s "${d}"/* "${s}/" 2>/dev/null || true
      rm -f "${s}/$1"
      d="${s}"
    fi
    out="${out:+${out}:}${d}"
  done
  echo "${out}"
}
# No SWARMDEV_BIN and no go on PATH: the version-only path cannot read main's CI, so it runs everything,
# and says why.
NOGO="$(without go)"
# shellcheck disable=SC2317,SC2329 # called through check
nobin() ( unset SWARMDEV_BIN; PATH="${NOGO}"; says "$@" )
check "the no-go PATH has no go" [ -z "$(PATH="${NOGO}" command -v go || true)" ]
git -C "${G}" checkout -q release
check "a version-only release with no SWARMDEV_BIN and no go runs everything" nobin false
check "a version-only release with no SWARMDEV_BIN and no go says why" grep -qF 'SWARMDEV_BIN is unset and go is not on PATH' "${tmp}/log"
# No timeout program on PATH: no read of main's CI could be bounded, so it runs everything, reading nothing.
NOTIMEOUT="$(without timeout)"
# shellcheck disable=SC2317,SC2329 # called through check
untimed() ( PATH="${NOTIMEOUT}"; says "$@" )
check "the no-timeout PATH has no timeout" [ -z "$(PATH="${NOTIMEOUT}" command -v timeout || true)" ]
check "a version-only release with no timeout on PATH runs everything" untimed false
check "a version-only release with no timeout on PATH says why" grep -qF 'no timeout program on PATH' "${tmp}/log"
check "a version-only release with no timeout on PATH reads no gh" lines "${FX}/gh.log" 0

# Every verdict before the version-only path's last check starts no binary: a SWARMDEV_BIN that logs each
# run stays unrun on a board-only PR and on a release whose base is behind main.
printf '#!/bin/sh\necho "$@" >> "%s"\nexit 1\n' "${tmp}/bin-runs" > "${tmp}/logbin"; chmod +x "${tmp}/logbin"
git -C "${G}" checkout -q board
check "a board-only PR with a logging SWARMDEV_BIN is board-only" says true SWARMDEV_BIN="${tmp}/logbin"
echo 1111111111111111111111111111111111111111 > "${FX}/tip"; git -C "${G}" checkout -q release
check "a release on a base behind main with a logging SWARMDEV_BIN runs everything" says false SWARMDEV_BIN="${tmp}/logbin"
check "neither ran the binary" [ ! -e "${tmp}/bin-runs" ]

exit $((fails > 0))
