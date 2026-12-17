# shellcheck shell=bash
# diff_fixtures_release_confirm.sh — tests/diff_run.sh's fixtures for what merge --release does once
# the release PR has merged, and for its read of a merge queue before it enqueues: release_confirmed
# through release_upgrade's warnings, release_upgrade's early stops, release_parent and
# release_queue_empty. fx_reader_release_confirm_body runs release_confirmed's reader, the binary's
# _reader release-confirmed, alone. Each other fixture is the same swarm.sh merge --release <url> on both trees, in the plugin's own
# repo unless it says otherwise, on a green head, on diff_fixtures_release_gates.sh's project
# (diff_gate_release_project, diff_gate_release), which this file edits none of. SWARM_RELEASE_WAIT and
# SWARM_MERGE_POLL are 0 there, so release_confirmed polls once, and stdin is /dev/null, so
# release_upgrade stops at release_move's confirmation. The list failures (build.sh missing or failing)
# and release_move's terminal prompt cannot be reached from here, as the tree under test is the copy;
# release-confirm-go and release-upgrade-go carry them as Go tests. diff_run.sh sources this file, and
# every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# fx_reader_release_reads_body, the last, is no merge --release either: it runs the release-base,
# release-queue-empty and release-parent forms alone.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, H1 and the rest

# RC_FILES: the files scripts/build.sh --list names, which each release must hold.
RC_FILES="SHA256SUMS swarm-darwin-amd64 swarm-darwin-arm64 swarm-linux-amd64 swarm-linux-arm64"

# rc_release <draft> <name>:<state>... — v1.3.0's GitHub release as gh reads it: a draft or not, with
# these assets.
rc_release() {
  local d="$1" a l=""; shift
  for a in "$@"; do l+="${l:+,}{\"name\":\"${a%%:*}\",\"state\":\"${a#*:}\"}"; done
  echo "{\"assets\":[${l}],\"draft\":${d}}" > "${FX}/release"
}
# rc_uploaded [<name>] — each of RC_FILES but <name> as <name>:uploaded, one to a line.
rc_uploaded() { local a; for a in ${RC_FILES}; do [[ "${a}" == "${1:-}" ]] || echo "${a}:uploaded"; done; }
# rc_tag <sha>, rc_pre <sha> — v1.3.0's tag, and prerelease (RELEASE_BRANCH), on <sha>.
rc_tag() { printf '{"object":{"sha":"%s"}}' "$1" > "${FX}/tagref"; }
rc_pre() { printf '{"ref":"refs/heads/prerelease","object":{"sha":"%s","type":"commit"}}' "$1" > "${FX}/preref"; }

# rc_cmd <url> — the command: swarm.sh merge --release <url>, run only once `command -v claude` names
# the fixture's claude stub. Else it exits 1 before swarm.sh runs, so a stub left off PATH never runs
# a real claude plugin update.
rc_cmd() {
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'c="$(command -v claude)" || c=""
    [ "${c}" = "$1" ] || { echo "claude is ${c:-not on PATH}, not the stub $1, so swarm.sh did not run" >&2; exit 1; }
    shift; exec "$@"' _ "${ROOT}/bin/claude" bash "${TREE}/bin/swarm.sh" merge --release "$1")
}
# rc_project — the minor release PR (1.2.0 to 1.3.0) in the own repo, its head green, merged directly
# at ${M} on origin's main, which CI passes; v1.3.0's tag and prerelease on ${M}, its release published
# with every file uploaded; and the new version's swarm.sh where the plugin update leaves it. So, with
# nothing changed, it updates the plugin and moves no agent, as stdin is no terminal.
rc_project() {
  diff_gate_release_project; diff_gate_release minor
  mkdir -p "${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin"
  : > "${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh"
  rc_tag "${M}"; rc_pre "${M}"; echo '{"status":"behind"}' > "${FX}/compare.main"
  # shellcheck disable=SC2046 # one word a file
  rc_release false $(rc_uploaded)
  rc_cmd "${DIFF_GATE_URL}"
}

# --- release_confirmed, through release_upgrade's warnings

