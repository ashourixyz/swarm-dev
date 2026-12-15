#!/usr/bin/env bash
# dropped_holds_test.sh — the dropped-lines holds that ended in a hand merge with no commit after the hold,
# each pinned as a case file in tests/dropped_holds_cases/ (README.md there gives the format) and run
# through bash `swarm.sh dropped-lines --story <slug>`, so --own, --merged, --pr and the skips come from
# bash as merge passes them. Each case is built as a project that is a clone of a bare origin
# ashourixyz/swarm-dev.git, whose main is the case's tip and whose refs/pull/<n>/head is its head, with a gh
# stub that answers from the case. A case fails, naming its file, when:
# - the verdict is not its `expect:` (hold: exit 1; pass: exit 0 with nothing printed);
# - a hold's first printed `<file>: <text>` is not its `first:` line;
# - its `held:` text is not a line some merge of the case removes, as git show --remerge-diff gives it
#   (a cut that left out the merge the real hold was on);
# - its `dropped:` lines name dropped lines, and the case with those lines put back in its head does not
#   pass: so a case held for some other reason goes red;
# - its `events:` line names events (the runner writes none).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
CASES="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/dropped_holds_cases"
REPO=ashourixyz/swarm-dev
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
ROOT="$(cd "${tmp}" && pwd -P)"
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
# No user or system git config: no signing, and git's default conflict style whatever the machine sets.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
export GIT_AUTHOR_DATE=2026-11-13T00:00:00Z GIT_COMMITTER_DATE=2026-11-13T00:00:00Z
fails=0

# gh: a stub that answers from the case being run (FX names its folder): the PR's commits (commits.json),
# the PRs that hold a commit (pulls-<sha>.json, an empty list for a commit the case names no merged PR for)
# and repo view's name for the project's origin. Anything else, pr view included, is a 404.
mkdir -p "${ROOT}/bin"
cat > "${ROOT}/bin/gh" <<'STUB'
#!/bin/sh
q="."; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
case "$*" in
  *"/pulls/"*"/commits"*) jq -r "${q}" "${FX}/commits.json" ;;
  *"/commits/"*"/pulls"*) s=""; for a in "$@"; do case "${a}" in */commits/*/pulls*) s="${a#*/commits/}"; s="${s%%/pulls*}" ;; esac; done
                          if [ -f "${FX}/pulls-${s}.json" ]; then jq -r "${q}" "${FX}/pulls-${s}.json"; else echo '[]' | jq -r "${q}"; fi ;;
  "repo view"*) echo '{"nameWithOwner":"ashourixyz/swarm-dev"}' ;;
  *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

# field <file> <key> — the value of the case's first `<key>: ` line, from its lines before the first commit
field() { awk -v k="$2: " '/^commit: /{ exit } index($0, k) == 1 { print substr($0, length(k) + 1); exit }' "$1"; }

# build <case> <dir> [<put file>] — the case's commits in a new repo <dir>, each blob in <dir>.blobs/<id> and
# each commit's SHA in <dir>.sha/<label>. With a put file of `<path><TAB><line>` lines, the head's copy of
# each path it names ends with those lines: the dropped lines put back.
build() {
  local c="$1" d="$2" put="${3:-}" hl kind label ps p sha blob prev="" args=""
  hl="$(field "${c}" head)"
  git init -q "${d}"; mkdir -p "${d}.blobs" "${d}.sha"
  awk -v out="${d}.blobs" '
    n > 0 { print > (out "/" id); n--; if (n == 0) close(out "/" id); next }
    /^blob: / { id = $2; n = $3 + 0; printf "" > (out "/" id); if (n == 0) close(out "/" id) }' "${c}"
  while read -r kind label ps; do
    case "${kind}" in
      commit:)
        [[ -z "${prev}" ]] || commit_one "${d}" "${prev}" "${args}"
        prev="${label}"; args=""
        for p in ${ps}; do args+=" -p $(cat "${d}.sha/${p}")"; done
        rm -f "${d}/.git/case-index" ;;
      file:)
        blob="${d}.blobs/${label}"
        if [[ -n "${put}" && "${prev}" == "${hl}" ]] && P="${ps}" awk -F'\t' '$1 == ENVIRON["P"] { f = 1 } END { exit !f }' "${put}"; then
          cp "${blob}" "${d}.put"; blob="${d}.put"
          P="${ps}" awk -F'\t' '$1 == ENVIRON["P"] { print substr($0, length($1) + 2) }' "${put}" >> "${blob}"
        fi
        sha="$(git -C "${d}" hash-object -w "${blob}")"
        GIT_INDEX_FILE="${d}/.git/case-index" git -C "${d}" update-index --add --cacheinfo "100644,${sha},${ps}" ;;
    esac
  done < <(awk 'n > 0 { n--; next } /^blob: / { n = $3 + 0; next } /^(commit|file): /' "${c}")
  [[ -z "${prev}" ]] || commit_one "${d}" "${prev}" "${args}"
}

