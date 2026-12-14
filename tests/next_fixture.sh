# shellcheck shell=bash
# next_fixture.sh — sourced by next_test.sh, next_release_test.sh and next_agents_test.sh, so that no one
# of them runs long: the helpers their cases use, and the release fixture's gh stubs. A file that
# sources it first sets SWARM, fails and STUB_BIN (its own mktemp root), and exports CLAUDE_CONFIG_DIR
# under it (sleep_scale_test reads each test file for that).
# shellcheck disable=SC2034,SC2153,SC2154 # the files that source it set SWARM and the rest, and use these variables
# The first word of each first line next printed, one per line: the helpers (expect and expect_release
# below; expect_conductor, nxt, nextc and nextb in the files that source this) and the one-off cases
# that read its step record it, and next_test.sh's arm check at its end reads it.
STEPS="${STUB_BIN}/steps"; : > "${STEPS}"
record_step() { local first; first="$(past_reported "$1")"; first="${first%%$'\n'*}"; if [[ -n "${first}" ]]; then echo "${first%% *}" >> "${STEPS}"; fi; }
# past_reported <out> — next's output past its leading `idle: conductor <name> has reported (<time>),
# exit: read <report> and relay it, then swarm.sh close <name>` front lines, one for each report the lead has not collected, and its `lead <slug>
# is ready and holds <epics>, exit: ...` front lines after them, so a case that reads the step reads
# the line after them. No step starts with idle: or lead, so this never drops a step.
past_reported() {
  local o="$1"
  while [[ "${o%%$'\n'*}" == "idle: conductor "*" has reported ("*"), exit: read "*" and relay it, then swarm.sh close "* ||
    "${o%%$'\n'*}" == "lead "*" is ready and holds "*", exit: do its steps, then swarm.sh finish "* ]]; do
    if [[ "${o}" == *$'\n'* ]]; then o="${o#*$'\n'}"; else o=""; fi
  done
  printf '%s' "${o}"
}