# The release lacks swarm-linux-amd64.
fx_release_confirm_lacks_file() {
  rc_project
  # shellcheck disable=SC2046 # one word a file
  rc_release false $(rc_uploaded swarm-linux-amd64)
}
# The release's swarm-linux-amd64 is open, not uploaded.
fx_release_confirm_not_uploaded() {
  rc_project
  # shellcheck disable=SC2046 # one word a file
  rc_release false $(rc_uploaded swarm-linux-amd64) swarm-linux-amd64:open
}
# The release is a draft, with every file uploaded.
fx_release_confirm_draft() {
  rc_project
  # shellcheck disable=SC2046 # one word a file
  rc_release true $(rc_uploaded)
}
# prerelease is behind the tag: still on the base the release check read.
fx_release_confirm_pre_behind() { rc_project; rc_pre "$(git -C "${P}" rev-parse HEAD)"; }
# prerelease is ahead of the tag, on a later commit.
fx_release_confirm_pre_ahead() { rc_project; rc_pre "${H2}"; }
# prerelease's ref cannot be read.
fx_release_confirm_pre_unread() { rc_project; mv "${FX}/preref" "${FX}/preref.fail"; }
# No tag v1.3.0 within the wait.
fx_release_confirm_no_tag() { rc_project; rm "${FX}/tagref"; }
# The tag is on a later commit of the base (compare: ahead of the merge commit, then on main), and
# prerelease with it: it passes on the direct path, and the plugin is updated.
fx_release_confirm_later_tag() { rc_project; rc_tag "${H2}"; rc_pre "${H2}"; }
# The tag is on a commit off the base (compare: diverged from the merge commit).
fx_release_confirm_off_base() {
  rc_project; rc_tag "${H2}"; rc_pre "${H2}"; echo '{"status":"diverged"}' > "${FX}/compare.${M}"
}
# The tag is after the merge commit (compare: ahead) but off the base (compare with main: diverged).
fx_release_confirm_ahead_off_base() {
  rc_project; rc_tag "${H2}"; rc_pre "${H2}"; echo '{"status":"diverged"}' > "${FX}/compare.main"
}

# rc_queue — rc_project on a base with a merge queue: the queue's entries (the one read of them,
# release_queue_empty's) come from the wrapper ${ROOT}/qgh, which prints ${FX}/entries on stdout and
# ${FX}/entries.err on stderr, then exits ${FX}/entries.rc (0 when there is none), and passes every
# other call to merge_fixture.sh's stub. The queue holds no PR; the release reads in it once, then
# merged at ${M}.
rc_queue() {
  rc_project
  echo '{"data":{"repository":{"mergeQueue":{"id":"MQ_1"}}}}' > "${FX}/mq"; rc_entries 0
  qread "${FX}/queue.1" OPEN true null "${G}" -; qread "${FX}/queue.2" MERGED false null - "${M}"
  { printf '#!/bin/sh\nFX=%q GH=%q\n' "${FX}" "${ROOT}/bin/gh"
    cat <<'GH'
case "$*" in
  *"entries(first"*) [ ! -e "${FX}/entries" ] || cat "${FX}/entries"
                     [ ! -e "${FX}/entries.err" ] || cat "${FX}/entries.err" >&2
                     rc=0; [ ! -e "${FX}/entries.rc" ] || read -r rc < "${FX}/entries.rc"; exit "${rc}" ;;
esac
exec "${GH}" "$@"
GH
  } > "${ROOT}/qgh"
  chmod +x "${ROOT}/qgh"; FX_GH="${ROOT}/qgh"
}
# rc_entries <total> <n>... — the queue's entries: <total> in all, these PRs listed.
rc_entries() {
  local t="$1" n l=""; shift
  for n in "$@"; do l+="${l:+,}{\"pullRequest\":{\"number\":${n}}}"; done
  echo "{\"data\":{\"repository\":{\"mergeQueue\":{\"entries\":{\"totalCount\":${t},\"nodes\":[${l}]}}}}}" > "${FX}/entries"
}

# The tag on a later commit of the base, as fx_release_confirm_later_tag has it, through a merge queue:
# it must be on the release's own merge commit (RELEASE_EXACT), so the `other` warning, at once, and no
# claude call.
fx_release_confirm_queue_later_tag() { rc_queue; rc_tag "${H2}"; rc_pre "${H2}"; }

# --- release_confirmed's reader alone: _reader release-confirmed.