# commit_one <dir> <label> <parent args> — commit the case index as <label>
commit_one() {
  local tree
  if [[ -f "$1/.git/case-index" ]]; then tree="$(GIT_INDEX_FILE="$1/.git/case-index" git -C "$1" write-tree)"
  else tree="$(git -C "$1" mktree < /dev/null)"; fi
  # shellcheck disable=SC2086 # the parent args are -p <sha> pairs
  git -C "$1" commit-tree "${tree}" $3 -m "$2" > "$1.sha/$2"
}

# removes <dir> <tip> <head> <text> — succeed when a merge on head's first-parent line since tip removes a
# line that, with its control characters taken off as the check prints it, starts with <text>
removes() {
  local m
  for m in $(git -C "$1" rev-list --first-parent --merges "$2..$3"); do
    git -C "$1" show --remerge-diff --format= "${m}" | awk '/^--- (a\/|\/dev\/null)/ { next } /^-/ { print substr($0, 2) }' \
      | tr -d '\000-\011\013-\037\177' | T="$4" awk 'index($0, ENVIRON["T"]) == 1 { f = 1 } END { exit !f }' && return 0
  done
  return 1
}

# project <case> <dir> [<put file>] — the case built under <dir> (build) as the project <dir>/swarm-dev, a
# clone of the bare origin <dir>/ashourixyz/swarm-dev.git, with the gh stub's answers in <dir> (FX); sets
# TIP and HEAD to the case's tip and head SHAs
project() {
  local c="$1" d="$2" n p sq
  n="$(field "${c}" pr)"; n="${n##*/}"
  mkdir -p "${d}/ashourixyz"; FX="${d}"; export FX
  build "${c}" "${d}/work" "${3:-}"
  TIP="$(cat "${d}/work.sha/$(field "${c}" tip)")"; HEAD="$(cat "${d}/work.sha/$(field "${c}" head)")"
  git init -q --bare "${d}/ashourixyz/swarm-dev.git"; git -C "${d}/ashourixyz/swarm-dev.git" symbolic-ref HEAD refs/heads/main
  git -C "${d}/work" push -q "${d}/ashourixyz/swarm-dev.git" "${TIP}:refs/heads/main" "${HEAD}:refs/pull/${n}/head"
  git -C "${d}/work" rev-list --reverse "${TIP}..${HEAD}" | jq -R '{sha: .}' | jq -s . > "${d}/commits.json"
  while read -r p sq; do
    p="$(cat "${d}/work.sha/${p}")"; sq="$(cat "${d}/work.sha/${sq}")"
    echo "${sq}" >> "${d}/pulls-${p}.list"
  done < <(sed -n '/^commit: /q; s/^merged: //p' "${c}")
  for p in "${d}"/pulls-*.list; do   # one merged PR per squash the case names for that second parent
    [[ -f "${p}" ]] || continue
    jq -R '{merged_at: "2026-11-13T00:00:00Z", merge_commit_sha: .}' "${p}" | jq -s . > "${p%.list}.json"
  done
  git clone -q "${d}/ashourixyz/swarm-dev.git" "${d}/swarm-dev"
  mkdir -p "${d}/swarm-dev/.claude/swarm" "${d}/swarm-dev/board/stories" "${d}/swarm-dev/.swarm"
  printf 'board_dir = board\n' > "${d}/swarm-dev/.claude/swarm/config"; : > "${d}/swarm-dev/.swarm/events.tsv"
}