# item <path> <front-matter line>... — write a board file under docs/. An HLD ends with ## Epics, as
# the template's does.
item() {
  local path="docs/$1" title epics=""; shift
  title="$(basename "${path}" .md)"
  [[ "${path}" != docs/hld/* ]] || epics=$'\n## Epics'
  mkdir -p "$(dirname "${path}")"
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${title}"; [[ -z "${epics}" ]] || echo "${epics}"; } > "${path}"
}

# expect <name> <first line of `next`> <setup...> — build a board with the setup, check next. The
# whole output is left in out.
expect() {
  local name="$1" want="$2" dir got; shift 2
  dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
  [ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
  (
    cd "${dir}" && git init -q && mkdir -p docs/stories docs/epics docs/hld
    echo "# Stories" > docs/stories/README.md   # READMEs are never items
    for step in "$@"; do eval "${step}"; done
  )
  # The whole output, then its first line: `| head -1` can close the pipe while next is still
  # printing a gate's list, and the broken pipe fails the run under pipefail.
  # Its stderr is kept in ${err} too, for the checks that read it.
  out="$(cd "${dir}" && env -u HERDR_ENV bash "${SWARM}" next 2> "${dir}.err")"; got="$(past_reported "${out}")"; got="${got%%$'\n'*}"; record_step "${out}"
  err="$(cat "${dir}.err")"; rm -f "${dir}.err"; [[ -z "${err}" ]] || echo "${err}" >&2
  if [[ "${got}" == "${want}" ]]; then
    echo "ok   ${name}"
  else
    echo "FAIL ${name}: want '${want}', got '${got}'"; fails=$((fails + 1))
  fi
  rm -rf "${dir}" "${dir}-wt"
}

has_line() { # <name> <line> — a line of next's output in out is <line>
  if grep -qxF -- "$2" <<< "${out}"; then echo "ok   $1"; else echo "FAIL $1: no line '$2' in: ${out}"; fails=$((fails + 1)); fi
}
no_text() { # <name> <text> — no line of next's output in out holds <text>
  if grep -qF -- "$2" <<< "${out}"; then echo "FAIL $1: a line holds '$2' in: ${out}"; fails=$((fails + 1)); else echo "ok   $1"; fi
}

# release: a fixture repo whose origin/HEAD is main, plugin.json says 1.2.0 and the tag v1.2.0 is on
# origin/main; each setup runs after the tag, then main and every tag are pushed, as next reads the
# release tag from origin, and fetched. herdr=1 runs
# next with a stub herdr listing a working conductor. release_repo leaves the repo in rdir.
# REL_GH's gh stands in for GitHub: repo view names o/r (or the repo its nwo file names: OWN, a setup
# step, below), and pr list --state merged lists one merged PR
# per line of REL_PRS (<commit> <head>, numbered from 1). release_repo starts it with the tag's commit
# as release/v1.2.0's merge (non_fix_change reads the first change's story at that base), and
# merged_as adds to it. Any other call fails, as offline.
REL_GH="${STUB_BIN}/rel-gh"; REL_PRS="${REL_GH}/prs"; mkdir -p "${REL_GH}"
cat > "${REL_GH}/gh" <<'GH'
#!/bin/sh
case "$1 $2" in
  "repo view") printf '{"nameWithOwner":"%s"}\n' "$(cat "$(dirname "$0")/nwo" 2>/dev/null || echo o/r)"; exit 0 ;;
  "pr list") case "$*" in *"--state merged"*)
    exec awk 'BEGIN { printf "[" } { printf "%s{\"number\":%d,\"headRefName\":\"%s\",\"mergeCommit\":{\"oid\":\"%s\"}}", (NR > 1 ? "," : ""), NR, $2, $1 } END { print "]" }' "$(dirname "$0")/prs" ;;
  esac ;;
esac
exit 1
GH
chmod +x "${REL_GH}/gh"
release_repo() { # <setup>...
  rdir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
  : > "${REL_PRS}"; rm -f "${REL_GH}/nwo"
  (
    cd "${rdir}" && git init -q && git init -q --bare origin.git && git remote add origin "${rdir}/origin.git"
    printf 'origin.git\n' > .git/info/exclude
    mkdir -p docs/stories .claude-plugin bin && echo "# Stories" > docs/stories/README.md
    echo '{"name":"x","version":"1.2.0"}' > .claude-plugin/plugin.json
    git add -A && git -c user.name=t -c user.email=t@t commit -q -m init && git -c tag.gpgsign=false tag v1.2.0
    echo "$(git rev-parse HEAD) release/v1.2.0" >> "${REL_PRS}"
    for step in "$@"; do eval "${step}"; done
    git push -q --tags origin HEAD:main && git fetch -q origin && git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
    mkdir -p .swarm/briefs .swarm/state && touch .swarm/briefs/conduct-e1.md && echo "w:7 conduct-e1" > .swarm/state/tab
    printf '#!/bin/sh\necho %s\n' "'{\"result\":{\"agents\":[{\"name\":\"conduct-e1\",\"agent_status\":\"working\",\"pane_id\":\"w:7\"}]}}'" > bin/herdr
    chmod +x bin/herdr
  )
}
# release_next [<herdr: 0|1>] — next on release_repo's fixture in rdir, with REL_GH's gh: the whole
# output in out, its step recorded.
release_next() {
  if [[ ${1:-0} == 1 ]]; then out="$(cd "${rdir}" && HERDR_ENV=1 PATH="${rdir}/bin:${REL_GH}:${PATH}" bash "${SWARM}" next)"
  else out="$(cd "${rdir}" && env -u HERDR_ENV PATH="${REL_GH}:${PATH}" bash "${SWARM}" next)"; fi
  record_step "${out}"
}
# expect_release <name> <want> <herdr: 0|1> <setup>... — next's first line on release_repo's fixture;
# the whole output is left in out.
expect_release() {
  local name="$1" want="$2" herdr="$3" got; shift 3
  release_repo "$@"
  release_next "${herdr}"; got="${out%%$'\n'*}"
  if [[ "${got}" == "${want}" ]]; then echo "ok   ${name}"; else
    echo "FAIL ${name}: want '${want}', got '${got}'"; fails=$((fails + 1)); fi
  rm -rf "${rdir}"
}
# merged_as <slug> [<fix: line>] [<stories dir>] — a setup step: commit what the setup changed as the
# merge of story/<slug>'s PR. The story file (kind: code, and the fix: line when given) goes first in
# a commit of its own, which REL_PRS maps to board/plan-<slug>'s merge, so it is the base the story PR
# merged onto; then the rest, which REL_PRS maps to story/<slug>. <stories dir> is docs/stories by
# default; stories for a board at the root.
merged_as() {
  local d="${3:-docs/stories}" g=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
  mkdir -p "${d}"
  { echo ---; echo 'kind: code'; [[ -z "${2:-}" ]] || echo "$2"; echo ---; } > "${d}/$1.md"
  "${g[@]}" add "${d}/$1.md" && "${g[@]}" commit -q -m "Plan $1"
  echo "$(git rev-parse HEAD) board/plan-$1" >> "${REL_PRS}"
  "${g[@]}" add -A && "${g[@]}" commit -q -m "Merge story/$1"
  echo "$(git rev-parse HEAD) story/$1" >> "${REL_PRS}"
}
FIX="merged_as fx 'fix: true'"
# retro_file <version> <from> [<done: line>] — a setup step: write docs/retros/v<version>.md covering
# v<from>..v<version>, done (or with <done: line> in place of done:, '' for none). Committed by the
# step after it.
retro_file() {
  local d="${3-done: 2026-11-01}"
  mkdir -p docs/retros
  { echo ---; echo "covers: v$2..v$1"; [[ -z "${d}" ]] || echo "${d}"; echo ---; echo; echo "# Retro v$1"; } > "docs/retros/v$1.md"
}
COMMIT="git add -A && git -c user.name=t -c user.email=t@t commit -q -m change"
GH_FAIL="${STUB_BIN}/gh-fail"; mkdir -p "${GH_FAIL}"; printf '#!/bin/sh\nexit 1\n' > "${GH_FAIL}/gh"; chmod +x "${GH_FAIL}/gh"

# missing_arms <swarm.md> <step>... — print each step with no arm line, one per line.
missing_arms() {
  local md="$1" step line found; shift
  for step in "$@"; do
    found=0
    while IFS= read -r line; do
      if [[ "${line}" == "   - \`${step}"[\ \`]* ]]; then found=1; break; fi
    done < "${md}"
    if [[ ${found} == 0 ]]; then echo "${step}"; fi
  done
}
