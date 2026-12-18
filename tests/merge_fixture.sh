# shellcheck shell=bash
# merge_fixture.sh — sourced by merge_test.sh and the merge_*_test.sh files that share its cases, so
# each runs on a CI shard of its own: a project for swarm.sh merge, its stubs and the helpers the cases
# use. gh and herdr are stubs on PATH: gh logs every call to gh.log and answers from ${FX} (see
# serve); herdr lists the agents in ${ROOT}/agents ("<name> <pane>" lines). A file that sources it
# first sets ROOT, its own mktemp root, and exports CLAUDE_CONFIG_DIR under it (sleep_scale_test reads
# each test file for that), and ends with `finish`.
# shellcheck disable=SC2034,SC2120 # the cases that source it use these variables, and pass fresh its config lines
set -euo pipefail

# The cases' tags are plain, or annotated and unsigned: a machine's tag.gpgSign or tag.forceSignAnnotated
# would make `git tag` ask for a message, or run gpg.
export GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0=tag.gpgSign GIT_CONFIG_VALUE_0=false \
  GIT_CONFIG_KEY_1=tag.forceSignAnnotated GIT_CONFIG_VALUE_1=false
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
REPO="$(dirname "${SWARM}")/.."
P="${ROOT}/proj"; FX="${ROOT}/fx"; S="${P}/docs/stories/s.md"
H1=1111111111111111111111111111111111111111; H2=2222222222222222222222222222222222222222
M=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa; URL=https://github.com/o/r/pull/7
TIP=7777777777777777777777777777777777777777   # the base's head before the merge, whose CI red_base reads
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.swarm/state" "${ROOT}/bin"
# The user's settings allow swarm.sh merge, so a conductor may start under merge = agent (merge_rule_stop).
mkdir -p "${CLAUDE_CONFIG_DIR}"; echo '{"permissions":{"allow":["Bash(swarm.sh merge *)"]}}' > "${CLAUDE_CONFIG_DIR}/settings.json"
# Claude Code records one install, swarm-dev@swarm-dev: a release run from this checkout updates that one
# (internal/plugin's Installed).
mkdir -p "${CLAUDE_CONFIG_DIR}/plugins"
echo '{"version":2,"plugins":{"swarm-dev@swarm-dev":[{"scope":"user","installPath":"x","version":"1.2.0"}]}}' > "${CLAUDE_CONFIG_DIR}/plugins/installed_plugins.json"
git -C "${P}" init -q
# The board's repo has an origin, a local bare repo the gh stub names o/r (${FX}/origin).
git init -q --bare "${ROOT}/origin.git"; git -C "${P}" remote add origin "${ROOT}/origin.git"