# dl <case> <dir> — bash swarm.sh dropped-lines --story <slug> on the project <dir> made, its stdout and
# stderr then `exit <code>` on a line of its own
dl() {
  local n out rc=0
  n="$(field "$1" pr)"; n="${n##*/}"
  out="$(cd "$2/swarm-dev" && env -u HERDR_ENV SWARM_PROJECT="$2/swarm-dev" PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" dropped-lines --story "$(field "$1" story)" "${REPO}" "${n}" "${HEAD}" main 2>&1)" || rc=$?
  printf '%sexit %s' "${out:+${out}$'\n'}" "${rc}"
}

# run_case <case file> — build it, run bash dropped-lines --story on it, and check the verdict; with named
# dropped lines, run it again with them put back and want a pass
run_case() {
  local c="$1" name slug expect first held drops events d got rc out bad=""
  name="${c##*/}"; slug="$(field "${c}" story)"; expect="$(field "${c}" expect)"
  first="$(field "${c}" first)"; held="$(field "${c}" held)"; events="$(field "${c}" events)"
  drops="$(sed -n '/^commit: /q; s/^dropped: //p' "${c}")"
  d="${ROOT}/${slug}"; project "${c}" "${d}"
  out="$(dl "${c}" "${d}")"; rc="${out##*exit }"; out="${out%exit *}"; out="${out%$'\n'}"
  got="$(head -1 <<< "${out}" | sed -E 's/^[0-9a-f]{7} //')"
  case "${expect}" in
    hold) [[ ${rc} -eq 1 ]] || bad="want a hold (exit 1), got exit ${rc}: ${out:-nothing printed}"
          [[ -n "${bad}" || "${got}" == "${first}" ]] || bad="first line: want ${first}, got ${got}" ;;
    pass) [[ ${rc} -eq 0 && -z "${out}" ]] || bad="want a pass (exit 0, nothing printed), got exit ${rc}: ${out:-nothing printed}" ;;
    *) bad="expect: is ${expect:-missing}, not hold or pass" ;;
  esac
  # held: <when> <version> <count> <file>: <text>; the text is a line a merge of the case removes.
  held="${held#* * * }"
  [[ -n "${bad}" ]] || removes "${d}/work" "${TIP}" "${HEAD}" "${held#*: }" \
    || bad="no merge of the case removes the held line ${held}"
  [[ -n "${bad}" || "${events}" == none ]] || bad="events: is ${events:-missing}, not none: the runner writes no events"
  if [[ -z "${bad}" ]]; then
    case "${drops}" in
      "nothing: "?* | "unverified ("*")") [[ "${drops}" != *$'\n'* ]] || bad="a dropped: nothing or unverified line, and others" ;;
      "") bad="no dropped: line" ;;
      *) bad="$(put_back "${c}" "${d}.put" "${expect}" "${drops}")" ;;
    esac
  fi
  if [[ -z "${bad}" ]]; then echo "ok   ${name}: ${expect}"; else echo "FAIL ${name}: ${bad}"; fails=$((fails + 1)); fi
}

# put_back <case> <dir> <expect> <dropped lines> — nothing when the case, with each named `<file>: <text>`
# line put back in its head, passes; else why not
put_back() {
  local line out
  [[ "$3" == hold ]] || { echo "named dropped lines on an expect: $3 case"; return 0; }
  mkdir -p "$2"; : > "$2/lines"
  while IFS= read -r line; do
    [[ "${line}" == ?*": "* ]] || { echo "dropped: ${line} is not <file>: <text>"; return 0; }
    printf '%s\t%s\n' "${line%%: *}" "${line#*: }" >> "$2/lines"
  done <<< "$4"
  project "$1" "$2/case" "$2/lines"
  out="$(dl "$1" "$2/case")"
  [[ "${out}" == "exit 0" ]] || echo "with its dropped lines put back in its head, want a pass, got ${out//$'\n'/ | }"
}

count=0
for c in "${CASES}"/*.case; do
  [[ -f "${c}" ]] || continue
  run_case "${c}"; count=$((count + 1))
done
[[ ${count} -gt 0 ]] || { echo "FAIL no case file in ${CASES}"; fails=$((fails + 1)); }
echo "${count} cases, ${fails} failed"
[[ ${fails} -eq 0 ]]