# The body: _reader release-confirmed on the tree's binary, with the SWARMDEV_ frame set here and never
# through swarm.sh, whose own start runs awk, so tests/nopy_list.txt can bar python3, awk, sed, perl and
# curl for it. The tree's own scripts/build.sh --list names the files. For o/r, v1.3.0's tag and
# prerelease are on the merge commit and its release is published with each file uploaded: the form
# exits 0 and prints nothing. For o/q the tag is on a later commit and the read is through a merge queue
# (<exact> the merge commit): it exits 1 with `failed: other <sha>`, and reads no compare. The gh stub,
# of sh's printf alone, goes first on the command's own PATH, past diff_run.sh's shim: a tree with no
# cmd/swarm/reader_release_confirm.go runs true, so the calls would be the only difference. The command
# checks each answer itself and prints nothing, so the trees match; a wrong answer exits 1, which
# differs.
fx_reader_release_confirm_body() {
  local p m=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa l=2222222222222222222222222222222222222222 a rel=""
  diff_empty_project
  FX_GH=""; FX_CALLS=(); FX_ENV=()
  if [[ ! -f "${TREE}/cmd/swarm/reader_release_confirm.go" ]]; then FX_CMD=(true); return 0; fi
  for a in ${RC_FILES}; do rel+="${rel:+,}{\"name\":\"${a}\",\"state\":\"uploaded\"}"; done
  mkdir -p "${ROOT}/rc-bin"
  { printf '#!/bin/sh\nM=%q L=%q REL=%q\n' "{\"object\":{\"sha\":\"${m}\"}}" "{\"object\":{\"sha\":\"${l}\"}}" "{\"draft\":false,\"assets\":[${rel}]}"
    cat <<'GH'
case "$*" in
  "api repos/o/r/git/ref/tags/v1.3.0" | "api repos/o/r/git/ref/heads/prerelease") printf '%s\n' "${M}"; exit 0 ;;
  "api repos/o/q/git/ref/tags/v1.3.0") printf '%s\n' "${L}"; exit 0 ;;
  "api repos/o/r/releases/tags/v1.3.0") printf '%s\n' "${REL}"; exit 0 ;;
esac
exit 1
GH
  } > "${ROOT}/rc-bin/gh"
  chmod +x "${ROOT}/rc-bin/gh"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" m="$3" l="$4"; PATH="$2:${PATH}"
    rc() { "${x}" _reader release-confirmed "" - 0 "$1" "${m}" 1.3.0 main "$2" 0 0 -- 2> /dev/null; }
    out="$(rc o/r "")" && [[ -z "${out}" ]] || exit 1
    out="$(rc o/q "${m}")"; code=$?
    [[ ${code} -eq 1 && "${out}" == "failed: other ${l}" ]]' \
    _ "$(reader_plugin_bin)" "${ROOT}/rc-bin" "${m}" "${l}")
}

# --- release_upgrade's early stops