# gh: pr view (a draft while ${FX}/draft says true), pr ready, pr merge (fails unless --match-head-commit is ${FX}/head, or with ${FX}/merge-refuse; marks the PR merged with
# merge commit ${FX}/oid, else ${M}, and then fails the next ${FX}/readback-fails pr views) and repo view (the merge
# methods, or with nameWithOwner ${FX}/origin) from ${FX}; each api path from serve's fixture.
# STUB_FX, when set, is a run's own fixtures (two merges at once).
# shellcheck disable=SC2016 # ${STUB_FX} is the stub's, expanded when it runs
printf '#!/usr/bin/env bash\nFX="${STUB_FX:-%s}"; LOG="%s"; M="%s"\n' "${FX}" "${ROOT}/gh.log" "${M}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${LOG}"
# get <var> <file> [default] — <var> is <file>'s first line, else <default>: a builtin read, so no
# fork, as merge_test makes thousands of gh calls.
get() { local v="${3-}"; if [ -e "$2" ]; then v=""; IFS= read -r v < "$2" || true; fi; printf -v "$1" '%s' "${v}"; }
# put <file> — print <file>, as cat would but with no fork, ending its last line with a newline.
put() { local l; while IFS= read -r l || [ -n "${l}" ]; do printf '%s\n' "${l}"; done < "$1"; }
# serve <key> — the fixture <key>.<n> on the nth read of <key> when there is one, else <key>; with
# <key>.fail, print that (a partial answer) and fail; with <key>.<n>.fail, fail the nth read only, its
# text the error when it has one (else a 502); with <key>.404, a 404 with its message; with none of
# them, a 404 Not Found.
serve() {
  local n m; get n "${FX}/$1.n" 0; n=$((n + 1)); echo "${n}" > "${FX}/$1.n"
  if [ -e "${FX}/$1.fail" ]; then put "${FX}/$1.fail"; echo "gh: HTTP 502" >&2; exit 1; fi
  if [ -s "${FX}/$1.${n}.fail" ]; then put "${FX}/$1.${n}.fail" >&2; exit 1; fi
  if [ -e "${FX}/$1.${n}.fail" ]; then echo "gh: HTTP 502" >&2; exit 1; fi
  if [ -e "${FX}/$1.${n}" ]; then put "${FX}/$1.${n}"
  elif [ -e "${FX}/$1" ]; then put "${FX}/$1"
  elif [ -e "${FX}/$1.404" ]; then get m "${FX}/$1.404"; echo "gh: ${m} (HTTP 404)" >&2; exit 1
  else echo "gh: Not Found (HTTP 404)" >&2; exit 1; fi
}
case "$1 $2" in
  "pr view")
    [ ! -e "${FX}/pr-view.fail" ] || { echo "gh: could not resolve to a PullRequest" >&2; exit 1; }
    get left "${FX}/readback-left" 0
    if [ "${left}" -gt 0 ]; then echo $((left - 1)) > "${FX}/readback-left"; echo "gh: HTTP 502" >&2; exit 1; fi
    # The head update-branch moves, once its lag (pr views that still read the old head) is spent.
    if [ -e "${FX}/pending-head" ]; then get l "${FX}/pending-left" 0
      if [ "${l}" -gt 0 ]; then echo $((l - 1)) > "${FX}/pending-left"; else mv "${FX}/pending-head" "${FX}/head"; fi; fi
    get st "${FX}/state"; get st "${FX}/state.${3##*/}" "${st}"
    get h "${FX}/head"; get b "${FX}/base"; get mc "${FX}/mergecommit"; get nf "${FX}/nfiles"; get bd "${FX}/body" null; get cm "${FX}/commits" '[{}]'
    get mg "${FX}/mergeable" MERGEABLE; get hr "${FX}/headref" story/s   # the PR's branch: ${FX}/headref, else story/s
    get xr "${FX}/cross" false   # isCrossRepository: ${FX}/cross (true for a fork's PR), else false
    get dr "${FX}/draft" false   # isDraft: ${FX}/draft (true for a draft, until pr ready), else false
    get rd "${FX}/review-decision"   # reviewDecision: ${FX}/review-decision (REVIEW_REQUIRED), else empty
    # With -q (wait-pr's read), jq gives what gh would.
    q=""; prev=""; for a in "$@"; do [ "${prev}" != -q ] || q="${a}"; prev="${a}"; done
    out="$(printf '{"state":"%s","headRefOid":"%s","baseRefName":"%s","mergeCommit":%s,"changedFiles":%s,"body":%s,"commits":%s,"mergeable":"%s","headRefName":"%s","isCrossRepository":%s,"isDraft":%s,"reviewDecision":"%s"}\n' \
      "${st}" "${h}" "${b}" "${mc}" "${nf}" "${bd}" "${cm}" "${mg}" "${hr}" "${xr}" "${dr}" "${rd}")"
    if [ -n "${q}" ]; then printf '%s\n' "${out}" | jq -r "${q}"; else printf '%s\n' "${out}"; fi ;;
  # pr ready marks the draft ready, or fails while ${FX}/ready.fail exists.
  "pr ready") [ ! -e "${FX}/ready.fail" ] || { echo "gh: HTTP 403" >&2; exit 1; }; echo false > "${FX}/draft" ;;
  "pr merge")
    case " $* " in *" --disable-auto "*) exit 0 ;; esac
    want=""; prev=""; for a in "$@"; do [ "${prev}" != --match-head-commit ] || want="${a}"; prev="${a}"; done
    get h "${FX}/head"; [ "${want}" = "${h}" ] || { echo "GraphQL: Head branch was modified. Review and try the merge again." >&2; exit 1; }
    # With ${FX}/merge-refuse, GitHub refuses the merge with that text (a required review's --admin hint),
    # unless --admin bypasses the rule, as it does for an admin.
    case " $* " in *" --admin "*) ;; *) [ ! -e "${FX}/merge-refuse" ] || { put "${FX}/merge-refuse" >&2; exit 1; } ;; esac
    # --auto enqueues (with ${FX}/auto-fails, then fails with a 5xx): the queue fixture
    # (serve queue) says what happens next.
    # With ${FX}/auto-sleeps the enqueue lasts until term_merge has sent its TERM (${FX}/termed), 5 s at most.
    case " $* " in *" --auto "*) [ ! -e "${FX}/auto-sleeps" ] || for _ in $(seq 50); do [ ! -e "${FX}/termed" ] || break; sleep 0.1; done
      [ ! -e "${FX}/auto-fails" ] || { echo "gh: HTTP 502" >&2; exit 1; }; exit 0 ;; esac
    [ -e "${FX}/stays-open" ] || echo MERGED > "${FX}/state"
    get o "${FX}/oid" "${M}"; [ -e "${FX}/no-merge-commit" ] || printf '{"oid":"%s"}' "${o}" > "${FX}/mergecommit"
    [ ! -e "${FX}/readback-fails" ] || cp "${FX}/readback-fails" "${FX}/readback-left"
    # ${FX}/on-merge runs once the PR has merged: another command's work during merge's CI wait.
    [ ! -e "${FX}/on-merge" ] || sh "${FX}/on-merge"
    # A 5xx after GitHub merged it.
    [ ! -e "${FX}/merge-then-fail" ] || { echo "gh: HTTP 502" >&2; exit 1; } ;;
  # With ${FX}/origin.hang, the nameWithOwner read first sleeps a minute; with ${FX}/origin.hint it
  # prints that to stderr first, as gh prints a hint beside a good answer; with ${FX}/origin.fail it
  # prints that to stderr and fails.
  "repo view") case "$*" in
                 *nameWithOwner*) [ ! -e "${FX}/origin.hang" ] || sleep 60
                                  [ ! -e "${FX}/origin.hint" ] || put "${FX}/origin.hint" >&2
                                  [ ! -e "${FX}/origin.fail" ] || { cat "${FX}/origin.fail" >&2; exit 1; }
                                  cat "${FX}/origin" ;;
                 *) cat "${FX}/repo" ;;
               esac ;;
  # The merged PRs of --head story/<slug>: ${FX}/prlist.<slug>, else none; with ${FX}/prlist.<slug>.fail, a 5xx.
  # With no --head (non_fix_change's one read of every merged PR): ${FX}/prlist, else none; with
  # ${FX}/prlist.fail, a 5xx.
  "pr list") f="${FX}/prlist"; prev=""; for a in "$@"; do [ "${prev}" != --head ] || f="${FX}/prlist.${a##*/}"; prev="${a}"; done
             [ ! -e "${f}.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
             cat "${f}" 2>/dev/null || echo '[]' ;;
  # A run's status (run.<id>.status, read like any fixture), or its failed-job log: --log-failed's
  # "<job>\t<step>\t<timestamp> <line>" lines, which hang with ${FX}/run.hang.
  "run view") case "$*" in
                *"--json status"*) [ ! -e "${FX}/run.$3.statushang" ] || sleep 60; serve "run.$3.status" ;;
                *) [ ! -e "${FX}/run.hang" ] || sleep 60; serve "run.$3.log" ;;
              esac ;;
  # A rerun of a run's failed jobs runs ${FX}/rerun.<id> (it writes what CI reads next); with none,
  # GitHub refuses it. With ${FX}/rerun-502, the first one fails with a 5xx.
  # With ${FX}/rerun-502.keep, every one does.
  "run rerun") [ ! -e "${FX}/rerun-502" ] || { rm "${FX}/rerun-502"; echo "gh: HTTP 502" >&2; exit 1; }
               [ ! -e "${FX}/rerun-502.keep" ] || { echo "gh: HTTP 502" >&2; exit 1; }
               [ -e "${FX}/rerun.$3" ] || { echo "gh: run $3 cannot be rerun (HTTP 403)" >&2; exit 1; }; sh "${FX}/rerun.$3" ;;
  # Coloured, as with CLICOLOR_FORCE or GH_FORCE_TTY, unless asked for --color never.
  "pr diff") case "$*" in *"--color never"*) cat "${FX}/diff" ;; *) sed "s/^/$(printf '\033')[1m/" "${FX}/diff" ;; esac ;;
  api*)
    # A PR's review threads (_pr-ready --merge's read): the nodes in ${FX}/threads, else none, at
    # ${FX}/head; with ${FX}/threads.fail, a 5xx.
    case "$*" in *reviewThreads*)
      [ ! -e "${FX}/threads.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }
      get h "${FX}/head"; nodes=""; [ ! -e "${FX}/threads" ] || nodes="$(cat "${FX}/threads")"
      printf '{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[%s]}}}}}\n' "${h}" "${nodes}"
      exit 0 ;;
    esac
    # gh api rate_limit (wait-pr's read of a spent budget): ${FX}/rate_limit as the --jq filter gives it
    # ("<reset epoch> <reset time>"), else nothing (the budget is not spent).
    if [ "$2" = rate_limit ]; then [ ! -e "${FX}/rate_limit" ] || put "${FX}/rate_limit"; exit 0; fi
    # A PR's commits (pulls/<n>/commits, merge's dropped-lines reads), through its --jq filter: ${FX}/prcommits
    # as serve reads it (with prcommits.fail, a 5xx), else one plain commit at ${FX}/head, so no merge to scan;
    # with prcommits.hint, its text first on stderr, as gh prints a hint beside its answer.
    case "$*" in *"/pulls/"*"/commits?"*)
      q=.; prev=""; for a in "$@"; do [ "${prev}" != --jq ] || q="${a}"; prev="${a}"; done
      [ ! -e "${FX}/prcommits.hint" ] || put "${FX}/prcommits.hint" >&2   # a hint on stderr, whatever follows
      if [ -e "${FX}/prcommits" ] || [ -e "${FX}/prcommits.fail" ]; then out="$(serve prcommits)" || exit 1
      else get h "${FX}/head"; out="[{\"sha\":\"${h}\",\"parents\":[{\"sha\":\"0000000000000000000000000000000000000000\"}]}]"; fi
      printf '%s\n' "${out}" | jq -r "${q}"; exit ;;
    esac
    # reconcile's read of who closed a PR (_combined-into, repos/<o>/<r>/issues/<n> --hostname github.com):
    # no one named, so reconcile reopens a story whose PR closed unmerged, as before that read.
    case "$2" in repos/*/issues/*) echo '{"closed_by":null}'; exit 0 ;; esac
    for a in "$@"; do [ "${a}" = -i ] || path="${a}"; done   # the gh shim appends -i to a conditional read
    sha="${path#*/commits/}"; sha="${sha%%/*}"
    case "${path}" in
      # A head's checks in one GraphQL query (ci_gate poll: merge's head read, wait-pr's poll). With
      # ${FX}/gq it is built from the fixtures REST's reads serve (<sha>.checks, <sha>.status and, when
      # there is one, <sha>.runs, each read as serve reads it), its budget ${FX}/gq.rate (`<remaining>
      # <limit> <reset epoch>`, else 4000 of 5000 an hour ahead). Else it is serve poll, which no case
      # writes: a 404, so the caller reads by REST.
      *statusCheckRollup*)
        [ -e "${FX}/gq" ] || { serve poll; exit; }
        get ph "${FX}/head"; h="${ph}"; for a in "$@"; do case "${a}" in h=*) h="${a#h=}" ;; esac; done
        c="$(serve "${h}.checks")" || exit 1; s="$(serve "${h}.status")" || exit 1
        w='{"workflow_runs":[]}'; [ ! -e "${FX}/${h}.runs" ] || { w="$(serve "${h}.runs")" || exit 1; }
        get rl "${FX}/gq.rate" "4000 5000 $(($(date +%s) + 3600))"; read -r left limit reset <<< "${rl}"
        get st "${FX}/state"; get b "${FX}/base"; get nf "${FX}/nfiles"; get mg "${FX}/mergeable" MERGEABLE; get hr "${FX}/headref" story/s
        jq -nc --argjson r "$(printf '%s\n' "${c}" | jq -s '[.[].check_runs[]]')" --argjson s "$(printf '%s\n' "${s}" | jq -s '[.[].statuses[]]')" \
          --argjson w "$(printf '%s\n' "${w}" | jq -s '[.[].workflow_runs[]]')" --arg h "${h}" --arg ph "${ph}" --arg st "${st}" --arg b "${b}" \
          --argjson nf "${nf}" --arg mg "${mg}" --arg hr "${hr}" --argjson rl "[${left},${limit},${reset}]" '
          def up: if . == null then null else ascii_upcase end;
          # REST lists check runs newest first; a fixture run with no id gets one in that order.
          ([$r | to_entries[] | .value as $x | {__typename: "CheckRun", databaseId: ($x.id // (($r | length) - .key)), name: $x.name,
             status: ($x.status | up), conclusion: ($x.conclusion | up), permalink: $x.html_url}]
           + [$s[] | {__typename: "StatusContext", context, state: (.state | up), targetUrl: .target_url}]) as $nodes
          | {oid: $h, statusCheckRollup: {contexts: {totalCount: ($nodes | length), nodes: $nodes}},
             checkSuites: {totalCount: ($w | length), nodes: [$w[] | {status: (.status | up), conclusion: (.conclusion | up),
               workflowRun: {databaseId: .id, event, url: .html_url, file: {path}}}]}} as $c
          | {data: {rateLimit: {remaining: $rl[0], limit: $rl[1], resetAt: ($rl[2] | todate)}, repository: {
              pullRequest: {headRefOid: $ph, mergeable: $mg, baseRefName: $b, state: $st, changedFiles: $nf, headRefName: $hr,
                commits: {nodes: [{commit: $c}]}}, object: $c}}}' ;;
      # The merge queue's read of the PR (api graphql); a read that says merged marks the PR so.
      *"mergeQueue(branch"*) serve mq ;;   # whether the base has a merge queue
      # Turning auto-merge off and dequeuing: they succeed, unless ${FX}/mutation.fail.
      *"mutation("*) [ ! -e "${FX}/mutation.fail" ] || { echo "gh: HTTP 502" >&2; exit 1; }; echo '{"data":{}}' ;;
      # With ${FX}/queue-sleeps the first read lasts until term_merge has sent its TERM (${FX}/termed), 5 s at most.
      query=*) [ ! -e "${FX}/queue-sleeps" ] || { rm -f "${FX}/queue-sleeps"; for _ in $(seq 50); do [ ! -e "${FX}/termed" ] || break; sleep 0.1; done; }
               out="$(serve queue)" || exit 1; echo "${out}"
               case "${out}" in *'"state":"MERGED"'*) echo MERGED > "${FX}/state"; printf '{"oid":"%s"}' "${M}" > "${FX}/mergecommit" ;; esac ;;
      */check-runs*) serve "${sha}.checks"
                     # The head moves once its checks are read, before the merge; with move-head.<sha>, once
                     # <sha>'s are read while it is the head (a push during merge's wait on it).
                     get h "${FX}/head"; [ "${sha}" != "${h}" ] || [ ! -e "${FX}/move-head" ] || cp "${FX}/move-head" "${FX}/head"
                     get h "${FX}/head"; [ "${sha}" != "${h}" ] || [ ! -e "${FX}/move-head.${sha}" ] || cp "${FX}/move-head.${sha}" "${FX}/head"
                     # ${FX}/on-checks runs once then: another PR landing on the base while merge runs.
                     get h "${FX}/head"; [ "${sha}" != "${h}" ] || [ ! -e "${FX}/on-checks" ] || { sh "${FX}/on-checks"; rm -f "${FX}/on-checks"; }
                     # ${FX}/on-checks.<sha> runs once when <sha>'s checks are read: another run's work during merge's wait.
                     [ ! -e "${FX}/on-checks.${sha}" ] || { sh "${FX}/on-checks.${sha}"; rm -f "${FX}/on-checks.${sha}"; } ;;
      */commits/*/status*) serve "${sha}.status" ;;
      *event=merge_group*) serve mgruns ;;
      */actions/runs*) sha="${path#*head_sha=}"; serve "${sha%%&*}.runs" ;;
      # One workflow's own runs (queue-main's read of a push-only workflow's push runs): wfruns.<file>.
      */actions/workflows/*/runs\?*) w="${path#*/actions/workflows/}"; serve "wfruns.${w%%/*}" ;;
      # The base's activity (queue-main's read of the push that put a commit on it): activity.
      */activity\?*) serve activity ;;
      # --slurp (the epic guard's read) wraps the one page in a list of pages.
      */pulls/*/files*) case " $* " in *" --slurp "*) out="$(serve files)" || exit 1; echo "[${out}]" ;; *) serve files ;; esac ;;
      */rules/branches/*) serve rules ;;
      */git/ref/tags/*) serve tagref ;;     # the release's tag
      */releases/tags/*) serve release ;;   # its GitHub release
      */git/ref/heads/*) serve preref ;;   # the branch release.yml moves to the tag's commit (prerelease)
      */branches/main) serve basehead ;;   # the base's head (a merge queue's push)
      */branches/*) serve branch ;;
      # compare/<head>...<base branch>, merge's read of what the base gained: ${FX}/behind.<head> when
      # there is one, else ${FX}/behind (as serve
      # reads it, so behind.<n>.fail fails the nth read and behind.404 is a 404), else nothing (ahead_by
      # 0); with ${FX}/behind.hang it first sleeps a minute. compare/<base>...<head>: compare.<base>...<head>,
      # else compare.<base>, else compare, else for a branch
      # base the PR's files (the grant's read at the pinned head, failing as files does), else for a
      # commit base the head holds it (fix-main's compare of a red commit with a green one). A branch
      # base's compare lists the PR's files too, as GitHub's does: a fixture with no files key gets
      # ${FX}/files as it is, so protected_hold's read of the pinned head, at the same URL as merge_admin's
      # behind_by read, sees the files whatever a case wrote the fixture for. With ${FX}/compare.hang a
      # branch base's compare first sleeps a minute; compare.<base>.404 is a 404 with its message.
      */compare/*) c="${path##*/compare/}"; to="${c#*...}"; c="${c%%...*}"
                   [ "${#c}" = 40 ] || [ ! -e "${FX}/compare.hang" ] || sleep 60
                   if [ "${#c}" = 40 ] && [ "${#to}" != 40 ]; then
                     [ ! -e "${FX}/behind.hang" ] || sleep 60
                     if [ -e "${FX}/behind.${c}" ]; then serve "behind.${c}"
                     elif [ -e "${FX}/behind" ] || [ -e "${FX}/behind.fail" ] || [ -e "${FX}/behind.404" ]; then serve behind; else echo '{"ahead_by":0,"files":[]}'; fi
                   elif [ -e "${FX}/compare.${c}...${to}" ] || [ -e "${FX}/compare.${c}" ] || [ -e "${FX}/compare.${c}.404" ] || [ -e "${FX}/compare" ] || [ -e "${FX}/compare.fail" ]; then
                     if [ -e "${FX}/compare.${c}...${to}" ]; then out="$(serve "compare.${c}...${to}")" || exit 1   # one pair of commits
                     elif [ -e "${FX}/compare.${c}" ] || [ -e "${FX}/compare.${c}.404" ]; then out="$(serve "compare.${c}")" || exit 1
                     else out="$(serve compare)" || exit 1; fi
                     case "${out}" in
                       *'"files"'*) ;;
                       *) [ "${#c}" = 40 ] || { f="$(put "${FX}/files")"; if [ "${out}" = '{}' ]; then out="{\"files\":${f}}"; else out="${out%\}},\"files\":${f}}"; fi; } ;;
                     esac
                     echo "${out}"
                   elif [ "${#c}" != 40 ]; then out="$(serve files)" || exit 1; echo "{\"files\":${out}}"
                   else echo '{"status":"ahead","behind_by":0}'; fi ;;
      # PUT pulls/<n>/update-branch, merge's request to merge the base in: ${FX}/update as serve reads it,
      # and ${FX}/update.422 (or update.422.<expected_head_sha>, for that request alone) a 422 with its
      # message; with ${FX}/update.hang it first sleeps a minute, and with ${FX}/update.unread every pr
      # view after a 422 fails.
      # Whatever it answers, the PR's head becomes ${FX}/update-head.<expected_head_sha>, else
      # ${FX}/update-head, when there is one, after
      # ${FX}/update-lag more pr views (none by default): with update.422, another merge's request went first.
      */update-branch) [ ! -e "${FX}/update.hang" ] || sleep 60
                       e=""; for a in "$@"; do case "${a}" in expected_head_sha=*) e="${a#*=}" ;; esac; done
                       u="${FX}/update-head"; [ ! -e "${u}.${e}" ] || u="${u}.${e}"
                       [ ! -e "${u}" ] || { cp "${u}" "${FX}/pending-head"; get l "${FX}/update-lag" 0; echo "${l}" > "${FX}/pending-left"; }
                       k="${FX}/update.422"; [ ! -e "${k}.${e}" ] || k="${k}.${e}"
                       if [ -e "${k}" ]; then [ ! -e "${FX}/update.unread" ] || echo 99 > "${FX}/readback-left"
                         get m "${k}"; echo "gh: ${m} (HTTP 422)" >&2; exit 1; fi
                       serve update ;;
      # The .github/workflows listing at a ref with a fixture of its own (workflows.<ref>) gets that one, with
      # its own read count, else ${FX}/workflows.
      */contents/.github/workflows\?*) ref="${path##*ref=}"; if [ -e "${FX}/workflows.${ref}" ]; then serve "workflows.${ref}"; else serve workflows; fi ;;
      # A file read at a ref with a fixture of its own (wf.<file>.<ref>) gets that one. With
      # ${FX}/contents.hang it first sleeps a minute.
      # ${FX}/on-contents runs once first: another process's fetch while release_check reads.
      */contents/*) [ ! -e "${FX}/contents.hang" ] || sleep 60
                    [ ! -e "${FX}/on-contents" ] || { sh "${FX}/on-contents"; rm -f "${FX}/on-contents"; }
                    f="${path%%\?*}"; f="wf.${f##*/}"; ref="${path##*ref=}"
                    [ ! -e "${FX}/${f}.${ref}" ] || f="${f}.${ref}"; serve "${f}" ;;
      # The PR's merge ref, which ci_gate head reads for the workflows a pull_request runs: a 422, as
      # before GitHub makes one, so they are read at the head. Actions' workflows: none disabled.
      */commits/refs/pull/*) echo "gh: No commit found for SHA: refs/pull/7/merge (HTTP 422)" >&2; exit 1 ;;
      */actions/workflows\?*) echo '{"total_count":0,"workflows":[]}' ;;
      # A branch's head commit (gh api repos/o/r/commits/<branch> --jq .sha, a / in it as %2F):
      # commit.<branch>; one with no fixture of its own, such as release%2Fx, is at main's head
      # (commit.main, fresh's ${TIP}). A commit's files: commit.<sha>, else one file outside the board.
      */commits/*) if [ ! -e "${FX}/commit.${sha}" ] && [ "${#sha}" != 40 ] && [ -e "${FX}/commit.main" ]; then
                     case " $* " in *" --jq .sha "*) serve commit.main; exit ;; esac
                   fi
                   [ -e "${FX}/commit.${sha}" ] || { echo '{"files":[{"filename":"bin/x"}]}'; exit 0; }; serve "commit.${sha}" ;;
      *) echo "stub: no fixture for ${path}" >&2; exit 1 ;;
    esac ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
printf '#!/bin/sh\nA="%s"\n' "${ROOT}/agents" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
[ ! -e "$A.fail" ] || exit 1
echo "$*" >> "$A.log"
case "$1 $2" in
  # Enough for conduct to start a conductor: its agent joins the list, in pane w:new.
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:new"}}}' ;;
  "agent start") echo "$3 w:new" >> "$A" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "agent list") [ ! -e "$A.garbage" ] || { echo "not json"; exit 0; }
                awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                     { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\",\"cwd\":\"%s\",\"agent_session\":{\"value\":\"%s\"}}", (NR > 1 ? "," : ""), $1, $2, $3, $4 }
                     END { print "]}}" }' "$A" ;;
  "agent read") cat "$A.screen.$3" 2>/dev/null ;;   # a pane's text, when a case writes one
esac
STUB
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"
# claude: never the real one. Logs each call; plugin update fails with ${FX}/update.fail.
# shellcheck disable=SC2016 # expanded when the stub runs
printf '#!/bin/sh\necho "$*" >> "%s"\n[ "$2" != update ] || [ ! -e "%s/update.fail" ]\n' "${ROOT}/claude.log" "${FX}" > "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/claude"
# This project's panes: the conductor of epic e and the builder of story t.
printf 'w:c conduct-e\nw:b t\n' > "${P}/.swarm/state/e"
printf 'conduct-e w:c\nt w:b\n' > "${ROOT}/agents"

# run <name> <status> [conclusion] [sha] — one check run, or with [sha] one workflow run on it
# (<name>.yml its path).
run() {
  local c=null; [[ -z "${3:-}" ]] || c="\"$3\""
  printf '{"name":"%s","status":"%s","conclusion":%s,"html_url":"https://github.com/o/r/runs/%s","path":".github/workflows/%s.yml","head_sha":"%s"}' \
    "$1" "$2" "${c}" "$1" "$1" "${4:-${M}}"
}
# page <file> <key> <total> <item>... — one page of a list, appended to <file>.
page() { local f="$1" k="$2" t="$3" IFS=,; shift 3; printf '{"total_count":%s,"%s":[%s]}\n' "${t}" "${k}" "$*" >> "${f}"; }
checks() { local f="$1"; shift; rm -f "${f}"; page "${f}" check_runs "$#" "$@"; }
statuses() { local f="$1"; shift; rm -f "${f}"; page "${f}" statuses "$#" "$@"; }
wfruns() { local f="$1"; shift; rm -f "${f}"; page "${f}" workflow_runs "$#" "$@"; }
workflows() { # <name>... — .github/workflows on the merge commit: each <name>.yml runs on push to main
  local w list=""
  for w in "$@"; do
    list+="${list:+,}{\"name\":\"${w}.yml\",\"path\":\".github/workflows/${w}.yml\",\"type\":\"file\"}"
    printf 'name: %s\non:\n  pull_request:\n    types: [closed]\n  push:\n    branches: [main]   # main only\n' "${w}" > "${FX}/wf.${w}.yml"
  done
  echo "[${list}]" > "${FX}/workflows"
}
# item <slug> <front-matter line>... — a fresh story: its file, and no state file.
item() { { echo ---; printf '%s\n' "${@:2}"; echo ---; echo; echo "# $1"; } > "${P}/docs/stories/$1.md"; rm -f "${P}/.swarm/board-state/stories/$1"; }

# fresh [config line]... — merge = agent (a later line overrides it), since with merge = human the
# lead merges only under an HLD that grants merge (the grant cases below); story s in review with
# prs: ${URL}; head ${H1} with one green check run and no status; squash allowed; on the merge commit
# a green check run and a green run of the one workflow that runs on push to main; the base's head
# ${TIP} with no check run or status yet, which reads pending, so a story PR's merge goes on. At ${H1} itself
# .github/workflows lists nothing (workflows.${H1}), so merge's read of the head waits on no pull_request
# workflow and leaves the other reads' counts as they were; a case that tests that wait lists its own.
fresh() {
  # .swarm/repo-names too: a case may name the origin anew (${FX}/origin), and a name kept from the last case would answer for it.
  rm -rf "${FX}" "${P}/.swarm/events.tsv" "${P}/.swarm/repo-names" "${ROOT}/gh.log" "${P}"/docs/stories/fix-main-*; mkdir -p "${FX}"; : > "${ROOT}/gh.log"
  printf '%s\n' "merge = agent" "$@" > "${P}/.claude/swarm/config"
  echo OPEN > "${FX}/state"; echo "${H1}" > "${FX}/head"; echo null > "${FX}/mergecommit"; echo main > "${FX}/base"
  echo '[{"filename":"docs/stories/s.md","status":"modified"}]' > "${FX}/files"; echo 1 > "${FX}/nfiles"; : > "${FX}/diff"
  echo '{"nameWithOwner":"o/r"}' > "${FX}/origin"; echo '[]' > "${FX}/rules"; echo 'Branch not protected' > "${FX}/branch.404"
  echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/mq"
  echo '{"squashMergeAllowed":true,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}' > "${FX}/repo"
  checks "${FX}/${H1}.checks" "$(run test completed success)"; statuses "${FX}/${H1}.status"
  checks "${FX}/${M}.checks" "$(run test completed success)"; statuses "${FX}/${M}.status"
  workflows ci; wfruns "${FX}/${M}.runs" "$(run ci completed success "${M}")"; echo '[]' > "${FX}/workflows.${H1}"
  echo "${TIP}" > "${FX}/commit.main"; checks "${FX}/${TIP}.checks"; statuses "${FX}/${TIP}.status"
  item s "status: review" "prs: ${URL}"
}
# merge [VAR=value]... <args> — swarm.sh merge outside herdr unless VARs say otherwise; sets rc,
# output in ${ROOT}/out. Its CI waits get ${MERGE_CI} seconds (5 unless the file sets it: a merge that
# merges the base in also reads the new head's workflows, which on a loaded machine can take longer).
# A caller's MERGE_RUN array, when set, is a command swarm.sh runs under (merge_rules_test.sh's on_tty).
merge() {
  local envs=()
  while [[ "${1:-}" == [A-Z]*=* ]]; do envs+=("$1"); shift; done
  rc=0
  (cd "${P}" && ${MERGE_RUN[@]+"${MERGE_RUN[@]}"} env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT -u SWARM_AGENT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=0 SWARM_MERGE_READ_WAIT=0 SWARM_MERGE_CI_GRACE=0 \
    SWARM_MERGE_CI_SECONDS="${MERGE_CI:-5}" SWARM_RELEASE_WAIT=0 ${envs[@]+"${envs[@]}"} bash "${SWARM}" merge "$@" > "${ROOT}/out" 2>&1) || rc=$?
}
# events — each events.tsv line's command, target and outcome(), the outcome without its key=value tail.
# A test that sets FIXTURE_OWN_EVENTS before it sources this file defines its own events() after it, so
# EVENT_AWK is not read from bin/lib/agents.sh for it.
EVENT_AWK=""
[[ -n "${FIXTURE_OWN_EVENTS:-}" ]] \
  || EVENT_AWK="$(PROJECT_DIR="${ROOT}" bash -c 'source "$1/agents.sh"; printf %s "${EVENT_OUTCOME_AWK}"' _ "${REPO}/bin/lib")"
events() { awk -F'\t' "${EVENT_AWK}"'{ print $2 " " $3 " " outcome($5) }' "${P}/.swarm/events.tsv" 2>/dev/null || true; }
merge_lines() { events | grep -c '^merge ' || true; }
logged() { events | grep -- "$1" > /dev/null; }
# and_logged <pattern> <command>... — the command succeeds and events.tsv has a line matching
# <pattern>: one check, so a miss counts as a FAIL and never ends the file under set -e.
and_logged() { local p="$1"; shift; "$@" && logged "${p}"; }

fails=0
check() { local name="$1"; shift; if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi; }
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
merged() { grep -q '^pr merge' "${ROOT}/gh.log"; }
not_merged() { ! merged; }
said() { grep -qF -- "$1" "${ROOT}/out"; }
# refused <name> <text> — the last merge failed naming <text>, called no pr merge, and logged one merge line.
refused() {
  is "$1: exits non-zero" 1 "${rc}"
  check "$1: says ${2}" said "$2"
  check "$1: no pr merge" not_merged
  is "$1: one merge line" 1 "$(merge_lines)"
}

# release_origin — origin's first commit, on main and tagged v1.2.0, holds a done docs/retros/v1.3.0.md
# (covers v1.2.0..v1.3.0), so a 1.2.0 to 1.3.0 release passes merge --release's retro gate. origin's
# default branch is main. The tag is a plain ref, so no tag.gpgSign in the machine's git config turns it
# into one that needs a message.
release_origin() {
  mkdir -p "${P}/docs/retros"
  printf -- '---\ncovers: v1.2.0..v1.3.0\ndone: 2026-11-01\n---\n\n# Retro: v1.3.0\n' > "${P}/docs/retros/v1.3.0.md"
  git -C "${P}" add -f docs/retros/v1.3.0.md
  git -C "${P}" -c user.name=t -c user.email=t@t commit -q -m init; git -C "${P}" update-ref refs/tags/v1.2.0 HEAD
  git -C "${P}" push -q origin HEAD:refs/heads/main v1.2.0; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
}
# release_pr — fresh, with no story s: a PR that changes only .claude-plugin/plugin.json's version, 1.2.0 to
# 1.3.0, its merge commit's first parent origin's main.
release_pr() {
  fresh; rm "${S}"; echo '[{"filename":".claude-plugin/plugin.json","status":"modified"}]' > "${FX}/files"
  echo '{"name":"x","version":"1.2.0","hooks":{}}' > "${FX}/wf.plugin.json"
  echo '{"name":"x","version":"1.3.0","hooks":{}}' > "${FX}/wf.plugin.json.${H1}"
  parent "$(git -C "${ROOT}/origin.git" rev-parse main)"
}
# parent <sha> — the merge commit's first parent, as gh reads it.
parent() { printf '{"files":[{"filename":".claude-plugin/plugin.json"}],"parents":[{"sha":"%s"}]}' "$1" > "${FX}/commit.${M}"; }
# The helpers the files split from merge_test.sh and from merge_rules_test.sh share.
# FM — the fix-main story a red main at M writes.
FM="${P}/docs/stories/fix-main-${M:0:7}.md"
# fix_pr [url] [key] — the PR (${URL} unless given) is fix-main-4444444's own, the fix of a red of <key>
# (o/r main unless given) logged before every other events.tsv line, so it is never the newest red: no
# other story PR merges while a red's fix-main story is open (red_base), so a case that checks how a
# merge clears a red main, or writes one, merges this fix.
FIXSHA=4444444444444444444444444444444444444444
fix_pr() {
  local e="${P}/.swarm/events.tsv" l
  l="$(printf '2026-10-18T09:00:00Z\tmain-red\t%s\t-\t%s test (failure)' "${FIXSHA}" "${2:-o/r main}")"
  grep -qxF -- "${l}" "${e}" 2>/dev/null || { { printf '%s\n' "${l}"; cat "${e}" 2>/dev/null || true; } > "${e}.new" && mv "${e}.new" "${e}"; }
  rm -f "${S}"; item "fix-main-${FIXSHA:0:7}" "status: review" "prs: ${1:-${URL}}" "kind: code"
}
# required_test — fresh, with a ruleset on main that requires the check test.
required_test() { fresh; echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' > "${FX}/rules"; }
# job <name> <status> <conclusion> <run>/job/<n> — one Actions job, as gh lists it.
job() { printf '{"name":"%s","status":"%s","conclusion":"%s","html_url":"https://github.com/o/r/actions/runs/%s"}' "$@"; }
# OWN_REPO and OWN — the plugin's own repo (plugin.json's repository), and a PR in it.
OWN_REPO="$(python3 -c 'import json, sys; print(json.load(sys.stdin)["repository"].lower().rstrip("/").split("github.com/")[-1])' < "${REPO}/.claude-plugin/plugin.json")"
OWN="https://github.com/${OWN_REPO}/pull/7"
# hld <name> <grants> <epic> — an agreed HLD granting <grants>, and an active epic whose hld: names it,
# on the board and, at any ref, as gh reads it (merge --board's epic guard reads it at both ends).
hld() {
  mkdir -p "${P}/docs/hld" "${P}/docs/epics"
  printf -- '---\nstatus: agreed\ngrants: [%s]\n---\n\n# %s\n' "$2" "$1" > "${P}/docs/hld/$1.md"
  printf -- '---\nstatus: active\nhld: %s\n---\n\n# %s\n' "$1" "$3" > "${P}/docs/epics/$3.md"
  cp "${P}/docs/epics/$3.md" "${FX}/wf.$3.md"
}
# granted <grants> [front-matter line]... — merge = human, and s in review under epic g, under HLD h.
granted() { fresh "merge = human"; hld h "$1" g; item s "status: review" "prs: ${URL}" "epic: g" "${@:2}"; }
# epr <epics> [config line]... — fresh with the config lines, no story s, and a board PR changing
# docs/epics/<epic>.md for each of the space-separated <epics>, in that order.
epr() {
  local e list=""
  fresh "${@:2}"; rm "${S}"
  for e in $1; do list+="${list:+,}{\"filename\":\"docs/epics/${e}.md\",\"status\":\"modified\"}"; done
  echo "[${list}]" > "${FX}/files"; wc -w <<< "$1" | tr -d ' ' > "${FX}/nfiles"
}
# fx_at <file> <ref> <front-matter line>... — <file> (a basename) as gh reads it at <ref>.
fx_at() { { echo ---; printf '%s\n' "${@:3}"; echo ---; } > "${FX}/wf.$1.$2"; }
# day <n> — the local date <n> days before today (-1: tomorrow). An epic's agreed: is a ticket only
# from today back AGREED_MAX_AGE (board.sh's, 7) days.
day() { python3 -c 'import datetime, sys; print(datetime.date.today() - datetime.timedelta(days=int(sys.argv[1])))' "$1"; }
# board_merged <case> — merge exited 0 and merged the PR.
board_merged() { is "$1: exits 0" 0 "${rc}"; check "$1: merged" merged; }
# commit, gt, held, moved — commits on main, for merge_rules_test.sh and merge_rules_own_release_test.sh.
commit() { # <file>... — a commit on main that changes each file, pushed to origin
  local f; for f in "$@"; do mkdir -p "$(dirname "${P}/${f}")"; echo x >> "${P}/${f}"; git -C "${P}" add -f "${f}"; done
  git -C "${P}" -c user.name=t -c user.email=t@t commit -q -m "$*"; git -C "${P}" push -q origin HEAD:refs/heads/main
}
gt() { git -C "${P}" -c user.name=t -c user.email=t@t "$@"; }
# held <command>... — run it (commits on main), then put origin's main back; prints the commit, for moved.
held() { local was; was="$(gt rev-parse HEAD)"; "$@"; gt rev-parse HEAD; gt push -q -f origin "${was}:refs/heads/main"; }
# moved <sha> — origin's main moves to <sha> once the head's checks are read.
moved() { echo "git -C '${ROOT}/origin.git' update-ref refs/heads/main $1" > "${FX}/on-checks"; }
# The merge queue's helpers, for merge_queue_test.sh and merge_board_note_test.sh.
G=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb   # the merge group's commit
# now / ago — a fixture event's time: a minute after the enqueue the test is about to make (this
# run's), or ten seconds before it (an earlier run's, such as its stop()'s dequeue).
stamp() { python3 -c 'import sys, time; print(time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + int(sys.argv[1]))))' "$1"; }
now() { stamp 60; }
ago() { stamp -10; }
# qread <file> <state> <in queue> <auto-merge> <group|-> <merge commit|-> [reason [when]] — one graphql
# read of the PR, its head ${QHEAD:-H1}; a reason is a removal from the queue at <when> (default now).
# Its queue entry is in state ${QSTATE:-AWAITING_CHECKS} (its group's CI runs) with a group, and
# with QSTATE=QUEUED and no group it waits its turn.
qread() {
  local g=null m=null r=""
  [[ "$5" == - ]] || g="{\"state\":\"${QSTATE:-AWAITING_CHECKS}\",\"headCommit\":{\"oid\":\"$5\"}}"
  [[ "$5" != - || -z "${QSTATE:-}" ]] || g="{\"state\":\"${QSTATE}\",\"headCommit\":null}"
  [[ "$6" == - ]] || m="{\"oid\":\"$6\"}"
  [[ -z "${7:-}" ]] || r="{\"reason\":\"$7\",\"createdAt\":\"${8:-$(now)}\"}"
  printf '{"data":{"repository":{"pullRequest":{"id":"PR_7","state":"%s","headRefOid":"%s","isInMergeQueue":%s,"autoMergeRequest":%s,"mergeCommit":%s,"mergeQueueEntry":%s,"timelineItems":{"nodes":[%s]}}}}}\n' \
    "$2" "${QHEAD:-${H1}}" "$3" "$4" "${m}" "${g}" "${r}" > "$1"
}
WAITING='{"enabledAt":"x"}'
# The union rig, for merge_base_moved_test.sh's conflict cases and diff_fixtures_merge_union.sh: a
# conflict GitHub will not merge in (its update-branch answers 422 at the head), on a real origin.
# union_rig — o/r's clone ${ROOT}/r beside the project (repos_dir is the project's parent), whose bare
# origin ${OR} (${ROOT}/o/r.git) takes W's pushes. Its post-receive hook does what GitHub does when
# story/s moves: the stub's PR head and refs/pull/7/head follow it, with green checks, no pull_request
# workflow, gh's list of the PR's commits, and for a merge an up-to-date compare with main; it also
# keeps the pushed commit's object in ${FX}/pushed.commit (its parents, signature and message). The
# clone signs with a stub gpg, which logs each call to ${SIGN}/log and fails while ${SIGN}/fail is
# there. W's commits have fixed dates, so each SHA is the same on every run. Sets B0 (the base), P1
# (adds two rows to ${LIST}), P2 (changes SWARM_B's row and adds one), P3 (adds a row, and a line to
# bin/y.sh), M1 (main's head: a row of its own, a line to bin/y.sh and a change to bin/x.sh) and
# TRAILER, the brief's trailer.
# It defines, only once called, so no file that sources this one and never calls it loses its own: wg
# (git as W's committer), wput, row, pr_head and pr_case.
# shellcheck disable=SC2329 # pr_head and pr_case are the calling file's
union_rig() {
  OR="${ROOT}/o/r.git"; W="${ROOT}/w"; SIGN="${ROOT}/sign"; LIST=docs/port/swarm-names.tsv
  wg() { GIT_AUTHOR_DATE=2026-11-01T00:00:00Z GIT_COMMITTER_DATE=2026-11-01T00:00:00Z git -c user.name=t -c user.email=t@t "$@"; }
  # wput <file> <line>... — W's <file> holds the lines, committed on the branch checked out; prints the commit.
  wput() { mkdir -p "$(dirname "${W}/$1")"; printf '%s\n' "${@:2}" > "${W}/$1"; wg -C "${W}" add -A; wg -C "${W}" commit -qm "$1"; wg -C "${W}" rev-parse HEAD; }
  row() { printf '%s\t%s' "$1" "$2"; }
  # pr_head <commit> — fresh, and PR 7 at <commit>: o/r's story/s is deleted first, so the push always
  # moves it and the hook always runs.
  pr_head() {
    fresh; checks "${FX}/pushed.checks" "$(run test completed success)"; statuses "${FX}/pushed.status"
    git -C "${OR}" update-ref -d refs/heads/story/s 2>/dev/null || true
    wg -C "${W}" push -q "${OR}" "$1:refs/heads/story/s"
  }
  # pr_case <head> — PR 7 at <head> (pr_head), the base gained ${LIST} since its CI, and GitHub answers the
  # request to merge main in with a 422, as for a conflict.
  pr_case() {
    pr_head "$1"; rm -f "${SIGN}/log" "${SIGN}/fail"
    gained 1 "${LIST}"; echo "merge conflict between base and head" > "${FX}/update.422"
  }
  wg init -q -b main "${W}"; mkdir -p "${ROOT}/o" "${SIGN}"; wg init -q --bare "${OR}"
  wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" > /dev/null
  wput bin/x.sh x > /dev/null; B0="$(wput bin/y.sh y)"
  wg -C "${W}" checkout -q -b pr1 "${B0}"; P1="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" "$(row SWARM_P2 bin/p2.sh)")"
  wg -C "${W}" checkout -q -b pr2 "${B0}"; P2="$(wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b2.sh)" "$(row SWARM_P1 bin/p1.sh)")"
  wg -C "${W}" checkout -q -b pr3 "${B0}"; wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_P1 bin/p1.sh)" > /dev/null
  P3="$(wput bin/y.sh y y-pr)"
  wg -C "${W}" checkout -q main; wput "${LIST}" "$(row name file)" "$(row SWARM_A bin/a.sh)" "$(row SWARM_B bin/b.sh)" "$(row SWARM_M1 bin/m1.sh)" > /dev/null
  wput bin/y.sh y y-main > /dev/null; M1="$(wput bin/x.sh x-main)"; wg -C "${W}" push -q "${OR}" main
  wg clone -q "${OR}" "${ROOT}/r"
  git -C "${ROOT}/r" config user.name "Swarm Test"; git -C "${ROOT}/r" config user.email swarm@example.com
  git -C "${ROOT}/r" config gpg.format openpgp; git -C "${ROOT}/r" config gpg.program "${SIGN}/gpg"
  printf '#!/bin/sh\nD="%s"\n' "${SIGN}" > "${SIGN}/gpg"
  cat >> "${SIGN}/gpg" <<'GPG'
echo "$*" >> "$D/log"; cat > /dev/null
[ ! -e "$D/fail" ] || { echo "gpg: signing failed: No secret key" >&2; exit 2; }
printf '[GNUPG:] KEY_CONSIDERED STUB 0\n[GNUPG:] SIG_CREATED D 1 8 00 1 STUB\n' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\n\nc3R1Yg==\n-----END PGP SIGNATURE-----\n'
GPG
  printf '#!/bin/sh\nFX="%s"\n' "${FX}" > "${OR}/hooks/post-receive"
  cat >> "${OR}/hooks/post-receive" <<'HOOK'
while read -r _ new ref; do
  [ "${ref}" = refs/heads/story/s ] || continue
  git update-ref refs/pull/7/head "${new}"; echo "${new}" > "${FX}/head"; git cat-file commit "${new}" > "${FX}/pushed.commit"
  cp "${FX}/pushed.checks" "${FX}/${new}.checks"; cp "${FX}/pushed.status" "${FX}/${new}.status"; echo '[]' > "${FX}/workflows.${new}"
  [ "$(git rev-list --parents -n 1 "${new}" | wc -w)" -ne 3 ] || echo '{"ahead_by":0,"files":[]}' > "${FX}/behind.${new}"
  json="["; sep=""
  for c in $(git rev-list --reverse "refs/heads/main..${new}"); do
    ps="$(git rev-list --parents -n 1 "${c}" | cut -d' ' -f2- | sed -E 's/([0-9a-f]+)/{"sha":"\1"}/g; s/ /,/g')"
    json="${json}${sep}{\"sha\":\"${c}\",\"parents\":[${ps}]}"; sep=,
  done
  echo "${json}]" > "${FX}/prcommits"
done
HOOK
  chmod +x "${SIGN}/gpg" "${OR}/hooks/post-receive"
  TRAILER="Co-Authored-By: Test Bot <bot@example.com>"
  printf '# Brief\n\nEnd every commit with %s.\n' "${TRAILER}" > "${P}/.claude/swarm/brief.md"
}
# gained <n> <path>... — the base has <n> commits the head lacks, changing <path>s.
gained() {
  local n="$1" p l=""; shift
  for p in "$@"; do l+="${l:+,}{\"filename\":\"${p}\",\"status\":\"modified\"}"; done
  echo "{\"ahead_by\":${n},\"files\":[${l}]}" > "${FX}/behind"
}

# qfresh — fresh, with a merge queue on main, and lint red on the merge group's commit.
# finish <what> — the file's last line: a summary, and exit 1 when any check failed.
finish() {
  echo
  if [[ ${fails} -eq 0 ]]; then echo "all $1 tests passed"; else echo "${fails} $1 test(s) failed"; exit 1; fi
}