# A release of o/r, which is not the plugin's own repo.
fx_release_upgrade_not_own() { rc_project; echo '{"nameWithOwner":"o/r"}' > "${FX}/origin"; rc_cmd https://github.com/o/r/pull/7; }
# CI on the base is red at the merge commit.
fx_release_upgrade_ci_red() { rc_project; checks "${FX}/${M}.checks" "$(run test completed failure)"; }

# --- release_parent

# rc_later — two commits on main past the base the release check reads, left on origin but not on its
# main; prints the second.
rc_later() {
  local was
  was="$(git -C "${P}" rev-parse HEAD)"
  diff_gate_main "late one" bin/late1.sh > /dev/null; diff_gate_main "late two" bin/late2.sh
  git -C "${P}" push -q -f origin "${was}:refs/heads/main"
}
# The merge commit's first parent is not the base the check read: origin's main moves to two later
# commits as the PR merges, and the merge commit sits on them. The warning names both, the refusal
# follows, and merge exits as before.
fx_release_parent_other() {
  local late
  rc_project; late="$(rc_later)"; parent "${late}"
  echo "git -C '${ROOT}/origin.git' update-ref refs/heads/main ${late}" > "${FX}/on-merge"
}
# That case with the project's origin pointing nowhere by then, so the fetch fails: git still reads the
# two commits, which the project made, and the warning names them.
fx_release_parent_no_fetch() {
  local late
  rc_project; late="$(rc_later)"; parent "${late}"
  echo "git -C '${P}' remote set-url origin '${ROOT}/no-origin.git'" > "${FX}/on-merge"
}
# The first parent is a commit git cannot read: the warning names the range.
fx_release_parent_unread_log() { rc_project; parent "${H2}"; }
# gh cannot read the merge commit's parents.
fx_release_parent_unread_gh() { rc_project; rm "${FX}/commit.${M}"; }

# --- release_queue_empty

# The queue read fails, with a body on stdout and an error on stderr: the refusal names the last line.
fx_release_queue_read_fails() {
  rc_queue; echo '{"data":' > "${FX}/entries"; echo "gh: HTTP 502" > "${FX}/entries.err"; echo 1 > "${FX}/entries.rc" # vacuous-test: ok, a body cut short on purpose
}
# gh exits 0 with a warning on stderr beside the JSON: the merged text is not JSON.
fx_release_queue_warning() { rc_queue; echo "warning: gh is out of date" > "${FX}/entries.err"; }
# An answer with no queue entries: no queue on main.
fx_release_queue_no_entries() { rc_queue; echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/entries"; }
# The queue holds #12 beside the release.
fx_release_queue_other() { rc_queue; rc_entries 2 7 12; }
# The queue holds 101 PRs, the release among the first 100 listed: the refusal names the other 99
# and `1 more`.
fx_release_queue_101() {
  rc_queue
  # shellcheck disable=SC2046 # one word a PR
  rc_entries 101 $(seq 7 106)
}

# --- The body: merge --release's three reads as _reader forms on the tree's binary alone.

# The body: _reader release-base, release-parent and release-queue-empty on the tree's binary, with the
# SWARMDEV_ frame set here and never through swarm.sh, whose frame starts awk. The project is a clone of
# a local bare origin whose main has one commit, with a second commit of its own that origin lacks.
# release-base prints origin's main, and fails on a branch origin lacks. release-parent passes the
# checked base as the first parent, names the second commit when it is the parent, and gives the
# unreadable line when gh fails. release-queue-empty passes a queue holding only the release, and refuses
# one holding #12 beside it. The gh stub, of sh's printf alone, answers from QUEUE and PARENT, which the
# command sets; it goes first on the command's own PATH, past diff_run.sh's shim: a tree with no
# cmd/swarm/reader_release_reads.go runs true, so the calls would be the only difference. The command
# checks each answer and exit itself and prints nothing, so the trees match; a wrong one exits 1.
fx_reader_release_reads_body() {
  local p a b l
  FX_GH=""; FX_CALLS=(); FX_ENV=()
  diff_gate_git_env
  git init -q -b main "${ROOT}/seed"; git -C "${ROOT}/seed" commit -q --allow-empty -m one
  git clone -q --bare "${ROOT}/seed" "${ROOT}/origin.git"; git clone -q "${ROOT}/origin.git" "${ROOT}/proj"
  git -C "${ROOT}/proj" commit -q --allow-empty -m two
  if [[ ! -f "${TREE}/cmd/swarm/reader_release_reads.go" ]]; then FX_CMD=(true); return 0; fi
  a="$(git -C "${ROOT}/proj" rev-parse HEAD~1)"; b="$(git -C "${ROOT}/proj" log --format=%h -1)"; l="$(git -C "${ROOT}/proj" rev-parse HEAD)"
  mkdir -p "${ROOT}/rr-bin"
  cat > "${ROOT}/rr-bin/gh" <<'GH'
#!/bin/sh
case "$1 $2" in
  "api graphql") printf '%s\n' "${QUEUE}"; exit 0 ;;
  "api repos/o/r/commits/"*) [ -n "${PARENT}" ] || exit 1; printf '{"parents":[{"sha":"%s"}]}\n' "${PARENT}"; exit 0 ;;
esac
exit 1
GH
  chmod +x "${ROOT}/rr-bin/gh"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
  # shellcheck disable=SC2016 # the inner bash expands its arguments
  FX_CMD=(bash -c 'x="$1" a="$3" m=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa q="{\"data\":{\"repository\":{\"mergeQueue\":{\"entries\":"
    PATH="$2:${PATH}"; export PARENT QUEUE
    run() { rc=0; out="$("${x}" _reader "$1" "" - 30 "${@:2}" -- 2> /dev/null)" || rc=$?; }
    run release-base main; [[ ${rc} -eq 0 && "${out}" == "${a}" ]] || exit 1
    run release-base nope; [[ ${rc} -eq 1 && "${out}" == "failed: cannot fetch origin/nope or read its commit" ]] || exit 1
    PARENT="${a}"; run release-parent o/r "${m}" main "${a}"; [[ ${rc} -eq 0 && -z "${out}" ]] || exit 1
    PARENT="$7"; run release-parent o/r "${m}" main "${a}"; [[ ${rc} -eq 1 && "${out}" == "$4" ]] || exit 1
    PARENT=""; run release-parent o/r "${m}" main "${a}"; [[ ${rc} -eq 1 && "${out}" == "$5" ]] || exit 1
    QUEUE="${q}{\"totalCount\":1,\"nodes\":[{\"pullRequest\":{\"number\":7}}]}}}}}"
    run release-queue-empty o/r main 7 "swarm.sh merge --release u"; [[ ${rc} -eq 0 && -z "${out}" ]] || exit 1
    QUEUE="${q}{\"totalCount\":2,\"nodes\":[{\"pullRequest\":{\"number\":7}},{\"pullRequest\":{\"number\":12}}]}}}}}"
    run release-queue-empty o/r main 7 "swarm.sh merge --release u"; [[ ${rc} -eq 1 && "${out}" == "$6" ]]' \
    _ "$(reader_plugin_bin)" "${ROOT}/rr-bin" "${a}" \
    "failed: aaaaaaa's first parent is ${b}, not ${a:0:7}, the base the release check read, so it ships ${b} unchecked" \
    "failed: gh cannot read the first parent of aaaaaaa, so whether it ships commits the release check never read is unknown" \
    "failed: --release: the merge queue on main holds #12, so #7 was not enqueued: a PR queued with the release could land in its push and take its tag; run swarm.sh merge --release u again once they have landed" "${l}")
  FX_CWD="${p}"
}
