# shellcheck shell=bash

# config_trailers — commit_trailers from the config, one trailer per line.
config_trailers() {
  # shellcheck disable=SC2154 # assigned in another file
  [[ -z "${CFG_commit_trailers}" ]] || tr ';' '\n' <<< "${CFG_commit_trailers}" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//'
}

# brief_trailers — the commit trailers: commit_trailers, then those the project's brief names, wherever
# a line has one (quoted or backticked in a sentence too): a <Word>-by: token, a name with a letter in
# it and no colon or quote (so a match starts at the last token before the email, never in the prose
# ahead of it), and <an email>. A placeholder such as Co-Authored-By: <who> <email> has no name, so it
# is not one. One per line, in that order, each once.
brief_trailers() {
  {
    config_trailers
    # shellcheck disable=SC2016 # the backticks are literal: a name holds none
    [[ ! -f "${PROJECT_BRIEF}" ]] || grep -oE '[A-Z][A-Za-z]*(-[A-Za-z]+)*-[Bb]y: [^<>"`:]*[A-Za-z][^<>"`:]* <[^<>[:space:]]+@[^<>[:space:]]+>' "${PROJECT_BRIEF}" || true
  } | awk '!seen[$0]++'
}

# origin_has <branch> — true when the project's origin has <branch>, false when it has not (ls-remote
# exits 2); dies when it cannot tell, so a step never goes on from a guess.
origin_has() {
  local rc=0
  git -C "${PROJECT_DIR}" ls-remote --exit-code origin "refs/heads/$1" >/dev/null 2>&1 || rc=$?
  [[ ${rc} -eq 0 || ${rc} -eq 2 ]] || die "board-pr: cannot tell whether origin has $1"
  return "${rc}"
}

# board_read base|head <path> — story_taken's reader for board_pr open: <path> at origin/<base>, or
# in the worktree <wt> (board_pr's locals); fails 1 when it is absent and 2 when it cannot be read.
# board_read from <path> — the old path of the rename to <path> in board_pr's local changes
# (board_changes), or nothing. board_read ref — origin/<base>, which open has fetched. The epic guard
# reads the same ends in the binary, from the locals open hands it (epic_unticketed's board reader).
board_read() {
  local t
  if [[ "$1" == from ]]; then
    P="$2" awk -F'\t' '$1 ~ /^R/ && $3 == ENVIRON["P"] { print $2; exit }' <<< "${changes}"
  elif [[ "$1" == ref ]]; then
    echo "origin/${base}"
  elif [[ "$1" == base ]]; then
    t="$(git -C "${wt}" ls-tree --name-only "origin/${base}" -- "$2")" || return 2
    [[ -n "${t}" ]] || return 1
    git -C "${wt}" show "origin/${base}:$2" || return 2
  else
    [[ -e "${wt}/$2" || -L "${wt}/$2" ]] || return 1
    cat -- "${wt}/$2" 2>/dev/null || return 2
  fi
}

# board_changes <commit> — git diff -M --name-status from <commit> to the worktree <wt> (board_pr's
# local): its commits, uncommitted edits and new files alike, so a file moved with mv and not added
# pairs as a rename. Run over a throwaway index holding the real index's entries (a file staged with
# git add -f past .gitignore too, which open's git add -A commits) with each new file added as
# intent-to-add: it leaves the real index alone and puts no file in the object store. --index-info
# records no stat data, so git compares every file by its bytes; a copy of the real index trusted a
# stat match, and a file rewritten to the same size within the second it was checked out (review to
# active) read as unchanged.
board_changes() (
  # Not local: the EXIT trap runs once the locals are gone.
  tmp="$(mktemp -d)" || exit 1
  trap 'rm -rf "${tmp}"' EXIT
  git -C "${wt}" ls-files -s -z > "${tmp}/entries" || exit 1
  export GIT_INDEX_FILE="${tmp}/index"
  git -C "${wt}" update-index -z --index-info < "${tmp}/entries" || exit 1
  git -C "${wt}" add -A -N . || exit 1
  git -C "${wt}" -c core.quotepath=off diff --no-color -M --name-status "$1"
)

# board_pr_kind <name> <board> — the kind of the board PR <name>: plan (plan-<hld>, scope-<epic>),
# agreement (agree-<hld or epic>), retro file (retro-<x>), finish (finish-<slug>, drop-<slug>), hold
# (hold-<slug>), else story-scope edit. A plan, agreement or retro file name counts only when it names
# an HLD, epic or retro in <board> (the PR's worktree's), by its file name made clean
# (board_pr_names); a story slug such as plan-hld-gaps, scope-creep or retro-goals-step is a
# story-scope edit.
board_pr_kind() {
  local x="${1#*-}"
  case "$1" in
    plan-?*) board_pr_names "$2/hld" "${x}" && { echo plan; return; } ;;
    scope-?*) board_pr_names "$2/epics" "${x}" && { echo plan; return; } ;;
    agree-?*) { board_pr_names "$2/hld" "${x}" || board_pr_names "$2/epics" "${x}"; } && { echo agreement; return; } ;;
    retro-?*) board_pr_names "$2/retros" "${x}" && { echo "retro file"; return; } ;;
    finish-?* | drop-?*) echo finish; return ;;
    hold-?*) echo hold; return ;;
  esac
  echo "story-scope edit"
}

# board_pr_names <dir> <x> — true when a file <dir>/<f>.md other than the README has <f>, lower-cased
# with each run of characters other than a-z and 0-9 turned into one - and - trimmed from both ends,
# equal to <x>: the name /hld and /epic give an agreement PR (agree-<x>).
board_pr_names() {
  local f names=""
  [[ "$2" != readme ]] || return 1
  for f in "$1"/*.md; do [[ ! -f "${f}" ]] || names+="$(basename "${f}" .md)"$'\n'; done
  names="$(tr '[:upper:]' '[:lower:]' <<< "${names}" | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//')"
  grep -qxF -- "$2" <<< "${names}"
}

# board_pr_kind_line <name> <board> — open's line on stderr: a plan or agreement PR needs one
# codex-review pass before it merges (the commands run it before open, so it may be done); the other
# kinds none. How a PR lands is not here: merge and grants decide that (finish's own line, and
# board_pr_merge_rule in the conductor's brief, say it).
board_pr_kind_line() {
  local kind; kind="$(board_pr_kind "$1" "$2")"
  case "${kind}" in
    plan | agreement) echo "board-pr: $1 is a ${kind} PR: it needs one swarm.sh codex-review pass before it merges; skip it if you ran it" ;;
    *) echo "board-pr: $1 is a ${kind} PR: no codex-review" ;;
  esac
}

# board_pr start|open|done <name> ... — the lead's board edits, each in its own worktree, never the
# main checkout: start makes <repo>-wt/_board-<name> (a path no story slug makes) on a new
# board/<name> from origin/<base> and prints its path; open <name> "<title>" <body-file> commits every change (all under the board, or on its own paths for a board at the root) with
# the brief's trailers, pushes and opens the PR (or pushes to the one open), printing its URL (its
# kind's line, board_pr_kind_line, goes to stderr, after a warning for each new code story no plan
# wrote, from _planless-stories), and refuses once the branch's PR has merged or closed; done <name> removes board/<name> on origin, then
# the worktree and board/<name> here, once the PR on the branch's tip has merged or closed, or, with
# no PR, when the branch has no commit past the base; for a plan PR that closed unmerged, it also
# removes .swarm/<hld or epic>/critic.json when that is no newer than the branch's tip commit, and
# names it. It checks everything before removing anything. main logs each as board-pr:<step> <name>, with a refusal's
# reason.
board_pr() {
  local step="${1:-}" name="${2:-}" wt b base dir real url rel where changes files f msg prs tip rtip why critic ct split="" sign=() stories=()
  [[ "${step}" == start || "${step}" == open || "${step}" == "done" ]] \
    || die "usage: swarm.sh board-pr start <name> | open <name> \"<title>\" <body-file> | done <name>"
  [[ "${name}" =~ ^[a-z0-9][a-z0-9-]*$ ]] || die "board-pr: '${name}' is not a name (a-z, 0-9 and -)"
  [[ ${BOARD_IN_REPO} == 1 ]] || die "board-pr: the board is not in the project's repo"
  # The _ keeps it apart from story worktrees, <repo>-wt/<slug>: a slug never has one.
  wt="$(worktree_for "${PROJECT_DIR}" "_board-${name}")"; b="board/${name}"
  case "${step}" in
    start)
      # Resolved through any symlink or .., so a worktree can never land in the main checkout.
      dir="$(dirname "${wt}")"; real="${wt}"
      [[ ! -d "${dir}" ]] || real="$(cd "${dir}" && pwd -P)/$(basename "${wt}")"
      [[ "${real}" != "${PROJECT_DIR}" && "${real}" != "${PROJECT_DIR}/"* ]] \
        || die "board-pr: ${wt} resolves to ${real}, in the main checkout"
      [[ ! -e "${wt}" && ! -L "${wt}" ]] || die "board-pr: ${wt} exists"
      ! git -C "${PROJECT_DIR}" show-ref -q --verify "refs/heads/${b}" || die "board-pr: the branch ${b} exists"
      ! origin_has "${b}" || die "board-pr: origin has ${b}; run swarm.sh board-pr done ${name}, or delete it there"
      base="$(base_for "${PROJECT_DIR}")"
      git -C "${PROJECT_DIR}" worktree add -q -b "${b}" "${wt}" "origin/${base}" >&2 \
        || die "board-pr: git worktree add failed for ${wt} from origin/${base}"
      echo "${wt}" ;;
    open)
      [[ $# -eq 4 && -n "$3" ]] || die "usage: swarm.sh board-pr open <name> \"<title>\" <body-file>"
      [[ -f "$4" && -r "$4" ]] || die "board-pr: no body file at $4"
      [[ "$(git -C "${wt}" symbolic-ref -q --short HEAD 2>/dev/null)" == "${b}" ]] \
        || die "board-pr: ${wt} is not a worktree on ${b}; run swarm.sh board-pr start ${name}"
      # base_for fetches origin/<base>, with the tags on it, so the epic checks read it as it is now (an
      # HLD superseded since the start counts, and so does a tag pushed since).
      base="$(base_for "${PROJECT_DIR}")" || die "board-pr: cannot fetch origin's base branch, so whether an epic goes active with no ticket is unknown"
      rel="$(board_rel)"
      # Committed and uncommitted changes since the base, new files too: each changed path, a rename's
      # old path included (a copy's source is unchanged, so not that).
      changes="$(board_changes "$(git -C "${wt}" merge-base HEAD "origin/${base}")")" || die "board-pr: cannot list the changes in ${wt}"
      # A story here named fix-main-* is a planner's (swarm.sh writes its own in the main checkout), and
      # git ignores the name, so neither the list above nor the add below would see it. One the base
      # already tracks is left alone. Checked before the empty check, which it would otherwise read as
      # a PR that changes nothing.
      for f in "${wt}/${rel}stories/"fix-main-*.md; do
        [[ -e "${f}" ]] || continue
        ! git -C "${wt}" cat-file -e "origin/${base}:${rel}stories/${f##*/}" 2>/dev/null || continue
        die "board-pr: $(fix_main_slug_why "$(basename "${f}" .md)")"
      done
      files="$(awk -F'\t' '{ print ($1 ~ /^C/ ? $3 : $2) } $1 ~ /^R/ { print $3 }' <<< "${changes}")"
      [[ -n "${files}" ]] || die "board-pr: ${wt} changes nothing"
      # A story that names two repos would open a PR in each, and its review agent reviews only one: the
      # binary's _story-repos (cmd/swarm/story_repos.go) names each such story the PR adds or changes.
      stories=()
      while IFS= read -r f; do
        # A story is a .md file right in the stories folder, never one below it, nor its README.
        [[ "${f%/*}/" == "${rel}stories/" && "${f##*.}" == md && "${f##*/}" != README.md && -f "${wt}/${f}" ]] || continue
        stories+=("${wt}/${f}")
      done <<< "${files}"
      if [[ ${#stories[@]} -gt 0 ]]; then
        f="$(binary_run _story-repos "${stories[@]}" 2>&1)" || die "board-pr: ${f//$'\n'/; }"
      fi
      where="${rel}"; [[ -n "${rel}" ]] || where="the board's paths ($(board_paths | paste -sd' ' - | sed 's/ /, /g'))"
      # git C-quotes a path holding a ", \, tab or newline, and a quoted path would slip past the prefix
      # checks here and in epic_unticketed.
      while IFS= read -r f; do
        [[ "${f}" != \"* ]] || die "board-pr: ${f} has a quote, backslash, tab or newline in its name; rename it"
        in_board "${f}" || die "board-pr: ${f} is outside ${where}"
      done <<< "${files}"
      # An epic that goes active with no ticket is refused before anything is pushed. Checked outside
      # the $(...), where a die would not stop this. The guard reads the base at origin/<base> and the
      # head in the worktree, its renames from changes.
      f="$(epic_unticketed board "${wt}" "${base}" "${changes}" "${files}")" || die "board-pr: ${f}"
      if [[ -n "${f}" ]]; then
        # The first epic; after a tab, the clause naming the deleted epic whose agreed: it carries.
        f="${f%%$'\n'*}"; why=""; [[ "${f}" != *$'\t'* ]] || { why="${f#*$'\t'}"; f="${f%%$'\t'*}"; }
        die "board-pr: ${f} goes active with no ticket (agreed: within the last ${AGREED_MAX_AGE} days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on)${why}; commit it as status: draft first, then run /swarm-dev:epic ${f}"
      fi
      # So is one that goes active above the stage the base allows, whatever lead_epics says.
      f="$(stage_gate board "${wt}" "${base}" "${changes}" "${files}")" || die "board-pr: ${f}"
      [[ -z "${f}" ]] || die "board-pr: ${f}"
      # A plan writes over no story another plan owns, unless its body names the fold (story_taken).
      if [[ "$(board_pr_kind "${name}" "${wt}${rel:+/${rel%/}}")" == plan ]]; then
        f=""; [[ "${name}" != scope-* ]] || f="${name#scope-}"
        f="$(story_taken board_read "${files}" "${f}" "$4")" || die "board-pr: ${f}"
        [[ -z "${f}" ]] || die "board-pr: ${f}"
      fi
      # A large epic's split (scope-<epic> leaves <epic> at status: split) waits for its split critic's
      # answer (commands/plan-epic.md step 0), written since this worktree started: an older one is an
      # abandoned draft's. Not since the children: the lead edits them after, to fix its findings. A
      # later board PR on an epic the base already has split (a missed child, a split-gap fix) is no
      # new split, and neither is any other board PR: they start no critic.
      f="${wt}/${rel}epics/${name#scope-}.md"
      if [[ "${name}" == scope-?* && -f "${f}" && "$(fm "${f}" status)" == split ]] \
        && [[ "$(git -C "${wt}" show "origin/${base}:${rel}epics/${name#scope-}.md" 2>/dev/null | sed -n 's/^status: *//p' | head -1)" != split ]]; then
        split="${PROJECT_DIR}/.swarm/${name#scope-}"
        [[ "$(json "isinstance(d.get('findings'), list)" 2>/dev/null < "${split}/split-critic.json")" == True ]] \
          || die "board-pr: ${name#scope-} is split, but .swarm/${name#scope-}/split-critic.json holds no {findings:[...]}; start the split critic first"
        [[ "${split}/split-critic.json" -nt "${wt}/.git" ]] \
          || die "board-pr: ${name#scope-} is split, but .swarm/${name#scope-}/split-critic.json is older than this board PR's worktree (an earlier draft's); start the split critic again"
      fi
      url="$(git -C "${PROJECT_DIR}" remote get-url origin)"
      prs="$(gh pr list -R "${url}" --head "${b}" --state all --json state,url,headRefOid)" || die "board-pr: gh cannot list the PRs on ${b}"
      # A second open pushes more edits to the PR the first one opened. Once that PR merged or closed,
      # the branch still holds its commits: a new PR would apply them again (squashed) or mix them in.
      # A PR is this branch's when its head came after the branch's start (its reflog's first entry;
      # origin/<base> when that is gone): an earlier use of the name merged before it.
      url="$(json "next((p['url'] for p in d if p['state'] == 'OPEN'), '')" <<< "${prs}")"
      if [[ -z "${url}" ]]; then
        tip="$(git -C "${wt}" reflog --format=%H "refs/heads/${b}" 2>/dev/null | tail -1)"
        for f in $(json "' '.join(p['headRefOid'] for p in d)" <<< "${prs}"); do
          if git -C "${wt}" merge-base --is-ancestor "${f}" HEAD 2>/dev/null && ! git -C "${wt}" merge-base --is-ancestor "${f}" "${tip:-origin/${base}}"; then
            die "board-pr: the PR on ${b} has merged or closed; run swarm.sh board-pr done ${name}, then start again"
          fi
        done
      fi
      git -C "${wt}" add -A
      if ! git -C "${wt}" diff --cached --quiet; then
        msg="$3"; f="$(brief_trailers)"; [[ -z "${f}" ]] || msg+=$'\n\n'"${f}"
        # shellcheck disable=SC2154 # assigned in another file
        [[ "${CFG_sign_commits}" != true ]] || sign=(-S)
        git -C "${wt}" commit -q ${sign[@]+"${sign[@]}"} -m "${msg}" || die "board-pr: the commit failed in ${wt}"
      fi
      git -C "${wt}" push -q -u origin "${b}" || die "board-pr: cannot push ${b}"
      [[ -n "${url}" ]] || url="$(gh pr create -R "$(git -C "${PROJECT_DIR}" remote get-url origin)" --base "${base}" --head "${b}" --title "$3" --body-file "$4")" \
        || die "board-pr: gh pr create failed for ${b}"
      url="${url##*$'\n'}"
      # A split's board PR, its day and URL, so flow's split block shows every split, a clean one too.
      # A second open of the same PR keeps the first day.
      if [[ -n "${split}" ]] && ! grep -qsF "${url}" "${split}/split-pr"; then
        printf '%s\t%s\n' "$(date +%F)" "${url}" > "${split}/split-pr"
      fi
      # A code story no plan wrote gets a warning, never a refusal (_planless-stories).
      f=-; [[ "${name}" != scope-?* || "$(board_pr_kind "${name}" "${wt}${rel:+/${rel%/}}")" != plan ]] || f="${name#scope-}"
      binary_run _planless-stories "${wt}" "${rel}" "${PROJECT_DIR}/.swarm" "${f}" <<< "${changes}" || true
      board_pr_kind_line "${name}" "${wt}${rel:+/${rel%/}}" >&2
      echo "${url}" ;;
    done)
      url="$(git -C "${PROJECT_DIR}" remote get-url origin)" || die "board-pr: ${PROJECT_DIR} has no origin"
      tip="$(git -C "${PROJECT_DIR}" rev-parse -q --verify "refs/heads/${b}" || true)"
      # origin's tip, or nothing when origin has no such branch; one that moved past ours is not ours to drop.
      rtip="$(git -C "${PROJECT_DIR}" ls-remote origin "refs/heads/${b}")" || die "board-pr: cannot tell whether origin has ${b}"
      rtip="${rtip%%[[:space:]]*}"
      [[ -z "${rtip}" || -z "${tip}" || "${rtip}" == "${tip}" ]] \
        || die "board-pr: origin's ${b} is at ${rtip:0:7}, not ${tip:0:7} here; pull it into the worktree, or delete it there"
      tip="${tip:-${rtip}}"
      [[ -n "${tip}" ]] || die "board-pr: there is no ${b} here or on origin"
      # Any open PR on the branch stops it. Of the rest, only a PR on the branch's tip counts: an
      # earlier use of the name leaves its merged PR behind.
      prs="$(gh pr list -R "${url}" --head "${b}" --state all --json state,headRefOid \
        | SWARM_TIP="${tip}" json "'OPEN' if any(p['state'] == 'OPEN' for p in d) else ' '.join(p['state'] for p in d if p['headRefOid'] == e['SWARM_TIP'])")" \
        || die "board-pr: gh cannot list the PRs on ${b}"
      [[ "${prs}" != OPEN ]] || die "board-pr: the PR on ${b} is still open"
      # With no PR, only a branch with nothing past the base goes (a start that was abandoned).
      if [[ -z "${prs}" ]]; then
        base="$(base_for "${PROJECT_DIR}")"
        [[ -z "$(git -C "${PROJECT_DIR}" rev-list "origin/${base}..${tip}" 2>/dev/null || echo unknown)" ]] \
          || die "board-pr: no PR on ${b} has its tip ${tip:0:7}, and it has commits past origin/${base}; open it first"
      fi
      if [[ -e "${wt}" ]]; then
        [[ "$(git -C "${wt}" symbolic-ref -q --short HEAD 2>/dev/null)" == "${b}" ]] || die "board-pr: ${wt} is not a worktree on ${b}; it is left alone"
        [[ -z "$(git -C "${wt}" status --porcelain --untracked-files=all)" ]] || die "board-pr: ${wt} has uncommitted changes"
        [[ ! -e "$(git -C "${wt}" rev-parse --absolute-git-dir)/locked" ]] || die "board-pr: ${wt} is locked; git worktree unlock it first"
      fi
      # branch -D fails on a branch checked out anywhere: the main checkout, or another worktree.
      f="$(git -C "${PROJECT_DIR}" worktree list --porcelain \
        | awk -v b="branch refs/heads/${b}" -v w="${wt}" '/^worktree / { p = substr($0, 10) } $0 == b && p != w { print p; exit }')"
      [[ -z "${f}" ]] || die "board-pr: ${b} is checked out at ${f}; switch that checkout off it first"
      # A plan PR that closed unmerged leaves its critic's answer behind, which lead-stop's plan check
      # would count as a plan still waiting on the user. Only an answer no newer than the branch's tip
      # commit is that plan's; a re-plan begun before this done writes a newer one, which stays. The kind
      # is read from the PR's worktree, as open read it: the main checkout may be behind origin.
      critic=""
      if [[ " ${prs} " == *" CLOSED "* && " ${prs} " != *" MERGED "* ]]; then
        rel="$(board_rel)"
        dir="${BOARD}"; [[ ! -d "${wt}" ]] || dir="${wt}${rel:+/${rel%/}}"
        if [[ "$(board_pr_kind "${name}" "${dir}")" == plan ]]; then
          critic="${PROJECT_DIR}/.swarm/${name#*-}/critic.json"
          ct="$(git -C "${PROJECT_DIR}" log -1 --format=%ct "${tip}" 2>/dev/null)" && [[ -f "${critic}" ]] \
            && python3 -I -c 'import os, sys; sys.exit(int(os.path.getmtime(sys.argv[1])) > int(sys.argv[2]))' "${critic}" "${ct}" \
            || critic=""
        fi
      fi
      # origin first: its delete can fail (the lease, a protected branch), and the local state must
      # then stay for the next run.
      [[ -z "${rtip}" ]] || git -C "${PROJECT_DIR}" push -q --force-with-lease="refs/heads/${b}:${rtip}" origin --delete "${b}" \
        || die "board-pr: cannot delete ${b} on origin"
      if [[ -e "${wt}" ]]; then
        why="$(git -C "${PROJECT_DIR}" worktree remove "${wt}" 2>&1)" || die "board-pr: cannot remove ${wt}: ${why%%$'\n'*}"
      fi
      git -C "${PROJECT_DIR}" worktree prune
      ! git -C "${PROJECT_DIR}" show-ref -q --verify "refs/heads/${b}" || git -C "${PROJECT_DIR}" branch -q -D "${b}"
      if [[ -n "${critic}" ]]; then
        rm -f "${critic}"
        echo "removed ${wt}, ${b} and .swarm/${name#*-}/critic.json"
      else
        echo "removed ${wt} and ${b}"
      fi ;;
  esac
}

# keys_only <path> — true when the edit to the tracked file <path> changes only SET_FM_KEYS lines of
# its front matter (an older swarm.sh wrote its keys there).
keys_only() {
  # shellcheck disable=SC2016 # $0 is awk's
  local rest='/^---$/ { n++ } n == 1 && match($0, /^[a-z_]+:/) && index(keys, " " substr($0, 1, RLENGTH - 1) " ") { next } { print }'
  cmp -s <(git -C "${PROJECT_DIR}" show "HEAD:$1" | awk -v keys=" ${SET_FM_KEYS} " "${rest}") \
    <(awk -v keys=" ${SET_FM_KEYS} " "${rest}" "${PROJECT_DIR}/$1")
}

# key_moves <path> [given] — each SET_FM_KEYS key of the story or epic <path> whose value, read
# through its state (so a value swarm.sh wrote after the edit wins), differs from HEAD's, as
# <key><tab><value> lines: what keys_to_state moves. When the incoming commits change the file's
# status or prs, those two are left out: an older swarm.sh's status write gives way to theirs (a merged
# PR's status: done), so checking the file out drops it. With given, it prints instead each of those
# two whose uncommitted value in the file the checkout drops for a different incoming one, as
# <key><tab><value><tab><incoming value>, an empty one as (none); none when the incoming status is
# done over a review, building or held status, the finish an older swarm.sh's status write waited on.
key_moves() {
  local f="${PROJECT_DIR}/$1" head up="" k v u skip=""
  head="$(git -C "${PROJECT_DIR}" show "HEAD:$1")"
  if up="$(git -C "${PROJECT_DIR}" show "@{upstream}:$1" 2>/dev/null)"; then
    for k in status prs; do
      [[ "$(get_fm - "${k}" <<< "${up}")" == "$(get_fm - "${k}" <<< "${head}")" ]] || skip=" status prs "
    done
  fi
  if [[ -n "${2:-}" ]]; then
    [[ "$(get_fm - status <<< "${up}")" != "done" || " review building held " != *" $(get_fm - status < "${f}") "* ]] || return 0   # loose-match: ok space-padded, so a whole word
    for k in ${skip}; do
      v="$(get_fm - "${k}" < "${f}")"; u="$(get_fm - "${k}" <<< "${up}")"
      [[ "${v}" == "$(get_fm - "${k}" <<< "${head}")" || "${v}" == "${u}" ]] \
        || printf '%s\t%s\t%s\n' "${k}" "${v:-(none)}" "${u:-(none)}"
    done
    return 0
  fi
  for k in ${SET_FM_KEYS}; do
    [[ "${skip}" != *" ${k} "* ]] || continue
    v="$(get_fm "${f}" "${k}")"
    [[ "${v}" == "$(get_fm - "${k}" <<< "${head}")" ]] || printf '%s\t%s\n' "${k}" "${v}"
  done
}

# keys_meet_base <path> — true when the incoming commits keep the story or epic <path> and change its
# depends_on, or set a key key_moves would move (never status or prs, which give way) to another value
# than the one moved: moved to its state, the old values would read over the new ones (a status
# flipped to ready over a new dependency). The same value on both sides goes through.
keys_meet_base() {
  local k v u head up
  up="$(git -C "${PROJECT_DIR}" show "@{upstream}:$1" 2>/dev/null)" || return 1
  head="$(git -C "${PROJECT_DIR}" show "HEAD:$1")"
  [[ "$(get_fm - depends_on <<< "${up}")" == "$(get_fm - depends_on <<< "${head}")" ]] || return 0
  while IFS=$'\t' read -r k v; do
    u="$(get_fm - "${k}" <<< "${up}")"
    [[ "${u}" == "$(get_fm - "${k}" <<< "${head}")" || "${u}" == "${v}" ]] || return 0
  done < <(key_moves "$1")
  return 1
}

# keys_to_state <path> — for the story or epic <path>, whose unstaged edit is keys_only: move each
# key_moves value into its state, with HEAD's value as its base, and check the file out, so fm reads it
# as before. Fails when a step does; the caller puts the file and its state back.
keys_to_state() {
  local f="${PROJECT_DIR}/$1" k v pairs=()
  while IFS=$'\t' read -r k v; do pairs+=("${k}" "${v}"); done < <(key_moves "$1")
  git -C "${PROJECT_DIR}" checkout -q -- "$1" || return 1
  [[ ${#pairs[@]} -eq 0 ]] || (state_set "${f}" "${pairs[@]}") || return 1
  if [[ ${#pairs[@]} -gt 0 ]]; then
    echo "reconcile: $1 changed only swarm.sh's own keys; they are in its board state now, and the file is checked out"
  else
    echo "reconcile: $1 changed only swarm.sh's own keys, which the pull replaces; the file is checked out"
  fi
}

# PULL_STOP: the outcome of the last pull-failed incident, kept until a pull goes through, so a stop
# that lasts across reconciles is logged once.
PULL_STOP="${PROJECT_DIR}/.swarm/pull-failed"

# blob_of <file> — the id of <file>'s bytes, written to git's object store, or - when there is no file.
blob_of() { if [[ -f "$1" ]]; then git -C "${PROJECT_DIR}" hash-object -w --no-filters -- "$1"; else echo -; fi; }

# put_back <file> <blob>... — write each <file> back from its <blob> in git's object store, or remove it
# for -: what pull_board_repo changed before a pull that failed.
put_back() {
  while [[ $# -gt 1 ]]; do
    if [[ "$2" == - ]]; then rm -f "$1"; else git -C "${PROJECT_DIR}" cat-file blob "$2" > "$1"; fi
    shift 2
  done
}

# board_story <path> — the slug when <path> (from the project's root) is one story file on the board;
# nothing for any other path, or for more than one.
board_story() {
  local f="${PROJECT_DIR}/$1"
  f="${f#"${BOARD}/stories/"}"
  [[ "${f}" != "${PROJECT_DIR}/$1" && "${f}" == *.md && "${f}" != *[/[:space:]]* && "${f}" != README.md ]] || return 0
  echo "${f%.md}"
}

# pull_board_repo — pull the main checkout fast-forward, touching no edit. Once it has fetched, it
# succeeds, touching nothing, when there is nothing to pull (HEAD has every upstream commit). It
# stops, touching nothing, when it cannot fetch, the pull cannot fast-forward (local commits), or a
# tracked file the incoming commits change is changed here too, staged or not: that stop names those
# files and logs an incident, pull-failed: <files>, once while the same stop lasts (PULL_STOP). A
# story or epic among them whose edit is only to swarm.sh's own keys does not stop it: before the
# merge it moves those keys into board state (keys_to_state), unless the incoming commits change its
# depends_on or set those keys to other values (keys_meet_base), which stops it as a changed file
# does. Once the pull is in, it names each status or prs of such a file that gave way to a different
# incoming value, on stdout and in an incident, key-dropped: <file> <key>: <ours> -> <theirs>, with slug=
# when <file> is a story (board_story), as a pull-failed incident has when it names one story file and nothing else. It also
# removes each untracked board file whose bytes are already the incoming one's, which the pull brings
# back. If the merge then fails (git refuses it: another untracked file it would overwrite), it puts
# each of those changes back (put_back), so a failed pull changes nothing. A changed file the incoming
# commits leave alone stays as it is through the pull. On failure PULL_WHY says why and what to do
# before reconcile runs again.
PULL_WHY=""
pull_board_repo() {
  local incoming line p b o k v u stop="" meet="" given="" board other out keys=() undo=()
  git -C "${PROJECT_DIR}" fetch -q || { PULL_WHY="cannot fetch; pull it by hand"; return 1; }
  ! git -C "${PROJECT_DIR}" merge-base --is-ancestor '@{upstream}' HEAD || return 0
  if ! git -C "${PROJECT_DIR}" merge-base --is-ancestor HEAD '@{upstream}'; then
    PULL_WHY="it has commits the base does not ($(git -C "${PROJECT_DIR}" log --format=%h '@{upstream}..HEAD' | paste -sd' ' -)), so it cannot fast-forward; pull it by hand"
    return 1
  fi
  incoming="$(git -C "${PROJECT_DIR}" diff --name-only --no-renames HEAD '@{upstream}')"
  while IFS= read -r line; do
    p="${line:3}"
    grep -qxF -- "${p}" <<< "${incoming}" || continue   # the pull leaves it alone
    if [[ "${line:0:2}" == " M" && ( "${PROJECT_DIR}/${p}" == "${BOARD}/stories/"* || "${PROJECT_DIR}/${p}" == "${BOARD}/epics/"* ) ]] \
      && keys_only "${p}"; then
      if keys_meet_base "${p}"; then
        meet+="${meet:+ }${p}"
      else
        keys+=("${p}"); given+="$(key_moves "${p}" given | sed "s|^|${p}"$'\t'"|")"$'\n'
      fi
    else
      stop+="${stop:+$'\n'}${p}"
    fi
  done < <(git -C "${PROJECT_DIR}" status --porcelain --untracked-files=no)
  if [[ -n "${stop}${meet}" ]]; then
    o="pull-failed: $(paste -sd' ' - <<< "${stop}")${stop:+${meet:+ }}${meet}"
    if [[ "$(cat "${PULL_STOP}" 2>/dev/null)" != "${o}" ]]; then
      record_incident - "${o}" "$(board_story "${o#pull-failed: }")"
      { printf '%s\n' "${o}" > "${PULL_STOP}"; } 2>/dev/null || true
    fi
    board=""; other=""
    while IFS= read -r p; do
      [[ -n "${p}" ]] || continue
      if in_board "${p}"; then board+="${board:+ }${p}"; else other+="${other:+ }${p}"; fi
    done <<< "${stop}"
    PULL_WHY=""
    [[ -z "${board}" ]] || PULL_WHY="board files are changed here: ${board}; land each edit through swarm.sh board-pr, or check the file out to drop it"
    [[ -z "${other}" ]] || PULL_WHY+="${PULL_WHY:+; }files outside the board are changed here: ${other}; commit or move each change"
    [[ -z "${meet}" ]] || PULL_WHY+="${PULL_WHY:+; }swarm.sh's keys are changed here in ${meet}, and the incoming commits change its depends_on or the same keys; check each file out, and once the pull is in, set its keys again through swarm.sh"
    return 1
  fi
  # From here undo lists each file changed and the blob it was (- for none), for put_back.
  for p in "${keys[@]+"${keys[@]}"}"; do
    state_name "${PROJECT_DIR}/${p}"
    if ! { b="$(blob_of "${PROJECT_DIR}/${p}")" && undo+=("${PROJECT_DIR}/${p}" "${b}") \
      && b="$(blob_of "${STATE_PATH}")" && undo+=("${STATE_PATH}" "${b}") && keys_to_state "${p}"; }; then
      put_back "${undo[@]+"${undo[@]}"}"
      PULL_WHY="cannot move swarm.sh's keys in ${p} into its board state, so every edit stays; fix what the error above names"
      return 1
    fi
  done
  while IFS= read -r p; do
    b="$(git -C "${PROJECT_DIR}" rev-parse -q --verify "@{upstream}:${p}")" || continue
    git -C "${PROJECT_DIR}" cat-file blob "${b}" | cmp -s - "${PROJECT_DIR}/${p}" || continue
    undo+=("${PROJECT_DIR}/${p}" "${b}"); rm "${PROJECT_DIR}/${p}"
  done < <(git -C "${PROJECT_DIR}" ls-files --others --exclude-standard -- "${BOARD}")
  # Fast-forward to the upstream fetched above, which every check here read: a pull would fetch again.
  if ! out="$(git -C "${PROJECT_DIR}" merge -q --ff-only '@{upstream}' 2>&1)"; then
    put_back "${undo[@]+"${undo[@]}"}"
    # shellcheck disable=SC2034 # PULL_WHY is read in another file
    PULL_WHY="git refused the pull ($(tr '\t' ' ' <<< "${out}" | paste -sd' ' -)); fix what it names"
    return 1
  fi
  rm -f "${PULL_STOP}"
  while IFS=$'\t' read -r p k v u; do
    [[ -n "${p}" ]] || continue
    echo "reconcile: ${p}: the pull's ${k}: ${u} replaced your uncommitted ${k}: ${v}; set it again if you meant it"
    record_incident - "key-dropped: ${p} ${k}: ${v} -> ${u}" "$(board_story "${p}")"
  done <<< "${given}"
}

# archive_session <name> — keep a gzip'd copy of <name>'s Claude session log (its newest agents.tsv
# line's session) as .swarm/sessions/<date>-<name>-<session>.jsonl.gz, once per session: Claude Code
# deletes session logs after cleanupPeriodDays. .swarm/ is git-ignored, so the copy stays on this
# machine, readable by its user only; nothing is redacted. An agent with no session (codex) has nothing to keep. A copy that
# fails is reported and never stops the close: the session log itself is untouched.
archive_session() {
  local name session src dir f
  # agents.tsv holds names cut at 32 characters, so a longer name's session is not known: the newest
  # line under its cut may be another agent's that shares it, still running.
  name="$(agent_name "$1")"; [[ "${name}" == "$1" ]] || return 0
  [[ -f "${AGENTS_LOG}" ]] || return 0
  session="$(awk -F'\t' -v n="${name}" 'NF == 7 && $3 == n { s = $7 } END { print s }' "${AGENTS_LOG}" 2>/dev/null || true)"
  [[ -n "${session}" && "${session}" != - ]] || return 0
  dir="${SESSIONS_DIR}"
  for f in "${dir}"/*-"${session}".jsonl.gz; do [[ ! -e "${f}" ]] || return 0; done
  # The binary's _session-log entry (cmd/swarm/session_log.go). With no binary, binary_run's die ends
  # only the $(...); the || true outside it keeps that from stopping a caller under set -e, and src
  # stays empty, so nothing is archived.
  src="$(binary_run _session-log "${CLAUDE_PROJECTS}" "${session}" 2>/dev/null)" || true
  [[ -n "${src}" ]] || return 0
  # Readable by this user only: the copy may hold secrets.
  ( umask 077 && mkdir -p "${dir}" && gzip -c "${src}" > "${dir}/.${session}.tmp" \
    && mv "${dir}/.${session}.tmp" "${dir}/$(date +%F)-${name}-${session}.jsonl.gz" ) \
    || { rm -f "${dir}/.${session}.tmp"; echo "${name}: could not archive session ${session}; its log is still at ${src}" >&2; }
}

# is_close_cause <word> — true for a cause close takes: why the builder stopped. met, stalled and
# bound are attempts; impossible, paused and cleared-on-error are not. CLOSE_CAUSE_WORDS is the one
# list; CLOSE_CAUSES is it as prose, for messages.
CLOSE_CAUSE_WORDS="met impossible stalled bound paused cleared-on-error"
is_close_cause() { [[ "$1" =~ ^[a-z-]+$ && " ${CLOSE_CAUSE_WORDS} " == *" $1 "* ]]; }
CLOSE_CAUSES="${CLOSE_CAUSE_WORDS// /, }"; CLOSE_CAUSES="${CLOSE_CAUSES%, *} or ${CLOSE_CAUSES##*, }"
# CLOSE_DROP: set by close --drop, which clears a build whose PR is open (close_agent).
CLOSE_DROP=""

# shut_agent <name> — archive <name>'s session log, close what was opened for it (close_panes) and
# remove its ZDOTDIR (clean_env's), unless its pane could not be closed (CLOSE_PANE_KEPT). close_agent
# and step_up both end a builder this way, and each checks CLOSE_PANE_KEPT after.
shut_agent() {
  # One builder, two names: herdr's (agent_name, cut at 32 characters), which failed_build and
  # retire_agent map to, and the pane record's full slug (start_agent's pane name), which close_panes
  # matches. Passing close_panes the cut name would leave a long slug's pane open.
  close_panes "$1"
  # Kept while its pane is (close_pane could not close it, or close refused it): the agent may still
  # be using it, and the session and ZDOTDIR under the cut name may be another live agent's.
  [[ -z "${CLOSE_PANE_KEPT}" ]] || return 0
  archive_session "$1"
  rm -rf "${PROJECT_DIR}/.swarm/zdotdir/$(agent_name "$1")"
}

# NOT_CLOSED: what a close prints when the builder's pane could not be closed (<name> is the name).
NOT_CLOSED="not closed: <name>'s pane is still open, so nothing was counted or cleared; close it again once herdr answers"

# keep_build <slug> <cause> <urls> <heads> — a bare close of a story's builder whose PRs <urls> are
# open (<heads> their head SHAs, - for one gh did not give). A give-up's PR may be red or unreviewed:
# its heads' checks (heads_green, read fresh) and review (review_pass) are read once, and what has not
# passed goes in the note. The story then goes in review with those PRs as review puts it
# (review_state), or is held as review holds it, with kept: <date> <close> (<note>) so nothing takes it
# for reviewed: waiting_on_user and lead_queue list it as kept, never merge, and review clears the
# line. It is logged as kept, never review, so no report counts a give-up as a hand-off. The state is
# written before the builder closes (shut_agent), so a state_set that dies leaves the builder open;
# when the pane could not be closed, the state goes back to ready (NOT_CLOSED). The worktree and
# branches stay, and nothing is counted.
keep_build() {
  local f="${BOARD}/stories/$1.md" head rc=0 reviewed=1 note="" money=""
  mkdir -p "${LEAD_DIR}"   # heads_green records a green head beside LEAD_GREEN
  # shellcheck disable=SC2086 # one URL per word
  LEAD_FRESH=1 heads_green $3 || rc=$?
  case "${rc}" in 0) ;; 2) note="checks not read" ;; *) note="not green" ;; esac
  for head in $4; do [[ "${head}" != - ]] && review_pass "$1" "${head}" || reviewed=0; done
  [[ ${reviewed} == 1 ]] || note="${note:+${note}, }not reviewed"
  # shellcheck disable=SC2086 # one URL per word
  review_state "${f}" "$(date +%F) close${2:+ $2}${note:+ (${note})}" $3
  shut_agent "$1"
  if [[ -n "${CLOSE_PANE_KEPT}" ]]; then
    state_set "${f}" status ready prs "" held_by "" kept ""
    [[ -n "${CLOSE_REFUSED}" ]] || echo "${NOT_CLOSED/<name>/$1}"
    return 0
  fi
  record_event kept "$1" "ok ($3${note:+; ${note}})"
  if [[ -n "${REVIEW_HELD}" ]]; then
    # A parent that costs money waits on the user's merge (money_walk), as mark_review says.
    [[ -z "$(money_walk "${REVIEW_HELD}")" ]] || money=" (costs money)"
    echo "kept${note:+ (${note})}: $1's PR $3, its branch story/$1 and its worktree stay, and nothing was counted or cleared; held: it waits for ${REVIEW_HELD}${money} to merge, as review holds it. swarm.sh close $1 ${2:+$2 }--drop closes the PR and clears the build"
    return 0
  fi
  echo "kept${note:+ (${note})}: $1 is in review with its PR $3, its branch story/$1 and its worktree, and nothing was counted or cleared; it is not offered to merge until swarm.sh review $1 $3 marks it reviewed. swarm.sh close $1 ${2:+$2 }--drop closes the PR and sends the story back to ready"
}

# back_to_ready <slug> — a story in review that --drop clears goes back to ready, its PRs no longer
# its. Called once the close's hold or count is written, so a step that fails first leaves it in review.
back_to_ready() {
  local f="${BOARD}/stories/$1.md"
  [[ "$(fm "${f}" status)" != review ]] || state_set "${f}" status ready prs "" kept ""
}

# conductor_busy <conductor> — succeed, with BUSY_WHY saying why, when closing <conductor> now could
# cut its work short, else fail with BUSY_WHY empty. Its state is session_state's over close_lists'
# Claude Code list, under herdr's name for it (agent_name cuts it at 32 characters), or herdr's status
# where herdr answers for it or Claude Code no longer lists its session. It is busy in any state but a
# finished one (idle, herdr's idle or done, a busy turn stopped on an API error (api_stopped), whose
# exit is this close, or no agent under the name in a list herdr gave), each refusal naming the state;
# an unreadable state is refused too (fail closed). With merge = agent it is also busy while its epic's
# Finish PR (swarm.sh finish <epic>, on board/finish-<epic>) is open, whose swarm.sh merge --board may
# be running in its pane, where a close would kill it. A list of that branch's PRs gh could not give
# says so: whether such a merge runs is not known (fail closed). With merge = human no conductor's pane
# merges a board PR (merge_caller), so gh is not asked. The backlog conductor finishes no epic, and a
# board outside the project's repo, or a project with no origin, opens no Finish PR.
BUSY_WHY=""
conductor_busy() {
  local state pane epic origin prs open head n
  # Over the close's own lists (close_lists, which close_panes then keeps: CLOSE_KEEP_READ), so the
  # close reads Claude Code's list once. A session that list does not have (none recorded, or gone)
  # reads herdr's status from CLOSE_AGENTS, empty when herdr gave no list, as agent_status was.
  # Never in a subshell, or the lists it reads are lost to the close: it sets BUSY_WHY instead of
  # printing.
  BUSY_WHY=""; close_lists; CLOSE_KEEP_READ=1
  n="$(agent_name "$1")"; state="$(session_state "${n}" "${CLOSE_CLAUDE}" </dev/null)"
  [[ "${state}" != herdr && "${state}" != gone ]] || state="herdr:$(awk -v n="${n}" '$3 == n { print $2; exit }' <<< "${CLOSE_AGENTS}")"
  if [[ "${state}" == busy ]]; then pane="$(agent_field "${n}" pane_id)"; ! api_stopped "${n}" "${pane}" || state=stopped; fi
  # Busy with only its own swarm.sh waits live, which herdr reads done or idle (between_turns): its turn has ended.
  if [[ "${state}" == busy ]] && between_turns "${n}" "$(awk -v n="${n}" '$3 == n { print $2; exit }' <<< "${CLOSE_AGENTS}")"; then state=between; fi
  # Only a finished state lets the close go on, as live_agents keeps every other: idle, herdr's idle or
  # done, a turn stopped on an API error, between turns, or no agent under the name in a list herdr gave.
  case "${state}" in
    idle|stopped|between|herdr:idle|herdr:done) ;;
    herdr:) [[ -n "${CLOSE_AGENTS_OK}" ]] \
              || { BUSY_WHY="could not have its state read (herdr gave no agent list), so whether it is working is not known"; return 0; } ;;
    busy|herdr:working) BUSY_WHY="is working"; return 0 ;;
    unknown) BUSY_WHY="could not have its state read (Claude Code's agent list failed), so whether it is working is not known"; return 0 ;;
    *) BUSY_WHY="is ${state#herdr:}, not idle"; return 0 ;;
  esac
  # Only with merge = agent does a conductor's pane merge a board PR (merge_caller): with merge = human
  # its Finish PR waits on the user, and no merge of it runs there.
  # shellcheck disable=SC2154 # assigned in another file
  [[ "${CFG_merge}" == agent ]] || return 1
  epic="$(conduct_epic "$1")"
  [[ "${epic}" != backlog && ${BOARD_IN_REPO} == 1 ]] || return 1
  origin="$(git -C "${PROJECT_DIR}" remote get-url origin 2>/dev/null)" || return 1
  head="board/finish-${epic}"
  if ! prs="$(gh pr list -R "${origin}" --head "${head}" --state all --json url,state,headRefName 2>/dev/null)" \
     || ! open="$(SWARM_HEAD="${head}" json "' '.join(p['url'] for p in d if p.get('headRefName') == e['SWARM_HEAD'] and p['state'] == 'OPEN')" <<< "${prs}")"; then
    BUSY_WHY="could not have its Finish PR read (gh could not list the PRs on ${head}), so whether a swarm.sh merge --board of it still runs in its pane is not known"; return 0
  fi
  [[ -n "${open}" ]] || return 1
  BUSY_WHY="has its Finish PR ${open} open, and the swarm.sh merge --board that lands it may be running in its pane"
  return 0
}

# unpushed_work <slug> — succeed, printing what would be lost, when clearing <slug>'s build
# (clear_build) would delete work origin does not have: commits on story/<slug>, or on its worktree's
# HEAD, that no branch on origin reaches, tracked files changed in the worktree, staged or not, or
# new files in it not added to git, each file counted, leaving out what .gitignore covers. Origin's branches are read from origin itself (ls-remote), never the
# clone's remote-tracking refs, which can name a branch origin no longer has. Any branch whose tip this
# clone lacks (origin's main moved on since the last fetch, a merge GitHub made on story/<slug>, a
# stacked child's or a step-up's branch pushed from another clone) may still reach those commits, so
# when the count is not 0 every such branch is fetched, not story/<slug> alone, and it counts
# again; a close with nothing unpushed in a clone that is current fetches nothing. When origin or the
# worktree cannot be read, or that fetch fails, what is pushed is not known, and it succeeds too (fail
# closed). It fails when nothing would be lost, or the story's repo is not found (clear_build then
# clears nothing).
unpushed_work() {
  local slug="$1" src wt tips="" head heads refs n=0 dirty=0 new=0 st
  src="$(repo_dir "$(fm_gone "${BOARD}/stories/$1.md" repo)")" || return 1
  wt="$(worktree_for "${src}" "${slug}")"
  ! head="$(git -C "${src}" rev-parse -q --verify "refs/heads/story/${slug}")" || tips="${head}"
  if [[ -d "${wt}" ]]; then
    if ! head="$(git -C "${wt}" rev-parse -q --verify HEAD)" \
       || ! st="$(git -C "${wt}" status --porcelain --untracked-files=all)"; then
      echo "its worktree could not be read by git"; return 0
    fi
    # status lists an untracked file as "?? <path>" and leaves out an ignored one (no --ignored).
    tips+=" ${head}"; new="$(grep -c '^??' <<< "${st}" || true)"; dirty="$(grep -c '^[^?]' <<< "${st}" || true)"
  fi
  if [[ -n "${tips# }" ]]; then
    heads="$(git -C "${src}" ls-remote --heads origin 2>/dev/null)" \
      || { echo "origin's branches could not be read, so whether its commits are pushed is not known"; return 0; }
    n="$(unpushed_count "${src}" "${tips}" "${heads}")" \
      || { echo "git could not count its commits against origin's"; return 0; }
    if [[ "${n}" != 0 ]]; then
      refs="$(missing_heads "${src}" "${heads}")"
      if [[ -n "${refs}" ]]; then
        # shellcheck disable=SC2086 # one ref per word
        git -C "${src}" fetch -q origin ${refs} 2>/dev/null \
          || { echo "origin's branches this clone lacks could not be fetched, so whether its commits are pushed is not known"; return 0; }
        n="$(unpushed_count "${src}" "${tips}" "${heads}")" \
          || { echo "git could not count its commits against origin's"; return 0; }
      fi
    fi
  fi
  [[ "${n}" != 0 || "${dirty}" != 0 || "${new}" != 0 ]] || return 1
  echo "${n} commit(s) origin does not have, ${dirty} tracked file(s) changed and not committed, ${new} new file(s) not added"
}

# unpushed_count <repo> <tips> <heads> — how many commits <tips> (SHAs) reach that none of <heads>
# (ls-remote's lines) does, over the heads <repo> has: rev-list cannot name a commit it lacks.
unpushed_count() {
  local have
  have="$(awk 'NF { print $1 }' <<< "$3" | git -C "$1" cat-file --batch-check | awk '$2 == "commit" { print "^" $1 }')"
  # shellcheck disable=SC2086 # one SHA per word
  printf '%s\n' $2 ${have} | git -C "$1" rev-list --count --stdin
}

# missing_heads <repo> <heads> — the refs of <heads> (ls-remote's lines) whose tip <repo> lacks, one
# per line.
missing_heads() {
  awk 'NR == FNR { if ($2 == "missing") m[$1]; next } ($1 in m) { print $2 }' \
    <(awk 'NF { print $1 }' <<< "$2" | git -C "$1" cat-file --batch-check) - <<< "$2"
}

# close_cut <name> — the name a close acts on (CLOSE_NAME), as given or the full name its cut stands
# for, and the names a cut shares (CLOSE_SHARED, space-separated, empty unless two or more). herdr,
# wait and status print a long name cut at AGENT_NAME_MAX characters (agent_name). A name that long,
# and not itself a name this project's records hold (cut_names), is a cut: with one recorded name
# under it, it stands for that name, and stderr says so; with two or more, it stands for none, and
# the close arm refuses it. A cut that starts with conduct- is mapped or refused so only when a tab
# record has a pane line under one of its names (a builder whose slug starts with conduct-), and is
# otherwise left to close_epic as given. The binary's _close-cut entry (cmd/swarm/close_cut.go)
# decides. Never in a subshell, or its two answers are lost.
CLOSE_NAME=""; CLOSE_SHARED=""
close_cut() {
  local out
  CLOSE_NAME="$1"; CLOSE_SHARED=""
  # Two lines, the name and the shared names; the dot keeps a newline the name ends with.
  out="$(binary_run _close-cut "$1" && echo .)" || die "close: the names recorded under $1 could not be read"
  out="${out%$'\n.'}"
  # shellcheck disable=SC2034 # read by the close arm in bin/swarm.sh
  CLOSE_SHARED="${out##*$'\n'}"
  # shellcheck disable=SC2034 # read by the close arm and the event line in bin/swarm.sh
  CLOSE_NAME="${out%$'\n'*}"
  return 0
}

# close_agent <name> [cause] — close what was opened for <name> (shut_agent).
# A conductor (conduct-<name>, no story of that name) that conductor_busy finds busy is refused before
# anything closes, the refusal naming why (BUSY_WHY).
# A close that would end a failed build whose PR is still open closes the builder alone and puts the
# story in review with that PR (keep_build); impossible, paused and cleared-on-error, which would hand
# the story on, are refused instead. Only with CLOSE_DROP set (close --drop) does it go on to clear
# the build, printing what it dropped (clear_build). A bare impossible close whose PRs failed_build
# did not list is refused, since its clear_build would delete story/<name> on origin and so close
# any PR still open there, and so is any impossible close while a PR merged or is merging.
# An unknown cause is refused before anything closes, and so, with goal on, is a missing one while
# <name>'s story is still ready (its builder is giving up), and so is impossible for a story that
# cannot be handed on (impossible_refused). A close that ends a failed build (failed_build, decided
# before anything closes, while the builder can still be found) then clears the attempt away
# (clear_build), so the next build starts fresh. With no cause, met, stalled or bound it first raises
# the story's attempts: by one, and when that build was escalate, the story becomes the lead's
# (escalate_story), unless the story is under the lead's hold (under_lead_hold): then the close is a pause,
# with no attempt, no idle-no-pr incident and no step-up, and needs no cause with goal on.
# impossible, paused and cleared-on-error count nothing. impossible makes the story
# the lead's (impossible_story) whether or not there was a build to clear; paused and cleared-on-error
# hold it for the lead (held_story) when the close ends a build. A close that ends a build with no
# open or merged PR on story/<name> logs an idle-no-pr incident (record_incident, its slug= <name>), the one place it is logged, unless
# the builder did not stop of itself (stalled, paused or cleared-on-error) or handed it on (impossible);
# with escalate_ladder set, that close then steps the build up (ladder_step no-pr) instead, if it can.
# Before any of that clears a build, once the pane has closed, work origin does not have (unpushed_work)
# keeps the worktree and branch: stderr names them and what is unpushed, and nothing is counted, held,
# handed on or cleared.
close_agent() {
  local cause="${2:-}" f="${BOARD}/stories/$1.md" prs counted=0 n why rc open="" heads="" lost src lead=""
  # The message never repeats the word: main logs a die's first line.
  [[ -z "${cause}" ]] || is_close_cause "${cause}" \
    || die "close: the cause must be ${CLOSE_CAUSES} (swarm.sh close <name> [cause])"
  if [[ "$1" == conduct-* && ! -f "${f}" ]] && conductor_busy "$1"; then
    die "close: $1 ${BUSY_WHY}, so nothing was closed: close it again once it is idle and no Finish PR of its is open. A swarm.sh merge --board that lands its Finish PR closes $1 itself, once that merge has exited and $1 is idle, as this close was tried"
  fi
  # shellcheck disable=SC2154 # assigned in another file
  [[ -n "${cause}" || "${CFG_goal}" == off || ! -f "${f}" || "$(fm "${f}" status)" != ready ]] || under_lead_hold "$1" close \
    || die "close: with goal on, $1's story is still ready, so say why its builder stopped: swarm.sh close $1 <cause>, the cause one of ${CLOSE_CAUSES}"
  if [[ "${cause}" == impossible ]] && why="$(impossible_refused "$1")"; then
    die "close: $1 cannot be closed impossible, because ${why}; nothing was closed"
  fi
  rc=0; prs="$(failed_build "$1")" || rc=$?
  if [[ ${rc} == 0 ]]; then
    counted=1
    # The open PRs' URLs, then their heads, on two lines. A list that cannot be read keeps
    # everything: nothing has closed yet.
    [[ -n "${CLOSE_DROP}" ]] || open="$(json "' '.join(p['url'] for p in d if p['state'] == 'OPEN') + '\n' + ' '.join(p.get('headRefOid') or '-' for p in d if p['state'] == 'OPEN')" <<< "${prs}")" \
      || die "close: $1's PR list could not be read, so nothing was closed or counted"
    heads="${open#*$'\n'}"; open="${open%%$'\n'*}"
  elif [[ "${cause}" == impossible && ${rc} == "${BUILD_MERGING}" ]]; then
    die "close: a PR on story/$1 merged or is merging (auto-merge set), so $1 cannot be closed impossible: clearing its build would delete the branch under that PR; nothing was closed"
  elif [[ "${cause}" == impossible && -z "${CLOSE_DROP}" ]]; then
    # Clearing the build would delete story/$1 on origin, which closes any PR still open on it.
    die "close: $1's PRs were not listed (no builder open, or gh could not list them), so a PR may be open: swarm.sh close $1 impossible --drop clears its build anyway; nothing was closed"
  fi
  if [[ -n "${open}" ]]; then
    [[ ! "${cause}" =~ ^(impossible|paused|cleared-on-error)$ ]] \
      || die "close: $1's PR ${open} is open, and a ${cause} close hands the story to the lead and clears its build, closing that PR: run swarm.sh close $1 ${cause} --drop for that, or close it with no cause (met, stalled or bound with goal on) to keep the PR in review; nothing was closed"
    keep_build "$1" "${cause}" "${open}" "${heads}"
    return 0
  fi
  # Under the lead's hold (under_lead_hold), a close that ends a build with no cause or a counted one pauses
  # it: no idle-no-pr incident, no step-up and no attempt (below).
  if [[ ${counted} == 1 && ! "${cause}" =~ ^(impossible|paused|cleared-on-error)$ ]] && under_lead_hold "$1" close; then lead=1; fi
  if [[ ${counted} == 1 && -z "${lead}" ]]; then
    if [[ ! "${cause}" =~ ^(stalled|paused|cleared-on-error|impossible)$ && "$(json "any(p['state'] != 'CLOSED' for p in d)" <<< "${prs}")" != True ]]; then
      record_incident "$1" "idle-no-pr: closed (${cause:-no cause}) with no open or merged PR on story/$1" "$1"
      # With the ladder on, the next model takes the build over instead: no attempt, nothing cleared.
      # A step-up that failed partway closed the builder already: nothing more is done here.
      # main logs no close then (stepped_up_since): the escalate line ends the stepped-up build.
      rc=0; ladder_step "$1" no-pr || rc=$?
      [[ ${rc} != 0 ]] || return 0
      [[ ${rc} != "${STEP_UP_PARTWAY}" ]] || die "close: $1's step-up failed partway, after its builder was closed, so nothing more was closed or counted; wait --lead tells the lead, so leave $1 alone"
      [[ ${rc} != "${STEP_UP_BUSY}" ]] || die "close: another step-up or a restart of $1 is running and may be starting its next builder, so nothing was closed or counted: wait on $1, then close it if it still needs closing"
    fi
  fi
  shut_agent "$1"
  # Its pane could not be closed (close_pane said why): the builder may still be working in its
  # worktree, so nothing is counted, held, handed on or cleared.
  if [[ -n "${CLOSE_PANE_KEPT}" ]]; then
    [[ -n "${CLOSE_REFUSED}" ]] || echo "${NOT_CLOSED/<name>/$1}"   # a refusal said why (close_panes)
    return 0
  fi
  # Each path below that clears the build (clear_build) first checks for work origin does not have,
  # once the builder has stopped: with any, the worktree and branch stay and only the pane closed.
  if [[ "${cause}" == impossible || ${counted} == 1 ]] && lost="$(unpushed_work "$1")"; then
    src="$(repo_dir "$(fm_gone "${f}" repo)")"
    # restart_build starts only a ready story's builder with no hold (held_by:), so only that one is told to.
    why=""
    [[ "$(fm "${f}" status)" != ready || -n "$(get_fm "${f}" held_by)" ]] || why=", and swarm.sh restart $1 starts its builder there again"
    echo "swarm: $1: kept its worktree $(worktree_for "${src}" "$1") and branch story/$1 in ${src}: ${lost}. So this close closed its pane only, and nothing was counted, held, handed on or cleared. Push the work${why}, or remove the worktree and branch by hand once the work is not wanted" >&2
    return 0
  fi
  if [[ -n "${lead}" ]]; then
    back_to_ready "$1"
    clear_build "$1" "the build of $1 stopped under the lead's hold (${LEAD_HOLD_WHY}), which is not an attempt" "${prs}"
    echo "paused: $1 is held by the lead (${LEAD_HOLD_WHY}), so this close counted no attempt and started no step-up; swarm.sh hold --release $1 lets a conductor start it again"
    return 0
  fi
  if [[ "${cause}" == impossible ]]; then
    # With --drop, the build is cleared even when failed_build declined (a builder gone, gh down),
    # so the story builds again after reset; only PRs failed_build listed are closed.
    # Handed on first, for the same reason as a hold below.
    impossible_story "$1" "${prs}" "${counted}"
    clear_build "$1" "the build of $1 stopped (impossible), which is not an attempt" "${prs:-[]}"
    return 0
  fi
  case "${cause}" in paused|cleared-on-error)
    # Held, its build cleared so it builds again once the hold is lifted, when the close ends a build
    # (counted). A story whose PR merged or is merging, or whose PRs gh could not list, is left as it was, and for a story
    # an agent builds the close says so (not held:).
    # The hold first: a block that cannot be written dies with the build still there, so the story is
    # not left ready with its build cleared for the next conductor to start again.
    if [[ ${counted} == 1 ]]; then
      held_story "$1" "${cause}" "${prs:-[]}"
      back_to_ready "$1"
      clear_build "$1" "the build of $1 stopped (${cause}), which is not an attempt" "${prs:-[]}"
    elif ! impossible_refused "$1" >/dev/null; then
      echo "not held: $1 (${cause}) ended no build here (no builder open, a PR merged or merging, or gh could not list its PRs), so its story is as it was: list it for the lead and do not start it again"
    fi
    return 0 ;;
  esac
  if [[ ${counted} != 1 ]]; then
    [[ -z "${CLOSE_DROP}" || ! -f "${f}" ]] \
      || echo "not dropped: $1 has no build this close can drop (it is neither ready nor in review or held with a PR open, its builder is closed with no PR open, a PR merged or is merging, or gh could not list its PRs)"
    return 0
  fi
  n="$(get_fm "${f}" attempts)"
  # Checked before the arithmetic, which would evaluate it.
  [[ "${n}" =~ ^(0|[1-9][0-9]*)?$ ]] \
    || { echo "swarm: ${f}: attempts must be a non-negative whole number, not '${n}'; this failed build is not counted or cleared" >&2; return 0; }
  n=$((${n:-0} + 1))
  set_fm "${f}" attempts "${n}"
  back_to_ready "$1"
  clear_build "$1" "attempt ${n} at $1 failed" "${prs}"
  escalate_story "$1" "${n}" "${prs}"
}

# STEP_UP_TRIGGERS: why a build is handed up the ladder: round STEP_UP_FINDINGS of review findings, CI red
# twice, a stalled builder, or a builder that stopped with no PR. step_trigger says each in prose.
# STEP_UP_FINDINGS: the findings tell since a build started that steps it up (tell_agent; the
# step_up_findings setting); STEP_UP_RED_HEADS: the red heads on its PR that do (ci_red_step). The
# trigger names carry them.
# shellcheck disable=SC2154 # assigned in another file
STEP_UP_FINDINGS="${CFG_step_up_findings}"
STEP_UP_RED_HEADS=2
# TOP_RUNG_FINDINGS: the findings tell since a build reached the ladder's top rung (or started on or above it)
# that holds the story for the lead instead (tell_agent, top_rung_story; the top_rung_rounds setting):
# past the top, only the lead.
# shellcheck disable=SC2034,SC2154 # read in another file; CFG_top_rung_rounds is assigned in another file
TOP_RUNG_FINDINGS="${CFG_top_rung_rounds}"
# STEP_UP_PARTWAY: step-up's exit status when it failed after closing the builder, and only then.
# STEP_UP_BUSY: ladder_step's when another step-up of the story, or a restart, holds its lock: it may be
# starting the next builder, so the caller touches nothing.
STEP_UP_PARTWAY=4
STEP_UP_BUSY=5
STEP_UP_TRIGGERS="findings-${STEP_UP_FINDINGS} ci-red-${STEP_UP_RED_HEADS} stalled no-pr"
step_trigger() {
  case "$1" in
    "findings-${STEP_UP_FINDINGS}") echo "its builder was sent review findings ${STEP_UP_FINDINGS} times" ;;
    "ci-red-${STEP_UP_RED_HEADS}") echo "its PR's CI went red on ${STEP_UP_RED_HEADS} heads" ;;
    stalled) echo "its builder stalled" ;;
    no-pr) echo "its builder stopped with no PR" ;;
  esac
}
# HANDOVER_DIFF_LINES: how much of the diff a handover brief pastes; the builder reads the rest itself.
HANDOVER_DIFF_LINES=400

# step_up <slug> <trigger> [findings] — hand a story's build to escalate_ladder's next model: close its builder
# (its session archived, no attempt counted, its worktree, branch and PR kept) and start the next rung
# (start_rung) in the same worktree with handover_brief. The build is the newest agents.tsv line for
# its agent: a building role on one of LADDER_MODELS. The next rung is the ladder's first model above
# it, run as step_role picks. Refused, with nothing closed, with escalate_ladder empty, at or above its
# top rung, and for a story that is not ready, not an agent's kind, or has no worktree; refused too,
# with no rung started, when the old builder's pane could not be closed. [findings] is a file the brief pastes
# too (tell_agent's). A stalled step-up keeps bg= test= sign= on its marker for its escalate line: as
# wait_agent's agent_stalled read them, passed in SWARM_STALL_READS, when it runs as _step-up (STEP_UP_AUTO);
# else read fresh with stall_reads before the builder is closed, so a 1 can show.
step_up() {
  local slug="$1" trigger="$2" f="${BOARD}/stories/$1.md" last fromrole from to rank role names src wt b reads="" n
  [[ "${trigger}" =~ ^[a-z0-9-]+$ && " ${STEP_UP_TRIGGERS} " == *" ${trigger} "* ]] \
    || die "step-up: the trigger must be one of ${STEP_UP_TRIGGERS// /, } (swarm.sh step-up <slug> <trigger>)"
  [[ -n "${CFG_escalate_ladder}" ]] || die "step-up: escalate_ladder is empty (off), so there is no next model; nothing was closed"
  step_up_story "${slug}"; src="${STEP_SRC}"; wt="$(worktree_for "${src}" "${slug}")"
  last="$(awk -F'\t' -v n="$(agent_name "${slug}")" '$3 == n { l = $2 " " $5 } END { print l }' "${AGENTS_LOG}" 2>/dev/null || true)"
  read -r fromrole from <<< "${last}"
  { [[ -n "${fromrole}" && " ${BUILDER_ROLES} " == *" ${fromrole} "* ]] && rank="$(model_rank "${from}")"; } \
    || die "step-up: ${slug}'s newest agents.tsv line is not a build on one of ${LADDER_MODELS} (${last:-none}); nothing was closed"
  to="$(ladder_next "${from}")" || die "step-up: ${slug}'s builder is on ${from}, at or above escalate_ladder's top rung, so there is no next model; nothing was closed"
  # What start_rung and start_agent would refuse on, before the builder is closed: a role policy no
  # longer knows (one of LEGACY_BUILDER_ROLES), an env: name not set here, an untrusted folder, a /goal,
  # a worktree git cannot read (which exits with git's status: a refusal, not a failure partway).
  role="$(step_role "${fromrole}" "${to}")" || die "step-up: swarm.sh policy could not be read (see above); nothing was closed"
  (binary_run policy "${role}") >/dev/null 2>&1 \
    || die "step-up: ${slug}'s build is ${fromrole}, which steps up as ${role}, a role nothing starts now; nothing was closed"
  names="$(story_env "${f}")" || die "${names}"
  require_trusted "${wt}"; goal_preflight "${slug}" "${src}"; git -C "${wt}" rev-parse --git-dir >/dev/null
  b="${PROJECT_DIR}/.swarm/briefs/${slug}"; mkdir -p "${b%/*}"
  # [findings] kept beside the marker, so start_rung's brief (and a resume's) pastes them. Copied
  # first: a marker is left only by a step-up that got as far as closing the builder.
  rm -f "${b}.findings.md"; [[ -z "${3:-}" ]] || cp "$3" "${b}.findings.md"
  if [[ "${trigger}" == stalled ]]; then
    if [[ -n "${STEP_UP_AUTO:-}" && "${SWARM_STALL_READS:-}" =~ ^bg=[01]\ test=[01]\ sign=[01]$ ]]; then reads="${SWARM_STALL_READS}"
    else n="$(agent_name "${slug}")"; reads="$(stall_reads "${n}" "$(agent_field "${n}" pane_id)")"; fi
  fi
  # Not passed on to the rung: SWARM_* reaches every agent.
  unset SWARM_STALL_READS
  # The marker (step_up_marker): while this swarm.sh runs, the lead's poll reads it as a step-up under way.
  step_up_marker "${b}.step-up" "${trigger} ${from} ${to} ${role}${reads:+ ${reads}}"
  # From here a failure is not a refusal: the old builder is closed. step_up_failed logs it, and
  # ladder_step's _step-up (STEP_UP_AUTO) says so and exits STEP_UP_PARTWAY.
  # shellcheck disable=SC2064 # expand now: the slug is local
  trap "step_up_failed '${slug}'" EXIT
  STEP_UP_CLOSED=""
  # The old builder goes first: the new one takes its name, and start_rung reads the worktree for the
  # brief only once nothing writes to it.
  shut_agent "${slug}"
  if [[ -n "${CLOSE_PANE_KEPT}" ]]; then
    # Its pane could not be closed (close_pane said why), or close refused a live agent under its cut
    # (close_panes said why): the old builder may still be working in the worktree, so no second one
    # starts there. A refusal, not a failure partway: nothing changed.
    trap - EXIT
    rm -f "${b}.step-up" "${b}.findings.md"
    [[ -z "${CLOSE_REFUSED}" ]] || die "step-up: ${slug}'s builder pane was not closed (see above), so nothing was stepped up"
    die "step-up: ${slug}'s builder pane could not be closed, so it may still be working in its worktree; nothing was stepped up"
  fi
  STEP_UP_CLOSED=1
  # The old builder is gone: the marker says so, and a pane herdr lists under its name from here is
  # the new rung's (step_up_closed).
  step_up_marker "${b}.step-up" "${trigger} ${from} ${to} ${role}${reads:+ ${reads}}" closed
  start_rung "${slug}"
}

# step_up_story <slug> — die, naming why, unless <slug>'s story can be stepped up: on the board, ready,
# of a kind an agent builds (agent_kind), not a stacked child held for review (held_by:, which
# build_story never starts again), not under the lead's hold (under_lead_hold), with a worktree, and, as failed_build asks, no PR on story/<slug>
# merged or set to auto-merge (its build is done, not stuck) and gh able to list them. STEP_SRC is its
# repo dir, STEP_PR its open PR's URL, or empty when it has none, and STEP_PRS gh's list of them. Run in the caller's shell, so a
# die is the command's own.
step_up_story() {
  local f="${BOARD}/stories/$1.md" url prs
  [[ "$1" =~ ^[a-z0-9-]+$ && -f "${f}" ]] || die "step-up: no story ${f}"
  [[ "$(fm "${f}" status)" == ready ]] || die "step-up: $1 is not status: ready; nothing was closed"
  agent_kind "$(fm "${f}" kind)" || die "step-up: $1 is kind: $(fm "${f}" kind), which no agent builds; nothing was closed"
  [[ -z "$(get_fm "${f}" held_by)" ]] \
    || die "step-up: $1 is held until its parents merge (held_by:), and is reviewed again, never built again; nothing was closed"
  ! under_lead_hold "$1" step-up || die "step-up: $1 is held by the lead (${LEAD_HOLD_WHY}), so no step-up runs until swarm.sh hold --release $1; nothing was closed"
  STEP_SRC="$(repo_dir "$(fm "${f}" repo)")" || die "step-up: $1: ${STEP_SRC}"
  [[ -d "$(worktree_for "${STEP_SRC}" "$1")" ]] \
    || die "step-up: $1 has no worktree at $(worktree_for "${STEP_SRC}" "$1"), so there is no build to hand on; nothing was closed"
  if ! url="$(git -C "${STEP_SRC}" remote get-url origin 2>/dev/null)" \
     || ! prs="$(gh pr list -R "${url}" --head "story/$1" --state all --json state,url,autoMergeRequest </dev/null 2>/dev/null)" \
     || ! STEP_PR="$(json "next((p['url'] for p in d if p['state'] == 'OPEN'), '')" <<< "${prs}" 2>/dev/null)"; then
    die "step-up: could not list the PRs on story/$1 (git or gh), so nothing was closed"
  fi
  STEP_PRS="${prs}"
  [[ "$(json "any(p['state'] == 'MERGED' or (p['state'] == 'OPEN' and p.get('autoMergeRequest')) for p in d)" <<< "${prs}")" == False ]] \
    || die "step-up: a PR on story/$1 has merged or is set to auto-merge, so its build is done, not stuck; nothing was closed"
}

# step_up_resume <slug> — `step-up --resume`: start the rung a step-up closed the old builder for but
# could not start, from the brief and .step-up marker it wrote, once the story still passes
# step_up_story (a story made kind: lead since gets no agent).
step_up_resume() {
  local slug="$1" rung
  local lock="${PROJECT_DIR}/.swarm/locks/step-up-$1"
  [[ "${slug}" =~ ^[a-z0-9-]+$ && -f "${PROJECT_DIR}/.swarm/briefs/${slug}.step-up" ]] \
    || die "step-up --resume: no step-up of '${slug}' waits to start (no .swarm/briefs/${slug}.step-up)"
  # One step-up of a story at a time (ladder_step's lock): a refused resume leaves the marker as it is.
  step_lock "${lock}" || die "step-up --resume: another step-up of ${slug} is running; nothing was started"
  # The rung read under the lock: a resume that ran between the check above and the lock started it
  # (start_rung removes the marker) and freed the lock, so this one must start no second builder, and
  # nothing failed, so it logs nothing. A marker with an empty first line is no rung to start either.
  rung="$(head -1 "${PROJECT_DIR}/.swarm/briefs/${slug}.step-up" 2>/dev/null)" || rung=""
  [[ -n "${rung}" ]] || { rm -rf "${lock}"; die "step-up --resume: ${slug}'s .swarm/briefs/${slug}.step-up is gone or empty since the check above (a resume that ran meanwhile started the rung); nothing was started"; }
  # Its own pid next, and closed, since a resume only follows a close, so the lead's poll reads the
  # resume as under way from here. From here a refusal is a failed resume too: it logs its
  # step-up:failed line, and the lock goes on any exit.
  step_up_marker "${PROJECT_DIR}/.swarm/briefs/${slug}.step-up" "${rung}" closed
  # shellcheck disable=SC2064 # expand now: the slug and lock are local
  trap "step_up_failed '${slug}'; rm -rf '${lock}'" EXIT
  STEP_UP_CLOSED=1   # the step-up that wrote the marker closed the builder
  STEP_UP_RESUMING=1
  step_up_story "${slug}"
  require_trusted "$(worktree_for "${STEP_SRC}" "${slug}")"; goal_preflight "${slug}" "${STEP_SRC}"
  # start_rung clears the trap once the rung runs.
  start_rung "${slug}"
  rm -rf "${lock}"
}

# step_up_marker <file> <first line> [closed] — write a .step-up marker: <first line> (<trigger> <from>
# <to> <role>, then a stalled one's bg= test= sign=, which start_rung reads), then `pid <n>`, this
# swarm.sh's pid, then `closed` once the old builder is closed. While that process runs, the step-up
# is under way; once it is gone and the marker is still there, the step-up failed (no_agent_lines
# prints `step-up failed:`), and with `closed` a pane herdr lists under the builder's name is the new
# rung's, not the old builder (step_up_closed).
step_up_marker() {
  { printf '%s\npid %s\n' "$2" "$$"; [[ -z "${3:-}" ]] || echo closed; } > "$1.tmp" && mv "$1.tmp" "$1"
}

# step_up_die <slug> <why> <message> — a step-up of <slug> stopped after its builder was closed: log
# `step-up:failed <slug> ok (<why>)`, the line flow reads, then die with <message>. Its .step-up marker
# stays for step-up --resume, and wait --lead tells the lead.
# STEP_UP_CLOSED: set once step_up has closed the old builder (and by a resume, whose step-up did).
# STEP_UP_WHY: the <why> step_up_die logged, which step_up_note names. STEP_UP_RESUMING: set by
# step_up_resume, whose failure step_up_failed notes no conductor (the lead ran it).
STEP_UP_LOGGED=""; STEP_UP_CLOSED=""; STEP_UP_WHY=""; STEP_UP_RESUMING=""
step_up_die() {
  STEP_UP_LOGGED=1; STEP_UP_WHY="$2"; record_event step-up:failed "$1" "ok ($2)"
  die "$3"
}

# start_rung <slug> — start the rung <slug>'s .step-up marker names (<trigger> <from> <to> <role>, and a
# stalled one's bg= test= sign=),
# once the old builder is closed: refuse while the worktree holds a git step it left unfinished (an
# index.lock, a merge, rebase, cherry-pick or revert) or with origin's default branch unread, write
# handover_brief beside the marker (with the step-up's findings.md, when it has one), start <role> on <to> in the worktree with it, then log escalate
# `ok (<trigger>: <from> -> <to>)`, with the marker's bg= test= sign= in its tail, drop the marker and send the /goal its caller's goal_preflight made. start_agent runs with errexit on, so a
# step that fails stops it with that step's own message; then the marker stays and the message says
# to run step-up --resume. The rung has started only once its brief is taken up: an agent start_agent
# recorded before deliver_prompt failed is closed and loses its agents.tsv line, so a resume starts it
# afresh and the rung is on record once.
start_rung() {
  local slug="$1" f="${BOARD}/stories/$1.md" prompt="${PROJECT_DIR}/.swarm/briefs/$1.md" trigger from to role src names epic n rc wt gd p base since errf err late goal="${PREFLIGHT_GOAL}"
  local reads=() rest
  read -r trigger from to role rest < "${prompt%.md}.step-up"
  read -r -a reads <<< "${rest}"
  src="$(repo_dir "$(fm "${f}" repo)")" || die "step-up: ${slug}: ${src}"
  names="$(story_env "${f}")" || die "${names}"
  epic="$(fm "${f}" epic)"
  wt="$(worktree_for "${src}" "${slug}")"
  gd="$(git -C "${wt}" rev-parse --absolute-git-dir)" || step_up_die "${slug}" "worktree unreadable" "step-up: ${slug}: git cannot read the worktree ${wt}; once that is fixed, run swarm.sh step-up --resume ${slug}"
  for p in index.lock MERGE_HEAD rebase-merge rebase-apply CHERRY_PICK_HEAD REVERT_HEAD; do
    [[ ! -e "${gd}/${p}" ]] \
      || step_up_die "${slug}" "git step unfinished: ${p}" "step-up: ${slug}'s ${from} builder is closed, but its worktree ${wt} holds ${gd}/${p}, a git step left unfinished: finish or abort it there, then run swarm.sh step-up --resume ${slug}"
  done
  base="$(base_for "${src}")" \
    || step_up_die "${slug}" "default branch unread" "step-up: ${slug}'s ${from} builder is closed, but origin's default branch could not be read (see above); once it can, run swarm.sh step-up --resume ${slug}"
  handover_brief "${slug}" "${src}" "${base}" "${trigger}" "${from}" "${to}" \
    "$( [[ ! -f "${prompt%.md}.findings.md" ]] || echo "${prompt%.md}.findings.md")" > "${prompt}"
  n="$(wc -l < "${AGENTS_LOG}")"; n=$((n)); since="$(date +%s)"   # before the brief, for send_goal
  # start_agent's stderr goes out as it comes, and a copy tells rung_late whether the brief may have
  # gone out. The copy is read and removed at once, and on a signal before that (step_up's EXIT trap
  # still runs on that exit, 128 + the signal's number).
  errf="$(mktemp)" || step_up_die "${slug}" "mktemp failed" "step-up: ${slug}'s ${from} builder is closed, but mktemp failed, so no ${to} builder was started; run swarm.sh step-up --resume ${slug}"
  # shellcheck disable=SC2064 # expand now: errf is local
  { trap "rm -f '${errf}'; exit 129" HUP; trap "rm -f '${errf}'; exit 130" INT; trap "rm -f '${errf}'; exit 143" TERM; }
  set +e
  { (set -e; start_agent "${epic:-${slug}}" "${slug}" "${wt}" "${role}" "${prompt}" "${slug}" "${names}" "${to}") 2>&1 1>&3 \
      | { tee "${errf}" >&2 || cat >/dev/null; }; rc=${PIPESTATUS[0]}; } 3>&1
  err="$(cat "${errf}")"; rm -f "${errf}"; trap - HUP INT TERM
  set -e
  if { [[ ${rc} -ne 0 ]] || [[ "${err}" == *"herdr did not show the turn start"* ]]; } \
    && awk -F'\t' -v n="${n}" -v a="$(agent_name "${slug}")" 'NR > n && $3 == a { f = 1 } END { exit !f }' "${AGENTS_LOG}"; then
    # Recorded, but its brief may not have been taken up (start_agent failed, or herdr sent it once and
    # deliver_prompt only warned): a slow starter may only need longer than its window, so it is read
    # once more (rung_late) before anything is closed.
    late=0; rung_late "${slug}" "${to}" "${err}" || late=$?
    if [[ ${late} -eq 0 ]]; then
      rc=0
      echo "step-up: ${slug}'s ${to} builder took up its brief after all"
    elif [[ ${late} -eq 2 ]]; then
      step_up_die "${slug}" "start unclear" "step-up: ${slug}'s ${from} builder is closed, and herdr could not say whether the ${to} builder took up its brief; its pane is kept: look at it (herdr agent read $(agent_name "${slug}")) before resuming with swarm.sh step-up --resume ${slug}"
    else
      # Its brief was not taken up: closed (it would sit idle with no brief), and not on record
      # until a resume starts it. A pane already gone is no reason to stop.
      rc=1; shut_agent "${slug}" >/dev/null 2>&1 || true
      if [[ -n "${CLOSE_PANE_KEPT:-}" ]]; then echo "step-up: ${slug}'s ${to} builder's pane could not be closed: look at it (herdr agent read $(agent_name "${slug}")) before resuming; the resume retires an idle agent there and refuses one that works or waits" >&2
      else echo "step-up: ${slug}'s ${to} builder is closed" >&2; fi
      # Its line goes under the lock record_agent appends under, held from the read to the replace, so
      # a line another conductor records meanwhile is kept.
      state_lock "${AGENTS_LOG}.lock"
      { awk -F'\t' -v n="${n}" -v a="$(agent_name "${slug}")" 'NR <= n || $3 != a' "${AGENTS_LOG}" > "${AGENTS_LOG}.tmp" \
          && mv "${AGENTS_LOG}.tmp" "${AGENTS_LOG}"; } || echo "step-up: could not take ${slug}'s unstarted ${to} builder off ${AGENTS_LOG}" >&2
      rm -f "${AGENTS_LOG}.tmp"; state_unlock "${AGENTS_LOG}.lock"
    fi
  fi
  [[ ${rc} -eq 0 ]] \
    || step_up_die "${slug}" "start failed" "step-up: ${slug}'s ${from} builder is closed, but the ${to} builder did not start (see above); its worktree, branch and brief are kept: once that is fixed, run swarm.sh step-up --resume ${slug}"
  # The rung runs: from here nothing is a failed step-up (step_up_failed's trap).
  trap - EXIT
  rm -f "${prompt%.md}.step-up" "${prompt%.md}.findings.md"
  record_event escalate "${slug}" "ok (${trigger}: ${from} -> ${to})" "${reads[@]+"${reads[@]}"}"
  echo "stepped up: ${slug} from ${from} to ${to} (${role}), in ${wt}"
  [[ -n "${goal}" ]] || return 0
  printf '%s\n' "${goal}" > "${prompt%.md}.goal.md"
  # A /goal that does not set is said on its own: the step-up stands.
  set +e
  (set -e; send_goal "${slug}" "${prompt%.md}.goal.md" brief "${since}")
  rc=$?
  set -e
  [[ ${rc} -eq 0 ]] || echo "swarm: ${slug}: stepped up, and its ${to} builder runs, but its /goal did not set (see above): send ${prompt%.md}.goal.md as its /goal by hand" >&2
}

# rung_late <slug> <model> <err> [who] — when start_agent's stderr <err> says the brief may have gone out
# (the tries review_start_failed reads as unclear, start_unclear's words) and the agent was not blocked on a question before
# it, warn that <slug>'s new <model> builder has not shown it took up its brief, and read it by its
# pane once more over SLOW_PROMPT_TIMEOUT_MS (prompt_settle, against a fresh agent: idle, no turn).
# Succeeds when that read finds it working, blocked or past a turn; fails on any other <err>, with no
# pane (gone), or when it is still idle with no turn, and start_rung closes it. Returns 2 when the read
# is unsure (herdr gave no status twice in a row), and start_rung keeps the pane. [who] names the caller
# in its messages: step-up (start_rung's), or restart (restart_settle's), whose pane is never closed here.
rung_late() {
  # shellcheck disable=SC2034 # prompt_settle reads SETTLE_READS
  local SETTLE_READS=$((SLOW_PROMPT_TIMEOUT_MS / 5000)) pane v who="${4:-step-up}"
  case "$3" in
    *agent_blocked*) return 1 ;;
    *"may or may not have the brief"*|*"herdr sent it the brief"*|*"reply to the brief could not be read"*) ;;
    *) return 1 ;;
  esac
  pane="$(agent_field "$(agent_name "$1")" pane_id)"
  [[ -n "${pane}" ]] || return 1
  echo "${who}: warning: $1's $2 builder has not shown it took up its brief; its pane is kept and read again for $((SLOW_PROMPT_TIMEOUT_MS / 1000))s$([[ "${who}" != step-up ]] || echo " before it is closed")" >&2
  v="$(prompt_settle "${pane}" idle -)"
  case "${v}" in
    taken) return 0 ;;
    "again idle") return 1 ;;
  esac
  echo "${who}: $1's $2 builder: ${v#unsure }" >&2
  return 2
}

# step_up_failed <slug> — the exit trap of step_up once the old builder is closed, and of step_up_resume
# once it rewrote the marker: on a failure (the .step-up marker kept for step-up --resume, which also
# keeps step_due from trying this build again), log its step-up:failed line unless step_up_die did, the
# why being the die's message (DIE_FILE, set for a logged command) or the exit status, and note the
# story's conductor (step_up_note) unless it is a resume. A _step-up (STEP_UP_AUTO) then says so and
# exits STEP_UP_PARTWAY; any other keeps its status. One that stopped inside the close with the pane
# still open (STEP_UP_CLOSED unset, CLOSE_PANE_KEPT set) is a refusal: its marker goes, and nothing is
# logged or noted.
step_up_failed() {
  local rc=$? why=""
  [[ ${rc} != 0 ]] || return 0
  if [[ -z "${STEP_UP_CLOSED}" && -n "${CLOSE_PANE_KEPT:-}" ]]; then
    # Stopped inside the close with the pane still open (close_panes died on it): a refusal, as when
    # step_up sees CLOSE_PANE_KEPT itself. The marker goes, and so does the PARTWAY status.
    rm -f "${PROJECT_DIR}/.swarm/briefs/$1.step-up" "${PROJECT_DIR}/.swarm/briefs/$1.findings.md"
    return 0
  fi
  [[ -z "${DIE_FILE}" ]] || read -r why 2>/dev/null < "${DIE_FILE}" || true
  [[ -n "${STEP_UP_LOGGED}" ]] || record_event step-up:failed "$1" "ok (${why:-exit ${rc}})"
  # Outside any set -e: a note that fails must not change how the step-up ends. A resume is the
  # lead's own, so it notes no one.
  [[ -n "${STEP_UP_RESUMING}" ]] || step_up_note "$1" "${STEP_UP_WHY:-${why:-exit ${rc}}}" || true
  [[ -n "${STEP_UP_AUTO:-}" ]] || return 0
  echo "step-up failed: $1 stopped after its builder was closed. wait --lead tells the lead, whose exit is swarm.sh step-up --resume $1 once the cause is fixed; leave $1 alone: do not close, retry, tell or list it"
  exit "${STEP_UP_PARTWAY}"
}

# STEP_UP_NOTE_WAIT: how long step_up_note's read of herdr's list and its tell may take together
# (within): it runs under the story's step-up lock, so a hung herdr must not hold that, or the
# caller's tell, for longer.
STEP_UP_NOTE_WAIT=120

# step_up_note <slug> <why> — step_up_failed's note to <slug>'s conductor (conduct-<epic>, or the
# backlog's with no epic), so one whose builder a review agent's tell stepped up hears of it: the
# story, <why> and the resume. Sent as `swarm.sh tell <conductor> note`, so it is logged as tell:note
# and note_wake prompts one whose turn has ended, all within STEP_UP_NOTE_WAIT seconds. Nothing is sent
# with no conductor of this project listed, or one that wrote its report (nobody reads its inbox). A
# note that fails or runs out of time, or a list that cannot be read, is warned of.
step_up_note() {
  local e name note listed left rc=0 end=$((SECONDS + STEP_UP_NOTE_WAIT))
  e="$(fm "${BOARD}/stories/$1.md" epic 2>/dev/null)" || e=""
  if [[ -n "${e}" ]]; then name="$(conductor_name "${e}")"; else name="$(conductor_name backlog)"; fi
  [[ ! -f "$(conductor_report "${name}")" ]] || return 0
  # agent_field's test, on a list read within the deadline: a pane this project opened holds the name.
  listed="$(within "${STEP_UP_NOTE_WAIT}" herdr agent list </dev/null 2>/dev/null | SWARM_NAME="${name}" SWARM_PANES="$(own_panes)" \
    json "any(a.get('name') == e['SWARM_NAME'] and a.get('pane_id') in e['SWARM_PANES'].split() for a in d['result']['agents'])" 2>/dev/null)" || listed=""
  if [[ "${listed}" != True ]]; then
    # False is a list with no such conductor; anything else is a read that failed or ran out of time.
    [[ "${listed}" == False ]] || echo "warning: ${name} was not noted that $1's step-up failed (herdr's agent list could not be read); wait --lead still tells the lead" >&2
    return 0
  fi
  left=$((end - SECONDS))
  note="$(mktemp "${TMPDIR:-/tmp}/swarm-note.XXXXXX")" || { echo "warning: ${name} was not noted that $1's step-up failed (mktemp failed)" >&2; return 0; }
  printf '%s\n\n%s\n' "swarm.sh sent this note itself, on a failed step-up; the lead may not know of it yet." \
    "$1's step-up failed after its builder was closed ($2). wait --lead tells the lead, whose exit is swarm.sh step-up --resume $1 once the cause is fixed. Leave $1 alone: do not close, retry, tell or list it." > "${note}"
  # Its stdout to stderr: a caller reads this step-up's stdout (wait_agent's ladder_step).
  SWARM_PROJECT="${PROJECT_DIR}" within "${left}" "${BASH}" "${SWARM_HOME}/bin/swarm.sh" tell "${name}" note "${note}" >&2 || rc=$?
  rm -f "${note}"
  (( rc != 142 )) || { echo "warning: ${name} was not noted that $1's step-up failed (it took over ${STEP_UP_NOTE_WAIT}s); wait --lead still tells the lead" >&2; return 0; }
  [[ ${rc} -eq 0 ]] || echo "warning: ${name} was not noted that $1's step-up failed (exit ${rc}); wait --lead still tells the lead" >&2
}

# restart_build <slug> — `restart`: start a started story's builder again once herdr no longer lists it
# (no_agent_exit's exit for a ready story), in its worktree and on its branch, in the tab build_story puts
# it in. Its newest agents.tsv line gives its role, kind, model and session. When the resume command
# resume_file wrote for that Claude session (RESUME_DIR/<session>.argv) names a session that took a
# prompt (restart_session, restart_took), it reopens that session (restart_resume); else it starts a
# fresh builder in that role on that model, the one builder_model reads, with handover_brief
# (restart_fresh). A builder wait --lead last saw in manual mode, in the session agents.tsv records
# (manual_marked), starts fresh too, with a note that says why: a resumed session comes back in manual
# mode. Either way the restart drops its manual mark. It holds the story's step-up lock (step_lock)
# throughout, so no second restart and no step-up starts a builder beside it. Refused, with nothing started, for a story that is not ready,
# not of a kind an agent builds (kind: lead, as every escalated story is), held (held_for:, held_by:
# until its parents merge, or the lead's hold, under_lead_hold), or has a .step-up marker (step-up --resume starts that rung); with no
# worktree, one holding a git step left unfinished, one not on story/<slug>, or no builder in
# agents.tsv; while herdr lists its builder, or cannot list its agents; when a PR on story/<slug> has
# merged or is set to auto-merge; while its lock is held; and when its read of herdr's list or of the PRs
# fails or takes over SWARM_RESTART_READ_WAIT seconds (default HERDR_LIST_WAIT). It logs its own `restart <slug> ok
# (<how>)` line (main logs only a failure), which build_started and review_round never read.
# With check (upgrade_one's, before it stops a builder with no session to resume), it reads no herdr
# list, as that builder is still in its pane, and returns after the refusals and restart_fresh's
# (restart_fresh_ready), starting nothing.
restart_build() {
  local slug="$1" check="${2:-}" f="${BOARD}/stories/$1.md" src wt gd p name listed role kind model session resume names tab url prs manual=""
  local lock="${PROJECT_DIR}/.swarm/locks/step-up-$1" wait="${SWARM_RESTART_READ_WAIT:-${HERDR_LIST_WAIT}}"
  [[ "${slug}" =~ ^[a-z0-9-]+$ && -f "${f}" ]] || die "restart: no story ${f} (swarm.sh restart <slug>)"
  step_lock "${lock}" || die "restart: a step-up, restart or top-rung hold of ${slug} is running (it holds ${lock}); nothing was started"
  # shellcheck disable=SC2064 # expand now: the lock is local
  trap "rm -rf '${lock}'" EXIT
  [[ "$(fm "${f}" status)" == ready ]] || die "restart: ${slug} is not status: ready; nothing was started"
  agent_kind "$(fm "${f}" kind)" \
    || die "restart: ${slug} is kind: $(fm "${f}" kind), which the lead runs, not an agent (an escalated story is too); nothing was started"
  [[ -z "$(get_fm "${f}" held_for)" ]] \
    || die "restart: ${slug} is held for the lead (held_for: $(get_fm "${f}" held_for)): reset or drop it; nothing was started"
  [[ -z "$(get_fm "${f}" held_by)" ]] \
    || die "restart: ${slug} is held until its parents merge (held_by:), and is reviewed again, never built again; nothing was started"
  ! under_lead_hold "${slug}" restart \
    || die "restart: ${slug} is held by the lead (${LEAD_HOLD_WHY}): restart it only after swarm.sh hold --release ${slug}; nothing was started"
  [[ ! -e "${PROJECT_DIR}/.swarm/briefs/${slug}.step-up" ]] \
    || die "restart: ${slug} has a step-up waiting to start (.swarm/briefs/${slug}.step-up): run swarm.sh step-up --resume ${slug} instead; nothing was started"
  src="$(repo_dir "$(fm "${f}" repo)")" || die "restart: ${slug}: ${src}"
  wt="$(worktree_for "${src}" "${slug}")"
  [[ -d "${wt}" ]] || die "restart: ${slug} has no worktree at ${wt}, so there is no build to start again; nothing was started"
  gd="$(git -C "${wt}" rev-parse --absolute-git-dir 2>/dev/null)" || die "restart: git cannot read ${slug}'s worktree ${wt}; nothing was started"
  for p in index.lock MERGE_HEAD rebase-merge rebase-apply CHERRY_PICK_HEAD REVERT_HEAD; do
    [[ ! -e "${gd}/${p}" ]] \
      || die "restart: ${slug}'s worktree ${wt} holds ${gd}/${p}, a git step left unfinished: finish or abort it there first; nothing was started"
  done
  [[ "$(git -C "${wt}" symbolic-ref -q --short HEAD 2>/dev/null)" == "story/${slug}" ]] \
    || die "restart: ${slug}'s worktree ${wt} is not on story/${slug} (switched or detached): put it back there first; nothing was started"
  name="$(agent_name "${slug}")"
  # Both reads below are bounded (within): a hung herdr or gh would keep the lock from every step-up.
  listed=False
  [[ -n "${check}" ]] || listed="$(within "${wait}" herdr agent list </dev/null 2>/dev/null | SWARM_NAME="${name}" json "any(a.get('name') == e['SWARM_NAME'] for a in d['result']['agents'])" 2>/dev/null)" || listed=""
  [[ "${listed}" != True ]] || die "restart: ${slug}'s builder ${name} is still listed (herdr agent list): wait on it or tell it; nothing was started"
  [[ "${listed}" == False ]] \
    || die "restart: herdr could not list its agents (it failed or took over ${wait}s), so whether ${slug}'s builder is there is not known; nothing was started"
  read -r role kind model session <<< "$(awk -F'\t' -v n="${name}" '$3 == n { l = $2 " " $4 " " $5 " " $7 } END { print l }' "${AGENTS_LOG}" 2>/dev/null || true)"
  [[ -n "${session}" ]] || die "restart: ${slug} has no builder in ${AGENTS_LOG}, so there is no build to start again; nothing was started"
  # As step_up_story reads them: a merged or auto-merging PR is a build that is done. STEP_PR, the open PR
  # or empty, is what handover_brief names.
  if ! url="$(git -C "${src}" remote get-url origin 2>/dev/null)" \
     || ! prs="$(within "${wait}" gh pr list -R "${url}" --head "story/${slug}" --state all --json state,url,autoMergeRequest </dev/null 2>/dev/null)" \
     || ! STEP_PR="$(json "next((p['url'] for p in d if p['state'] == 'OPEN'), '')" <<< "${prs}" 2>/dev/null)"; then
    die "restart: could not list the PRs on story/${slug} (git or gh failed, or gh took over ${wait}s); nothing was started"
  fi
  [[ "$(json "any(p['state'] == 'MERGED' or (p['state'] == 'OPEN' and p.get('autoMergeRequest')) for p in d)" <<< "${prs}")" == False ]] \
    || die "restart: a PR on story/${slug} has merged or is set to auto-merge, so its build is done; nothing was started"
  names="$(story_env "${f}")" || die "${names}"
  # A builder with no session starts fresh (upgrade's case): restart_fresh's own refusals too.
  [[ -z "${check}" ]] || { restart_fresh_ready "${slug}" "${src}" "${role}"; return 0; }
  tab="$(fm "${f}" epic)"; tab="${tab:-${slug}}"   # as build_story: the epic's tab, or a one-off's own
  resume=""
  ! manual_marked "${name}" "${session}" || manual=manual
  if [[ -z "${manual}" && "${kind}" == claude && "${session}" != - && -f "${RESUME_DIR}/${session}.argv" ]]; then
    resume="$(restart_session "${session}")" \
      || die "restart: ${RESUME_DIR}/${session}.argv is not a resume command swarm.sh wrote (python3 -I <wrapper> claude --resume <session> ...); nothing was started"
    # A builder whose brief never landed has nothing to resume: it starts fresh, with the brief.
    restart_took "${resume}" || resume=""
  fi
  if [[ -n "${resume}" ]]; then
    restart_resume "${slug}" "${tab}" "${wt}" "${session} ${resume}" "${names}"
    record_event restart "${slug}" "ok (resumed session ${resume})"
    echo "restarted: ${slug}, its session ${resume} reopened in ${wt}"
  else
    restart_fresh "${slug}" "${tab}" "${src}" "${role} ${model} ${manual}" "${names}"
  fi
  rm -f "${LEAD_MANUAL}/${name}"
}

# restart_session <session> — the session <session>'s resume command (resume_file's .argv) resumes: its
# --resume argument, which hooks/agent-state.sh moves to the new session after a /clear. Fails when the
# file is not the shape resume_file writes.
restart_session() {
  local a=() l
  while IFS= read -r l; do a+=("${l}"); done < "${RESUME_DIR}/$1.argv"
  [[ ${#a[@]} -ge 6 && "${a[0]} ${a[1]}" == "python3 -I" && "${a[2]}" == "${RESUME_DIR}/$1.py" \
     && "${a[3]} ${a[4]}" == "claude --resume" && "${a[5]}" =~ ^[A-Za-z0-9-]+$ ]] || return 1
  echo "${a[5]}"
}

# recorded_current <name> — the session <name> is in now by agents.tsv's record: its recorded session
# followed through its resume command (restart_session) to where a /clear moved it, or the recorded one
# itself when that file is missing or not resume_file's shape; nothing when none is recorded.
recorded_current() {
  local rec cur
  rec="$(recorded_session "$1")"
  [[ -n "${rec}" ]] || return 0
  cur="$(restart_session "${rec}" 2>/dev/null)" || cur="${rec}"
  echo "${cur}"
}

# restart_took <session> — succeed when Claude session <session>'s main log (report.Logs.SessionLog)
# holds a user prompt (sessions.IsPrompt, not a Task subagent's entry): its brief, or a later one,
# landed. Fails with no log. The binary's _restart-took entry (cmd/swarm/restart_took.go) reads it. It
# runs in a subshell of its own: with no binary, binary_run's die ends only that subshell, so the
# restart goes on and starts a fresh builder, as a failed python3 did.
restart_took() {
  ( binary_run _restart-took "${CLAUDE_PROJECTS}" "$1" ) 2>/dev/null
}

# restart_resume <slug> <tab> <wt> "<session> <resume>" <names> — reopen <slug>'s builder's Claude session
# <resume> (restart_session of its agents.tsv <session>) in a new pane in <tab>, at <wt>, with the flags
# of its resume command (resume_file's .argv), as upgrade_one starts one again (one retry of herdr's
# agent start, as start_agent, but none in a fresh pane: a shell that does not take the environment
# dies), report that command to herdr as start_agent does, and tell the builder why.
restart_resume() {
  local name argv a resume=() flags=() pane out seq msg try session id
  read -r session id <<< "$4"
  name="$(agent_name "$1")"; argv="${RESUME_DIR}/${session}.argv"
  while IFS= read -r a; do resume+=("${a}"); done < "${argv}"
  flags=("${resume[@]:6}")
  require_trusted "$3"   # a fresh start's start_agent checks it, for a Claude builder only
  # shellcheck disable=SC2119 # takes no argument here
  require_claude
  require_herdr_version
  rm -f "${PANE_DIR:?}/${name}"   # the last holder's pane record (pane_check), as start_agent
  pane="$(next_pane "$2" "$3" "$1")"
  local -x SWARM_RESUME="${argv}"
  a="$(agent_env_names)"
  clean_env "${pane}" "${name}" "${a}${a:+ }$5"
  for try in 1 2; do
    out="$(herdr agent start "${name}" --kind claude --pane "${pane}" --timeout 60000 -- --resume "${id}" ${flags[@]+"${flags[@]}"} 2>&1)" && break
    if [[ ${try} -eq 2 ]]; then
      herdr pane close "${pane}" >/dev/null 2>&1 || out="${out} (and pane ${pane} could not be closed: close it by hand)"
      die "restart: herdr could not reopen ${name}'s session ${id}: ${out}"
    fi
    nap 3
  done
  # As start_agent: without it a herdr restart would resume the session without its guards, and the
  # builder has done nothing in this pane yet, so a refusal closes it.
  seq="$(python3 -I -c 'import time; print(time.time_ns())')" || seq=""
  if [[ -z "${seq}" ]] || ! out="$(herdr pane report-agent "${pane}" --source swarm --agent claude --state idle --seq "${seq}" \
      --agent-session-id "${id}" -- "${resume[@]}" 2>&1)"; then
    herdr pane close "${pane}" >/dev/null 2>&1 || out="${out} (and pane ${pane} could not be closed: close it by hand)"
    die "restart: herdr did not take ${name}'s resume command, so a herdr restart would drop its guards; its pane is closed: ${out:-could not read the clock (python3)}"
  fi
  msg="$(mktemp "${TMPDIR:-/tmp}/swarm-restart.XXXXXX")" || die "restart: ${name}'s session ${id} is open in pane ${pane}, but it could not be told to carry on: tell it (swarm.sh tell $1 resume <file>)"
  printf '%s\n' "swarm.sh restart reopened this session in a new pane: your last one was gone, and with it any background command, subagent or monitor you had running (a wait-pr, a codex-review). You are in the same worktree, ${3}, on story/$1. Check git status and your PR, start again any wait you still need, and carry on where you stopped." > "${msg}"
  restart_run deliver_prompt "${name}" "${msg}" "${pane}"
  rm -f "${msg}"
  [[ ${RESTART_RC} -eq 0 ]] || die "restart: ${name}'s session ${id} is open in pane ${pane}, but it was not told to carry on: tell it (swarm.sh tell $1 resume <file>)"
  restart_settle "$1" "$(builder_model "$1")" \
    "it may not have taken up the prompt to carry on: read it (herdr agent read ${name}) and, if it sits idle, tell it to carry on (swarm.sh tell $1 resume <file>)"
}

# RESTART_ERR, RESTART_RC: restart_run's copy of its command's stderr, and its exit status.
RESTART_ERR=""; RESTART_RC=0

# restart_run <cmd>... — run <cmd>... in a subshell with errexit on (never in an || or if, where bash
# drops it), its stderr shown as it comes and kept in RESTART_ERR, its status in RESTART_RC, as
# start_rung runs start_agent. Its temp file goes on a signal too.
restart_run() {
  local f
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-restart-err.XXXXXX")" || die "restart: mktemp failed, so nothing was started"
  # shellcheck disable=SC2064 # expand now: f is local
  { trap "rm -f '${f}'; exit 129" HUP; trap "rm -f '${f}'; exit 130" INT; trap "rm -f '${f}'; exit 143" TERM; }
  set +e
  { (set -e; "$@") 2>&1 1>&3 | { tee "${f}" >&2 || cat >/dev/null; }; RESTART_RC=${PIPESTATUS[0]}; } 3>&1
  set -e
  RESTART_ERR="$(cat "${f}")"; rm -f "${f}"; trap - HUP INT TERM
}

# restart_settle <slug> <model> <what to do> — after a start or prompt that exited 0, when RESTART_ERR
# is deliver_prompt's warning that herdr sent the prompt but did not show the turn start, read the
# builder once more (rung_late, as start_rung does). Unless it took the prompt up after all, die with
# <what to do>, its pane kept: herdr lists it, so no no-agent line would ever name it.
restart_settle() {
  local late=0
  [[ "${RESTART_ERR}" == *"herdr did not show the turn start"* ]] || return 0
  rung_late "$1" "$2" "${RESTART_ERR}" restart || late=$?
  if [[ ${late} -eq 0 ]]; then echo "restart: $1's builder took up its prompt after all"; return 0; fi
  die "restart: $1's builder runs in its pane, but herdr does not show that it took up its prompt$([[ ${late} -ne 2 ]] || echo " (herdr could not say)"); $3"
}

# restart_fresh <slug> <tab> <src> "<role> <model> [manual]" <names> — start a fresh builder for <slug> in
# <role> on <model> in its worktree, in <tab>, with handover_brief (trigger restart, or restart-manual
# with manual, from and to both <model>), as start_rung starts a rung, then log the restart line and
# send the /goal goal_preflight made.
restart_fresh() {
  local slug="$1" role model manual wt base prompt="${PROJECT_DIR}/.swarm/briefs/$1.md" since goal rc=0 how="no session to resume"
  read -r role model manual <<< "$4"
  [[ -z "${manual}" ]] || how="out of manual mode"
  restart_fresh_ready "${slug}" "$3" "${role}"; goal="${PREFLIGHT_GOAL}"; base="${RESTART_BASE}"
  wt="$(worktree_for "$3" "${slug}")"
  mkdir -p "${prompt%/*}"
  handover_brief "${slug}" "$3" "${base}" "restart${manual:+-manual}" "${model}" "${model}" > "${prompt}"
  since="$(date +%s)"   # before the brief, for send_goal
  # start_agent said why it failed. Once it has recorded the builder, its pane is kept: it may lack its
  # brief. restart_run keeps its errexit (start_rung's form) and its stderr for restart_settle.
  restart_run start_agent "$2" "${slug}" "${wt}" "${role}" "${prompt}" "${slug}" "$5" "${model}"
  [[ ${RESTART_RC} -eq 0 ]] \
    || die "restart: ${slug}'s fresh builder did not start cleanly (see above); if herdr lists it, read it (herdr agent read $(agent_name "${slug}")) and, with no brief taken up, send ${prompt} (swarm.sh tell ${slug} nudge ${prompt})"
  restart_settle "${slug}" "${model}" \
    "read it (herdr agent read $(agent_name "${slug}")) and, if it sits idle with no brief, send it (swarm.sh tell ${slug} nudge ${prompt})"
  record_event restart "${slug}" "ok (fresh on ${model}: ${how})"
  echo "restarted: ${slug}, a fresh ${role} builder on ${model} in ${wt}${manual:+, out of manual mode}"
  [[ -n "${goal}" ]] || return 0
  printf '%s\n' "${goal}" > "${prompt%.md}.goal.md"
  set +e
  (set -e; send_goal "${slug}" "${prompt%.md}.goal.md" brief "${since}")
  rc=$?
  set -e
  [[ ${rc} -eq 0 ]] || echo "swarm: ${slug}: restarted, and its builder runs, but its /goal did not set (see above): send ${prompt%.md}.goal.md as its /goal by hand" >&2
}

# RESTART_BASE: the base branch restart_fresh_ready read.
RESTART_BASE=""

# restart_fresh_ready <slug> <src> <role> — restart_fresh's refusals, before it starts anything: a
# <role> nothing starts now, a /goal Claude Code cannot run (goal_preflight, which sets PREFLIGHT_GOAL),
# start_agent's own fixed refusals for a Claude builder (a worktree Claude Code does not trust, a herdr
# too old), and an origin whose default branch cannot be read (base_for, into RESTART_BASE).
# restart_build's check runs it too, so upgrade hears of them before it stops a builder.
restart_fresh_ready() {
  local line
  line="$(binary_run policy "$3" 2>/dev/null)" \
    || die "restart: $1's last build ran as $3, a role nothing starts now; nothing was started"
  goal_preflight "$1" "$2"
  if [[ "${line%% *}" == claude ]]; then require_trusted "$(worktree_for "$2" "$1")"; require_herdr_version; fi
  RESTART_BASE="$(base_for "$2")" || die "restart: origin's default branch could not be read (see above); nothing was started"
}

# builder_model <slug> — the model of the newest agents.tsv line for <slug>'s builder.
builder_model() {
  awk -F'\t' -v n="$(agent_name "$1")" '$3 == n { m = $5 } END { print m }' "${AGENTS_LOG}" 2>/dev/null || true
}

# build_started <slug> — when <slug>'s current build started: its newest ok story or escalate line,
# or ok agent line (a builder started by hand, whose target is the agent name); empty with none.
build_started() {
  awk -F'\t' -v s="$1" -v n="$(agent_name "$1")" "${EVENT_OUTCOME_AWK}"'
    outcome($5) ~ /^ok/ && ((($2 == "story" || $2 == "escalate") && $3 == s) || ($2 == "agent" && $3 == n)) { t = $1 }
    END { print t }' "${EVENTS_LOG}" 2>/dev/null || true
}

# ladder_step <slug> <trigger> [findings] — step_up <slug> for a trigger swarm.sh saw itself (close,
# wait --stall, tell, watch, a review pane's wait-pr): 0 when it stepped up; STEP_UP_PARTWAY when it failed after closing the
# builder, and the caller stops; STEP_UP_BUSY when another step-up or a restart of it holds the lock, and the caller
# touches nothing; any other status when nothing was closed (a refusal, said on stderr,
# or a failure before the close), and the caller carries on as before. One step-up of a story at a
# time, under its lock (step_lock); inside it step_due reads the build again, and with nothing due
# (another step-up came first, no rung above, a partway failure this build) it runs nothing and returns 1.
# The _step-up it runs inherits its environment, so a stalled one gets its caller's SWARM_STALL_READS
# (wait_agent's).
ladder_step() {
  local since lock="${PROJECT_DIR}/.swarm/locks/step-up-$1" rc=1
  # With the ladder off nothing is due, and no lock is taken: a step-up never runs.
  [[ -n "${CFG_escalate_ladder:-}" ]] || return 1
  since="$(build_started "$1")"
  step_lock "${lock}" || return "${STEP_UP_BUSY}"
  if step_due "$1" "${since}"; then
    # A swarm.sh of its own: step_up's die then ends only it, and set -e holds in it, which a subshell
    # called from a condition, as every caller does, would run without. As _step-up it is not logged:
    # a refusal is no sign of life (internal/stall), and step_up logs its own escalate line.
    rc=0; "${BASH}" "${SWARM_HOME}/bin/swarm.sh" _step-up "$1" "$2" ${3:+"$3"} || rc=$?
  fi
  rm -rf "${lock}"
  return "${rc}"
}

# step_due <slug> <since> — a step-up of <slug> is due: its build is still the one that started at
# <since>, its builder's model has a rung above it (ladder_next; none has with the ladder empty), and
# no step-up of it waits on --resume (a .step-up marker: one that failed after closing the builder).
step_due() {
  [[ "$(build_started "$1")" == "$2" ]] || return 1
  ladder_next "$(builder_model "$1")" >/dev/null || return 1
  [[ ! -e "${PROJECT_DIR}/.swarm/briefs/$1.step-up" ]]
}

# ladder_next <model> — the first escalate_ladder model ranked above <model> (model_rank) and not below
# min_model, which policy starts no role under; fails when none is, or <model> is not one of LADDER_MODELS.
ladder_next() {
  local m r rank floor
  rank="$(model_rank "$1")" || return 1
  # shellcheck disable=SC2154 # CFG_min_model is set from bin/settings/ by load_settings
  floor="$(model_rank "${CFG_min_model}")"
  for m in ${CFG_escalate_ladder//,/ }; do
    r="$(model_rank "${m}")"
    if (( r > rank && r >= floor )); then echo "${m}"; return 0; fi
  done
  return 1
}

# step_lock <dir> — take a lock: make <dir> with this shell's pid in it. Held by a live pid, or by
# one still writing its pid, it fails; held by a pid that is gone, it is taken over.
step_lock() {
  local pid
  mkdir -p "${1%/*}"
  if ! mkdir "$1" 2>/dev/null; then
    pid="$(cat "$1/pid" 2>/dev/null || true)"
    [[ -n "${pid}" ]] && ! kill -0 "${pid}" 2>/dev/null || return 1
    rm -rf "$1"; mkdir "$1" 2>/dev/null || return 1
  fi
  echo "$$" > "$1/pid"
}

# stepped_up_since <slug> <time> — <slug> has an ok escalate line at or after <time>.
stepped_up_since() {
  awk -F'\t' -v s="$1" -v t="$2" "${EVENT_OUTCOME_AWK}"'
    $2 == "escalate" && $3 == s && $1 >= t && outcome($5) ~ /^ok/ { f = 1 } END { exit !f }' "${EVENTS_LOG}" 2>/dev/null
}

# handover_brief <slug> <src> <base> <trigger> <from> <to> [findings] — the next rung's brief, or with
# trigger restart a fresh builder's on the same model (restart_fresh), and with restart-manual one's
# whose last session dropped to manual mode: the builder's
# brief (story_brief), then why the build was handed on (for restart-manual, a note naming the open PR
# or none and the branch head), the PR body's Models: line, for a story
# stacked on parents with open PRs build_story's Merge after note, the story as the board holds it
# (the last builder may have deleted it from the worktree already), the diff from handover_from
# (committed, uncommitted and untracked; its first HANDOVER_DIFF_LINES lines, in a fence longer than
# any run of backticks in it), the review agent's review file when it is of this HEAD (a pass or a
# stop: its findings to fix go to the builder by tell, in a .round.md file), [findings], the file of
# the tell the step-up took the place of, and the story PR's failing checks.
handover_brief() {
  local wt models from parents open="" merged="" p prs="" stack="" tree="" out rc diff fence='```' pr checks head findings="${PROJECT_DIR}/.swarm/reviews/$1.md" reviewed found why note=""
  wt="$(worktree_for "$2" "$1")"
  parents="$(stacked_parents "$1")"
  for p in ${parents//,/ }; do
    if pr="$(open_pr "$2" "${p}")"; then prs+="${prs:+ }${pr}"; open+="${open:+ }${p}"
    elif merged_pr "$2" "${p}"; then merged+="${merged:+ }${p}"; fi
  done
  from="$(handover_from "${wt}" "$2" "$3" "${open}")" || from="origin/$3"
  if [[ -n "${prs}" ]]; then
    stack=$'\n\n'"This story is stacked on ${open}: open your PR against \`$3\` all the same, with \`Merge after ${prs}\` in its body. The diff below starts at their branches, so their commits are not in it."
  elif [[ -n "${merged}" ]]; then
    # A parent's PR merged, squashed most often, so its commits are on the base under other ids: the
    # diff is of origin/<base> to this branch as if the base were merged in (merge-tree's tree), then
    # what is not committed. A merge that conflicts (merge-tree exits 1, its tree full of markers)
    # keeps the merge-base diff, and says so.
    out="$(git -C "${wt}" merge-tree --write-tree "origin/$3" HEAD 2>/dev/null)" && rc=0 || rc=$?
    if [[ ${rc} -eq 0 && "${out%%$'\n'*}" =~ ^[0-9a-f]{40,64}$ ]]; then
      tree="${out%%$'\n'*}"; from="origin/$3"
      stack=$'\n\n'"This story was stacked on ${merged}, whose PRs have merged: merge \`origin/$3\` into your branch before you push, so its PR shows only this story's work. The diff below is against \`origin/$3\` as if you had."
    else
      stack=$'\n\n'"This story was stacked on ${merged}, whose PRs have merged, and merging \`origin/$3\` into your branch conflicts: merge it in and resolve that before you push. The diff below is from the merge-base with \`origin/$3\`, so it holds their commits too."
    fi
  fi
  # Every model agents.tsv has building this story, in order, then this one.
  models="$({ awk -F'\t' -v n="$(agent_name "$1")" '$3 == n { print $5 }' "${AGENTS_LOG}" 2>/dev/null; echo "$6"; } | awk '!seen[$0]++' | paste -sd, - | sed 's/,/, /g')"
  # head stops reading at the cap, so git stops too: a writer it cut off dies of SIGPIPE (128 + 13),
  # which ends the untracked loop; git diff --no-index exits 1 for every file that differs. With
  # pipefail that SIGPIPE fails the pipeline, so || true. git's warnings stay out of the diff.
  diff="$( { if [[ -n "${tree}" ]]; then git -C "${wt}" diff "${from}" "${tree}"; git -C "${wt}" diff HEAD; else git -C "${wt}" diff "${from}"; fi
             git -C "${wt}" ls-files -z --others --exclude-standard | while IFS= read -r -d '' p; do
               git -C "${wt}" diff --no-index -- /dev/null "${p}" || (( $? < 128 )) || break
             done
           } 2>/dev/null | head -n "${HANDOVER_DIFF_LINES}" || true)"
  while [[ "${diff}" == *"${fence}"* ]]; do fence+='`'; done   # loose-match: ok any run of backticks in the diff
  head="$(git -C "${wt}" rev-parse HEAD)"
  reviewed="$(sed -n 's/^head: *//p' "${findings}" 2>/dev/null | head -n 1 || true)"   # no findings file: none
  if [[ ! -f "${findings}" ]]; then found="No review findings on file."
  elif [[ "${reviewed}" == "${head}" ]]; then found="$(cat "${findings}")"
  else found="The last review (${findings}) was of ${reviewed:-an unnamed head}, not this branch's HEAD ${head}, so its findings are not pasted here: they may be fixed already. Read it, and check each one before you act on it."; fi
  pr="${STEP_PR}"   # step_up_story's list: gh read it, so empty is no open PR
  if [[ -z "${pr}" ]]; then
    checks="No open PR on story/$1."
  else
    # gh pr checks exits 1 when a check failed and 8 while one is pending, printing them all the same;
    # with no failing line printed, its exit and error tell none failing, no checks and a gh error apart.
    out="$(gh pr checks "${pr}" --json name,bucket,link --jq '.[] | select(.bucket == "fail") | "- \(.name): \(.link)"' </dev/null 2>&1)" && rc=0 || rc=$?
    checks="$(grep '^- ' <<< "${out}" || true)"
    if [[ -z "${checks}" ]]; then
      case "${rc}:${out}" in
        0:*|8:*) checks="None failing on ${pr}." ;;
        *"no checks reported"*) checks="No checks reported on ${pr}." ;;
        *) checks="gh could not list ${pr}'s checks: run \`gh pr checks ${pr}\`." ;;
      esac
    fi
  fi
  case "$4" in
    restart) why="started again on $6 by swarm.sh restart because its pane was gone and it left no session to resume" ;;
    restart-manual)
      why="started again on $6 by swarm.sh restart in a fresh session, out of manual mode"
      note=$'\n\n'"### Why a fresh session"$'\n\n'"That builder's Claude session dropped from auto mode to manual mode, where each command with a pipe, a subshell or a \`cd\` stops on a permission prompt. A resumed session comes back in manual mode, so swarm.sh restart started this new one, which has none of that session's context but this brief. $(if [[ -n "${pr}" ]]; then echo "Its PR is ${pr}: carry on with it, and open no second one."; else echo "No PR is open on story/$1 yet."; fi) The branch story/$1 is at ${head}." ;;
    *) why="stepped up to you on $6 because $(step_trigger "$4")" ;;
  esac
  story_brief "$1" "$2" "$3"
  cat <<EOF

## Handover

You take this story over from a builder on $5, ${why}.
This worktree and its branch story/$1 are as that builder left them: carry on from them, and never
start again from origin/$3. The PR body lists every model that worked on this story on one line, the
models line: \`Models: ${models}\`. If a PR is open, edit its body to add it (\`gh pr edit --body-file\`).${stack}${note}

### The story, as the board holds it

$(story_text "$1")

### The diff since ${from}, committed or not, untracked files too (its first ${HANDOVER_DIFF_LINES} lines; \`git diff ${from}\` has the tracked files' all)

${fence}diff
${diff:-(no change yet)}
${fence}

### Open findings

${found}
$(if [[ -n "${7:-}" ]]; then printf '\nThese findings were being sent to the last builder when it was stepped up:\n\n'; cat "$7"; fi)

### Failing checks

${checks}
EOF
}

# merged_pr <repo-dir> <slug> — true when a PR on story/<slug> in the repo's origin has merged.
merged_pr() {
  local url
  url="$(git -C "$1" remote get-url origin 2>/dev/null)" || return 1
  [[ "$(gh pr list -R "${url}" --head "story/$2" --state merged --json number --jq length </dev/null 2>/dev/null)" =~ ^[1-9] ]]
}

# handover_from <wt> <src> <base> <parents> — where a handover diff starts: the merge-base of HEAD
# and origin/<base>, or for a story stacked on <parents> (those with open PRs; fetched first) of HEAD
# and their branches, so neither the base's newer commits nor the parents' are in it.
# ponytail: with several parents git picks one merge-base, so the others' commits show; diff against
# a merge of their branches if that matters.
handover_from() {
  local refs="" p
  for p in $4; do
    git -C "$2" fetch -q origin "+refs/heads/story/${p}:refs/remotes/origin/story/${p}" 2>/dev/null || true
    if git -C "$1" rev-parse -q --verify "origin/story/${p}" >/dev/null; then refs+=" origin/story/${p}"; fi
  done
  # shellcheck disable=SC2086 # one ref per word
  git -C "$1" merge-base HEAD ${refs:-"origin/$3"}
}

# impossible_refused <name> — print why `close <name> impossible` cannot hand <name>'s story on, and
# succeed; fail, printing nothing, when it can: a story on the board, still ready, of a kind an agent
# builds (agent_kind). Whether its build can be cleared does not matter.
impossible_refused() {
  local f="${BOARD}/stories/$1.md" st kind
  [[ "$1" =~ ^[a-z0-9-]+$ && -f "${f}" ]] || { echo "there is no story file ${f}"; return 0; }
  st="$(fm "${f}" status)"
  [[ "${st}" == ready ]] || { echo "its story is ${st:-without a status}, not ready"; return 0; }
  kind="$(fm "${f}" kind)"
  agent_kind "${kind}" || { echo "its story is kind: ${kind}, which no agent builds"; return 0; }
  return 1
}

# escalated_file <slug> — where lead_block writes the lead's block: .swarm/escalated/<slug>, never the
# tracked story file, and not STATE_DIR, whose top-level names are tab labels. reset_story deletes it.
escalated_file() { echo "${PROJECT_DIR}/.swarm/escalated/$1"; }
# NO_KIND_LINE: escalated_from:'s value for a story that had no kind: line (built as code), so reset
# takes the line out again and the file is its committed text.
NO_KIND_LINE="code (default)"

# escalate_story <slug> <attempt> <prs> — after a counted close of an escalate build (the role on
# the newest agents.tsv line for the slug's agent), the story is the lead's to decide (lead_block),
# with a block naming the lead's choices. A story reset once already (reset_at) is offered only drop.
# The close of any other build changes nothing here.
escalate_story() {
  local f="${BOARD}/stories/$1.md" role from text when put k
  role="$(awk -F'\t' -v n="$(agent_name "$1")" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null || true)"
  [[ "${role}" == escalate ]] || return 0
  from="$(get_fm "${f}" kind)"; from="${from:-${NO_KIND_LINE}}"
  put="puts back \`kind: ${from}\`"
  [[ "${from}" != "${NO_KIND_LINE}" ]] || put="takes the \`kind:\` line out again (it had none, so it builds as code)"
  when="$(reset_at "$1")"
  text="**Escalated.** Attempt $2, built on Fable, failed, so no agent builds this story until the lead decides, then tells the user what it chose and why:"$'\n\n'
  if [[ -n "${when}" ]]; then
    text+="- It was reset once already (${when}), and \`swarm.sh reset\` refuses a second, so drop it: run \`swarm.sh drop $1 <reason>\`, which takes this story off the board, and commit the change in a board PR."
  else
    text+="- Re-scope the story, then run \`swarm.sh reset $1 <reason>\`, which ${put} while it still says \`kind: lead\` (a kind you set yourself stays), and clears \`attempts:\`. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go. At most one reset per story: after a second failed escalate build, drop it."$'\n'
    text+="- Or drop it: run \`swarm.sh drop $1 <reason>\`, which takes this story off the board, and commit the change in a board PR."
  fi
  k="$(lead_block "$1" "${text}" "$3")"
  record_event escalated "$1" "ok (attempts $2, ${k} PRs)"
  echo "escalated: $1 is kind: lead now, for the lead to reset or drop"
}

# impossible_story <slug> <prs> <listed> — after `close <slug> impossible`, the builder replied
# IMPOSSIBLE: the story's **Done when** cannot be met, so, like a failed Fable build, it is the lead's
# to decide: a lead_block with no **You:** step, naming the lead's choices, with <prs> (failed_build's
# list). Unless <listed> is 1, failed_build listed no PRs, and the block says so. attempts: stays as it was.
impossible_story() {
  local when choice none=""
  when="$(reset_at "$1")"
  choice="- Re-scope its **Done when** (the judge called it impossible from the builder's session), then run \`swarm.sh reset $1 <reason>\`, which puts its kind back so it is built again. When the board is in the story's repo, a builder reads the story from the branch it starts from: merge the re-scope as a board PR first, then reset and pull the board in one go."$'\n'"- Or drop it: run \`swarm.sh drop $1 <reason>\`, which takes this story off the board, and commit the change in a board PR."
  [[ -z "${when}" ]] || choice="- It was reset once already (${when}), and \`swarm.sh reset\` refuses a second, so drop it: run \`swarm.sh drop $1 <reason>\`, and put a re-scoped **Done when** in a new story if it is still wanted."
  [[ "$3" == 1 ]] || none="swarm.sh did not list the PRs on story/$1, so look at them before you reset it: \`gh pr list --head story/$1 --state all\` in its repo."
  lead_block "$1" "**Impossible.** The builder replied \`IMPOSSIBLE:\`, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:"$'\n\n'"${choice}" "$2" "${none}" >/dev/null
  echo "impossible: $1 is kind: lead now, for the lead to re-scope or drop"
}

# held_story <slug> <cause> <prs> — after `close <slug> paused` or `close <slug> cleared-on-error`
# ends a build, the story is held for the lead: a lead_block with no **You:** step and held_for: <cause>, so
# no conductor or /swarm-dev:swarm run builds it again, logged as held. attempts: stays as it was. Lifting the hold with reset
# is not the story's one reset (main logs it as reset:held, which reset_at does not read).
held_story() {
  local why="it paused on its goal"
  [[ "$2" != cleared-on-error ]] || why="its goal was cleared on an error"
  lead_block "$1" "**Held ($2).** The builder stopped because ${why}, and this build was not counted as an attempt. No agent builds this story until the lead decides, then tells the user what it chose and why:"$'\n\n'"- Lift the hold: run \`swarm.sh reset $1 <reason>\`, which puts its kind back and leaves \`attempts:\` as it is, so it is built again. Lifting a hold is not the story's one reset, and a later pause or error holds it again."$'\n'"- Or drop it: run \`swarm.sh drop $1 <reason>\`, which takes this story off the board, and commit the change in a board PR." "$3" >/dev/null
  set_fm "${BOARD}/stories/$1.md" held_for "$2"
  record_event held "$1" "ok ($2)"
  echo "held: $1 is kind: lead now (${2}), for the lead to lift the hold with reset, or drop"
}

# top_rung <slug> — with escalate_ladder set, <slug>'s builder is on or above the ladder's top rung: on
# one of LADDER_MODELS with no rung above it (ladder_next), as an escalate_after Fable build is with a
# ladder that tops out lower (sonnet,opus), so no step-up is left.
top_rung() {
  local m
  [[ -n "${CFG_escalate_ladder:-}" ]] || return 1
  m="$(builder_model "$1")"
  model_rank "${m}" >/dev/null && ! ladder_next "${m}" >/dev/null
}

# top_rung_since <slug> — when top-rung findings rounds count from: the newer of build_started and an
# ok reset of <slug>, so a builder kept through the lead's reset gets fresh rounds.
top_rung_since() {
  awk -F'\t' -v s="$1" -v t="$(build_started "$1")" "${EVENT_OUTCOME_AWK}"'
    $2 ~ /^reset/ && $3 == s && index(outcome($5), "ok") == 1 && $1 > t { t = $1 }
    END { print t }' "${EVENTS_LOG}" 2>/dev/null || true
}

# top_rung_hold <slug> <findings> <round> — tell_agent's hold of a build on or above the ladder's top
# rung (top_rung) drawing findings round <round> (TOP_RUNG_FINDINGS or more) there. Under the story's
# step-up lock (ladder_step's), so two tells never both hold it: a story held already (escalated_from:,
# whatever its status) is refused, and it is held (top_rung_story) only where a step-up could run
# (step_up_story: ready, an agent's kind, no held_by:, a worktree, no PR merged or set to auto-merge, gh
# able to list them). The caller runs it with set +e and outside any condition, so the set -e in its
# subshell holds (bash ignores set -e under ! or ||). 0 when held; non-zero when nothing was held (said on
# stderr), and the findings go as usual. A failure after lead_block ran dies: the story is the lead's
# already, so its findings are never sent.
top_rung_hold() {
  local lock="${PROJECT_DIR}/.swarm/locks/step-up-$1" rc
  step_lock "${lock}" || die "tell: $1 was not told: a step-up, restart or hold of it is running; wait on it, then tell it"
  if [[ -n "$(get_fm "${BOARD}/stories/$1.md" escalated_from)" ]]; then
    rm -rf "${lock}"; die "tell: $1 was not told: it is held for the lead already (escalated_from:); the lead decides it"
  fi
  (set -e; step_up_story "$1"; top_rung_story "$1" "$2" "$3")
  rc=$?
  rm -rf "${lock}"
  [[ ${rc} != 0 ]] || return 0
  [[ ! -e "$(escalated_file "$1")" && -z "$(get_fm "${BOARD}/stories/$1.md" escalated_from)" ]] \
    || die "tell: $1 was not told: its top-rung hold failed partway (see above), after its lead block was written, so it is kind: lead without all of its hold (held_for: top-rung, a held line); list it for the lead"
  echo "swarm: tell: $1 was not held for the lead (see above), so its findings go as usual" >&2
  return "${rc}"
}

# top_rung_story <slug> <findings> <round> — after step_up_story (STEP_PRS, STEP_PR, STEP_SRC), hold the
# story for the lead as held_story does (held_for: top-rung, logged held; reset lifts it, leaves attempts:
# as it is, and is not the story's one reset), with <findings> in its block and kept in
# .swarm/briefs/<slug>.held-findings.md (unless they are that file), which reset leaves, for the lead to
# send after it. The builder, its worktree and PR are kept, so the block says to close them before a drop.
# The review ends there: it writes review-finished <slug> ok with verdict=held and round=, review_round's,
# the round whose findings were held.
top_rung_story() {
  local kept="${PROJECT_DIR}/.swarm/briefs/$1.held-findings.md" wt m
  m="$(builder_model "$1")"; wt="$(worktree_for "${STEP_SRC}" "$1")"
  [[ "$2" -ef "${kept}" ]] || { mkdir -p "${kept%/*}" && cp "$2" "${kept}"; } \
    || die "$1: could not keep its findings in ${kept}, so the story is left as it was"
  lead_block "$1" "**Held (top-rung).** Its builder on ${m}, on or above the ladder's top rung, drew review findings round $3 there, so they were not sent and no step-up is left. The builder and its PR are kept, and no attempt was counted. No agent builds this story until the lead decides, then tells the user what it chose and why:"$'\n\n'"- Narrow the scope to something that fails closed, split the story, or accept the PR with the findings filed as follow-up stories. Then lift the hold: run \`swarm.sh reset $1 <reason>\`, which puts its kind back and leaves \`attempts:\` as it is (lifting a hold is not the story's one reset), and send the kept builder the findings it still needs: \`swarm.sh tell $1 findings ${kept}\` (reset leaves that file)."$'\n'"- Or drop it. A drop leaves what this hold kept, so close that first: the builder with \`swarm.sh close $1\` (a held story counts nothing; with goal on, give a cause such as \`stalled\`), ${STEP_PR:+its open PR with \`gh pr close ${STEP_PR} --delete-branch\`, }and its worktree and branch with \`git -C ${STEP_SRC} worktree remove ${wt} && git -C ${STEP_SRC} branch -D story/$1\`. Then run \`swarm.sh drop $1 <reason>\`, which takes this story off the board, and commit the change in a board PR."$'\n\n'"The findings that were not sent (kept in ${kept}):"$'\n\n'"$(cat "$2")" "${STEP_PRS}" >/dev/null
  set_fm "${BOARD}/stories/$1.md" held_for top-rung
  record_event held "$1" "ok (top-rung: findings round $3 on ${m})"
  record_event review-finished "$1" ok "round=$(review_round "$1")" verdict=held
}

# lead_block <slug> <text> <prs> [none] — no agent builds the story now: kind: lead, escalated_from: its
# kind (NO_KIND_LINE when it has no kind: line), still ready, and a block in its escalated_file with <text>
# and every PR in <prs> (failed_build's gh list), or [none] when <prs> has none (by default, that no
# PR was found). Prints how many PRs it named.
lead_block() {
  local f="${BOARD}/stories/$1.md" e d tmp from urls k=0
  e="$(escalated_file "$1")"; d="$(dirname "${e}")"
  from="$(get_fm "${f}" kind)"
  urls="$(json "'\n'.join('- ' + p['url'] for p in d)" <<< "${3:-[]}")"
  [[ -z "${urls}" ]] || k="$(grep -c . <<< "${urls}")"
  # The block first: a story escalated with no block would leave the lead nothing to decide from.
  # Written whole to a temp file beside it, then moved into place, so a failure leaves no partial block.
  mkdir -p "${d}" 2>/dev/null || die "$1: could not create ${d} for its block, so the story is left as it was"
  tmp="$(mktemp "${d}/.$1.XXXXXX" 2>/dev/null)" || die "$1: could not write its block in ${d}, so the story is left as it was"
  if ! { printf '%s\n\n' "$2" \
           && if [[ -n "${urls}" ]]; then printf "The attempts' PRs:\n\n%s\n" "${urls}"; else echo "${4:-No PR was found on story/$1.}"; fi
       } 2>/dev/null > "${tmp}" || ! mv -f "${tmp}" "${e}"; then
    rm -f "${tmp}"; die "$1: could not write its block to ${e}, so the story is left as it was"
  fi
  set_fm "${f}" kind lead
  set_fm "${f}" escalated_from "${from:-${NO_KIND_LINE}}"
  echo "${k}"
}

# failed_build <name> — succeed when closing <name> ends a failed build, and print gh's list of the
# PRs on story/<name>: <name> is a story on the board, still ready, of kind code, docs or chore,
# whose builder this project has open in herdr under that name (not closed by hand, not already
# retired), and none of its PRs merged or is open with auto-merge set (else it fails with
# BUILD_MERGING). With CLOSE_DROP set, a story in review or a held child (blocked, held_by:), or one whose builder is closed, will do
# while a PR on story/<name> is open, so a build a bare close kept (keep_build) can be dropped. With merge = agent a close
# that comes before the board is pulled, or while the merge waits on auto-merge, finds the story still
# ready, so only the PR tells. One gh call answers both; when it fails, nothing is counted or cleared,
# and stderr says so.
BUILD_MERGING=3
failed_build() {
  local slug="$1" f="${BOARD}/stories/$1.md" src url prs merging st need_open=""
  [[ "${slug}" =~ ^[a-z0-9-]+$ && -f "${f}" ]] || return 1
  st="$(fm "${f}" status)"
  # A held child (blocked, held_by:) is one a bare close kept, as review holds it.
  [[ "${st}" == ready || ( -n "${CLOSE_DROP}" && ( "${st}" == review || ( "${st}" == blocked && -n "$(get_fm "${f}" held_by)" ) ) ) ]] || return 1
  [[ "${st}" == ready ]] || need_open=1
  case "$(fm "${f}" kind)" in ""|code|docs|chore) ;; *) return 1 ;; esac
  if [[ -z "$(agent_field "$(agent_name "${slug}")" pane_id)" ]]; then
    [[ -n "${CLOSE_DROP}" ]] || return 1
    need_open=1
  fi
  src="$(repo_dir "$(fm "${f}" repo)")" \
    || { echo "swarm: ${slug}: ${src}, so this close counts no failed build and clears nothing" >&2; return 1; }
  if ! url="$(git -C "${src}" remote get-url origin)" \
     || ! prs="$(gh pr list -R "${url}" --head "story/${slug}" --state all --json number,state,url,autoMergeRequest,headRefOid)" \
     || ! merging="$(json "any(p['state'] == 'MERGED' or (p['state'] == 'OPEN' and p.get('autoMergeRequest')) for p in d)" <<< "${prs}")"; then
    echo "swarm: ${slug}: could not list the PRs on story/${slug}, so this close counts no failed build and clears nothing" >&2
    return 1
  fi
  [[ "${merging}" == False ]] || return "${BUILD_MERGING}"
  [[ -z "${need_open}" || "$(json "any(p['state'] == 'OPEN' for p in d)" <<< "${prs}")" == True ]] || return 1
  printf '%s\n' "${prs}"
}

# clear_build <slug> <why> <prs> — clear a build away (a failed one, or one reconcile found merged or
# closed), so the next one starts fresh: in
# the story's repo, its worktree and story/<slug>; each of <prs> (failed_build's gh list) still open,
# closed unmerged with a comment saying <why> (the attempt, or the cause); then story/<slug> on origin. With
# CLOSE_DROP set (close --drop), each step that succeeds is printed as dropped:, with the head SHA of
# each branch (read before it goes) and each PR. A step that fails
# is said on stderr, and the rest still run. A held child (held_by:) loses the hold and its prs: line,
# so it no longer counts as open in touches_rows. A story a pulled commit took off the board is
# cleared in the repo its deleted copy names (fm_gone), and has no hold left to lose.
clear_build() {
  local slug="$1" b="story/$1" src wt url head sha
  src="$(repo_dir "$(fm_gone "${BOARD}/stories/$1.md" repo)")" || { echo "swarm: ${slug}: ${src}; nothing cleared" >&2; return 0; }
  wt="$(worktree_for "${src}" "${slug}")"
  if [[ -e "${wt}" ]]; then
    git -C "${src}" worktree remove --force "${wt}" || echo "swarm: ${slug}: could not remove ${wt}" >&2
    [[ -z "${CLOSE_DROP}" || -e "${wt}" ]] || echo "dropped: the worktree ${wt}"
  fi
  # A worktree whose directory went by hand is still registered, and would keep the branch.
  git -C "${src}" worktree prune || echo "swarm: ${slug}: could not prune ${src}'s worktrees" >&2
  if sha="$(git -C "${src}" rev-parse -q --verify "refs/heads/${b}")"; then
    if git -C "${src}" branch -q -D "${b}"; then
      [[ -z "${CLOSE_DROP}" ]] || echo "dropped: ${b} in ${src}, head ${sha}"
    else
      echo "swarm: ${slug}: could not delete ${b} in ${src}" >&2
    fi
  fi
  while read -r url head; do
    [[ -n "${url}" ]] || continue
    gh pr close "${url}" --comment "swarm.sh close: $2, so this PR is closed unmerged and the next build starts fresh." >/dev/null \
      || { echo "swarm: ${slug}: gh could not close ${url}" >&2; continue; }
    [[ -z "${CLOSE_DROP}" ]] || echo "dropped: ${url}, closed unmerged, head ${head:-unknown} (git push origin ${head:-<sha>}:refs/heads/${b} and reopen it to restore)"
  done < <(json "'\n'.join(p['url'] + ' ' + p.get('headRefOid', '') for p in d if p['state'] == 'OPEN')" <<< "${3:-[]}")
  if sha="$(git -C "${src}" ls-remote --exit-code origin "refs/heads/${b}" 2>/dev/null)"; then
    if git -C "${src}" push -q origin --delete "${b}"; then
      [[ -z "${CLOSE_DROP}" ]] || echo "dropped: ${b} on origin, head ${sha%%[[:space:]]*}"
    else
      echo "swarm: ${slug}: could not delete ${b} on origin" >&2
    fi
  fi
  [[ -f "${BOARD}/stories/$1.md" ]] || return 0
  # A held child's hold goes with its build, and so does the prs: line the hold kept; so does a kept: line.
  if [[ -n "$(get_fm "${BOARD}/stories/$1.md" held_by)" ]]; then
    state_set "${BOARD}/stories/$1.md" held_by "" prs ""
  fi
  [[ -z "$(get_fm "${BOARD}/stories/$1.md" kept)" ]] || state_set "${BOARD}/stories/$1.md" kept ""
}

# close_panes <name> — close <name>'s pane, or its tab when that was the tab's last pane. Only what
# .swarm/state records under exactly <name> is taken: its pane line, its tab records, and for a
# conductor its epic's (close_epic). A conductor's name closes its epic's tabs, with any story panes
# left in them, except a tab close_tabs keeps for a live agent; the conductor's own pane (own_pane)
# then closes alone. A conductor whose pane cannot be found while herdr gives no agent list, or could
# not be closed, is said, and fails; a builder whose pane could not be closed is said, and
# CLOSE_PANE_KEPT is set (close_pane). herdr's names stop at AGENT_NAME_MAX characters, so with
# nothing recorded under a name that long, a live agent herdr lists under its cut (cut_live) may be
# another's: nothing closes, CLOSE_REFUSED says why and CLOSE_PANE_KEPT is set, so nothing is counted,
# cleared or kept. With nothing recorded and nothing live under the cut, nothing closes, as for a
# pane closed by hand.
CLOSE_PANE_KEPT=""; CLOSE_REFUSED=""; CLOSE_KEEP_READ=""
close_panes() {
  local state pane own e="" live
  # Read afresh for each close, unless conductor_busy just read them for this one.
  [[ -n "${CLOSE_KEEP_READ}" ]] || CLOSE_READ=""
  CLOSE_KEEP_READ=""; CLOSE_PANE_KEPT=""; CLOSE_REFUSED=""
  for state in "${STATE_DIR}"/*; do
    [[ -f "${state}" ]] || continue
    pane="$(awk -v n="$1" 'NF > 1 && $2 == n { print $1; exit }' "${state}")"
    [[ -z "${pane}" ]] || { close_pane "${pane}" "$1" "${state}"; return; }
  done
  close_lists
  [[ "$(agent_name "$1")" != conduct-* ]] || e="$(close_epic "$1")"
  if [[ ${#1} -ge ${AGENT_NAME_MAX} ]] && ! has_records "$1" && { [[ -z "${e}" ]] || ! has_records "${e}"; }; then
    live="$(cut_live "$1")"
    if [[ -n "${live}" ]]; then
      CLOSE_REFUSED="close: nothing in .swarm/state is recorded as $1, and herdr lists $(agent_name "$1"), its first ${AGENT_NAME_MAX} characters, on pane ${live}, which may be another agent's that shares the cut, so nothing was closed, counted, cleared or kept: close by the full recorded name, or, if that pane is $1's, close it by hand (herdr pane close <pane>) and close $1 again"
      echo "swarm: ${CLOSE_REFUSED}" >&2; CLOSE_PANE_KEPT=1; return 0
    fi
  fi
  own="$(own_pane "$1" "${e}")"
  [[ -z "${e}" ]] || close_tabs "${e}" "${own}"
  close_tabs "$1" "${own}"
  [[ -z "${own}" ]] || close_pane "${own}" "$1" "" alone || true
  [[ -z "${CLOSE_PANE_KEPT}" ]] || die "close: $1's pane ${own} could not be closed, so it is still open"
  [[ -n "${own}" || -n "${CLOSE_AGENTS_OK}" || "$(agent_name "$1")" != conduct-* ]] \
    || die "close: herdr gave no agent list and no tab record names $1's pane, so it could not be found and is still open"
}

# has_records <label> — a tab record of <label>, or of its numbered overflow, is in .swarm/state.
has_records() {
  local s
  for s in "${STATE_DIR}/$1" "${STATE_DIR}/$1"-*; do
    [[ -f "${s}" ]] && label_record "${s}" "$1" && return 0
  done
  return 1
}

# close_epic <conductor> — the label of its epic's tabs, or nothing. It is the name without conduct-
# when a brief of that name exists (.swarm/briefs/<name>.md, whoever's: start_conductor's, or a
# builder's whose slug it is, as on main), when the name is not AGENT_NAME_MAX long, so not cut, or
# when the records hold no name under it. A cut that is the backlog conductor's (conductor_name
# backlog: AGENT_NAME_MAX long for a project directory name of 9 or more characters, its brief under
# conduct-backlog, so no record is under the name) is backlog's, as conduct_epic maps it. Else, when
# the records hold one name under the cut (cut_record), it is that one's epic if it is a conductor's:
# conduct-<epic> with its brief, and no story of that name, since a story's slug may start with
# conduct- too. Two names under the cut, or one that is no conductor's, give nothing: the cut is not
# this conductor's alone, and the name without conduct- may be a third epic's label. With two it says
# so on stderr, since the close goes on and closes no epic's tabs, and stdout is the label.
close_epic() {
  local full rc=0
  if [[ -f "${PROJECT_DIR}/.swarm/briefs/$1.md" || ${#1} -ne ${AGENT_NAME_MAX} ]]; then echo "${1#conduct-}"; return 0; fi
  [[ "$1" != "$(conductor_name backlog)" ]] || { echo backlog; return 0; }
  full="$(cut_record "$1")" || rc=$?
  if [[ ${rc} -eq 1 ]]; then echo "${1#conduct-}"
  elif [[ ${rc} -eq 0 && "${full}" == conduct-* && -f "${PROJECT_DIR}/.swarm/briefs/${full}.md" && ! -f "${BOARD}/stories/${full}.md" ]]; then
    echo "${full#conduct-}"
  elif [[ ${rc} -eq 2 ]]; then
    echo "swarm: close: $1 is the cut of more than one recorded name, so no epic's tabs were closed: close by the conductor's full name (conduct-<epic>)" >&2
  fi
}

# cut_live <name> — the panes this project recorded where herdr lists an agent under <name>'s agent
# name (CLOSE_AGENTS), comma-separated.
cut_live() {
  local p ours out=""
  ours="$(own_panes)"
  while read -r p; do
    # A here-string, not a pipe: grep -q stops at its match, and under pipefail own_panes' SIGPIPE would fail it.
    if [[ -n "${p}" ]] && grep -qxF -- "${p}" <<< "${ours}"; then out+="${out:+, }${p}"; fi
  done < <(awk -v n="$(agent_name "$1")" '$3 == n { print $1 }' <<< "${CLOSE_AGENTS}")
  printf '%s' "${out}"
}

# own_pane <name> [epic] — the pane this project's agent <name> holds. A conductor's (with its epic)
# is its tab records' line named conductor (<epic>'s and their numbered overflow's, or its own
# label's for the backlog), confirmed by herdr's pane list when herdr gave one, so a line a gone pane
# left is passed over. Else, for a name shorter than AGENT_NAME_MAX, it is herdr's (CLOSE_AGENTS)
# under that name, on a pane a tab record has: herdr holds a longer name only cut, which never says
# whose it is.
own_pane() {
  local p n s
  if [[ -n "${2:-}" ]]; then
    for s in "${STATE_DIR}/$2" "${STATE_DIR}/$2"-* "${STATE_DIR}/$1"; do
      [[ -f "${s}" ]] || continue
      label_record "${s}" "$2" || [[ "${s##*/}" == "$1" ]] || continue
      while read -r p n; do
        [[ "${n}" == conductor ]] || continue
        [[ -z "${CLOSE_PANES}" ]] || awk -v p="${p}" '$1 == p { f = 1 } END { exit !f }' <<< "${CLOSE_PANES}" || continue
        echo "${p}"; return 0
      done < "${s}"
    done
  fi
  [[ ${#1} -lt ${AGENT_NAME_MAX} ]] || return 0
  p="$(awk -v n="$(agent_name "$1")" '$3 == n { print $1; exit }' <<< "${CLOSE_AGENTS}")"
  # A here-string, not a pipe: grep -q stops at its match, and under pipefail own_panes' SIGPIPE would fail it.
  if [[ -n "${p}" ]] && grep -qxF -- "${p}" <<< "$(own_panes)"; then echo "${p}"; fi
}

# close_pane <pane> <name> [tab-record] [alone] — close <pane> and drop it from its tab record (found
# when not given), or close that record's own tab (close_tab, never close_tabs' label sweep, which
# takes sibling and overflow tabs) when it is the record's last pane, unless alone is given; when that
# tab is kept for a live agent herdr has in it besides, or herdr has no tab of that label, <pane>
# closes alone. Fails when no tab record has it. The binary's _pane-gone closes the pane: a pane herdr
# answers pane_not_found for is gone, and counts as closed, so its record goes and that is said. When
# herdr could not list that tab or close the pane, the pane and its record are kept, that is said,
# CLOSE_PANE_KEPT is set for the caller to act on, and it succeeds: under errexit a failure here would
# stop reconcile's loop over merged stories. A pane it closes by itself, or finds gone, gets its
# pane-closed line in events.tsv (pane_closed), with the name its tab record held; one it closes with
# its tab gets it from close_tab.
close_pane() {
  local state="${3:-}" id rec shut
  if [[ -z "${state}" ]]; then
    for state in "${STATE_DIR}"/*; do
      [[ -f "${state}" ]] && record_has "${state}" "$1" && break
      state=""
    done
  fi
  [[ -n "${state}" ]] || return 1
  if [[ -z "${4:-}" && $(wc -l < "${state}") -le 1 ]]; then
    if ! id="$(tab_ids "${state}")"; then
      echo "kept pane $2 ($1) in tab ${state##*/}: herdr could not list its workspace's tabs, so neither was checked nor closed"
      CLOSE_PANE_KEPT=1; return 0
    fi
    # With no herdr tab of that label there is none to close: the pane closes by itself below.
    [[ -z "${id}" ]] || close_tab "${state}" "${id}" "$1"
  fi
  [[ -f "${state}" ]] || return 0
  rec="$(awk -v p="$1" 'NF == 2 && $1 == p { print $2; exit }' "${state}")"
  # The binary closes the pane through herdr and prints closed, gone (herdr has no such pane) or open.
  # Checked, not left to errexit: a caller's `|| true` turns that off here.
  if ! shut="$(binary_run _pane-gone "$1")"; then
    echo "swarm: could not close pane $2 ($1): it is still open, and its tab record keeps it" >&2
    CLOSE_PANE_KEPT=1; return 0
  fi
  record_drop "${state}" "$1"
  pane_closed "$1" "$2" "${rec}"
  if [[ "${shut}" == gone ]]; then echo "closed pane $2: herdr had no pane $1 any more, so only its record went"
  else echo "closed pane $2"
  fi
}

# pane_closed <pane> <name> [recorded] [slug] — events.tsv's pane-closed line for a pane this script
# closed: its target <name> (- for none), its tail pane=<pane> and agent_fields' slug= and role=. Those
# are read from [recorded], the name the pane's tab record held, which is whole: a retired one
# (<name>-done) reads the name it held before, on RETIRED_LOG's exact pane and name, so a review
# agent's name of AGENT_NAME_MAX or more keeps its slug. With no record, or a retired one
# RETIRED_LOG lacks, from <name>, as agent_fields reads it; so too with a recorded `conductor`, the
# word start_conductor records in place of the name. [slug], when the caller has it, is the slug.
pane_closed() {
  local who="${3:-}" whole="" old kv=()
  [[ "${who}" != - && "${who}" != conductor ]] || who=""
  if [[ "${who}" =~ -done[0-9]*$ ]]; then
    old="$(awk -F'\t' -v p="$1" -v n="${who}" '$1 == p && $2 == n { o = $3 } END { print o }' "${RETIRED_LOG}" 2>/dev/null)" || old=""
    if [[ -n "${old}" ]]; then who="${old}"; whole=1; fi
  elif [[ -n "${who}" ]]; then whole=1
  fi
  [[ -n "${who}" ]] || who="$2"
  read -r -a kv <<< "$(agent_fields "${who}" "${4:-}" "${whole}")"
  record_event pane-closed "${2:--}" ok "pane=$1" "${kv[@]+"${kv[@]}"}"
}

# tab_conductor <tab-label> — the conductor's name for a tab record's `conductor` line (start_conductor
# records that word, not its name). The backlog conductor's tab is labelled with its name
# (conductor_name backlog), so that label, or its numbered overflow, is the name. Otherwise
# conductor_name of the record's label, or, for a numbered overflow (<label>-<n>) no epic is named
# for, of <label>.
tab_conductor() {
  local l="$1" b
  b="$(conductor_name backlog)"
  if [[ "${l}" == "${b}" || ( "${l}" =~ -[0-9]+$ && "${l%-*}" == "${b}" ) ]]; then echo "${b}"; return 0; fi
  [[ ! "${l}" =~ -[0-9]+$ || -f "${BOARD}/epics/${l}.md" ]] || l="${l%-*}"
  conductor_name "${l}"
}

# label_record <tab-record> <label> — succeed when the record is <label>'s own or its numbered
# overflow's (<label>-2 ...), never a longer label's: epic ce-foo's, or a story backlog-x's, is not
# ce's or the backlog's.
label_record() {
  local r="${1#"${STATE_DIR}/$2"}"
  [[ "${1}" == "${STATE_DIR}/$2"* && ( -z "${r}" || "${r}" =~ ^-[0-9]+$ ) ]]   # loose-match: ok r, the rest after the prefix, is checked to be empty or -<n>
}

# record_has <tab-record> <pane> — succeed when the record has a line for <pane>.
record_has() { awk -v p="$2" 'NF <= 2 && $1 == p { f = 1 } END { exit !f }' "$1"; }

# record_drop <tab-record> <pane> — drop <pane>'s line from the record, and the record once it is empty.
record_drop() {
  awk -v p="$2" '!(NF <= 2 && $1 == p)' "$1" > "$1.tmp" && mv "$1.tmp" "$1"
  [[ -s "$1" ]] || rm -f "$1"
}

# record_kept <tab-record> <pane> <name> <agent> — put a pane close_tabs kept in <tab-record>, its line
# moved from any other tab record, so the kept tab stays recorded; succeed when the record has it then.
# Only this project's: a pane in no record whose <agent> has no agents.tsv line here (a user's own
# session, another project's agent, one with no name) is kept open but never recorded, and fails.
record_kept() {
  local s ours=""
  record_has "$1" "$2" 2>/dev/null && return 0
  for s in "${STATE_DIR}"/*; do
    [[ -f "${s}" && "${s}" != "$1" && "${s}" != *.tmp ]] || continue
    record_has "${s}" "$2" || continue
    ours=1; record_drop "${s}" "$2"
  done
  if [[ -z "${ours}" ]]; then
    [[ -n "$4" && -f "${AGENTS_LOG}" ]] || return 1
    awk -F'\t' -v n="$4" '$3 == n { f = 1 } END { exit !f }' "${AGENTS_LOG}" || return 1
  fi
  echo "$2 $3" >> "$1"
}

# close_lists — what close's guard reads once per close (close_panes clears CLOSE_READ): herdr's
# panes as "<pane> <tab>" lines (CLOSE_PANES, empty when herdr gave none) and agents as "<pane>
# <status> <name>" lines, "-" for an agent with no name (CLOSE_AGENTS; CLOSE_AGENTS_OK is empty when
# herdr gave no agent list), Claude Code's list (CLOSE_CLAUDE, claude_agents' JSON or empty when it
# failed), the tab records' lines (CLOSE_RECORDS) and the names agents started under (CLOSE_STARTED,
# agents.tsv's). The open PRs (close_heads) and the records' full names (close_stories) are read
# when first asked for. herdr's status is the word for an agent no session answers for, as in
# read_state.
CLOSE_READ=""
close_lists() {
  [[ -z "${CLOSE_READ}" ]] || return 0
  CLOSE_READ=1
  CLOSE_PANES="$(herdr pane list 2>/dev/null </dev/null | json "'\n'.join('%s %s' % (p['pane_id'], p.get('tab_id') or '-') for p in d['result']['panes'])" 2>/dev/null)" || CLOSE_PANES=""
  CLOSE_AGENTS_OK=1
  CLOSE_AGENTS="$(herdr agent list 2>/dev/null </dev/null | json "'\n'.join('%s %s %s' % (a['pane_id'], a.get('agent_status') or 'unknown', a.get('name') or '-') for a in d['result']['agents'])" 2>/dev/null)" \
    || { CLOSE_AGENTS=""; CLOSE_AGENTS_OK=""; }
  CLOSE_CLAUDE="$(claude_agents </dev/null)" || CLOSE_CLAUDE=""
  CLOSE_RECORDS="$(cat "${STATE_DIR}"/* 2>/dev/null || true)"
  CLOSE_STARTED="$(awk -F'\t' 'NF == 7 { print $3 }' "${AGENTS_LOG}" 2>/dev/null || true)"
  CLOSE_HEADS=""; CLOSE_HEAD_SRCS=""; CLOSE_STORIES=""; CLOSE_STORIES_READ=""
}

# close_heads <repo-dir> — read the heads of the open PRs on the repo's origin into CLOSE_HEADS
# ("<repo-dir>\t<head>" lines), once per repo per close; fails (1) with no origin, which has no PR,
# and (2) when gh cannot tell.
close_heads() {
  local rc url heads
  rc="$(awk -F'\t' -v s="$1" '$1 == s { print $2; exit }' <<< "${CLOSE_HEAD_SRCS}")"
  if [[ -z "${rc}" ]]; then
    rc=0
    if ! url="$(git -C "$1" remote get-url origin 2>/dev/null)"; then rc=1
    # ponytail: 1000 open PRs per repo; page through gh api if a repo ever holds more.
    elif ! heads="$(gh pr list -R "${url}" --state open --limit 1000 --json headRefName --jq '.[].headRefName' </dev/null 2>/dev/null)"; then rc=2
    else CLOSE_HEADS+="$(awk -v s="$1" 'NF { print s "\t" $0 }' <<< "${heads}")"$'\n'; fi
    CLOSE_HEAD_SRCS+="$1"$'\t'"${rc}"$'\n'
  fi
  return "${rc}"
}

# close_stories — the full names the records hold (cut_names: the stories', the briefs' and the tab
# records' pane names) into CLOSE_STORIES, once per close, for cut_record to match each herdr name
# against: a long name's agent is known to herdr by its first AGENT_NAME_MAX characters (agent_name).
close_stories() {
  [[ -z "${CLOSE_STORIES_READ}" ]] || return 0
  CLOSE_STORIES_READ=1
  CLOSE_STORIES="$(cut_names)"
}

# live_agents <tab-ids> <tab-record> [pane] — set LIVE to each agent in a pane of those tabs, <pane>'s
# aside, that a tab close must not take, as "<pane>\t<name>\t<why>\t<herdr's name or ->" lines: the
# pane running this command (HERDR_PANE_ID), whatever is in it, since a review agent idles there while
# its own swarm.sh tell or merge runs in the background and steps the build up or reconciles; working
# or waiting (session_state, else herdr's status), its state unknown (herdr gave no agent list too)
# or any other not known to be idle or finished, its story's PR open on story/<name>
# (close_heads) or gh could not say, or, for a name agent_name may have cut, no story found: the
# records hold no name under it, or two (cut_record), or one that is no story's. The panes are
# herdr's (close_lists), since a pane moved in by hand closes with the tab and one moved out does
# not; the record's stand in when herdr lists none in those tabs. <name> is the record's
# (record_name), else that story's, else herdr's, else the pane. A recorded pane with no agent yet
# is kept (starting); an unrecorded one, or a story whose repo has no origin, has nothing to keep.
# It runs in close_tabs' own shell, so what close_heads and close_stories read lasts the close.
live_agents() {
  local panes pane st who name s f src rc
  LIVE=""
  # The ids space-separated (two tabs can share a label; close_tabs joins them), matched as " <id> ".
  panes="$(awk -v t=" $1 " 'index(t, " " $2 " ") { print $1 }' <<< "${CLOSE_PANES}")"
  [[ -n "${panes}" || ! -f "$2" ]] || panes="$(awk '{ print $1 }' "$2")"
  while read -r pane; do
    [[ -n "${pane}" && "${pane}" != "${3:-}" ]] || continue
    name="$(record_name "${pane}" "${CLOSE_RECORDS}")"
    if [[ "${pane}" == "${HERDR_PANE_ID:-}" ]]; then
      who="$(awk -v p="${pane}" '$1 == p && $3 != "-" { print $3; exit }' <<< "${CLOSE_AGENTS}")"
      live_line "${pane}" "${name:-${who:-${pane}}}" "the pane running this command" "${who:--}"; continue
    fi
    if [[ -z "${CLOSE_AGENTS_OK}" ]]; then live_line "${pane}" "${name:-${pane}}" "herdr gave no agent list, so its state is unknown" -; continue; fi
    read -r _ st who <<< "$(awk -v p="${pane}" '$1 == p { print; exit }' <<< "${CLOSE_AGENTS}")"
    if [[ -z "${st}" ]]; then
      # No agent in it: one a tab record has may be one still starting (next_pane records the pane
      # before start_agent's agent start), so it is kept; any other holds nothing to lose.
      ! awk -v p="${pane}" '$1 == p { f = 1 } END { exit !f }' <<< "${CLOSE_RECORDS}" \
        || live_line "${pane}" "${name:-${pane}}" "starting: no agent in it yet" -
      continue
    fi
    [[ "${who}" != - ]] || who=""
    if [[ -z "${name}" && ${#who} -eq ${AGENT_NAME_MAX} ]]; then
      close_stories
      # Only a story's: any other name (a review agent's brief) says nothing of what its agent holds.
      name="$(cut_record "${who}" "${CLOSE_STORIES}")" && [[ -f "${BOARD}/stories/${name}.md" ]] \
        || { live_line "${pane}" "${who}" "its story could not be found" "${who}"; continue; }
    fi
    name="${name:-${who:-${pane}}}"
    s=herdr; [[ -z "${who}" ]] || s="$(session_state "${who}" "${CLOSE_CLAUDE}" </dev/null)"
    # No session to ask, or Claude Code lists none live under the recorded id (gone: exited, or a new
    # session): herdr's status answers, so an agent herdr has working is kept.
    [[ "${s}" != herdr && "${s}" != gone ]] || s="herdr:${st}"
    case "${s}" in
      busy|herdr:working) live_line "${pane}" "${name}" working "${who:--}"; continue ;;
      waiting*|herdr:blocked) live_line "${pane}" "${name}" waiting "${who:--}"; continue ;;
      # Finished, as tell and free_agent_name read it.
      idle|herdr:idle|herdr:done) ;;
      *)
        # A retired builder is finished too: retire_agent renames it <slug>-done, a name no agent
        # started under, so agents.tsv has no line for it (a live builder whose slug ends in -done
        # was started under it). Any other state (herdr's starting or error, or one that could not
        # be read) is not known to be idle: kept.
        if [[ "${who}" =~ -done[0-9]*$ ]] && ! grep -qxF -- "${who}" <<< "${CLOSE_STARTED}"; then :
        elif [[ "${s}" == unknown || "${s}" == herdr:unknown ]]; then live_line "${pane}" "${name}" "its state could not be read" "${who:--}"; continue
        else live_line "${pane}" "${name}" "state ${s#herdr:}" "${who:--}"; continue; fi ;;
    esac
    f="${BOARD}/stories/${name}.md"
    [[ "${name}" =~ ^[a-z0-9-]+$ && -f "${f}" ]] || continue
    src="$(repo_dir "$(fm "${f}" repo)")" || { echo "swarm: ${name}: ${src}, so no PR of its was looked for" >&2; continue; }
    rc=0; close_heads "${src}" || rc=$?
    case ${rc} in
      0) ! grep -qxF -- "${src}"$'\t'"story/${name}" <<< "${CLOSE_HEADS}" || live_line "${pane}" "${name}" "PR open" "${who:--}" ;;
      2) live_line "${pane}" "${name}" "gh could not list its PRs" "${who:--}" ;;
    esac
  done <<< "${panes}"
}

# live_line <pane> <name> <why> <agent> — one line of LIVE.
live_line() { LIVE+="$1"$'\t'"$2"$'\t'"$3"$'\t'"$4"$'\n'; }

# tidy [--yes] — tidy's first half (tidy_worktrees is the second): the panes this script opened that
# hold nothing to read any more: no agent in them
# (a start that failed) or a retired agent (<name>-done, left open by retire_agent).
# It also lists a builder, review agent or epic conductor that herdr has done or idle once its story or
# epic has left origin's board, with nothing uncommitted or unpushed in its worktree, and names one it
# keeps for such work (internal/drive's DoneOffBoard). Lists them; with
# --yes, closes them, drops them from the tab records and logs a pane-closed line for each it closed
# (pane_closed). Working and waiting agents are never
# touched, nor the pane this runs in. Run it when nothing is starting: a pane whose agent is still
# starting has no agent yet, so it looks empty.
tidy_panes() {
  local yes="${1:-}" agents panes closable pane name reason file line close="" kept="" rec n=0
  [[ "${yes}" != --yes || -n "${HERDR_PANE_ID:-}" ]] || die "tidy --yes: HERDR_PANE_ID is not set, so this pane could not be kept open"
  agents=$(herdr agent list 2>/dev/null) || die "tidy: herdr gave no agent list"
  panes=$(herdr pane list 2>/dev/null) || die "tidy: herdr gave no pane list"
  # The binary's _tidy-panes entry (cmd/swarm/tidy_panes.go) picks them, one <pane>\t<name>\t<reason>\t<tab>
  # line each. It fails on a list it cannot read, saying why on stderr, and with no binary binary_run's
  # die ends only the $(...): either way tidy closes nothing and dies with its own line.
  # The two lists go on stdin with a NUL between them, never as arguments: Linux refuses one argument
  # past 131,072 bytes, and a list that long is what tidy is run to shrink.
  closable=$(SWARM_OWN="$(own_panes)" binary_run _tidy-panes "${STATE_DIR}" "${HERDR_PANE_ID:-}" \
    < <(printf '%s\0%s' "${agents}" "${panes}")) || die "tidy: could not read herdr's lists"
  # A line with a fifth field, keep, is a pane tidy keeps and names.
  while IFS= read -r line; do
    [[ -n "${line}" ]] || continue
    if [[ "${line}" == *$'\t'keep ]]; then kept+="${line%$'\t'keep}"$'\n'; else close+="${line}"$'\n'; fi
  done <<< "${closable}"
  while IFS=$'\t' read -r pane name reason file; do
    [[ -n "${pane}" ]] || continue
    case "${reason}" in
      done\;*) echo "  close ${name} (${reason})  [${file} ${pane}]" ;;
      *) echo "  ${name}  ${reason}  [${file} ${pane}]" ;;
    esac
  done <<< "${close%$'\n'}"
  while IFS=$'\t' read -r pane name reason file; do
    [[ -z "${pane}" ]] || echo "  keep ${name} (${reason})  [${file} ${pane}]"
  done <<< "${kept%$'\n'}"
  if [[ -z "${close}" ]]; then echo "no pane to close"; return 0; fi
  if [[ "${yes}" != --yes ]]; then echo "(swarm.sh tidy --yes closes them)"; return 0; fi
  while IFS=$'\t' read -r pane name reason file; do
    herdr pane close "${pane}" >/dev/null 2>&1 || { echo "could not close ${pane} (${name})"; continue; }
    rec="$(awk -v p="${pane}" 'NF == 2 && $1 == p { print $2; exit }' "${STATE_DIR}/${file}")"
    { awk -v p="${pane}" '$1 != p' "${STATE_DIR}/${file}" > "${STATE_DIR}/${file}.tmp" && mv "${STATE_DIR}/${file}.tmp" "${STATE_DIR}/${file}"; } \
      || die "tidy: closed ${pane} but could not update ${STATE_DIR}/${file}"
    [[ -s "${STATE_DIR}/${file}" ]] || rm -f "${STATE_DIR}/${file}"
    pane_closed "${pane}" "${name}" "${rec}"
    n=$((n + 1))
  done <<< "${close%$'\n'}"
  echo "closed ${n}"
}

# tidy_worktrees [--yes] — tidy's second half: the worktrees of the project's repo under <repo>-wt/
# (worktree_for) that hold nothing to lose. One is removable when, checked in this order:
# - its folder name is no story on the board (stories/<name>.md)
# - git has not locked it
# - no herdr pane is open in it or in a folder under it
# - its branch has no open PR (close_heads), so a board-pr or release worktree still in use stays
# - `git status --porcelain` in it prints nothing
# - its HEAD is on origin: origin/<its branch> as this clone last saw it contains it (a push from the
#   worktree sets that ref, and a branch GitHub deleted once its PR merged leaves it behind), or
#   origin's base branch (base_for, fetched once) does
# It lists each removable one, then each kept one with the first reason that kept it. With --yes it
# removes the removable ones with `git worktree remove` (never --force, so git refuses one that has
# gained uncommitted changes since), runs `git worktree prune`, and prints how many it removed and
# the space freed. The main checkout is never in <repo>-wt/, so it is never listed. Local branches
# stay, and so do the worktrees of a story's other repo (repo:). herdr's pane list, the open PRs and
# the fetch happen only once a worktree gets that far; the pane list is read after tidy_panes closed
# its panes.
tidy_worktrees() {
  local yes="${1:-}" wtdir real list path head branch locked name why st kb rc where panes="" read_panes="" base="" fetched="" go="" kept="" n=0 m=0 freed=0
  [[ ${PROJECT_IS_GIT} == 1 ]] || { echo "worktrees: the project is not a git repo, so none were looked at"; return 0; }
  wtdir="$(dirname "$(worktree_for "${PROJECT_DIR}" x)")"; real="${wtdir}"
  [[ ! -d "${wtdir}" ]] || real="$(cd "${wtdir}" && pwd -P)"
  # One <path>\t<HEAD>\t<branch, or - when detached>\t<1 when locked> line per worktree whose folder is
  # in <repo>-wt/, as git names it or through any symlink in the way.
  # shellcheck disable=SC2016 # $0 and $2 are awk's
  list="$(git -C "${PROJECT_DIR}" worktree list --porcelain | awk -v d="${wtdir}" -v r="${real}" '
    function emit(  up) { if (p == "") return; up = p; sub(/\/[^\/]*$/, "", up); if (up == d || up == r) print p "\t" h "\t" b "\t" l; p = "" }
    /^worktree / { emit(); p = substr($0, 10); h = ""; b = "-"; l = 0 }
    /^HEAD / { h = $2 }
    /^branch refs\/heads\// { b = substr($0, 19) }
    /^locked/ { l = 1 }
    END { emit() }')" || { echo "worktrees: git could not list the worktrees of ${PROJECT_DIR}"; return 1; }
  [[ -n "${list}" ]] || { echo "worktrees: none under ${wtdir}"; return 0; }
  echo "worktrees under ${wtdir}:"
  CLOSE_HEADS=""; CLOSE_HEAD_SRCS=""
  while IFS=$'\t' read -r path head branch locked <&3; do
    name="${path##*/}"; why=""
    # A folder removed by hand: git worktree prune drops its record, and there is nothing to remove.
    [[ -d "${path}" ]] || continue
    if [[ -f "${BOARD}/stories/${name}.md" ]]; then why="its story is on the board"
    elif [[ "${locked}" == 1 ]]; then why="it is locked (git worktree unlock it first)"
    fi
    if [[ -z "${why}" ]]; then
      if [[ -z "${read_panes}" ]]; then
        read_panes=1
        panes="$(herdr pane list 2>/dev/null </dev/null | json "'\n'.join('%s\t%s' % (p.get('pane_id') or '-', (p.get('cwd') or '').rstrip('/')) for p in d['result']['panes'])" 2>/dev/null)" \
          || { echo "worktrees: herdr gave no pane list, so none were removed"; return 1; }
      fi
      why="$(A="${path}" B="${wtdir}/${name}" awk -F'\t' '$2 != "" && ($2 == ENVIRON["A"] || index($2, ENVIRON["A"] "/") == 1 || $2 == ENVIRON["B"] || index($2, ENVIRON["B"] "/") == 1) { print "pane " $1 " is open in it"; exit }' <<< "${panes}")"
    fi
    if [[ -z "${why}" && "${branch}" != - ]]; then
      rc=0; close_heads "${PROJECT_DIR}" || rc=$?
      case ${rc} in
        0) ! grep -qxF -- "${PROJECT_DIR}"$'\t'"${branch}" <<< "${CLOSE_HEADS}" || why="its branch ${branch} has an open PR" ;;
        2) why="gh could not list the open PRs, so whether ${branch} has one is unknown" ;;
      esac
    fi
    if [[ -z "${why}" ]]; then
      if ! st="$(git -C "${path}" status --porcelain 2>/dev/null)"; then why="git status fails in it"
      elif [[ -n "${st}" ]]; then why="it has uncommitted work"
      fi
    fi
    if [[ -z "${why}" ]] && ! { [[ "${branch}" != - ]] && git -C "${PROJECT_DIR}" merge-base --is-ancestor "${head}" "refs/remotes/origin/${branch}" 2>/dev/null; }; then
      [[ -n "${fetched}" ]] || { fetched=1; base="$(base_for "${PROJECT_DIR}" </dev/null)" || base=""; }
      where="its detached HEAD ${head:0:7} is not on origin/${base}"
      [[ "${branch}" == - ]] || where="its HEAD ${head:0:7} is on neither origin/${branch} nor origin/${base}"
      if [[ -z "${base}" ]]; then why="origin's base branch could not be fetched, so whether its HEAD ${head:0:7} is on origin is unknown"
      elif ! git -C "${PROJECT_DIR}" merge-base --is-ancestor "${head}" "refs/remotes/origin/${base}" 2>/dev/null; then
        why="it has commits not on origin (${where})"
      fi
    fi
    if [[ -n "${why}" ]]; then kept+="  keep    ${name}  ${why}"$'\n'; continue; fi
    go+="${path}"$'\t'"${name}"$'\n'; m=$((m + 1))
    where="${branch}"; [[ "${where}" != - ]] || where="detached HEAD"
    echo "  remove  ${name}  (${where}: nothing uncommitted, HEAD on origin)"
  done 3<<< "${list}"
  printf '%s' "${kept}"
  if [[ ${m} -eq 0 ]]; then echo "no worktree to remove"; return 0; fi
  if [[ "${yes}" != --yes ]]; then echo "(swarm.sh tidy --yes removes the ${m} marked remove)"; return 0; fi
  while IFS=$'\t' read -r path name <&3; do
    [[ -n "${path}" ]] || continue
    # du fails on a file it cannot read, but still prints the total it could.
    kb="$( { du -sk "${path}" 2>/dev/null || true; } | awk 'NR == 1 { print $1 }')"
    if why="$(git -C "${PROJECT_DIR}" worktree remove "${path}" 2>&1 </dev/null)"; then
      n=$((n + 1)); freed=$((freed + ${kb:-0}))
    else
      echo "could not remove ${name}: ${why%%$'\n'*}"
    fi
  done 3<<< "${go}"
  git -C "${PROJECT_DIR}" worktree prune || echo "worktrees: git worktree prune failed in ${PROJECT_DIR}"
  echo "removed ${n} of ${m} worktrees, freed $(kb_size "${freed}")"
}

# TIDY_BOARD_DAYS: how long a later or blocked story's file goes unchanged in git before tidy --board
# lists it.
TIDY_BOARD_DAYS=30

# tidy_board — tidy --board: the stories and epics on the board for the lead to go through with the
# user, one line each with every reason that names it and the day git last changed its file:
# - a story whose status is later or blocked and whose file no commit changed in TIDY_BOARD_DAYS
# - a story whose epic: names an epic not on the board
# - a story whose depends_on names a slug that is neither a story or epic on the board nor a file
#   under stories/ or epics/ in the board's git history (a hand step such as operator:<x> is no slug,
#   so it is skipped)
# - an epic whose stories have all left the board but that is still there (epic_built: a missed
#   finish)
# It changes no file and makes no gh call. The dates come from one git log over the board's stories/
# and epics/, so a file with uncommitted changes, or none committed yet, counts as changed today. On a
# board outside git it can read no dates or history, so it says so, judges no age and reads every
# depends_on not on the board as gone. Every story's story_deps is read in one start of the binary;
# when that read fails (list_lines) it says so and judges no depends_on.
tidy_board() {
  local now hist="" dirty="" ingit=1 f slug st ep why line="" n=0 total=0 d dep when i stories=() sdeps=()
  now="$(date +%s)"
  board_snapshot "${TMPDIR:-/tmp}/swarm-tidy-board.$$.written" || true
  if git -C "${BOARD}" rev-parse -q --verify HEAD >/dev/null 2>&1; then
    # One "<path><TAB><commit time><TAB><day>" line per file under stories/ or epics/ that git ever had,
    # from its newest commit: the log runs newest first, so the first time a path shows is its last
    # change. A commit's own line is "<time><TAB><day>"; a path starts with stories/ or epics/.
    # shellcheck disable=SC2016 # $0 is awk's
    hist="$(git -C "${BOARD}" log --relative --no-renames --format='%ct%x09%cs' --name-only -- stories/ epics/ \
      | awk '/^[0-9]+\t/ { t = $0; next } $0 != "" && !($0 in s) { s[$0] = 1; print $0 "\t" t }')" \
      || die "tidy --board: git could not read the history of ${BOARD}"
    # Changed since the last commit, or untracked: a slug made again after its old file was deleted
    # is untracked, and must not take the old file's date.
    dirty="$(git -C "${BOARD}" diff --relative --name-only HEAD -- stories/ epics/ \
      && git -C "${BOARD}" ls-files --others --exclude-standard -- stories/ epics/)" \
      || die "tidy --board: git could not read the uncommitted changes in ${BOARD}"
  else
    ingit=0
    echo "board: ${BOARD} has no git history, so no age is judged and every depends_on not on the board reads as gone"
  fi
  while IFS= read -r f; do stories+=("${f}"); done < <(board stories)
  if [[ ${#stories[@]} -gt 0 ]]; then
    if list_lines story_deps "${stories[@]}"; then sdeps=("${LIST_LINES[@]}")
    else echo "board: the stories' depends_on could not be read, so none is judged"; fi
  fi
  for i in ${stories[@]+"${!stories[@]}"}; do
    f="${stories[i]}"
    slug="${f##*/}"; slug="${slug%.md}"; why=""; total=$((total + 1))
    when="$(tidy_board_when "stories/${slug}.md")"
    st="$(fm "${f}" status)"
    if [[ ${ingit} == 1 && ( "${st}" == later || "${st}" == blocked ) ]]; then
      d=$(( (now - ${when%% *}) / 86400 ))
      (( d < TIDY_BOARD_DAYS )) || why+="; ${st}, and unchanged for ${d} days"
    fi
    ep="$(fm "${f}" epic)"
    [[ -z "${ep}" || -f "${BOARD}/epics/${ep}.md" ]] || why+="; its epic ${ep} is not on the board"
    for dep in ${sdeps[i]-}; do
      [[ "${dep}" =~ ^[a-z0-9-]+$ ]] || continue
      [[ ! -f "${BOARD}/stories/${dep}.md" && ! -f "${BOARD}/epics/${dep}.md" ]] || continue
      ! awk -F'\t' -v a="stories/${dep}.md" -v b="epics/${dep}.md" '$1 == a || $1 == b { f = 1; exit } END { exit !f }' <<< "${hist}" \
        || continue
      why+="; its depends_on ${dep} is neither on the board nor in its git history"
    done
    [[ -n "${why}" ]] || continue
    line+="  story  ${slug}  ${why#; }  (last changed ${when#* })"$'\n'; n=$((n + 1))
  done
  while IFS= read -r f <&3; do
    slug="${f##*/}"; slug="${slug%.md}"; total=$((total + 1))
    epic_built "${slug}" || continue
    when="$(tidy_board_when "epics/${slug}.md")"
    line+="  epic   ${slug}  every story of it has left the board, but it is still here: finish it with swarm.sh finish ${slug}  (last changed ${when#* })"$'\n'
    n=$((n + 1))
  done 3< <(board epics)
  if [[ ${n} -eq 0 ]]; then
    echo "board: nothing to go through (${total} stories and epics looked at)"
  else
    echo "board: ${n} of ${total} stories and epics to go through with the user:"
    printf '%s' "${line}"
    echo "(tidy --board changes nothing. For each line the user drops, take it off the board in a board PR, or with swarm.sh drop <slug> <reason> for an escalated story; a keep needs nothing.)"
  fi
  tidy_board_decided
}

# TIDY_DECIDED_HEAD: the line that opens an epic's list of calls the lead made alone, as the lead writes
# it: this text, then the day, "(YYYY-MM-DD)", and the rest of the line.
TIDY_DECIDED_HEAD='**Decided by the lead ('

# tidy_board_decided — tidy --board's last section: every call the lead made alone and wrote into an
# epic on the board, so the user can read and overrule them in one place. An epic's list is the
# "- " items right under a line that starts with TIDY_DECIDED_HEAD and a day; an indented line goes on
# with the item above it, and any other line ends the list. One line per item, "<day>  <epic>  <text>",
# newest day first; items of one day keep the epics' order and their own. No such list says so.
# Not yet ported: close-board-go (epic port-close) ports tidy --board, this section with it.
tidy_board_decided() {
  local f epic_files=() rows
  while IFS= read -r f; do epic_files+=("${f}"); done < <(board epics)
  rows=""
  if [[ ${#epic_files[@]} -gt 0 ]]; then
    # shellcheck disable=SC2016 # $0 is awk's
    rows="$(awk -v head="${TIDY_DECIDED_HEAD}" '
      function flush() { if (item != "") print day "\t" slug "\t" item; item = "" }
      FNR == 1 { flush(); on = 0; slug = FILENAME; sub(/.*\//, "", slug); sub(/\.md$/, "", slug) }
      index($0, head) == 1 && substr($0, length(head) + 1, 11) ~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]\)$/ {
        flush(); on = 1; day = substr($0, length(head) + 1, 10); next }
      on && /^- / { flush(); item = substr($0, 3); next }
      on && item != "" && /^[ \t]+[^ \t]/ { sub(/^[ \t]+/, ""); item = item " " $0; next }
      on { flush(); on = 0 }
      END { flush() }' "${epic_files[@]}" | LC_ALL=C sort -s -t$'\t' -k1,1r)" \
      || die "tidy --board: could not read the epics in ${BOARD}/epics"
  fi
  if [[ -z "${rows}" ]]; then
    echo "decided by the lead: none, as no epic on the board has a \"Decided by the lead (<day>)\" list"
    return 0
  fi
  echo "decided by the lead: $(grep -c '' <<< "${rows}") calls in $(cut -f2 <<< "${rows}" | sort -u | grep -c '') epics, newest first, for the user to read; each stands until the user overrules it in its epic:"
  # shellcheck disable=SC2016 # $0 is awk's
  awk -F'\t' '{ d = $1; e = $2; sub(/^[^\t]*\t[^\t]*\t/, ""); print "  " d "  " e "  " $0 }' <<< "${rows}"
}

# tidy_board_when <path under the board> — "<commit time> <day>" for the file's last change, read from
# tidy_board's now, ingit, hist and dirty: today's, marked uncommitted, for a file changed since its
# last commit or never committed, and "unknown, no git history" for its day on a board outside git.
tidy_board_when() {
  local t=""
  if [[ ${ingit} == 0 ]]; then echo "${now} unknown, no git history"; return; fi
  grep -qxF -- "$1" <<< "${dirty}" || t="$(awk -F'\t' -v p="$1" '$1 == p { print $2 " " $3; exit }' <<< "${hist}")"
  if [[ -n "${t}" ]]; then echo "${t}"; else echo "${now} $(date +%Y-%m-%d) (uncommitted)"; fi
}

# kb_size <KB> — a size in KB for a person: KB under 1 MB, MB under 1 GB, else GB to one decimal.
kb_size() { awk -v k="$1" 'BEGIN { if (k < 1024) printf "%d KB\n", k; else if (k < 1048576) printf "%d MB\n", k / 1024; else printf "%.1f GB\n", k / 1048576 }'; }

# CLOSE_IDLE_SECONDS: how long close_when_idle's waiter waits for a retired review agent's turn to end
# (a conductor's, and the lead's collect of it) once the command that started the wait has exited,
# before it leaves the pane open (under 30 minutes, so a stuck agent is not waited on for long). CLOSE_CMD_SECONDS: how long it waits for that command to exit
# first; a merge's own waits end well inside it. CLOSE_IDLE_POLL: how often it looks, in seconds.
# CLOSING_DIR holds each waiter's <name>.pid while it runs, and its output, <name>.log.
CLOSE_IDLE_SECONDS="${SWARM_CLOSE_IDLE_SECONDS:-1200}"
CLOSE_CMD_SECONDS=1200
CLOSE_IDLE_POLL="${SWARM_CLOSE_IDLE_POLL:-5}"
CLOSING_DIR="${PROJECT_DIR}/.swarm/closing"

# close_when_idle <name> <pane> — close <pane> once the command running now has exited, where closing
# it now would kill that command, and once <name>'s turn has ended. <name> is either herdr's name for
# review-<slug>, which merged_review or handed_review just retired because that command (a swarm.sh
# merge in its pane, or its reconcile; or the swarm.sh review that hands the PR to the user) runs
# there, or a conductor, conduct-<epic>, whose Finish PR a swarm.sh merge
# --board just landed (merge_pr), maybe from the conductor's own pane. So it starts the waiter,
# swarm.sh _close-when-idle (close_idle_wait), detached as review_restart starts its run: nohup, in a
# session of its own (setsid), so closing the pane does not end it, pinned to this project, and given
# $$, the swarm.sh process running now. It runs from PROJECT_DIR, not this command's cwd: a merge run
# in the story's worktree removes that worktree (clear_build) right after, and from a deleted
# directory `claude agents` fails, so every poll would read unknown and the pane would never close.
# Its output goes to CLOSING_DIR/<name>.log, never to this
# command's, so the agent's Bash call does not wait on it; its pid goes to CLOSING_DIR/<name>.pid.
# What it will do is said; a CLOSING_DIR it cannot make is said, and the pane stays open.
close_when_idle() {
  local how="close it with swarm.sh tidy --yes once it is done" when=" and its turn has ended"
  if [[ "$1" == conduct-* ]]; then
    how="close it with swarm.sh close $1 once it is idle"
    when=", its turn has ended and the lead has collected it (collect's swarm.sh close $1, refused or not)"
  fi
  mkdir -p "${CLOSING_DIR}" 2>/dev/null \
    || { echo "$1 stays open in pane $2: ${CLOSING_DIR} could not be made, so nothing waits to close it; ${how}"; return 0; }
  SWARM_PROJECT="${PROJECT_DIR}" nohup python3 -I -c 'import os, sys; os.chdir(os.environ["SWARM_PROJECT"]); os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
    "${BASH}" "${SWARM_HOME}/bin/swarm.sh" _close-when-idle "$1" "$2" "$$" </dev/null > "${CLOSING_DIR}/$1.log" 2>&1 &
  echo "$!" > "${CLOSING_DIR}/$1.pid"
  echo "$1 closes once this command has exited${when}; if that has not happened ${CLOSE_IDLE_SECONDS}s after this command exits, it is left open, with a close-when-idle line in .swarm/events.tsv"
}

# close_idle_wait <name> <pane> <pid> — swarm.sh _close-when-idle, close_when_idle's waiter. Every
# CLOSE_IDLE_POLL seconds, once <pid> has exited, it reads the tab record's name for <pane>: for a
# review agent the -done name retire_agent gave <name>, for a conductor (conduct-<epic>) the name
# start_agent records its pane under, conductor; anything else, and it stops with nothing closed (a
# tidy, a close or a deleted project took the pane first). Then it reads the agent's state:
# session_state's word for <name>'s session, or, where herdr answers for it (no session, or one Claude
# Code no longer lists), herdr's status for this project's agent under the recorded -done name, or
# <name> for a conductor (list_field over one herdr agent list; a list herdr fails to give, or one that
# does not parse, reads as unknown, never as no agent), and prints `read <state>` to its log; a
# conductor's busy is `between` when between_turns says so. Idle, between,
# done, or no agent under that name any more: a review agent's pane closes (close_pane, which closes
# its tab too when the pane was the record's last). A conductor closes as collect's close closes it
# (shut_agent: its epic's tabs, its own pane, its session archived), but only once its report is there
# and the lead has collected it (report_collected tried: a swarm.sh close of it since the report,
# refused or not, under <name> or, for a cut name, its full conduct-<epic>); until then it reads as
# uncollected, since closing it would take collect off next, which finds a conductor to collect by its
# pane. Either logs
# `close-when-idle <name> closed (pane <pane>)`. A pane herdr could not close is logged as
# `close-when-idle <name> left open: ...`. So is one whose agent is still not idle (or, for a
# conductor, not collected) CLOSE_IDLE_SECONDS after <pid> exited, naming its state, or whose <pid>
# still runs CLOSE_CMD_SECONDS after the waiter started: that pane stays open for tidy --yes, or a
# conductor for collect's close. On its way out it removes CLOSING_DIR/<name>.pid while that holds its
# own pid.
close_idle_wait() {
  local name="$1" pane="$2" pid="$3" who state agents end="" cap conductor="" full="" agent how cmd="the command that retired it" report
  [[ -n "${name}" && -n "${pane}" && "${pid}" =~ ^[0-9]+$ ]] || die "usage: swarm.sh _close-when-idle <name> <pane> <pid>"
  how="close its pane ${pane} with swarm.sh tidy --yes"
  [[ "${name}" != conduct-* ]] || { conductor=1; how="close it with swarm.sh close ${name}"; cmd="the merge that landed its Finish PR"; }
  # A long epic's conductor: herdr holds <name> cut at 32 characters, and the lead's close is logged
  # under the name the lead gave it, most likely the full conduct-<epic> (conduct_epic maps the cut back).
  [[ -z "${conductor}" ]] || full="conduct-$(conduct_epic "${name}")"
  cap=$((SECONDS + CLOSE_CMD_SECONDS))
  while :; do
    # Nothing is read while <pid> runs: close_when_idle writes the pid file before <pid> can exit.
    if kill -0 "${pid}" 2>/dev/null; then
      if (( SECONDS >= cap )); then
        record_event close-when-idle "${name}" "left open: ${cmd} (pid ${pid}) was still running ${CLOSE_CMD_SECONDS}s later; ${how} once it is done"
        break
      fi
    else
      [[ -n "${end}" ]] || end=$((SECONDS + CLOSE_IDLE_SECONDS))
      who="$(awk -v p="${pane}" 'NF == 2 && $1 == p { print $2 }' "${STATE_DIR}"/* 2>/dev/null | sort -u)" || who=""
      if [[ -n "${conductor}" && "${who}" != conductor ]]; then
        echo "pane ${pane} is no longer recorded as ${name}'s (its record says '${who}'), so nothing was closed"; break
      elif [[ -z "${conductor}" && "${who}" != "${name:0:27}-done" && "${who}" != "${name:0:26}-done"[2-9] ]]; then
        echo "pane ${pane} is no longer recorded as retired ${name} (its record says '${who}'), so nothing was closed"; break
      fi
      agent="${who}"; [[ -z "${conductor}" ]] || agent="${name}"
      state="$(session_state "${name}")"
      if [[ "${state}" == herdr || "${state}" == gone ]]; then
        # A list that does not parse is unknown too: list_field would read it as no agent.
        if agents="$(herdr agent list 2>/dev/null)" && json "d['result']['agents'] and ''" <<< "${agents}" >/dev/null 2>&1; then
          state="herdr:$(list_field "${agent}" agent_status <<< "${agents}")"
        else state="herdr:unknown"; fi
      fi
      # A conductor busy with only its own swarm.sh waits live, its turn ended (between_turns), is done.
      if [[ -n "${conductor}" && "${state}" == busy ]] && between_turns "${name}"; then state=between; fi
      echo "read ${state}"
      case "${state}" in
        idle|between|herdr:idle|herdr:done|herdr:)
          [[ -z "${conductor}" ]] || report="$(conductor_report "${name}")"
          if [[ -n "${conductor}" ]] && ! report_collected "${name}" "${report}" tried && ! report_collected "${full}" "${report}" tried; then
            state=uncollected
          elif [[ -n "${conductor}" ]]; then
            # In a subshell, as merged_review closes one: close_panes dies on a pane it cannot find.
            if ( set -e; CLOSE_PANE_KEPT=""; shut_agent "${name}"; [[ -z "${CLOSE_PANE_KEPT}" ]] ); then
              record_event close-when-idle "${name}" "closed (pane ${pane})"
            else record_event close-when-idle "${name}" "left open: its pane ${pane} could not be closed (see .swarm/closing/${name}.log); ${how}"; fi
            break
          else
            CLOSE_PANE_KEPT=""
            close_pane "${pane}" "${who}" || { echo "pane ${pane} left its tab record while it was closed, so nothing was closed"; break; }
            if [[ -z "${CLOSE_PANE_KEPT}" ]]; then record_event close-when-idle "${name}" "closed (pane ${pane})"
            else record_event close-when-idle "${name}" "left open: herdr could not close its pane ${pane}; close it with swarm.sh tidy --yes"; fi
            break
          fi ;;
      esac
      if (( SECONDS >= end )); then
        if [[ "${state}" == uncollected ]]; then
          record_event close-when-idle "${name}" "left open: its report was still not collected ${CLOSE_IDLE_SECONDS}s after ${cmd} exited; collect it, and its close closes it"
        else
          record_event close-when-idle "${name}" "left open: it was still ${state#herdr:} ${CLOSE_IDLE_SECONDS}s after ${cmd} exited; ${how} once it is done"
        fi
        break
      fi
    fi
    sleep "${CLOSE_IDLE_POLL}"
  done
  [[ "$(cat "${CLOSING_DIR}/${name}.pid" 2>/dev/null)" != "$$" ]] || rm -f "${CLOSING_DIR}/${name}.pid"
}

# init_check — refuse init anywhere but the project's git root. main runs it before logging, since a
# project found from a subdirectory is that subdirectory, and a refused run must write nothing there.
init_check() {
  local top
  top="$(git rev-parse --show-toplevel 2>/dev/null)" || die "init: not in a git repo; run it from your project's root"
  [[ "$(pwd -P)" == "${top}" ]] || die "init: run it from the root of the git repo, ${top}"
  [[ "${PROJECT_DIR}" == "${top}" ]] || die "init: the project is ${PROJECT_DIR}; run init there"
}

# fill <text> <placeholder> <value> — <text> with its one <placeholder> replaced by <value>, literally.
fill() { printf '%s' "${1%%"$2"*}$3${1#*"$2"}"; }

# CI_MARK — the line that names a workflow init wrote.
CI_MARK="# swarm-dev wrote this file with swarm.sh init"
ORIGIN_ASK_SECONDS="${SWARM_ORIGIN_ASK_SECONDS:-15}"   # how long init waits on origin for its default branch

# origin_head — origin's default branch, as origin/<branch>: the cached origin/HEAD, else the HEAD
# origin advertises (ls-remote --symref, which needs nothing fetched), asked once and never prompting:
# GIT_TERMINAL_PROMPT=0, ssh in BatchMode unless the user names their own ssh, and a new session with
# no terminal to prompt on, whose whole process group is killed after ORIGIN_ASK_SECONDS. Fails when
# there is still no telling.
origin_head() {
  local env=(GIT_TERMINAL_PROMPT=0)
  git symbolic-ref -q --short refs/remotes/origin/HEAD && return
  [[ -n "${GIT_SSH_COMMAND:-}" || -n "$(git config core.sshCommand || true)" ]] || env+=("GIT_SSH_COMMAND=ssh -o BatchMode=yes")
  env "${env[@]}" python3 -c '
import os, signal, subprocess, sys
p = subprocess.Popen(["git", "ls-remote", "--symref", "origin", "HEAD"], stdin=subprocess.DEVNULL,
                     stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, start_new_session=True)
try:
    out = p.communicate(timeout=float(sys.argv[1]))[0]
except subprocess.TimeoutExpired:
    os.killpg(p.pid, signal.SIGKILL)
    sys.exit(1)
for line in out.splitlines():
    ref, _, name = line.partition("\t")
    if name == "HEAD" and ref.startswith("ref: refs/heads/"):
        print("origin/" + ref[len("ref: refs/heads/"):])
        sys.exit(0)
sys.exit(1)' "${ORIGIN_ASK_SECONDS}"
}

# init_ci <board> — with no .github/workflows, write templates/ci/ci.yml there, which runs make check on
# a PR and on a push to origin's default branch, and, for a board in the repo, the gate it runs:
# templates/ci/board-only.sh as .github/swarm-board-only.sh, which skips the checks when every path
# changed is one of the board's own files under <board> (the board's path from the root with a
# trailing /, empty for the root). A board outside the repo (<board> is /) gets no gate. A workflow
# init wrote is left as it is, its gate written again if it is missing; with any other, init prints
# the gate step to add.
init_ci() {
  local t branch ci=.github/workflows/ci.yml gate=.github/swarm-board-only.sh ours
  ours="$(grep -lsF "${CI_MARK}" .github/workflows/* | head -1 || true)"
  if [[ -n "${ours}" ]]; then
    echo "left   ${ours} (swarm-dev wrote it; delete it and run init again to rewrite it)"
    [[ "$1" == / ]] || init_gate "$1" "${gate}"
    return
  fi
  if [[ -d .github/workflows ]]; then
    if [[ "$1" == / ]]; then echo "left   .github/workflows (it exists)"; return; fi
    init_gate "$1" "${gate}"
    echo "left   .github/workflows (it exists); add this step to the job that runs your checks, before them (its checkout needs fetch-depth: 0), and give each check if: steps.gate.outputs.board_only != 'true'"
    sed -n '/- name: Skip a board-only change/,/- name: make check/p' "${SWARM_HOME}/templates/ci/ci.yml" | sed '$d'
    return
  fi
  branch="$(origin_head)" \
    || { echo "wrote no CI: cannot tell origin's default branch; set origin, or make it reachable, and run init again"; return; }
  t="$(fill "$(cat "${SWARM_HOME}/templates/ci/ci.yml")" @BRANCH@ "${branch#origin/}")"
  # No gate: its comment to its last line, the if: it sets on make check, and the deep checkout.
  [[ "$1" != / ]] || t="$(sed '/# swarm-dev: a change to only/,/run: bash .github\/swarm-board-only.sh/d; /if: steps.gate/d; /fetch-depth: 0/d' <<< "${t}")"
  [[ "$1" == / ]] || init_gate "$1" "${gate}"
  mkdir -p .github/workflows && printf '%s\n' "${t}" > "${ci}"
  echo "wrote  ${ci} (it runs make check$([[ "$1" == / ]] || echo ", unless a change is board-only"))"
}

# init_gate <board> <path> — the board-only gate at <path>, unless a file is there.
init_gate() {
  [[ ! -e "$2" ]] || return 0
  mkdir -p "$(dirname "$2")" && fill "$(cat "${SWARM_HOME}/templates/ci/board-only.sh")" @BOARD@ "$1" > "$2" && echo >> "$2"
  echo "wrote  $2 (CI's board-only gate)"
}

# init_hook <board> — the git pre-commit hook from templates/pre-commit, with <board> as init_ci has it:
# make check, unless the commit changes only the board's own files. A hook that exists is left as it
# is, and none is written while core.hooksPath is set: a repo's own is tracked, so init prints the
# lines to add (to husky's own file, not the one it regenerates under .husky/_/), and a global one runs
# in every repo, so init says to add them nowhere there.
init_hook() {
  local hook t why="" hooks_path
  t="$(fill "$(cat "${SWARM_HOME}/templates/pre-commit")" @BOARD@ "$1")"
  hook="$(git rev-parse --git-path hooks/pre-commit)"
  hooks_path="$(git config core.hooksPath || true)"
  if [[ -n "${hooks_path}" && -z "$(git config --local core.hooksPath)" ]]; then
    echo "left   ${hook} (core.hooksPath is ${hooks_path}, set outside this repo): wrote no hook, since one there runs in every repo; this repo's checks belong in none of them"
  elif [[ -z "${hooks_path}" && -f "${hook}" && "$(cat "${hook}")" == "${t}" ]]; then echo "left   ${hook} (swarm-dev wrote it)"
  elif [[ -n "${hooks_path}" || -e "${hook}" ]]; then
    [[ -z "${hooks_path}" ]] || why="core.hooksPath is ${hooks_path}"
    [[ "${hook}" != *.husky/_/pre-commit ]] || hook="${hook%_/pre-commit}pre-commit"
    echo "left   ${hook} (${why:-it exists}); add these lines to it, before any exec (a line after one never runs):"
    tail -n +2 <<< "${t}"
  else
    mkdir -p "$(dirname "${hook}")" && printf '%s\n' "${t}" > "${hook}" && chmod +x "${hook}"
    echo "wrote  ${hook} (it runs make check$([[ "$1" == / ]] || echo ", unless a commit is board-only"))"
  fi
  make -n check >/dev/null 2>&1 \
    || echo "make has no check target: add one to the Makefile; until then CI fails every change that is not board-only, and the hook checks nothing"
}

# init_commit_step <board> — the files init wrote that git does not track yet, with a line saying to
# commit them: CI runs only once its workflow is committed.
init_commit_step() {
  local wrote=(.gitignore .claude/swarm/config .github/workflows/ci.yml .github/swarm-board-only.sh) untracked="" f
  if [[ "$1" != / ]]; then
    while IFS= read -r f; do wrote+=("$1${f}"); done < <(board_templates)
  fi
  # Each path as init names it, kept when it exists and git does not track it or has it changed (read
  # from the index and HEAD, so no status.showUntrackedFiles setting can hide it).
  for f in "${wrote[@]}"; do
    [[ -e "${f}" ]] || continue
    if ! git ls-files --error-unmatch -- "${f}" >/dev/null 2>&1 || ! git diff --quiet HEAD -- "${f}" 2>/dev/null; then
      untracked+=" ${f}"
    fi
  done
  [[ -z "${untracked}" ]] || echo "Commit what init wrote, so CI runs and the config travels with the repo:${untracked}"
}

# board_templates — the board's template files, relative to the board, one per line.
board_templates() { (cd "${SWARM_HOME}/templates/docs" && find . -type f | sed 's|^\./||' | LC_ALL=C sort); }

# init_config — a commented commit_trailers line in .claude/swarm/config, unless the file names the key.
init_config() {
  local f=.claude/swarm/config
  grep -q commit_trailers "${f}" 2>/dev/null && return
  [[ ! -s "${f}" || -z "$(tail -c1 "${f}")" ]] || echo >> "${f}"
  echo "# commit_trailers = Co-Authored-By: Your Name <you@example.com>" >> "${f}"
  echo "added a commented commit_trailers line to ${f}"
}

# user_settings — the user's Claude Code settings file: the first of claude_settings.
user_settings() { local f; f="$(claude_settings)" && printf '%s\n' "${f%%$'\n'*}"; }

# claude_settings — the Claude Code settings files that can hold the merge rule, one per line: the
# user's first (under CLAUDE_CONFIG_DIR, or ~/.claude), then the project's shared and local ones. The
# binary's _merge-rule files (cmd/swarm/merge_rule.go, internal/allowrule) names them.
claude_settings() { binary_run _merge-rule files "${CLAUDE_CONFIG_DIR:-${HOME}/.claude}"; }

# merge_allowed — true when the permissions.allow lists of the claude_settings files, pooled, let
# through every form of swarm.sh merge an agent runs, on two PRs and SHAs of the project's GitHub
# origin, so a rule tied to one PR or SHA does not count. Bash alone, or a pattern of only *, does not
# count: agents run in auto mode, which sets such broad rules aside. The binary's _merge-rule allowed
# (internal/allowrule) decides, and its header gives the rule. It reads only those allow lists, so a
# deny or ask rule, or managed settings, can still block a merge it passes. It prints nothing (these
# files can hold tokens under env) and writes no file. A missing or broken file counts as no rule.
merge_allowed() { binary_run _merge-rule allowed "${CLAUDE_CONFIG_DIR:-${HOME}/.claude}"; }

# AUTO_MODE_DONE — the user's word that auto mode's setup ran, the date swarm.sh init --auto-mode-done
# wrote. v0.28.0: the 'Teach auto mode' dialog and permission prompts froze builder panes for hours.
AUTO_MODE_DONE="${PROJECT_DIR}/.swarm/auto-mode-done"

# auto_mode_set_up — true when auto mode's setup has run: the user said so (AUTO_MODE_DONE), or the
# user's settings hold a non-empty autoMode.environment, the list /auto-mode-setup writes there. Claude
# Code offers the 'Teach auto mode' dialog only while that list, merged from the user's, flag and
# managed policy settings, is empty; it takes autoMode from no project settings file. This reads only
# the user's settings file, so a user whose org sets the list in managed settings runs
# init --auto-mode-done. It reads only that list, prints nothing and writes no file.
auto_mode_set_up() {
  [[ -f "${AUTO_MODE_DONE}" ]] && return
  python3 -I -c '
import json, sys
try:
    env = json.load(open(sys.argv[1], encoding="utf-8"))["autoMode"]["environment"]
except (OSError, ValueError, LookupError, TypeError):
    sys.exit(1)
sys.exit(0 if isinstance(env, list) and env else 1)' "$(user_settings)"
}

# auto_mode_done — swarm.sh init --auto-mode-done: record the user's word that auto mode's setup ran,
# today's date in AUTO_MODE_DONE, so init stops printing that step. With main's line for the command
# in .swarm/events.tsv, that is all it writes: nothing outside .swarm/.
auto_mode_done() {
  { mkdir -p "${PROJECT_DIR}/.swarm" && date +%F > "${AUTO_MODE_DONE}"; } || die "init: cannot write ${AUTO_MODE_DONE}"
  echo "recorded that auto mode's setup ran, in ${AUTO_MODE_DONE#"${PROJECT_DIR}/"}; init no longer prints that step"
}

# init_claude — the Claude Code steps only the user can take: when merge_allowed finds no rule, the
# step that adds the merge rule (the binary's _merge-rule rule) to the user's settings, naming the
# files it read; until auto_mode_set_up, the step that runs /auto-mode-setup, and the command that
# records it ran.
init_claude() {
  local f user="" files="" rule
  if ! merge_allowed; then
    while IFS= read -r f; do
      [[ -n "${user}" ]] || user="${f}"
      files+="${files:+, }${f#"${PROJECT_DIR}/"}"
    done < <(claude_settings)
    rule="$(binary_run _merge-rule rule)"
    echo "Claude Code's settings have no permissions.allow rule that lets swarm.sh merge run (read ${files})."
    echo "Your step: add \"${rule}\" to permissions.allow in ${user}. Under merge = agent, or an HLD that grants merge, Claude Code refuses every swarm.sh merge an agent runs without it, and you merge each PR by hand."
  fi
  auto_mode_set_up && return
  echo "Auto mode has not learned your environment: $(user_settings) has no autoMode.environment, and nobody ran swarm.sh init --auto-mode-done here."
  echo "Your step: run /auto-mode-setup once in claude, so no agent's pane stops on the 'Teach auto mode' dialog. Then run swarm.sh init --auto-mode-done here, and init stops printing this step."
}

# BOARD_BASE_PAST: the sha256 of each Board.base the plugin shipped before the current one (git log --
# templates/docs/Board.base), one per line. A board's Board.base that matches one is a template nobody
# edited, so init replaces it with the current one. When the template changes, add the outgoing
# version's sha256 here; init_test.sh checks every past version in git history is listed.
BOARD_BASE_PAST='2da305247898d622618058c62cd705560ea90b83ce9b225687e565080f255103
302798ca551553b5d24d68577a24630f5d31dd7b6b9d006c66981a0810d02d62
9956edaf77067f1c503bbc52572022998ba127a653c5960ce164a8a8fa6ed102
ec19a467c31c0b2b5a168b1aee132727d8a0e6d5b26d4780d913227d53a5b5f9
ec48da53c63e58b127fbb7aa8b70d14a1f91dfd1b3fae9dcddb0e780ba3bf4c2'

# init_board_base <rel> — init's line for the board's Board.base, which exists (a dangling symlink too):
# replaced with the current template when it is a regular file, not a symlink, holding a past one nobody
# edited (BOARD_BASE_PAST); otherwise left, with how to compare when it is an edited file. A symlink is
# left as it is: replacing it would drop what the board linked to. A directory, a fifo or a file that
# cannot be read is left unread, since cmp or a hash would block on a fifo. The replacement is cp's copy
# into a directory of its own beside the file (mktemp -d), moved over the old one: a hard link to the old
# one keeps its bytes, no file beside it is written, and the new file has the mode cp gives init's other
# copies. Fails when it left the file; init stops when the replacement cannot be written.
init_board_base() {
  local have="${BOARD}/Board.base" want="${SWARM_HOME}/templates/docs/Board.base" sum="" dir=""
  if [[ -L "${have}" || ! -f "${have}" || ! -r "${have}" ]] || cmp -s "${have}" "${want}"; then
    echo "left   $1Board.base (it exists)"; return 1
  fi
  sum="$(python3 -I -c 'import hashlib, sys; print(hashlib.sha256(open(sys.argv[1], "rb").read()).hexdigest())' "${have}" 2>/dev/null)" \
    || { echo "left   $1Board.base (it exists)"; return 1; }
  if grep -qxF -- "${sum}" <<< "${BOARD_BASE_PAST}"; then
    { dir="$(mktemp -d "${have}.XXXXXX")" && cp "${want}" "${dir}/Board.base" && mv -f "${dir}/Board.base" "${have}"; } \
      || { [[ -z "${dir}" ]] || rm -rf "${dir}"; die "init: could not replace $1Board.base with the current template"; }
    rmdir "${dir}"
    echo "updated $1Board.base (an older template nobody edited, now the current one)"
    return
  fi
  echo "left   $1Board.base (edited): the template changed since; compare with diff $(printf '%q %q' "$1Board.base" "${want}")"
  return 1
}

# init_project — set the project up from the installed plugin, from its git root: the board templates
# (never over a file that exists, but for an unedited older Board.base, init_board_base), .claude/swarm/
# with a commented commit_trailers line, the .gitignore lines, a CI workflow and a pre-commit hook, then
# the Claude Code steps the user must take (init_claude). A second run changes nothing.
init_project() {
  local rel board f line n=0
  mkdir -p "${BOARD}" && BOARD="$(cd "${BOARD}" && pwd -P)"
  rel="$(board_rel)"
  while IFS= read -r f; do
    if [[ "${f}" == Board.base && ( -e "${BOARD}/${f}" || -L "${BOARD}/${f}" ) ]]; then
      if init_board_base "${rel}"; then n=$((n + 1)); fi
      continue
    fi
    if [[ -e "${BOARD}/${f}" ]]; then echo "left   ${rel}${f} (it exists)"; continue; fi
    mkdir -p "$(dirname "${BOARD}/${f}")" && cp "${SWARM_HOME}/templates/docs/${f}" "${BOARD}/${f}"
    echo "copied ${rel}${f}"; n=$((n + 1))
  done < <(board_templates)
  [[ ${n} -gt 0 ]] || echo "copied nothing: the board has every template file"
  [[ -d .claude/swarm ]] || { mkdir -p .claude/swarm; echo "created .claude/swarm/"; }
  init_config
  n=0
  for line in .swarm/ "${rel}.obsidian/*" "!${rel}.obsidian/app.json"; do
    # A board outside the repo is not the repo's to ignore.
    [[ "${line}" == .swarm/ || "${BOARD}/" == "${PROJECT_DIR}/"* ]] || continue
    # CRs stripped, so a CRLF file's lines still match.
    tr -d '\r' 2>/dev/null < .gitignore | grep -qxF -- "${line}" && continue
    [[ ! -s .gitignore || -z "$(tail -c1 .gitignore)" ]] || echo >> .gitignore
    echo "${line}" >> .gitignore; echo "added ${line} to .gitignore"; n=$((n + 1))
  done
  [[ ${n} -gt 0 ]] || echo ".gitignore already has every line"
  # The board for the CI gate and the hook: / for one outside the repo, which no repo path starts with.
  board="${rel}"; [[ "${BOARD}/" == "${PROJECT_DIR}/"* ]] || board=/
  init_ci "${board}"
  init_hook "${board}"
  init_commit_step "${board}"
  init_claude
  echo "Last step: run claude once in ${PROJECT_DIR} and accept the folder trust prompt. Agents won't start until it is trusted."
}

# close_tabs <label> [pane] — close every tab this script opened under <label> and its numbered
# overflow (label_record; close_tab each), <pane>'s agent aside from the check. Every tab, with its herdr ids (tab_ids), is
# listed before any is kept or closed: keeping one can move a later one's last line out of its
# record, which then goes, and that tab is visited all the same. A tab whose ids herdr could not list
# is kept and said (kept_unlisted), and the rest go on.
CLOSE_ALL=""
close_tabs() {
  local state id tabs=""
  for state in "${STATE_DIR}/$1" "${STATE_DIR}/$1"-*; do
    [[ -f "${state}" ]] || continue
    label_record "${state}" "$1" || continue
    if id="$(tab_ids "${state}")"; then tabs+="${state}"$'\t'"${id}"$'\n'; else kept_unlisted "${state}"; fi
  done
  while IFS=$'\t' read -r -u 3 state id; do
    [[ -z "${state}" ]] || close_tab "${state}" "${id}" "${2:-}"
  done 3<<< "${tabs}"
}

# tab_ids <tab-record> — the ids of the herdr tabs labelled as the record is, space-separated (two
# tabs can carry one label: a run that reopened it); fails when herdr cannot list them. A tab may be
# in another workspace (a conductor's is its HLD's): the record's first pane id,
# "<workspace>:<pane>", says which.
tab_ids() {
  local ws
  ws="$(head -1 "$1")"; ws="${ws%%:*}"; ws="${ws:-${HERDR_WORKSPACE_ID}}"
  herdr tab list --workspace "${ws}" </dev/null 2>/dev/null | python3 -c "
import json,sys
print(' '.join(t['tab_id'] for t in json.load(sys.stdin)['result']['tabs'] if t.get('label') == sys.argv[1]))" "${1##*/}"
}

# kept_unlisted <tab-record> — say a tab whose ids herdr could not list is kept, unchecked.
kept_unlisted() { echo "kept tab ${1##*/}: herdr could not list its workspace's tabs, so it was neither checked nor closed"; }

# close_tab <tab-record> <tab-ids> [pane] — close the record's herdr tabs (<tab-ids>) and the record,
# archiving the session of each agent in it first. herdr's tab close asks nothing, so a tab that
# holds a live agent besides <pane>'s (live_agents) is kept, unless CLOSE_ALL is set (close --all):
# each such agent is printed as kept and, when it is this project's, joins the tab's record
# (record_kept), so a later close --all, and tidy, still find the tab once the panes recorded there
# close; one that is not is said to stay unrecorded. With no tab of that label, nothing is closed and
# the record goes. A tab herdr could not close keeps its record, and that is said. Once its tabs closed,
# each pane the record holds gets its pane-closed line (pane_closed), a `conductor` line under its
# conductor's name (tab_conductor).
close_tab() {
  local tab_label="${1##*/}" n p why a t x
  if [[ -z "${CLOSE_ALL}" && -n "$2" ]]; then
    close_lists
    live_agents "$2" "$1" "${3:-}"
    if [[ -n "${LIVE}" ]]; then
      while IFS=$'\t' read -r p n why a; do
        if record_kept "$1" "${p}" "${n}" "${a#-}"; then echo "kept ${n} (${why}) in tab ${tab_label}: --all closes it too"
        else echo "kept ${n} (${why}) in tab ${tab_label}: no tab record of this project has it, so it stays unrecorded"; fi
      done <<< "${LIVE%$'\n'}"
      return 0
    fi
  fi
  if [[ -f "$1" ]]; then while read -r _ n; do [[ -z "${n}" ]] || archive_session "${n}"; done < "$1"; fi
  for t in $2; do
    # Checked, as close_pane checks its pane close: errexit would stop reconcile here, and a caller's
    # `|| true` would drop the record of a tab still open.
    if ! herdr tab close "${t}" >/dev/null 2>&1 </dev/null; then
      echo "swarm: could not close tab ${tab_label} (${t}): it is still open, and its record keeps it" >&2
      return 0
    fi
  done
  if [[ -n "$2" && -f "$1" ]]; then
    while read -r p n x; do
      [[ -z "${x}" && "${p}" =~ ^[A-Za-z0-9]+:[A-Za-z0-9]+$ ]] || continue
      if [[ "${n}" == conductor ]]; then pane_closed "${p}" "$(tab_conductor "${tab_label}")"; else pane_closed "${p}" "${n:--}" "${n}"; fi
    done < "$1"
  fi
  rm -f "$1"
  echo "closed ${tab_label}"
}

LEAD_POLL="${SWARM_LEAD_POLL:-30}"    # seconds between wait --lead's reads of the board, at least 1
LEAD_DRIVE="${SWARM_LEAD_DRIVE:-on}"  # on: each wait --lead poll runs one tick of the drive (lead_drive); off: none
# DRIVE_NEED: the exit of the binary's `_drive tick` when it printed a need: line (driveNeedExit in cmd/swarm/drive.go).
DRIVE_NEED=10
# wait --lead's own files and lead_rename's record, kept out of STATE_DIR, whose files close reads
# as tab records.
LEAD_DIR="${PROJECT_DIR}/.swarm/lead"
LEAD_SEEN="${LEAD_DIR}/seen"          # the lead's queue at wait --lead's last read, kept across runs
LEAD_GREEN="${LEAD_DIR}/green"        # "<PR URL> <sha>" per head ci_gate passed, so it runs once per head
LEAD_PID="${LEAD_DIR}/pid"            # the running wait --lead, which a new one takes over from
LEAD_HEADS="${LEAD_DIR}/heads"        # each review item's verdict from the last heads pass (lead_heads)
LEAD_HEADS_EVERY="${SWARM_LEAD_HEADS_EVERY:-300}"   # seconds between heads passes, at least 1
LEAD_HEADS_AT=""                      # SECONDS at this run's last heads pass, empty before the first
LEAD_EVENTS_AT="${LEAD_DIR}/events-at"   # "<byte offset> <inode>" of events.tsv that lead_events has read
LEAD_MERGES="${LEAD_DIR}/merges"      # build starts and merges, folded from events.tsv and the heads pass (lead_events, pr_head)
# shellcheck disable=SC2034 # board.sh reads it
LEAD_HELD="${LEAD_DIR}/held"          # "<PR URL> <sha> <epoch>" per PR a protected hold names, read by the last heads pass (held_heads)
LEAD_KNOWN=""                         # "<PR URL> <sha> <base> <changed>" lines this heads pass has read already, which heads_green takes
LEAD_WORKSPACE="${LEAD_DIR}/workspace"   # "<herdr workspace id>\t<its label, refused or kept>[\t<note>]" per line (lead_rename)
LEAD_HERDR_WAIT="${SWARM_LEAD_HERDR_WAIT:-5}"   # seconds each herdr call of lead_label may take (within)
# usage_line's: the /usage reading the user copies in (docs/reference-models.md § Settings gives its form), the
# seconds between its reads of the session logs, at least 0, and the seconds one read may take (within).
USAGE_READING="${PROJECT_DIR}/.swarm/usage-reading"
USAGE_EVERY="${SWARM_USAGE_EVERY:-600}"
USAGE_WAIT=60

# The plugin ships hooks/ beside bin/; a copy of bin/ alone (a test's stand-in plugin) has no lead.
# shellcheck source=hooks/lead-session.sh
[[ ! -f "${SWARM_HOME}/hooks/lead-session.sh" ]] || source "${SWARM_HOME}/hooks/lead-session.sh"

# lead_caller — true when the lead's own session runs this command, as hooks/lead-session.sh's
# lead_project tells it: no agent's environment (SWARM_AGENT, SWARM_GH_CALLER), a cwd outside any
# worktree, and a swarm project. False without the hook.
lead_caller() { declare -F lead_project > /dev/null && lead_project "${PWD}" > /dev/null; }

# lead_rename — the lead's first command in a herdr workspace labels that workspace and its tab
# `swarm-lead · <project_label>` (lead_label) and adds the workspace to LEAD_WORKSPACE, so a later
# command from any workspace there sends herdr nothing. It sends nothing outside herdr, without
# herdr's socket (HERDR_SOCKET_PATH, which the tests drop), from a swarm.sh another one runs
# (NESTED_CALL: a release's merge runs upgrade for each project with agents), with stderr going to /dev/null (the
# Stop hook's calls, through within: a refusal said there is lost), or from anyone but the lead: one
# lead_project walk from the cwd finds the project whose folder it is, which must be this one; a
# folder in no project (a board kept outside the repo) is the lead's of SWARM_PROJECT's (lead_caller).
# It runs before every command, so the record is read before any of that.
lead_rename() {
  local ws="${HERDR_WORKSPACE_ID:-}" id rest kept="" own
  [[ "${HERDR_ENV:-}" == 1 && -n "${ws}" && -z "${NESTED_CALL}" && -S "${HERDR_SOCKET_PATH:-}" ]] || return 0
  [[ ! /dev/stderr -ef /dev/null ]] || return 0
  if [[ -f "${LEAD_WORKSPACE}" ]]; then
    while IFS=$'\t' read -r id rest; do
      [[ "${id}" != "${ws}" ]] || return 0
      kept+="${id}"$'\t'"${rest}"$'\n'
    done < "${LEAD_WORKSPACE}"
  fi
  declare -F lead_project > /dev/null || return 0
  if own="$(SWARM_PROJECT="" lead_project "${PWD}")"; then [[ "${own}" == "${PROJECT_DIR}" ]] || return 0
  else lead_caller || return 0; fi
  # A subshell, so the bounded herdr ends with it.
  # shellcheck disable=SC2329 # called by name, by herdr_workspaces and lead_label
  ( herdr() { within "${LEAD_HERDR_WAIT}" herdr "$@"; }; lead_label "${ws}" "${kept}" )
}

# lead_label <workspace> <record lines> — lead_rename's herdr part. With no workspace or pane list,
# or a list without the workspace (herdr busy or restarting), it records nothing, so the next
# command tries again. A label swarm.sh gave another workspace (`<project> · <label>`, or an older
# swarm.sh's bare `backlog` or `<epic>`) is kept, so a lead opened in a conductor's workspace never
# takes it from the conductor; so is another project's lead's `swarm-lead · <name>`, told by the
# workspace's directory (neither in this project nor in its board), so a second lead opened there
# never takes the label the first lead's record holds. Otherwise the label is
# `swarm-lead · <project_label>`, where another lead's `swarm-lead · <name>` workspace counts as
# another dir's `<name> · ...` does, so the second lead of one dir name gets a label of its own. A
# lead workspace is this project's, not another lead's, when its dir is in the project or its board,
# or the record holds its id with the label it has now. A rename herdr refuses is said once on
# stderr, naming the record to delete to try again, and recorded all the same. The record is read
# again just before it is written, keeping only workspaces herdr still lists, and a lead workspace
# only while it has the label recorded for it (a refused or kept one stays whatever its label): two
# first commands at once both label, and only writes that land at the same instant lose a line,
# whose workspace its next command labels again.
lead_label() {
  local ws="$1" kept="$2" list others cur dir theirs="" label why="" note="" out rec tmp rc
  local prefix="swarm-lead${WORKSPACE_SEP}"   # the lead's label, before its project's (build.sh sets the separator)
  list="$(herdr_workspaces)" || return 0
  cur="$(W="${ws}" awk -F'\t' '$1 == ENVIRON["W"] { print "+" $2 "\t" $3; exit }' <<< "${list}")"
  [[ -n "${cur}" ]] || return 0
  dir="${cur#*$'\t'}"; cur="${cur#+}"; cur="${cur%%$'\t'*}"
  if [[ "${cur}" == "${prefix}"* ]]; then   # loose-match: ok a lead's label is the prefix, then its project's
    # Another project's lead's when its directory is in neither this project nor its board; with no
    # directory known, it is taken as this lead's own.
    [[ -z "${dir}" || "${dir}" == "${PROJECT_DIR}" || "${dir}" == "${PROJECT_DIR}/"* || "${dir}" == "${BOARD}" || "${dir}" == "${BOARD}/"* ]] || theirs="another project's lead"
  elif [[ "${cur}" == *"${WORKSPACE_SEP}"* || "${cur}" == backlog || ( -n "${cur}" && "${cur}" == "${cur##*/}" && -f "${BOARD}/epics/${cur}.md" ) ]]; then   # loose-match: ok any other label with ` · ` is a conductor's or its agents'
    theirs="a conductor or its agents"
  fi
  if [[ -n "${theirs}" ]]; then
    rec=kept; label="${cur}"
    echo "swarm: the lead runs in ${cur}, a workspace swarm.sh labelled for ${theirs}, so it keeps that label" >&2
  else
    others="$(P="${prefix}" S="${WORKSPACE_SEP}" W="${ws}" R="${kept}" D="${PROJECT_DIR}" B="${BOARD}" awk -F'\t' -v OFS='\t' '
      function own(c) { return c == ENVIRON["D"] || index(c, ENVIRON["D"] "/") == 1 || c == ENVIRON["B"] || index(c, ENVIRON["B"] "/") == 1 }
      BEGIN { n = split(ENVIRON["R"], r, "\n"); for (i = 1; i <= n; i++) if (split(r[i], f, "\t") > 1) rec[f[1]] = f[2] }
      index($2, ENVIRON["P"]) == 1 && $1 != ENVIRON["W"] && !($1 in rec && rec[$1] == $2) && !own($3) {
        $2 = substr($2, length(ENVIRON["P"]) + 1) ENVIRON["S"] "lead"; $3 = "-" }
      { print }' <<< "${list}")"
    label="${prefix}$(project_label "${others}")"; rec="${label}"
    # A call cut off (within's 142) is no answer from herdr: nothing is recorded, so the next command
    # sends both renames again.
    rc=0; out="$(herdr workspace rename "${ws}" "${label}" 2>&1 > /dev/null < /dev/null)" || rc=$?
    (( rc != 142 )) || return 0
    if (( rc != 0 )); then
      rec=refused; why="herdr would not label the lead's workspace ${ws} ${label} (${out%%$'\n'*})"
    elif [[ -n "${HERDR_TAB_ID:-}" ]]; then
      rc=0; out="$(herdr tab rename "${HERDR_TAB_ID}" "${label}" 2>&1 > /dev/null < /dev/null)" || rc=$?
      (( rc != 142 )) || return 0
      (( rc == 0 )) || { note="tab refused"; why="herdr labelled the lead's workspace ${label} but would not label its tab ${HERDR_TAB_ID} (${out%%$'\n'*})"; }
    fi
    [[ -z "${why}" ]] || echo "swarm: ${why}; swarm.sh will not try again in this workspace until you delete ${LEAD_WORKSPACE}" >&2
    [[ -z "${note}" ]] || rec+=$'\t'"${note}"
  fi
  mkdir -p "${LEAD_DIR}" 2>/dev/null && tmp="$(mktemp "${LEAD_WORKSPACE}.XXXXXX" 2>/dev/null)" || return 0
  if {
    [[ ! -f "${LEAD_WORKSPACE}" ]] || P="${prefix}" L="${list}" W="${ws}" awk -F'\t' '
      BEGIN { n = split(ENVIRON["L"], l, "\n"); for (i = 1; i <= n; i++) if (split(l[i], f, "\t") > 1) cur[f[1]] = f[2] }
      $1 != ENVIRON["W"] && ($1 in cur) && (index($2, ENVIRON["P"]) != 1 || $2 == cur[$1])' "${LEAD_WORKSPACE}"
    printf '%s\t%s\n' "${ws}" "${rec}"
  } > "${tmp}" 2>/dev/null; then mv -f "${tmp}" "${LEAD_WORKSPACE}" 2>/dev/null || rm -f "${tmp}"
  else rm -f "${tmp}"; fi
}

# heads_green <pr-url>... — 0 when there is at least one PR and every one's head is green, 1 when one is
# not or a URL is not a PR, 2 when none is red but gh or ci_gate could not read one. ci_gate head is
# skipped for a head LEAD_GREEN holds, setting LEAD_CACHED, unless LEAD_FRESH is set; each green head
# goes to LEAD_GREEN.new. ci_gate head gets the PR's base, number and changed file count, as wait-pr
# passes them, so a workflow its pull_request runs with no run on the head yet is pending, not green; a
# PR whose base or count gh did not give is unread. ci_gate head runs within LEAD_PRS_WAIT seconds, all its
# gh reads together, so a read that hangs cannot stall the poll; one cut short there is unread, never red,
# as is one whose read failed (3). A red or pending head is read again each time: a
# re-run can turn it green with no new SHA. LEAD_RED is "<url> <head>" for the red or pending head it
# stopped at, else empty. A head LEAD_KNOWN holds is taken from it, with its base and count, not read again.
heads_green() {
  local url repo n known head base changed rc=0 g
  LEAD_CACHED=""; LEAD_RED=""
  [[ $# -gt 0 ]] || return 1
  for url in "$@"; do
    [[ "${url}" =~ ^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$ ]] || return 1
    repo="${BASH_REMATCH[1]}"; n="${BASH_REMATCH[2]}"
    known="${LEAD_KNOWN#*$'\n'"${url} "}"   # loose-match: ok quoted, a whole "<url> " line start
    if [[ "${known}" != "${LEAD_KNOWN}" ]]; then known="${known%%$'\n'*}"; else known="$(pr_head "${url}")"; fi
    read -r head base changed <<< "${known}"
    [[ "${head}" =~ ^[0-9a-f]{40}$ ]] || { rc=2; continue; }
    if [[ -z "${LEAD_FRESH:-}" ]] && grep -qxF "${url} ${head}" "${LEAD_GREEN}" 2>/dev/null; then
      LEAD_CACHED=1
    else
      [[ "${base}" =~ ^[A-Za-z0-9._/-]+$ && "${changed}" =~ ^[0-9]+$ ]] || { rc=2; continue; }
      g=0; within "${LEAD_PRS_WAIT}" "$(gate_bin)" _ci-gate head "${repo}" "${head}" "${base}" "${n}" "${changed}" \
        </dev/null >/dev/null 2>&1 || g=$?
      # A read that failed (3), was cut off (within's 142) or never started (within's 127: gate_bin found
      # no binary, as when a checkout's Go does not build) is no answer: unread, never red.
      [[ ${g} -eq 0 ]] || { [[ ${g} -eq 3 || ${g} -eq 142 || ${g} -eq 127 ]] || { LEAD_RED="${url} ${head}"; return 1; }; rc=2; continue; }
    fi
    echo "${url} ${head}" >> "${LEAD_GREEN}.new"
  done
  return "${rc}"
}

# pr_head <pr-url> — "<head SHA> <base branch> <changed file count>", the PR's as gh reads them, for
# heads_green's ci_gate head; nothing (or less) when it cannot, or when the read runs over LEAD_PRS_WAIT
# seconds (within): a hung gh must not stall the poll. The same read gives the PR's state: one that
# reads MERGED gets a `G <time> <PR URL>` line in LEAD_MERGES (lead_merged), which covers a merge made
# on GitHub, with no merge event.
pr_head() {
  local out head state base changed
  [[ "$1" =~ ^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$ ]] || return 0
  out="$(within "${LEAD_PRS_WAIT}" gh pr view "${BASH_REMATCH[2]}" --repo "${BASH_REMATCH[1]}" --json headRefOid,state,baseRefName,changedFiles \
    --jq '[.headRefOid, .state, .baseRefName, (.changedFiles | tostring)] | join(" ")' </dev/null 2>/dev/null)" || true
  read -r head state base changed <<< "${out}"
  [[ "${state}" != MERGED ]] || printf 'G\t%s\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" >> "${LEAD_MERGES}" 2>/dev/null || true
  printf '%s\n' "${head}${base:+ ${base}}${changed:+ ${changed}}"
}

# lead_events — fold the lines events.tsv gained since the last call into LEAD_MERGES, and true when one of
# them is a merge line, of any outcome. It reads from the byte offset LEAD_EVENTS_AT keeps, never the whole
# file, up to the last whole line, so a line still being written is read next time. A file that shrank or
# was replaced (another inode) is folded again from its start. LEAD_MERGES gets, in the log's order, `S
# <time> <slug>` for an ok story or escalate line and `A <time> <agent>` for an ok agent line (a build start,
# as build_started reads one), and `M <time> <target>` for a merge line that ends ok or merged elsewhere
# (<target> is what the merge was given: a PR URL or a slug). False with no log, or when it could not write.
lead_events() {
  perl -e '
    my ($log, $at_file, $fold, $sep) = @ARGV;
    my ($at, $ino) = (0, "");
    if (open my $a, "<", $at_file) { my $l = <$a> // ""; ($at, $ino) = ($1, $2) if $l =~ /^(\d+) (\d+)$/; }
    open my $h, "<", $log or exit 1;
    my @st = stat $h;
    my $mode = ">>";
    if ($st[7] < $at || $st[1] ne $ino) { ($at, $mode) = (0, ">"); }
    seek $h, $at, 0 or exit 1;
    my $new = do { local $/; <$h> } // "";
    $new = substr($new, 0, rindex($new, "\n") + 1);
    my ($out, $merge) = ("", 0);
    for my $line (split /\n/, $new) {
      my @f = split /\t/, $line, -1;
      next if @f < 5;
      my $o = $f[4]; my $i = index($o, $sep); $o = substr($o, 0, $i) if $i >= 0;
      if ($f[1] eq "merge") { $merge = 1; $out .= "M\t$f[0]\t$f[2]\n" if $o eq "ok" || $o eq "merged elsewhere"; }
      elsif ($o =~ /^ok/ && ($f[1] eq "story" || $f[1] eq "escalate")) { $out .= "S\t$f[0]\t$f[2]\n"; }
      elsif ($o =~ /^ok/ && $f[1] eq "agent") { $out .= "A\t$f[0]\t$f[2]\n"; }
    }
    open my $o, $mode, $fold or exit 2; print $o $out; close $o or exit 2;
    open my $t, ">", "$at_file.tmp" or exit 2; print $t $at + length($new), " $st[1]\n"; close $t or exit 2;
    rename "$at_file.tmp", $at_file or exit 2;
    exit($merge ? 0 : 1);
  ' "${EVENTS_LOG}" "${LEAD_EVENTS_AT}" "${LEAD_MERGES}" "${EVENT_SEP}" 2>/dev/null
}

# lead_merged — of the slugs on stdin, one a line, each whose story on the board counts as merged, one a
# line: since its last build start (an S or A line in LEAD_MERGES), every URL on its prs: has an M or a G
# line (a heads pass read it MERGED, pr_head), or, for a story with at most one PR, the slug itself has an M
# line. swarm.sh merge logs a story PR's merge under the story's slug, which does not say which PR merged,
# so one merged PR of two never hides the other's lines. Exact matches only. Reads LEAD_MERGES and board
# files, never gh.
lead_merged() {
  local s f rows="" had=" "
  [[ -s "${LEAD_MERGES}" ]] || { cat > /dev/null; return 0; }
  while IFS= read -r s; do
    [[ -n "${s}" && "${s}" != */* && "${had}" != *" ${s} "* ]] || continue
    had+="${s} "; f="${BOARD}/stories/${s}.md"
    [[ -f "${f}" ]] || continue
    rows+="${s}"$'\t'"$(agent_name "${s}")"$'\t'"$(story_prs "${f}")"$'\n'
  done
  [[ -n "${rows}" ]] || return 0
  awk -F'\t' '
    function reset(s,  i) { whole[s] = 0; for (i = 1; i <= n[s]; i++) delete got[s, pr[s, i]] }
    FILENAME == ARGV[1] {
      want[$1] = 1; by_agent[$2] = $1; n[$1] = split($3, u, " ")
      for (i = 1; i <= n[$1]; i++) { pr[$1, i] = u[i]; owners[u[i]] = owners[u[i]] " " $1 }
      next
    }
    $1 == "S" && ($3 in want) { reset($3); next }
    $1 == "A" && ($3 in by_agent) { reset(by_agent[$3]); next }
    $1 == "M" || $1 == "G" {
      if (($3 in want) && n[$3] <= 1) whole[$3] = 1
      if ($3 in owners) { k = split(owners[$3], o, " "); for (j = 1; j <= k; j++) got[o[j], $3] = 1 }
    }
    END {
      for (s in want) {
        m = whole[s]
        if (!m && n[s] > 0) { m = 1; for (i = 1; i <= n[s]; i++) if (!((s, pr[s, i]) in got)) m = 0 }
        if (m) print s
      }
    }' <(printf '%s' "${rows}") "${LEAD_MERGES}"
}

# held_heads — the heads pass's first read: the head of each PR a protected hold names (protected_holds
# urls), story PR or not, to LEAD_HELD as `<PR URL> <head> <epoch>`, which protected_holds weighs a hold
# against, and to LEAD_KNOWN with its base and changed file count (pr_head), so heads_green reads none of
# them twice. <epoch> is the second the pass
# began, before any read, so a read it stamps later than a hold came after that hold. A PR whose head
# cannot be read is left out: its hold stands.
held_heads() {
  local u h t held=""
  LEAD_KNOWN=""; t="$(date +%s)"
  while IFS= read -r u; do
    h="$(pr_head "${u}")"
    [[ "${h%% *}" =~ ^[0-9a-f]{40}$ ]] || continue
    LEAD_KNOWN+=$'\n'"${u} ${h}"; held+="${u} ${h%% *} ${t}"$'\n'
  done < <(protected_holds urls)
  printf '%s' "${held}" > "${LEAD_HELD}.tmp" && mv "${LEAD_HELD}.tmp" "${LEAD_HELD}"
  LEAD_KNOWN+=$'\n'
}

# lead_review_items — waiting_on_user's review items as the lead's queue weighs them: a `kept: <slug>
# <PR URL>... (not reviewed)` line as it is, and with merge = human (or for a held item, under merge =
# agent too) `<tag> merge: <slug> <PR URL>...` for a story or epic awaiting a merge, <tag> p for a row
# of PRs held for a protected path or for dropped base lines (its ` (protected path)` or ` (dropped base
# lines)` tag, with or without costs money), 1 for a costs: money one, else -. It reads files only. [holds] goes to waiting_on_user.
lead_review_items() {
  local line tag
  # waiting_on_user's last line has no newline.
  while IFS= read -r line || [[ -n "${line}" ]]; do
    # A kept story (a give-up's PR, not reviewed) is the lead's to look at, never one to merge.
    if [[ "${line}" == "  kept: "* ]]; then echo "${line#  }"; continue; fi
    case "${line}" in
      "  awaiting your merge (protected path): "* | "  awaiting your merge (costs money) (protected path): "* \
        | "  awaiting your merge (dropped base lines): "* | "  awaiting your merge (costs money) (dropped base lines): "*) tag=p ;;
      "  awaiting your merge (costs money): "*) tag=1 ;;
      "  awaiting your merge: "*) tag=- ;;
      *) continue ;;
    esac
    # With merge = agent only a held item waits on the user: merge holds it for them.
    # shellcheck disable=SC2154 # assigned in another file
    [[ "${CFG_merge}" == human || "${tag}" != - ]] || continue
    line="${line#*): }"; line="${line#  awaiting your merge: }"; line="${line#epic }"
    echo "${tag} merge: ${line}"
  done < <(waiting_on_user "$@")
}

# lead_merge_shown <tag> <merge: line> <holds> — the line as lead_queue prints it, and so as LEAD_SEEN
# holds it: for a held row (tag p) the line, then ` (held: <why>; exit: <exit>)`, <why> from each PR's
# entry in <holds> (protected_holds), joined by "; ": `changes <path>[, <path>]...` for the paths and
# `its files could not be read: <why>` for each unreadable one, with the exit `the user merges it`; a
# dropped-lines entry (dropped_lines_what) as it is, with the exit `the builder restores them in a commit
# of its own, or the user reads the PR's answer and merges by hand`, or for an unchecked one `the user
# checks the merge by hand and merges it, or runs swarm.sh merge again`. A row with more than one exit
# joins them by "; ". Any other line as it is.
# LEAD_HEADS keeps the bare line, whose every word after the slug is a PR URL.
lead_merge_shown() {
  local u w e paths="" why="" exits=""
  [[ "$1" == p ]] || { echo "$2"; return 0; }
  for u in ${2#merge: * }; do
    w="$(awk -v u="${u}" '$1 == u { sub(/^[^ ]+ /, ""); print; exit }' <<< "$3")"
    e="the user merges it"
    case "${w}" in
      "") continue ;;
      "unreadable: "*) w="its files could not be read: ${w#unreadable: }" ;;
      *) if ! dropped_lines_what "${w}"; then
           [[ ", ${paths}, " == *", ${w}, "* ]] || paths+="${paths:+, }${w}"   # loose-match: ok quoted, a whole ", <path>, " entry
           w=""
         elif [[ "${w}" == "dropped base lines: "* ]]; then
           e="the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand"
         else e="the user checks the merge by hand and merges it, or runs swarm.sh merge again"; fi ;;
    esac
    [[ -z "${w}" || "; ${why}; " == *"; ${w}; "* ]] || why+="${why:+; }${w}"   # loose-match: ok quoted, a whole "; <why>; " entry
    [[ "; ${exits}; " == *"; ${e}; "* ]] || exits+="${exits:+; }${e}"   # loose-match: ok quoted, a whole "; <exit>; " entry
  done
  [[ -z "${paths}" ]] || why="changes ${paths}${why:+; }${why}"
  echo "$2 (held: ${why:-a protected path}; exit: ${exits:-the user merges it})"
}

# lead_unreported <seen> <PR URL>... — each URL that <seen> (space-separated) does not hold, after a space.
lead_unreported() {
  local s=" $1 " u
  shift
  for u in "$@"; do [[ "${s}" == *" ${u} "* ]] || printf ' %s' "${u}"; done
}

# lead_heads — the heads pass: read the PR heads of each review item lead_review_items lists
# (heads_green) and write its verdict to LEAD_HEADS, `<verdict> merge: <slug> <PR URL>...`: green when
# every head is, unread when none is red but one could not be read, red otherwise. wait_lead runs it on a
# run's first read and then at most once every LEAD_HEADS_EVERY seconds, as does open_story_prs beside it,
# so the polls between make no gh call. A held PR (costs: money, a protected path or dropped base lines) an earlier item already
# reports is not read again: a later held row loses it (lead_unreported), and a row left with none gets no
# verdict. It reads the heads of the held PRs first (held_heads), so a hold the builder pushed past is
# stale before the holds are read. The verdict is keyed by the item's whole line, as lead_queue looks it up. Whether the lead has seen
# an item is read from LEAD_SEEN in its printed form (lead_merge_shown).
lead_heads() {
  local tag line slug prs rc v urls="" seen=" " red="|" holds shown
  : > "${LEAD_GREEN}.new"; : > "${LEAD_HEADS}.new"
  held_heads
  holds="$(protected_holds)"
  while read -r tag line; do
    [[ "${tag}" != kept: ]] || continue
    slug="${line#merge: }"; slug="${slug%% *}"; prs="${line#merge: "${slug}"}"; urls+="${prs}"; rc=0
    if [[ "${tag}" != - ]]; then
      # A held PR is reported once, under the first item listing it (a story and its epic both may).
      # shellcheck disable=SC2086 # prs: is a space-separated list of URLs
      prs="$(lead_unreported "${seen}" ${prs})"
      [[ -n "${prs}" ]] || continue
    fi
    shown="$(lead_merge_shown "${tag}" "merge: ${slug}${prs}" "${holds}")"
    # shellcheck disable=SC2086 # prs: is a space-separated list of URLs
    heads_green ${prs} || rc=$?
    if [[ ${rc} -eq 0 && -n "${LEAD_CACHED}" ]] && ! grep -qxF "${shown}" "${LEAD_SEEN}" 2>/dev/null; then
      # About to wake the lead: a cached head can have gone red on a re-run since, so read each one again.
      # shellcheck disable=SC2086 # as above
      LEAD_FRESH=1 heads_green ${prs} || rc=$?
      # A cached head the re-read found red or pending leaves the cache, or every pass reads it fresh again.
      [[ -z "${LEAD_RED}" ]] || red+="${LEAD_RED}|"
    fi
    case "${rc}" in 0) v=green ;; 2) v=unread ;; *) v=red ;; esac
    echo "${v} ${line}" >> "${LEAD_HEADS}.new"
    # Seen once reported: a later item listing the PR still wakes the lead when this one was not green.
    [[ "${tag}" == - ]] || ! lead_head_wakes "${v}" "${shown}" || seen+="${prs# } "
  done < <(lead_review_items "${holds}")
  mv "${LEAD_HEADS}.new" "${LEAD_HEADS}"
  # A green head this pass did not reach (gh failed, or an earlier PR of its item was red) stays cached
  # while its PR is still in review. A head this pass's fresh re-read found red or pending (red) goes.
  touch "${LEAD_GREEN}"
  awk -v keep="${urls} " -v red="${red}" 'index(red, "|" $0 "|") { next }
    FILENAME == ARGV[1] { if (!($1 in got)) print; got[$1] = 1; next }
    !($1 in got) && index(keep, " " $1 " ") { print }' "${LEAD_GREEN}.new" "${LEAD_GREEN}" > "${LEAD_GREEN}.tmp"
  mv "${LEAD_GREEN}.tmp" "${LEAD_GREEN}"; rm -f "${LEAD_GREEN}.new"; LEAD_KNOWN=""
}

# lead_head_wakes <verdict> <merge: line> — true when a review item with that verdict is in the lead's
# queue: green, or unread while LEAD_SEEN has the line (as lead_merge_shown prints it), so a gh error wakes no one.
lead_head_wakes() { [[ "$1" == green ]] || { [[ "$1" == unread ]] && grep -qxF "$2" "${LEAD_SEEN}" 2>/dev/null; }; }

LEAD_PRS="${LEAD_DIR}/prs"            # the open story PRs the last heads pass read (open_story_prs), for pr_lines
LEAD_PRS_AT=0                         # the epoch second this run's last heads pass that wrote LEAD_PRS started, for restack_lines
LEAD_PRS_WAIT="${SWARM_LEAD_PRS_WAIT:-30}"   # seconds one gh read of the heads pass (open_story_prs, pr_head), or heads_green's ci_gate head with all its reads, may take before it counts as failed
LEAD_PRS_WARN_AFTER="${SWARM_LEAD_PRS_WARN_AFTER:-3}"   # heads passes in a row a repo's or a base's read fails before wait --lead warns
LEAD_REPOS=""                         # "<name> <owner/repo>" per repo this run resolved, so each costs one gh repo view a run
LEAD_PRS_FAILS=""                     # "<name> <n>": the heads passes in a row that could not read the repo's open PRs
LEAD_NWO=""                           # the owner/repo lead_nwo last resolved
LEAD_BASES="${LEAD_DIR}/bases"        # each base's head and its CI as the last heads pass read them (lead_bases), for main_red_lines
LEAD_BASE_RECHECK=7200                # seconds a base head read green is read again, for a rerun that fails on the same sha
LEAD_BASE_OF=""                       # "<owner/repo> <base>" per repo this run resolved the base of (lead_base)
LEAD_BASE=""                          # the base lead_base last resolved
LEAD_FIXES="${LEAD_DIR}/fixes"        # the fix-main runs main_red_fix started for each red base head, for main_red_lines
LEAD_FIX_TRIES=2                      # runs main_red_fix starts for a red head before its main-red: line names the lead's check
LEAD_FIX_LOG_SECONDS=60               # how long a run's reads of the failed runs' logs may take (its SWARM_FIX_MAIN_LOG_SECONDS)
LEAD_FIX_SECONDS=600                  # how long a run may live before main_red_fix stops it and counts it failed
# What git refuses in a branch name (a space, a control character, ~ ^ : ? * [ \), as a regex held in a
# variable, so bash 3.2 and 5 read its backslash alike.
LEAD_REF_BAD='[[:space:][:cntrl:]~^:?*[\]'
LEAD_BASE_FAILS=""                    # "<what>\t<n>": the heads passes in a row that could not read a base (lead_base_failed)

# lead_nwo <name> — set LEAD_NWO to the owner/repo of a repo a story names (<name>, `.` for the project's own):
# LEAD_REPOS' entry, else resolved as repo_slug does (gh repo view on its origin, within LEAD_PRS_WAIT) and added
# to LEAD_REPOS, so each costs one gh read a run. Fails 2 for a repo with no clone or no origin, 1 when gh
# fails or answers no owner/repo. It runs in the caller's shell, which keeps LEAD_REPOS.
lead_nwo() {
  local src origin
  LEAD_NWO="$(awk -v n="$1" '$1 == n { print $2; exit }' <<< "${LEAD_REPOS}")"
  [[ -z "${LEAD_NWO}" ]] || return 0
  if [[ "$1" == . ]]; then src="$(repo_dir "")" || return 2; else src="$(repo_dir "$1")" || return 2; fi
  origin="$(git -C "${src}" remote get-url origin 2>/dev/null)" || return 2
  LEAD_NWO="$(within "${LEAD_PRS_WAIT}" gh repo view "${origin}" --json nameWithOwner -q .nameWithOwner </dev/null 2>/dev/null)" || LEAD_NWO=""
  [[ "${LEAD_NWO}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] || { LEAD_NWO=""; return 1; }
  LEAD_REPOS+="$1 ${LEAD_NWO}"$'\n'
}

# open_story_prs — the heads pass's read of the open story PRs, for pr_lines to read each poll with no gh call (LEAD_PRS).
# For each repo a story names (its repo:, `.` for the project's own), resolved once a run to its owner/name
# (lead_nwo), it prints `= <name> <owner/repo>`, then one `gh pr list` per
# owner/repo, each gh read bounded by LEAD_PRS_WAIT seconds (within): `+ <owner/repo> <slug> <PR URL> <head>
# <mergeable> <checks> <opened, epoch seconds>` per open story/* PR from the repo itself, never a fork's. <checks> is green when the rollup GitHub returns
# has at least one check run and every check run and status in it passed (success, skipped or neutral); a required
# check that never reported is not seen, and `swarm.sh merge` runs ci_gate's full rule. A repo whose read failed or
# timed out is `- <name>`; at LEAD_PRS_WARN_AFTER such passes in a row it warns once on stderr (open_prs_failed).
# A repo with no clone or no origin has no PR to list and prints nothing. It runs in the caller's shell, which
# keeps LEAD_REPOS and LEAD_PRS_FAILS across passes.
open_story_prs() {
  local name nwo listed="" failed="" rows rc
  while IFS= read -r name; do
    [[ -n "${name}" ]] || continue
    rc=0; lead_nwo "${name}" || rc=$?
    (( rc != 2 )) || continue
    if (( rc != 0 )); then echo "- ${name}"; open_prs_failed "${name}"; continue; fi
    nwo="${LEAD_NWO}"
    echo "= ${name} ${nwo}"
    if grep -qxF "${nwo}" <<< "${failed}"; then echo "- ${name}"; open_prs_failed "${name}"; continue; fi
    if ! grep -qxF "${nwo}" <<< "${listed}"; then
      rows="$(within "${LEAD_PRS_WAIT}" gh pr list -R "${nwo}" --state open --limit 1000 --json url,headRefName,headRefOid,mergeable,statusCheckRollup,createdAt,isCrossRepository </dev/null 2>/dev/null \
        | python3 -I -c '
import datetime, json, sys
OK = ("SUCCESS", "SKIPPED", "NEUTRAL")
prs = json.load(sys.stdin)
if not isinstance(prs, list):
    sys.exit(1)
for p in prs:
    ref = (p.get("headRefName") or "") if isinstance(p, dict) else ""
    # A fork PR whose branch is named story/<slug> does not belong to the story.
    if not ref.startswith("story/") or p.get("isCrossRepository"):
        continue
    roll = p.get("statusCheckRollup") or []
    green = any(c.get("__typename") == "CheckRun" for c in roll) and all(((c.get("state") or "") if c.get("__typename") == "StatusContext" else (c.get("conclusion") or "") if (c.get("status") or "") == "COMPLETED" else "").upper() in OK for c in roll)
    opened = datetime.datetime.fromisoformat(p["createdAt"].replace("Z", "+00:00"))
    print(ref[6:], p["url"], p["headRefOid"], p.get("mergeable") or "UNKNOWN", "green" if green else "not", int(opened.timestamp()))
' 2>/dev/null)" || { failed+="${nwo}"$'\n'; echo "- ${name}"; open_prs_failed "${name}"; continue; }
      listed+="${nwo}"$'\n'
      awk -v n="${nwo}" 'NF { print "+ " n " " $0 }' <<< "${rows}"
    fi
    LEAD_PRS_FAILS="$(awk -v r="${name}" '$1 != r' <<< "${LEAD_PRS_FAILS}")"
  done < <(stories_fm repo | awk -F $'\x1f' '{ r = $2; gsub(/["\047]/, "", r); if (r == "") r = "."; if (r == "." || r ~ /^[A-Za-z0-9][A-Za-z0-9._-]*$/) print r }' | sort -u)
}

# open_prs_failed <name> — count a heads pass that could not read <name>'s open PRs; the LEAD_PRS_WARN_AFTER-th
# in a row warns on stderr, once until a read succeeds, saying who clears it.
open_prs_failed() {
  local n
  n="$(awk -v r="$1" '$1 == r { print $2 }' <<< "${LEAD_PRS_FAILS}")"; n=$(( ${n:-0} + 1 ))
  LEAD_PRS_FAILS="$(awk -v r="$1" '$1 != r' <<< "${LEAD_PRS_FAILS}")"$'\n'"$1 ${n}"
  [[ ${n} -eq ${LEAD_PRS_WARN_AFTER} ]] || return 0
  echo "warning: wait --lead could not read the open PRs of $([[ "$1" == . ]] && echo "the project's repo" || echo "repo $1") on ${n} heads passes in a row (gh failed or timed out), so its unmerged: and conflict: lines stand as last seen and no new one comes: check gh auth status and that gh can see the repo" >&2
}

# lead_base_failed <key> <what> — count a heads pass that could not read a base: <key> is `<owner/repo>` when it
# could not tell the base, `<owner/repo> <base>` when it could not read the head or its CI, <what> what it could
# not do. The LEAD_PRS_WARN_AFTER-th in a row warns on stderr, once until a read succeeds (lead_base_read).
lead_base_failed() {
  local n
  n="$(awk -F'\t' -v k="$1" '$1 == k { print $2 }' <<< "${LEAD_BASE_FAILS}")"; n=$(( ${n:-0} + 1 ))
  LEAD_BASE_FAILS="$(awk -F'\t' -v k="$1" '$1 != k' <<< "${LEAD_BASE_FAILS}")"$'\n'"$1"$'\t'"${n}"
  [[ ${n} -eq ${LEAD_PRS_WARN_AFTER} ]] || return 0
  echo "warning: wait --lead could not $2 on ${n} heads passes in a row (gh failed or timed out), so its main-red: line stands as last seen and no new one comes: check gh auth status, that gh can see the repo, and base_branches" >&2
}

# lead_base_read <key> — a heads pass read that base: its count of failed passes starts again.
lead_base_read() { LEAD_BASE_FAILS="$(awk -F'\t' -v k="$1" '$1 != k' <<< "${LEAD_BASE_FAILS}")"; }

# lead_base <owner/repo> — set LEAD_BASE to the repo's base as base_for picks it: the first base_branches entry
# GitHub has, or the repo's default branch when the list is empty. Each gh read is bounded (within
# BASE_HEAD_WAIT) and nothing is fetched, as base_for would. Resolved once a run (LEAD_BASE_OF); fails, and
# is asked again on the next pass, when a read fails or GitHub has none of the branches. Never a guess.
lead_base() {
  local b refs
  LEAD_BASE="$(awk -v r="$1" '$1 == r { print $2; exit }' <<< "${LEAD_BASE_OF}")"
  [[ -z "${LEAD_BASE}" ]] || return 0
  if [[ -n "${CFG_base_branches// /}" ]]; then
    # shellcheck disable=SC2086 # branch names separated by spaces, which load_config checked
    for b in ${CFG_base_branches}; do
      # A ref prefix, so it also lists dev-x for dev: only the whole name counts.
      refs="$(within "${BASE_HEAD_WAIT}" gh api --paginate --jq '.[].ref' "repos/$1/git/matching-refs/heads/${b}" </dev/null 2>/dev/null)" || return 1
      if grep -qxF "refs/heads/${b}" <<< "${refs}"; then LEAD_BASE="${b}"; break; fi
    done
  else
    LEAD_BASE="$(within "${BASE_HEAD_WAIT}" gh api --jq .default_branch "repos/$1" </dev/null 2>/dev/null)" || LEAD_BASE=""
  fi
  [[ -n "${LEAD_BASE}" && ! "${LEAD_BASE}" =~ ${LEAD_REF_BAD} ]] || { LEAD_BASE=""; return 1; }   # loose-match: ok LEAD_REF_BAD is a regex on purpose
  LEAD_BASE_OF+="$1 ${LEAD_BASE}"$'\n'
}

# lead_bases — the heads pass's read of each base's CI, for main_red_lines to read each poll with no gh call
# (LEAD_BASES). It covers the base (lead_base) of the project's repo and of each repo LEAD_REPOS holds, which
# open_story_prs resolved earlier in the same pass, and the repo and base of each live red main (red_mains).
# For each it reads the base's head (gh api, within BASE_HEAD_WAIT) and that head's CI (ci_gate base, within
# BASE_CI_WAIT): green, red, pending (running, or no check run or status yet) or unread. It writes `<owner/repo> <base>
# <sha> <verdict> <epoch> [<red checks>]` a base, the repo lowercased as main_key has it, <epoch> when <sha>
# first read as <verdict>, and the checks cut by ci_data. A pending, unread or red head is read again on every
# pass, and a green one for LEAD_BASE_RECHECK seconds, so a rerun that fails on the same sha still turns it
# red; past that a green head's CI is read again only once the base moves. A red head read red again keeps its
# line as first read, so a check that finishes later does not change the line and wake the lead twice. A head
# that cannot be read, a head whose CI cannot be read (the line's own head or a new one: a failed read replaces
# nothing), a base not resolved (its repo's lines stand, with no read of the base they name, which may be one no
# longer), a repo gh could not name (every line no read this pass replaced stays), and a red head whose CI now reads
# pending (a rerun under way) keep the line they had; a green head whose CI reads pending is written pending, so
# it is read again every pass, past LEAD_BASE_RECHECK too, until the rerun concludes. Each failed read counts
# towards a warning (lead_base_failed). A repo with no clone or no origin, which no pass can read, loses its
# lines, as open_story_prs lists no PR for it. On a concluded head (green or red) of a base red_mains holds, it
# runs clear_red_main, as reconcile's green_mains does on every head: that logs main-green and retires the base's
# unstarted fix-main stories once ci_gate fixed shows the red fixed, which a head red only on checks the base
# does not require does. It prints nothing on stdout.
lead_bases() {
  local name nwo base todo="" reds old x sha v at head out rc nv checks line now lost="" unresolved=""
  now="$(date +%s)"; reds="$(red_mains)"
  while read -r name; do
    [[ -n "${name}" ]] || continue
    # A repo gh could not name: which of the old lines are its is unknown, so none goes this pass.
    lead_nwo "${name}" || { [[ $? -ne 1 ]] || lost=1; continue; }
    nwo="$(tr '[:upper:]' '[:lower:]' <<< "${LEAD_NWO}")"
    if lead_base "${nwo}"; then todo+="${nwo} ${LEAD_BASE}"$'\n'; lead_base_read "${nwo}"
    else
      # Its lines stand as last read: the base they name may be one no longer, so nothing reads it.
      unresolved+="${nwo} "
      lead_base_failed "${nwo}" "tell the base of ${nwo}"
    fi
  done < <({ echo .; awk 'NF { print $1 }' <<< "${LEAD_REPOS}"; } | sort -u)
  todo+="$(awk 'NF { print $2, $3 }' <<< "${reds}")"
  : > "${LEAD_BASES}.new" || return 0
  while read -r nwo base; do
    [[ -n "${base}" ]] || continue
    old="$(awk -v r="${nwo}" -v b="${base}" '$1 == r && $2 == b { print; exit }' "${LEAD_BASES}" 2>/dev/null)"
    sha=""; v=""; at=""; [[ -z "${old}" ]] || read -r x x sha v at x <<< "${old}"
    [[ "${sha}" =~ ^[0-9a-f]{40}$ && "${at}" =~ ^[0-9]+$ ]] || { sha=""; v=""; }
    head="$(within "${BASE_HEAD_WAIT}" gh api --jq .sha "repos/${nwo}/commits/${base}" </dev/null 2>/dev/null)" || head=""
    if [[ ! "${head}" =~ ^[0-9a-f]{40}$ ]]; then
      [[ -z "${old}" ]] || echo "${old}" >> "${LEAD_BASES}.new"
      lead_base_failed "${nwo} ${base}" "read CI on ${base} of ${nwo}"; continue
    fi
    [[ "${head}" == "${sha}" ]] || v=""
    if [[ "${v}" == green ]] && (( now - at >= LEAD_BASE_RECHECK )); then
      line="${old}"
    else
      rc=0; out="$(within "${BASE_CI_WAIT}" "$(gate_bin)" _ci-gate base "${nwo}" "${head}" </dev/null 2>/dev/null)" || rc=$?
      case ${rc} in 0) nv=green ;; 1) nv=red ;; 2) nv=pending ;; *) nv=unread ;; esac
      if [[ "${nv}" == unread ]]; then lead_base_failed "${nwo} ${base}" "read CI on ${base} of ${nwo}"; else lead_base_read "${nwo} ${base}"; fi
      # A CI read that fails, on the line's head or a new one, replaces nothing: the line stands as last read. A red
      # head whose rerun is under way keeps its line too, so main-red: stands until the rerun concludes. A green one
      # is written pending, so it is read again every pass, past LEAD_BASE_RECHECK too, until the rerun concludes.
      if [[ "${nv}" == unread && -n "${sha}" ]] || [[ "${v}" == red && ( "${nv}" == pending || "${nv}" == red ) ]]; then
        line="${old}"
      else
        [[ "${nv}" == "${v}" ]] || at="${now}"
        checks=""; [[ "${nv}" != red ]] || checks=" $(red_names_only "${out%%$'\n'*}" | ci_data)"
        line="${nwo} ${base} ${head} ${nv} ${at}${checks}"
      fi
    fi
    echo "${line}" >> "${LEAD_BASES}.new"
    # Concluded while a red main of the base stands: clear it as reconcile (green_mains) does, once ci_gate fixed
    # shows this head fixed. fixed judges the required checks alone once each has a run, so a head red only on a
    # check the base does not require clears the red too; the base's pass-found line then names that check.
    read -r x x x v x <<< "${line}"
    if [[ "${v}" == green || "${v}" == red ]] && awk -v k="${nwo} ${base}" '$2 " " $3 == k { f = 1 } END { exit !f }' <<< "${reds}"; then
      clear_red_main "${nwo} ${base}" "${head}" "CI on ${base} is green at ${head:0:7}" </dev/null >/dev/null 2>&1 || true
    fi
  done < <(awk 'NF == 2 && !seen[$0]++' <<< "${todo}")
  # The lines no read this pass replaced: every one when a repo could not be named (which lines are its is
  # unknown), else those of each repo whose base could not be told. FILENAME, not FNR == NR: the new file may be empty.
  out=""; [[ -z "${lost}${unresolved}" ]] || out="$(awk -v lost="${lost}" -v keep="${unresolved}" \
    'FILENAME == ARGV[1] { got[$1 " " $2] = 1; next } !(($1 " " $2) in got) && (lost != "" || index(" " keep, " " $1 " "))' \
    "${LEAD_BASES}.new" "${LEAD_BASES}" 2>/dev/null)" || out=""
  [[ -z "${out}" ]] || echo "${out}" >> "${LEAD_BASES}.new"
  mv "${LEAD_BASES}.new" "${LEAD_BASES}"
}

# findings_open <file> — true when the ## Findings section of a review's findings file lists a finding: a
# non-empty line that does not say none.
findings_open() {
  awk '/^## / { f = ($0 ~ /^## Findings/); next }
    f && NF { l = tolower($0); sub(/^[-*] +/, "", l); if (l !~ /^(none|no findings)([^a-z]|$)/) o = 1 }
    END { exit !o }' "$1" 2>/dev/null
}

# story_pr_rows — the last heads pass's LEAD_PRS joined with the board as it is now, for pr_lines and
# stuck_lines: `<slug> <PR URL> <head> <mergeable> <checks> <opened> <kept 0|1>` for each open PR whose story is
# ready or in review, is one an agent builds (agent_kind) and names the PR's repo as its own (repo:, else the
# project's), and `<slug> -` for each such story of a repo the pass could not read.
story_pr_rows() {
  awk -v kinds=" ${AGENT_KINDS} " -v sep=$'\x1f' '
  FILENAME == ARGV[1] {
    split($0, v, sep); r = v[5]; gsub(/["\047]/, "", r); if (r == "") r = "."
    if ((v[2] == "ready" || v[2] == "review") && (v[3] == "" || index(kinds, " " v[3] " "))) { home[v[1]] = r; kept[v[1]] = (v[4] != "") }
    next
  }
  $1 == "=" { nwo[$2] = $3; next }
  $1 == "-" { lost[$2] = 1; next }
  $1 == "+" { row[++n] = $0; next }
  END {
    for (s in home) if (home[s] in lost) print s " -"
    for (i = 1; i <= n; i++) {
      split(row[i], f, " ")
      if ((f[3] in home) && nwo[home[f[3]]] == f[2] && !(home[f[3]] in lost))
        print f[3], f[4], f[5], f[6], f[7], f[8], kept[f[3]]
    }
  }' <(stories_fm status kind kept repo) "${LEAD_PRS}"
}

# pr_lines — the lead's queue's lines for open story PRs, from the last heads pass's LEAD_PRS joined with the board
# as it is now (story_pr_rows), so a poll makes no gh call. A PR counts when its story is ready or in review, is one an agent builds
# (agent_kind: a lead story's PR is the lead's), and names the PR's repo as its own (repo:, else the project's).
# `conflict: <slug> <PR URL>, exit: tell its builder to merge the base in` for one CONFLICTING with its base,
# unless stuck_lines named it this poll (STUCK_PRS): one line per PR.
# `unmerged: <slug> <PR URL>, exit: swarm.sh merge --head <sha> <PR URL>` for one MERGEABLE and green whose findings
# file is a pass on its head (review_pass), opened and reviewed queue_minutes or more ago (the findings file's
# mtime); when that file lists findings the exit is `triage .swarm/reviews/<slug>.md, then swarm.sh merge --head
# <sha> <PR URL> once every finding is declined`. No unmerged: for a kept story's PR (the kept: line's), a PR that
# already has a merge: line (lead_review_items), or one a `swarm.sh merge` is merging now (one ps read, only
# when such a line is due). A PR whose mergeable state GitHub is still working out (UNKNOWN), and each story of a
# repo the pass could not read, keeps its lines from LEAD_SEEN, so a lapse in the read neither drops a line nor
# wakes the lead with it again. So does, for its unmerged: line, a PR on a poll whose ps read failed: as in
# no_agent_lines, a process list that could not be read says nothing about a running merge.
pr_lines() {
  local slug url head mg ck opened kept m out items="" ps="" got=0 psok=1
  [[ -s "${LEAD_PRS}" ]] || return 0
  while read -r slug url head mg ck opened kept; do
    if [[ "${url}" == - ]]; then
      awk -v s="${slug}" '($1 == "unmerged:" || $1 == "conflict:") && $2 == s' "${LEAD_SEEN}" 2>/dev/null || true; continue
    fi
    if [[ "${mg}" == UNKNOWN ]]; then
      grep -F -e "unmerged: ${slug} ${url}," -e "conflict: ${slug} ${url}," "${LEAD_SEEN}" 2>/dev/null || true; continue
    fi
    # A PR stuck_lines named this poll has its stuck: line in place of this one.
    [[ "${mg}" != CONFLICTING || " ${STUCK_PRS} " == *" ${url} "* ]] || echo "conflict: ${slug} ${url}, exit: tell its builder to merge the base in"
    [[ "${mg}" == MERGEABLE && "${ck}" == green && "${kept}" == 0 ]] || continue
    review_pass "${slug}" "${head}" || continue
    m="$(perl -e 'my ($f, $o) = @ARGV; my @s = stat $f or exit 1; my $g = time - $s[9]; $g = time - $o if time - $o < $g; print int($g / 60)' \
      "${PROJECT_DIR}/.swarm/reviews/${slug}.md" "${opened}")" || continue
    # shellcheck disable=SC2154 # assigned in another file
    (( m >= CFG_queue_minutes )) || continue
    # The reads below are the poll's, made once and only for a line that is due.
    if (( got == 0 )); then got=1; items="$(lead_review_items)"; ps="$(ps -A -ww -o command= 2>/dev/null)" || psok=0; fi
    awk -v u="${url}" '$2 == "merge:" { for (i = 4; i <= NF; i++) if ($i == u) f = 1 } END { exit !f }' <<< "${items}" && continue
    # A process list that could not be read may hide a merge of this PR: keep the line it had, and add none.
    if (( psok == 0 )); then grep -F "unmerged: ${slug} ${url}," "${LEAD_SEEN}" 2>/dev/null || true; continue; fi
    awk -v u="${url}" 'index($0, "swarm.sh merge") { for (i = 1; i <= NF; i++) if ($i == u) f = 1 } END { exit !f }' <<< "${ps}" && continue
    out="swarm.sh merge --head ${head} ${url}"
    ! findings_open "${PROJECT_DIR}/.swarm/reviews/${slug}.md" \
      || out="triage .swarm/reviews/${slug}.md, then swarm.sh merge --head ${head} ${url} once every finding is declined"
    echo "unmerged: ${slug} ${url}, exit: ${out}"
  done < <(story_pr_rows)
}

# LEAD_DROPPED: the open story PRs the merge queue dropped, as the last heads pass read them (queue_dropped_read).
LEAD_DROPPED="${LEAD_DIR}/queue-dropped"

# queue_dropped_read — the heads pass's read, through the binary's _queue-dropped read (internal/leadqueue's
# queuedrop.go), of the open story PRs, and the PRs the stories' prs: name, whose last merge-queue event is a removal, over each owner/repo the
# pass's open_story_prs named (LEAD_PRS' = lines): one gh GraphQL read a repo. A repo whose read fails keeps its
# rows as last read, and so does each repo the pass did not name while it could not read one (a - line). With no binary, binary_run's die ends only its subshell, and the file stands.
queue_dropped_read() {
  local r repos=()
  # A repo open_story_prs could not read (a `- <name>` line) may be one gh could not name: its rows stand.
  ! grep -q '^- ' "${LEAD_PRS}" 2>/dev/null || repos+=(--keep-unnamed)
  while IFS= read -r r; do [[ -z "${r}" ]] || repos+=("${r}"); done < <(awk '$1 == "=" && !seen[$3]++ { print $3 }' "${LEAD_PRS}" 2>/dev/null)
  # Each story's prs: on stdin, so a PR one names (the PR its PR was combined into) counts on any branch.
  stories_fm prs 2>/dev/null | tr '\037' '\t' | ( binary_run _queue-dropped read "${LEAD_DROPPED}" ${repos[@]+"${repos[@]}"} ) > /dev/null 2>&1 || true
}

# queue_dropped_lines — `queue-dropped: <slug> <PR URL> (the merge queue removed it at <time>: <reason>, and no
# swarm.sh merge waits on it), exit: ...` for each row the last heads pass wrote (queue_dropped_read) whose PR no
# live swarm.sh merge claims (.swarm/merge-waiters), through the binary's _queue-dropped lines, with no gh call.
# A poll whose read fails keeps the queue-dropped: lines LEAD_SEEN has. With no file, it starts no process.
queue_dropped_lines() {
  [[ -f "${LEAD_DROPPED}" ]] || return 0
  ( binary_run _queue-dropped lines "${LEAD_DROPPED}" ) 2>/dev/null || grep '^queue-dropped: ' "${LEAD_SEEN}" 2>/dev/null || true
}

# STOP_GRACE: how many seconds a stop note waits before stop_lines reports it (SWARM_STOP_GRACE). The
# review agent writes the note, then tells it a model turn later; a poll between the two would wake the
# lead with a note its conductor is about to get, and the conductor would get it twice.
STOP_GRACE="${SWARM_STOP_GRACE:-120}"

# user_merges <story-file> — true for a story in review whose PR waits on the user's merge: under merge
# = human with no HLD merge grant (no_agent_granted), one that costs money (costs_tag), or one swarm.sh
# merge held for the user since its last review (a held: line, or one that ends the user merges it or
# waits on the user's merge). An unconfirmed merge, one to check by hand or the epic guard's goes to
# the lead, so it is not the user's. A kept story waits on its review agent or the lead, not the user.
user_merges() {
  local slug
  slug="$(basename "$1" .md)"
  [[ -z "$(get_fm "$1" kept)" ]] || return 1
  # shellcheck disable=SC2154 # load_config assigns it with printf -v
  if [[ "${CFG_merge}" != agent ]] && ! no_agent_granted "${slug}"; then return 0; fi
  [[ -z "$(costs_tag "$1")" ]] || return 0
  awk -F'\t' -v s="${slug}" "${EVENT_OUTCOME_AWK}"'
    $3 == s && $2 == "review" && index(outcome($5), "ok") == 1 { m = "" }
    $3 == s && $2 == "merge" { m = outcome($5) }
    END { exit !(m ~ /^held:/ || m ~ /the user merges it|waits on the user.s merge/) }' "${EVENTS_LOG}" 2>/dev/null
}

# stop_lines — `stopped: <slug> (<the stop note>), exit: <exit>` for each review agent's stop note
# (.swarm/reviews/<slug>.stop.md, which review_brief has it write and tell its conductor) that no
# conductor has, once it is STOP_GRACE seconds old. Its story is on the board and not done
# (review_agent removes the note when it starts a new agent, so one left is the newest agent's), and,
# in review, not one whose PR waits on the user's merge (user_merges: a merge held: hand-off), which is
# not the lead's.
# A conductor has the note only when its tell reached one (tell's .told marker beside the note, no
# older than it, naming the conductor) that still runs in a pane of the poll's herdr list (LEAD_AGENTS)
# with no report written and was not started again since (its brief no newer than the marker: a new
# start clears its inbox). A tell that failed leaves no marker, so a conductor started later, which
# never got the note, hides nothing. A poll with no herdr list keeps the stopped: lines LEAD_SEEN has,
# so a missed read neither drops a line nor wakes the lead with it again.
stop_lines() {
  local f slug story cond note told age
  [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
  if [[ -z "${LEAD_AGENTS_OK}" ]]; then grep '^stopped: ' "${LEAD_SEEN}" 2>/dev/null || true; return 0; fi
  for f in "${PROJECT_DIR}"/.swarm/reviews/*.stop.md; do
    [[ -f "${f}" ]] || continue
    slug="${f##*/}"; slug="${slug%.stop.md}"; story="${BOARD}/stories/${slug}.md"
    [[ -f "${story}" ]] || continue
    case "$(fm "${story}" status)" in
      done) continue ;;
      review) ! user_merges "${story}" || continue ;;
    esac
    age="$(perl -e 'print time - (stat shift)[9]' "${f}" 2>/dev/null)" || age=0
    (( ${age:-0} >= STOP_GRACE )) || continue
    told="$(cat "${f%.md}.told" 2>/dev/null)" || told=""
    if [[ -n "${told}" && ! "${f}" -nt "${f%.md}.told" && -n "$(list_field "${told}" pane_id <<< "${LEAD_AGENTS}")" \
          && ! -f "$(conductor_report "${told}")" && ! "${PROJECT_DIR}/.swarm/briefs/conduct-$(conduct_epic "${told}").md" -nt "${f%.md}.told" ]]; then
      continue
    fi
    cond="$(story_conductor "${slug}")"
    note="$(head -1 "${f}" | tr -d '\r')"
    echo "stopped: ${slug} (${note}), exit: act on its why as ${cond}'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note ${f}"
  done
}

# review_idle_lines — `review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close
# review-<slug>, then swarm.sh review-agent <slug> <PR URL>` for a story, ready or in review, whose review agent's turn ended
# stall_minutes or more ago with no review file and no stop note: the binary's _review-idle entry
# (cmd/swarm/review_idle.go, internal/stalls), over the poll's herdr list (LEAD_AGENTS). N is stall_minutes,
# never the minutes elapsed, so the line reads the same each poll. With no review brief it starts nothing. A
# poll with no herdr list, or an entry that fails, keeps the review-idle: lines LEAD_SEEN has.
review_idle_lines() {
  local out
  # No review brief, no candidate: no process start, as on a board with no review under way.
  compgen -G "${PROJECT_DIR}/.swarm/briefs/review-*.md" > /dev/null || return 0
  [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
  # With no binary, binary_run's die ends only the $(...), and the poll keeps the lines it had.
  if [[ -n "${LEAD_AGENTS_OK}" ]] && out="$(binary_run _review-idle <<< "${LEAD_AGENTS}" 2>/dev/null)"; then
    [[ -z "${out}" ]] || printf '%s\n' "${out}"
    return 0
  fi
  grep '^review-idle: ' "${LEAD_SEEN}" 2>/dev/null || true
}

# PLAN_START_GRACE: seconds after a plan agent's start mark (plan_mark) before plan_lines may call it ended.
# The mark is written before its pane opens, and the agent sits idle until its brief lands, so a poll in
# between would see an agent that has not begun. It is the longest start_agent can take after the mark:
# two tries for the pane's shell (ENV_READY_MS each, clean_env's fresh pane), two herdr agent start tries
# (HERDR_START_MS each), and the brief's delivery, the larger of a fable brief's SLOW_PROMPT_TIMEOUT_MS
# and deliver_prompt's two tries of PROMPT_TIMEOUT_MS, each followed by as long again of settle reads;
# then a margin for the pane's opening and the naps between tries (PLAN_START_MARGIN). 10 minutes by
# default, longer with SWARM_PROMPT_TIMEOUT_MS.
PLAN_START_MARGIN=60
PLAN_START_GRACE=$(( (2 * ENV_READY_MS + 2 * HERDR_START_MS \
  + (SLOW_PROMPT_TIMEOUT_MS > 4 * PROMPT_TIMEOUT_MS ? SLOW_PROMPT_TIMEOUT_MS : 4 * PROMPT_TIMEOUT_MS)) / 1000 + PLAN_START_MARGIN ))
# PLAN_STALL_MINUTES: how long a working plan agent's start mark, output and .partial may all stay unchanged
# before plan_lines calls it stalled. The line names this number, never the minutes elapsed: LEAD_SEEN
# dedupes whole lines, so a count would wake the lead every poll.
PLAN_STALL_MINUTES=60

# plan_lines — `planned: <epic> (<names> done), exit: /swarm-dev:plan-epic <epic>` for each plan swarm whose
# agents have all written their output, and `plan-missing: <epic> <name> ended without its output, exit:
# /swarm-dev:plan-epic <epic> (it starts that agent again)` for each agent of its attempt that has ended
# without one, and `plan-stalled: <epic> <name> (output unchanged <PLAN_STALL_MINUTES> min, working), exit:
# herdr pane close <pane>, then /swarm-dev:plan-epic <epic> (it starts that agent again from its .partial)` for
# each one herdr shows working in <pane> whose start mark, output and .partial (those that exist) are all
# PLAN_STALL_MINUTES or more old. A swarm is a tab record scope-<epic> (has_records' overflow scope-<epic>-<n> too) of an epic
# on the board, or plan-<hld> of an HLD on it, with `/swarm-dev:plan-hld <hld>` as the exit, or a
# .swarm/<slug>/started directory of such an epic or HLD that no record names; planned: only with a record
# that lists an agent and no plan board PR worktree (plan_pr_open; _board-plan-<hld> for an HLD). Its agents are the record's `<pane>
# <name>` lines and the attempt's start marks, .swarm/<epic>/started/<name> (plan_mark), newer than the
# reference below: next_pane prunes a failed or closed pane from the record, never from the marks. The
# planners name each agent <name>-<epic>, so two plans' agents never share a name; a plan started before
# that names it <name> alone, and is read the same way. Each <name>, less a trailing -<epic>, writes .swarm/<epic>/<name>.json, which counts only when it is newer
# than its planner's resume reference and parses as JSON. The reference is the epic file; for
# split-critic the scope worktree, so a split critic counts, and can be missing, only while that exists;
# for an HLD .swarm/<hld>/base-rev, or the HLD file on a board outside the repo. A missing
# reference counts nothing. planned: needs every agent counted. plan-missing: names a
# marked agent with no counted output whose mark is PLAN_START_GRACE seconds old and that the poll's
# herdr list (LEAD_AGENTS) shows in no pane of the swarm's own tab records, or shows idle or done with no background
# task in flight (bg_running, over its session log); a poll with no herdr list keeps the plan-missing: and
# plan-stalled: lines LEAD_SEEN has, as stop_lines does. Board and .swarm files, one python3 for a swarm's fresh outputs' JSON,
# one for the herdr list once an agent may have ended, and bg_running's per idle agent; no gh.
plan_lines() {
  local f label kind slug item groups="" names listed name n ref out exit done_list files rows seen bad mark started fresh
  local live live_read hname age quiet ages st pane wt panes
  for f in "${STATE_DIR}"/scope-?* "${STATE_DIR}"/plan-?*; do
    [[ -f "${f}" ]] || continue
    label="${f##*/}"
    [[ "${label}" != *.* ]] || continue   # a codex brief copy or a temporary file, as cut_names skips
    kind="${label%%-*}"; slug="${label#*-}"
    item="${BOARD}/epics"; [[ "${kind}" == scope ]] || item="${BOARD}/hld"
    if [[ ! -f "${item}/${slug}.md" && "${slug}" =~ ^(.+)-[0-9]+$ && -f "${item}/${BASH_REMATCH[1]}.md" ]]; then
      slug="${BASH_REMATCH[1]}"   # an overflow tab of the same swarm
    fi
    [[ -f "${item}/${slug}.md" ]] || continue
    groups+="${kind} ${slug}"$'\n'
  done
  # A plan with start marks but no tab record: its first agent's start failed before a tab opened. Its
  # epic's (else its HLD's) swarm, unless a record already names the slug.
  for f in "${PROJECT_DIR}"/.swarm/*/started; do
    [[ -d "${f}" ]] || continue
    slug="${f%/started}"; slug="${slug##*/}"
    ! grep -qxF -e "scope ${slug}" -e "plan ${slug}" <<< "${groups}" || continue
    if [[ -f "${BOARD}/epics/${slug}.md" ]]; then groups+="scope ${slug}"$'\n'
    elif [[ -f "${BOARD}/hld/${slug}.md" ]]; then groups+="plan ${slug}"$'\n'; fi
  done
  while read -r kind slug; do
    [[ -n "${slug}" ]] || continue
    if [[ "${kind}" == scope ]]; then
      wt=""; ! plan_pr_open "${slug}" || wt=1
      exit="/swarm-dev:plan-epic ${slug}"
    else
      wt=""; [[ ! -e "$(worktree_for "${PROJECT_DIR}" "_board-plan-${slug}")" ]] || wt=1
      exit="/swarm-dev:plan-hld ${slug}"
    fi
    listed=""; panes=""; live=""; live_read=""
    for f in "${STATE_DIR}/${kind}-${slug}" "${STATE_DIR}/${kind}-${slug}"-*; do
      { [[ -f "${f}" ]] && label_record "${f}" "${kind}-${slug}"; } || continue
      listed+="$(awk 'NF == 2 && $1 ~ /^[A-Za-z0-9]+:[A-Za-z0-9]+$/ { print $2 }' "${f}")"$'\n'
      panes+=" $(awk 'NF == 2 && $1 ~ /^[A-Za-z0-9]+:[A-Za-z0-9]+$/ { printf "%s ", $1 }' "${f}")"
    done
    names="${listed}"
    for f in "${PROJECT_DIR}/.swarm/${slug}/started"/*; do [[ ! -f "${f}" ]] || names+="${f##*/}"$'\n'; done
    # rows: "<n> <name> <started 0|1> <fresh 0|1>" per agent, each <n> once.
    done_list=""; files=(); rows=""; seen=" "
    while IFS= read -r name; do
      [[ -n "${name}" ]] || continue
      n="${name%-"${slug}"}"
      [[ "${seen}" != *" ${n} "* ]] || continue
      out="${PROJECT_DIR}/.swarm/${slug}/${n}.json"; mark="${PROJECT_DIR}/.swarm/${slug}/started/${name}"
      if [[ "${kind}" == plan ]]; then
        ref="${PROJECT_DIR}/.swarm/${slug}/base-rev"; [[ "${BOARD_IN_REPO}" == 1 ]] || ref="${BOARD}/hld/${slug}.md"
      elif [[ "${n}" == split-critic ]]; then ref="$(worktree_for "${PROJECT_DIR}" "_board-scope-${slug}")"
      else ref="${BOARD}/epics/${slug}.md"; fi
      # -nt alone is true against a missing reference.
      started=0; [[ ! -f "${mark}" || ! -e "${ref}" || ! "${mark}" -nt "${ref}" ]] || started=1
      # A mark from an earlier attempt, of an agent no longer in the record, is no agent of this one.
      [[ ${started} == 1 ]] || grep -qxF -- "${name}" <<< "${listed}" || continue
      fresh=0; if [[ -f "${out}" && -e "${ref}" && "${out}" -nt "${ref}" ]]; then fresh=1; files+=("${out}"); fi
      rows+="${n} ${name} ${started} ${fresh}"$'\n'; seen+="${n} "
    done < <(awk '!seen[$0]++' <<< "${names}")
    [[ -n "${rows}" ]] || continue
    bad=""
    if [[ ${#files[@]} -gt 0 ]]; then
      # The fresh outputs that do not parse, one per line.
      bad="$(python3 -I -c 'import json, sys
for p in sys.argv[1:]:
    try:
        with open(p, encoding="utf-8") as fh:
            json.load(fh)
    except Exception:
        print(p)' "${files[@]}" 2>/dev/null)" || continue
    fi
    out=""
    while read -r n name started fresh; do
      [[ -n "${n}" ]] || continue
      if [[ ${fresh} == 1 ]] && ! grep -qxF -- "${PROJECT_DIR}/.swarm/${slug}/${n}.json" <<< "${bad}"; then
        done_list+=", ${n}"; continue
      fi
      done_list="-"   # an agent without its output: no planned: line
      [[ ${started} == 1 ]] || continue
      # The mark's age, then the newest of the mark, the output and its .partial: how long the agent wrote nothing.
      ages="$(perl -e 'my ($m, @o) = @ARGV; my $n = (stat $m)[9] // exit 1; my $s = $n;
for (@o) { my $t = (stat)[9]; $n = $t if defined $t && $t > $n } print time - $s, " ", time - $n' \
        "${PROJECT_DIR}/.swarm/${slug}/started/${name}" "${PROJECT_DIR}/.swarm/${slug}/${n}.json" \
        "${PROJECT_DIR}/.swarm/${slug}/${n}.json.partial" 2>/dev/null)" || ages="0 0"
      age="${ages% *}"; quiet="${ages#* }"
      (( ${age:-0} >= PLAN_START_GRACE )) || continue
      if [[ -z "${live_read}" ]]; then
        live_read=1
        [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
        # "<name> <status> <pane>" for each agent in a pane of this swarm's own tab records: another plan's
        # agent of the same bare name (critic, lead, in a plan started before names carried the epic) says
        # nothing about this one.
        [[ -n "${LEAD_AGENTS_OK}" ]] \
          && live="$(SWARM_PANES="${panes}" json "'\n'.join('%s %s %s' % (a.get('name') or '-', a.get('agent_status') or 'unknown', a.get('pane_id')) for a in d['result']['agents'] if a.get('pane_id') in e['SWARM_PANES'].split())" <<< "${LEAD_AGENTS}" 2>/dev/null)" \
          || live_read=none
      fi
      if [[ "${live_read}" == none ]]; then
        grep -F -e "plan-missing: ${slug} ${n} ended without its output, " -e "plan-stalled: ${slug} ${n} (" "${LEAD_SEEN}" 2>/dev/null || true; continue
      fi
      no_agent_name hname "${name}"
      st=""; pane=""; read -r st pane <<< "$(awk -v n="${hname}" '$1 == n { print $2, $3; exit }' <<< "${live}")" || true
      case "${st}" in
        "") ;;   # in no pane of this swarm's records: its pane closed, it never started, or another holds the name
        # A turn that ended with a background task in flight still waits on it (bg_running: one whose process
        # still runs, launched less than TEST_RUN_STALLS times stall_minutes ago or a swarm.sh wait at any age).
        idle|done) ! bg_running "${hname}" || continue ;;
        # A turn that wrote nothing for an hour: a tell queues behind it, so only closing the pane frees the agent.
        working)
          if (( ${quiet:-0} >= PLAN_STALL_MINUTES * 60 )); then
            out+="plan-stalled: ${slug} ${n} (output unchanged ${PLAN_STALL_MINUTES} min, working), exit: herdr pane close ${pane}, then ${exit} (it starts that agent again from its .partial)"$'\n'
          fi
          continue ;;
        *) continue ;;
      esac
      out+="plan-missing: ${slug} ${n} ended without its output, exit: ${exit} (it starts that agent again)"$'\n'
    done <<< "${rows}"
    # While the plan's board PR worktree exists the plan is in its board PR, or about to be: no planned: line,
    # but an agent that ended without its output is still named (/plan-hld makes the worktree before any agent).
    # planned: needs a tab record that lists an agent: marks alone outlive a finished plan's closed tab.
    [[ -n "${wt}" || -z "${listed//$'\n'/}" || "${done_list}" == -* || -z "${done_list}" ]] \
      || echo "planned: ${slug} (${done_list#, } done), exit: ${exit}"
    printf '%s' "${out}"
  done < <(awk '!seen[$0]++' <<< "${groups}")
}

# Stacked children: what a parent's merge sends the stories stacked on it.
# RESTACK_DIR holds one file per child a parent's merge reached (restack_children), a line per merge:
# `<parent> <parent PR URL> <child PR URL> <child's head> <told|lead|pushed> <epoch written>`. A merge already
# in the file is not handled again. A `lead` line is wait --lead's restack: line until restack_lines sees the
# child's PR on a new head and appends a `pushed` line for that parent PR.
RESTACK_DIR="${PROJECT_DIR}/.swarm/restack"

# stacked_pr <child> <repo-dir> <parent PR URL>... — `<PR URL> <head> <parent PR URL>` for the child's open
# PR on story/<child> from the repo itself, never a fork's, when a line of its body says `Merge after` one of
# the parent's PR URLs, matched as a whole word (backticks, brackets, commas and a closing full stop around it
# dropped); nothing when no PR says so. Fails when the repo has no origin or gh cannot list the PRs.
stacked_pr() {
  local child="$1" src="$2" origin prs
  shift 2
  origin="$(git -C "${src}" remote get-url origin 2>/dev/null)" || return 1
  prs="$(gh pr list -R "${origin}" --head "story/${child}" --state open --json url,body,headRefOid,isCrossRepository </dev/null 2>/dev/null)" || return 1
  python3 -I -c '
import json, sys
want = set(sys.argv[1:])
prs = json.load(sys.stdin)
for p in prs if isinstance(prs, list) else []:
    # A fork PR whose branch is named story/<child> does not belong to the story.
    if p.get("isCrossRepository"):
        continue
    for line in (p.get("body") or "").splitlines():
        i = line.find("Merge after")
        if i < 0:
            continue
        for w in line[i + len("Merge after"):].replace(",", " ").split():
            w = w.strip("`\"()[]<>.;:*")
            if w in want:
                print(p["url"], p["headRefOid"], w)
                sys.exit(0)
' "$@" <<< "${prs}"
}

# restack_nudge <child> <parent> <parent PR URL> <child PR URL> <base> — the nudge a stacked child's builder
# gets once its parent merged: pull its branch, fetch and merge origin/<base> in, keep its own changes,
# build and vet the Go in a repo with a go.mod, push. The binary's _stack-text restack
# (cmd/swarm/stack_text.go, internal/stacktext) writes it. In a subshell, so a binary that cannot run
# fails only this call, and restack_children says the nudge could not be written.
restack_nudge() { ( binary_run _stack-text restack "$@" ); }

# restack_children <parent> <parent PR URL>... — once reconcile has seen every PR of the story <parent>
# merged: each story on the board, ready, blocked or in review, whose depends_on names <parent> and whose
# open PR says `Merge after` one of those URLs (stacked_pr) is restacked once per merge. With its builder
# open, the parent's story/<parent> goes in the child's .swarm/stack/<child> when it has one (`_stack-allow
# add`, which the guard reads; a failed write says so), and the builder is told restack_nudge's text as a nudge (tell_agent, in a background subshell under
# set -e, so a refusal or a failed step fails only that tell; the caller runs this one under set -e too, as
# a function called in a condition would run the tell with set -e off). Only a tell that went or was
# queued counts. With no builder open, a base that cannot be read (base_for), or a tell that failed or
# was replaced, the child gets a `lead` line in RESTACK_DIR, which wait --lead prints as restack:. Each
# one prints what it did, and a PR it could not read says so: the child's Stacked line in swarm.sh
# status still names what to do. Those stories' story_deps are read in one start of the binary; when
# that read fails (list_lines) it says no child was told, and tells none.
restack_children() {
  local parent="$1" f child src row url head purl base nudge out how why told rc i kids=() kdeps=()
  shift
  [[ $# -gt 0 ]] || return 0
  while IFS= read -r f; do
    child="$(basename "${f}" .md)"
    [[ "${child}" != "${parent}" && "${child}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || continue
    case "$(fm "${f}" status)" in ready|blocked|review) kids+=("${f}") ;; esac
  done < <(board stories)
  [[ ${#kids[@]} -gt 0 ]] || return 0
  if ! list_lines story_deps "${kids[@]}"; then
    echo "restack: could not read which stories depend on ${parent}, so none was told that it merged; each one's Stacked line in swarm.sh status says what to do"
    return 0
  fi
  kdeps=("${LIST_LINES[@]}")
  for i in "${!kids[@]}"; do
    f="${kids[i]}"; child="$(basename "${f}" .md)"
    [[ " ${kdeps[i]-} " == *" ${parent} "* ]] || continue
    src="$(repo_dir "$(fm "${f}" repo)")" || continue
    if ! row="$(stacked_pr "${child}" "${src}" "$@")"; then
      echo "restack: could not read ${child}'s open PR, so it was not told that ${parent} merged; its Stacked line in swarm.sh status says what to do"
      continue
    fi
    [[ -n "${row}" ]] || continue
    read -r url head purl <<< "${row}"
    ! awk -v u="${purl}" '$2 == u { f = 1 } END { exit !f }' "${RESTACK_DIR}/${child}" 2>/dev/null || continue
    mkdir -p "${RESTACK_DIR}" || { echo "restack: cannot create ${RESTACK_DIR}, so ${child} was not restacked"; continue; }
    how=lead; why=""
    nudge="${RESTACK_DIR}/${child}.nudge.md"; told="${RESTACK_DIR}/${child}.tell.out"
    if [[ "$(builder_state "${child}")" != open ]]; then
      why="has no builder to tell"
    elif ! base="$(base_for "${src}" 2>/dev/null)"; then
      why="has a builder, but its base could not be read, so it was not told"
    elif ! restack_nudge "${child}" "${parent}" "${purl}" "${url}" "${base}" > "${nudge}"; then
      why="has a builder, but ${nudge} could not be written, so it was not told"
    else
      # Beside the nudge, the parent's branch goes in the child's .swarm/stack/<child>, which the guard
      # (hooks/merge-guard.sh) reads: a merge of it is the builder's to make once the nudge names its parent.
      # A child with no record, a build from before the guard, is left with none.
      ( binary_run _stack-allow add "${child}" "story/${parent}" ) > /dev/null 2>&1 \
        || echo "restack: could not record story/${parent} in .swarm/stack/${child}, so the guard refuses ${child}'s builder a merge of it"
      # In the background, as reconcile runs green_mains: set -e then holds inside the tell, which a
      # tell run in an if's condition would lose, so a failed step stops it rather than going on.
      ( set -e; tell_agent "${child}" nudge "${nudge}" ) > "${told}" 2>&1 &
      rc=0; wait $! || rc=$?
      out="$(awk 'NF { l = $0 } END { print l }' "${told}" 2>/dev/null)" || out=""; rm -f "${told}"
      # tell_agent also ends 0 on `replaced: ...; not sent`, a tell that never went: only told and queued count.
      if (( rc == 0 )) && [[ "${out}" == "told "* || "${out}" == "queued: "* ]]; then
        how=told; echo "restacked: ${child} ${url} (parent ${parent} merged): ${out}"
      else
        why="has a builder, but it was not told (${out:-exit ${rc}})"
      fi
    fi
    printf '%s %s %s %s %s %s\n' "${parent}" "${purl}" "${url}" "${head}" "${how}" "$(date +%s)" >> "${RESTACK_DIR}/${child}" \
      || echo "restack: cannot write ${RESTACK_DIR}/${child}, so ${child} may be restacked again"
    [[ -z "${why}" ]] || echo "restack: ${child} ${url} (parent ${parent} merged) ${why}, so wait --lead lists it"
  done
}

# restack_lines — `restack: <child> <PR URL> (parent <p> merged), exit: ...` for each `lead` line in
# RESTACK_DIR (restack_children) with no `pushed` line for the same parent PR, while the child's PR is on the
# head it had then: the last heads pass's LEAD_PRS reads it, so a poll makes no gh call, and a PR that pass did
# not list keeps its line. A pass that lists the PR on a new head, and started after the lead line was written
# (LEAD_PRS_AT past its epoch), appends a `pushed` line, so a later pass that cannot read the PR does not
# bring it back; a head an older pass read says nothing about a push since. Lines are only appended, never
# rewritten, so a reconcile appending beside a poll loses none. A file whose story is off the board or done
# goes, so a later story with its slug starts with none.
restack_lines() {
  local f child p purl url head how at now pushed
  for f in "${RESTACK_DIR}"/*; do
    child="${f##*/}"
    [[ -f "${f}" && "${child}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || continue
    if ! open_item "${BOARD}/stories/${child}.md"; then rm -f "${f}" "${f}.nudge.md"; continue; fi
    pushed=" $(awk '$5 == "pushed" { printf "%s ", $2 }' "${f}" 2>/dev/null) " || pushed=" "   # outcome-scan: ok .swarm/restack/<slug>
    while read -r p purl url head how at; do
      [[ "${how}" == lead && "${pushed}" != *" ${purl} "* ]] || continue
      now="$(awk -v u="${url}" '$1 == "+" && $4 == u { print $5; exit }' "${LEAD_PRS}" 2>/dev/null)" || now=""
      if [[ -n "${now}" && "${now}" != "${head}" && "${at:-0}" =~ ^[0-9]+$ ]] && (( LEAD_PRS_AT > at )); then
        # A push since the parent merged: the child is being worked on, and its Stacked line says the rest.
        printf '%s %s %s %s pushed %s\n' "${p}" "${purl}" "${url}" "${now}" "${LEAD_PRS_AT}" >> "${f}" 2>/dev/null || true
        continue
      fi
      echo "restack: ${child} ${url} (parent ${p} merged), exit: start a builder in ${child}'s worktree to merge the base in and push, as its Stacked line in swarm.sh status says"
    done < "${f}"
  done
}

# lead_queue — one line per item waiting on the lead, as wait --lead prints it: `held: <slug> (<cause>)`
# for a story with held_for:, `escalated: <slug>` for any other escalated one, a `kept:` line
# (lead_review_items), `merge: <slug> <PR URL>...` for a review item whose verdict in LEAD_HEADS, the last
# heads pass's (lead_heads), wakes the lead (lead_head_wakes), with ` (held: changes <path>; exit: the user
# merges it)` after the URLs of a row held for a protected path, or its dropped-lines why and exit after
# those of a row held for dropped base lines (lead_merge_shown), and less any held PR an
# earlier line reported (lead_unreported). It reads the holds once (protected_holds) for its rows and its
# lines. Then, from no_agent_lines record: `step-up
# failed: <slug>, exit: swarm.sh step-up --resume <slug>` for a ready story whose step-up stopped
# after closing its builder, `no-agent: <slug>, exit: <exit>` for a started story no agent works
# on, and `no-review: <slug> <pr>, exit: ...` for one whose review agent never started or went. Those read the poll's herdr list (lead_agents) and one ps, and write a `no-agent <slug>`
# events.tsv line for a story whose missing agent no event explains yet, and start again a review agent
# whose start was cut short with tries left (no_review_line's restart). Then stop_lines' `stopped: <slug>
# (<note>), exit: ...` for a review agent's stop note no running conductor has, off the same list, review_idle_lines'
# `review-idle: <slug> ...` for a review agent idle past stall_minutes with no review file, and plan_lines'
# `planned: <epic> (<names> done), exit: ...` for a plan swarm whose agents have all written their output and
# `plan-missing: <epic> <name> ended without its output, exit: ...` for one of its agents that ended without it,
# and `plan-stalled: <epic> <name> (output unchanged <N> min, working), exit: ...` for one that wrote nothing for that long. wait --lead adds `unsent brief:
# <stem>, exit: <exit>` lines (unsent_lines) after its resend pass, which writes their .unsent markers,
# then `prompt: <agent> (<kind>), exit: <exit>` lines (prompt_lines). Before those, after no_agent_lines',
# come pr_lines' `conflict:` and `unmerged:` lines, from the file the last heads pass wrote (open_story_prs),
# with stuck_lines' just before them, queue_dropped_lines' `queue-dropped:` lines and restack_lines' `restack:` lines after them, and main_red_lines' `main-red:` lines (from events.tsv and the file the
# last heads pass wrote, lead_bases), reported_lines' and sign_blocked_lines' after, and unpushed_lines' `unpushed:`
# lines last.
# It fails, with that read's status, when a story's held_for: or the holds (on a second read) cannot be read. It never calls gh. It drops
# from LEAD_HEADS the verdict of an item no longer in review, so a review item that entered review, or
# came back to it, since the last pass waits for the next. next's idle: lines (idle_warned) come before
# no_agent_lines', read afresh each poll, so one goes once its dependency is in review or done; a poll
# whose check fails keeps the ones the last poll saw.
lead_queue() {
  local f held tag line v keep="" holds shown slug prs seen=" "
  # A read that fails (a state file or story file that cannot be read, whose die ends only its $(...))
  # fails the queue with its status, so lead_wake keeps LEAD_SEEN as the last good read left it. The holds
  # are read twice before that: a merge's reconcile can remove a state file between protected_holds' list
  # and its awk, and the second read, listing the board again, skips a file that is gone. Only the second says why.
  holds="$(protected_holds 2>/dev/null)" || holds="$(protected_holds)" || return
  while IFS= read -r f; do
    held="$(get_fm "${f}" held_for)" || return
    if [[ -n "${held}" ]]; then echo "held: $(basename "${f}" .md) (${held})"
    elif is_escalated "${f}"; then echo "escalated: $(basename "${f}" .md)"; fi
  done < <(board stories)
  while read -r tag line; do
    if [[ "${tag}" == kept: ]]; then echo "kept: ${line}"; continue; fi
    v="$(awk -v l="${line}" 'substr($0, index($0, " ") + 1) == l { print $1; exit }' "${LEAD_HEADS}" 2>/dev/null)" || v=""
    [[ -z "${v}" ]] || keep+="${v} ${line}"$'\n'
    shown="${line}"
    if [[ "${tag}" != - ]]; then
      # As lead_heads: a held PR an earlier line reported leaves this one, and a line left with none goes.
      slug="${line#merge: }"; slug="${slug%% *}"
      # shellcheck disable=SC2086 # the words after the slug are PR URLs
      prs="$(lead_unreported "${seen}" ${line#merge: "${slug}"})"
      [[ -n "${prs}" ]] || continue
      shown="$(lead_merge_shown "${tag}" "merge: ${slug}${prs}" "${holds}")"
    fi
    lead_head_wakes "${v}" "${shown}" || continue
    echo "${shown}"; [[ "${tag}" == - ]] || seen+="${prs# } "
  done < <(lead_review_items "${holds}")
  # A verdict on a head read before its item left review says nothing about the head it comes back with.
  [[ ! -f "${LEAD_HEADS}" ]] || { printf '%s' "${keep}" > "${LEAD_HEADS}.tmp" && mv "${LEAD_HEADS}.tmp" "${LEAD_HEADS}"; }
  # Advisory, as in next: a failed check warns on stderr, one line per poll, and keeps the idle: lines
  # the last poll saw (LEAD_SEEN), so the queue does not lose them and the next good poll wakes no one again.
  idle_warned "the idle: lines the last poll saw stand" || grep '^idle: ' "${LEAD_SEEN}" 2>/dev/null || true
  # A list it could not check (2) wakes no one; the other lines above still do.
  no_agent_lines record || true
  stop_lines
  review_idle_lines
  plan_lines
  stuck_lines
  pr_lines
  queue_dropped_lines
  restack_lines
  main_red_lines
  reported_lines
  sign_blocked_lines
  unpushed_lines
}

# STUCK_MINUTES: how long a builder's pending findings or conflict may sit on an unchanged PR head before
# stuck_lines names it (SWARM_STUCK_MINUTES). STUCK_READ_WAIT: seconds each of stuck_lines' claude and herdr
# reads may take (within). LEAD_PR_HEADS: `<slug> <head> <first seen> <conflict first seen, or ->` per open
# story PR, epochs, rewritten each poll. STUCK_PRS: the PR URLs stuck_lines named this poll, for pr_lines.
STUCK_MINUTES="${SWARM_STUCK_MINUTES:-60}"
STUCK_READ_WAIT=10
LEAD_PR_HEADS="${LEAD_DIR}/pr-heads"
STUCK_PRS=""

# stuck_lines — `stuck: <slug> <PR URL> (<findings|conflict> pending <N> min), exit: swarm.sh tell <slug> resume
# <file>` for an open story PR (story_pr_rows) whose builder sits idle on a pending item, N being STUCK_MINUTES,
# never the minutes elapsed: LEAD_SEEN dedupes whole lines, so a count would wake the lead every poll. The item
# is a findings tell (findings_told's: tell or tell:findings, ok or sent, since the build started) newest at least
# N minutes ago and no older than the head, on a head no review has passed (review_pass), or a CONFLICTING mergeable
# first seen on this head at least N minutes ago; a conflict wins over findings. A head counts from when a poll first saw it (LEAD_PR_HEADS, which drops a PR no longer open), so a
# tell made before wait --lead first saw the head is not one. Checks, cheapest first: those file reads, the builder
# live in the poll's herdr list (LEAD_AGENTS), its state idle (read_state's, over one claude agents read and that
# list), no background task (bg_running, one whose process still runs, launched less than TEST_RUN_STALLS times
# stall_minutes ago or a swarm.sh wait at any age), no test run in its pane (stuck_test_run). A PR of a repo the pass could not read,
# one whose mergeable is UNKNOWN on the same head, and a poll with no herdr list or no state for the builder keep
# the stuck: line LEAD_SEEN has.
stuck_lines() {
  local slug url head mg ck opened kept now rows old told rec="" oh of oc first conf kind name pane st claude="" read=""
  STUCK_PRS=""
  [[ -s "${LEAD_PRS}" ]] || return 0
  now="$(date +%s)"
  rows="$(story_pr_rows)"
  old="$(cat "${LEAD_PR_HEADS}" 2>/dev/null)" || old=""
  # One read of events.tsv for every PR, as epochs: `T <target> <newest findings tell>`, and the newest ok build
  # start, as build_started reads it: `S <slug>` for a story or escalate line, `A <name>` for an agent line. $o is
  # the outcome without its key=value tail: the text before the first EVENT_SEP (EVENT_OUTCOME_AWK's outcome).
  told="$(EVENT_SEP="${EVENT_SEP}" perl -MTime::Local=timegm -F'\t' -lane 'next unless $F[0] =~ /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)Z$/; $e = timegm($6, $5, $4, $3, $2 - 1, $1);
    $o = $F[4]; $i = index($o, $ENV{EVENT_SEP}); $o = substr($o, 0, $i) if $i >= 0;
    if (($F[1] eq "tell" || $F[1] eq "tell:findings") && ($o eq "ok" || $o =~ /herdr sent it the brief/)) { $t{"T $F[2]"} = $e }
    elsif ($o =~ /^ok/ && ($F[1] eq "story" || $F[1] eq "escalate")) { $t{"S $F[2]"} = $e }
    elsif ($o =~ /^ok/ && $F[1] eq "agent") { $t{"A $F[2]"} = $e }
    END { print "$_ $t{$_}" for sort keys %t }' "${EVENTS_LOG}" 2>/dev/null)" || told=""
  while read -r slug url head mg ck opened kept; do
    [[ -n "${slug}" ]] || continue
    name=""
    read -r oh of oc <<< "$(awk -v s="${slug}" '$1 == s { print $2, $3, $4; exit }' <<< "${old}")"
    if [[ "${url}" == - ]]; then
      [[ -z "${oh}" ]] || rec+="${slug} ${oh} ${of} ${oc}"$'\n'
      stuck_seen "${slug}"; continue
    fi
    first="${now}"; conf=-
    if [[ "${head}" == "${oh}" ]]; then first="${of}"; conf="${oc:--}"; fi
    if [[ "${mg}" == UNKNOWN ]]; then
      rec+="${slug} ${head} ${first} ${conf}"$'\n'
      # A new head is no longer the one the line was about.
      [[ "${head}" != "${oh}" ]] || stuck_seen "${slug}" "${url}"
      continue
    fi
    if [[ "${mg}" == CONFLICTING ]]; then [[ "${conf}" != - ]] || conf="${now}"; else conf=-; fi
    rec+="${slug} ${head} ${first} ${conf}"$'\n'
    kind=""
    if [[ "${conf}" != - ]] && (( now - conf >= STUCK_MINUTES * 60 )); then kind=conflict
    else
      # A tell before this build started (findings_told's bound) reached an earlier builder.
      no_agent_name name "${slug}"
      st="$(awk -v s="${slug}" -v n="${name}" '$1 == "T" && $2 == s { t = $3 } ($1 == "S" && $2 == s) || ($1 == "A" && $2 == n) { if ($3 > b) b = $3 }
        END { if (t != "" && t >= b) print t }' <<< "${told}")"
      [[ -z "${st}" ]] || (( st < first || now - st < STUCK_MINUTES * 60 )) || kind=findings
      # A review that passed on this head leaves the builder no findings to act on (the PR waits on its merge).
      [[ "${kind}" != findings ]] || ! review_pass "${slug}" "${head}" || kind=""
    fi
    [[ -n "${kind}" ]] || continue
    # The builder: live, idle, with no background task and no test run.
    [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
    if [[ -z "${LEAD_AGENTS_OK}" ]]; then stuck_seen "${slug}" "${url}"; continue; fi
    [[ -n "${name}" ]] || no_agent_name name "${slug}"
    pane="$(list_field "${name}" pane_id <<< "${LEAD_AGENTS}")"
    [[ -n "${pane}" ]] || continue
    if [[ -z "${read}" ]]; then read=1; claude="$(within "${STUCK_READ_WAIT}" claude agents --json </dev/null 2>/dev/null)" || claude=""; fi
    st="$(session_state "${name}" "${claude}" </dev/null)"
    [[ "${st}" != herdr ]] || st="herdr:$(list_field "${name}" agent_status <<< "${LEAD_AGENTS}")"
    case "${st}" in
      idle|herdr:idle|herdr:done) ;;
      unknown|herdr:unknown) stuck_seen "${slug}" "${url}"; continue ;;
      *) continue ;;
    esac
    ! bg_running "${name}" || continue
    ! stuck_test_run "${pane}" || continue
    STUCK_PRS+=" ${url}"
    echo "stuck: ${slug} ${url} (${kind} pending ${STUCK_MINUTES} min), exit: swarm.sh tell ${slug} resume <file>"
  done <<< "${rows}"
  mkdir -p "${LEAD_DIR}" 2>/dev/null && printf '%s' "${rec}" > "${LEAD_PR_HEADS}.tmp" && mv -f "${LEAD_PR_HEADS}.tmp" "${LEAD_PR_HEADS}" || true
}

# stuck_seen <slug> [PR URL] — print the stuck: lines LEAD_SEEN has for <slug> (and that PR), and note their PRs in
# STUCK_PRS, for a PR stuck_lines cannot check this poll.
stuck_seen() {
  local line u
  while IFS= read -r line; do
    [[ -n "${line}" ]] || continue
    u="${line#stuck: "$1" }"; u="${u%% *}"
    STUCK_PRS+=" ${u}"; echo "${line}"
  done < <(awk -v s="$1" -v u="${2:-}" '$1 == "stuck:" && $2 == s && (u == "" || $3 == u)' "${LEAD_SEEN}" 2>/dev/null || true)
}

# stuck_test_run <pane> — succeed when a test suite runs under <pane>'s shell, however long ago it started
# (the binary's _test-running entry, as agents.sh's test_running runs it), with herdr's process info read
# within STUCK_READ_WAIT seconds: a read that fails or hangs sees no run. As in test_running, binary_run
# runs in a subshell of its own, so a binary that cannot run sees no run and leaves the poll going.
stuck_test_run() {
  local info
  info="$(within "${STUCK_READ_WAIT}" herdr pane process-info --pane "$1" </dev/null 2>/dev/null)" || info=""
  ( binary_run _test-running "${info}" )
}

# main_red_lines — `main-red: <short sha> <owner/repo> <base> (<red checks>), exit: <exit>`, one line per red base:
# its red main in events.tsv (red_mains: a main-red no main-green has cleared, whoever logged it), else the head
# the last heads pass read red there (LEAD_BASES, lead_bases). The checks are cut by ci_data. The exit follows
# fix-main-<short sha>: `fix-main-<short sha> waits on the lead: handle its held: or escalated: line` when it is
# held or escalated; `wait for fix-main-<short sha>, whose build has started, to merge` once its build has begun
# or it is in review; `build fix-main-<short sha>, which next names first` while next would name it (main_red's
# test: buildable, no build begun), or, when main_red picks another base's red over it, `build fix-main-<short
# sha>, which next names after fix-main-<the pick's short sha>`; `fix-main-<short sha> is not one next builds:
# check its status and kind` otherwise. With no story yet, it is what main_red_fix wrote for that head this poll
# (LEAD_FIXES): `wait for fix-main-<short sha>, which a fix-main run is writing and next then names first` while
# a run is going or due, `read .swarm/lead/fix-main-<short sha>.log, as no run wrote fix-main-<short sha>, then
# fix <base> by hand` once every run failed, and `fix <base> by hand, as no fix-main story covers it yet` with
# no row (a logged red whose story has left the board) or for a head red only on checks the base does not
# require (skip). It reads events.tsv, those files and the board, never gh.
main_red_lines() {
  local sha repo base checks out f reds pick st
  reds="$(red_mains)"; pick="$(main_red)"; pick="${pick%% *}"
  while read -r sha repo base checks; do
    [[ -n "${base}" ]] || continue
    f="${BOARD}/stories/fix-main-${sha:0:7}.md"
    if [[ ! -f "${f}" ]]; then
      # No story yet: what main_red_fix wrote for this head this poll says why.
      st="$(awk -v k="${repo} ${base} ${sha}" '$1 " " $2 " " $3 == k { print $8; exit }' "${LEAD_FIXES}" 2>/dev/null)" || st=""
      if [[ "${st}" == failed ]]; then out="read .swarm/lead/fix-main-${sha:0:7}.log, as no run wrote fix-main-${sha:0:7}, then fix ${base} by hand"
      elif [[ -n "${st}" && "${st}" != skip ]]; then out="wait for fix-main-${sha:0:7}, which a fix-main run is writing and next then names first"
      else out="fix ${base} by hand, as no fix-main story covers it yet"; fi
    elif [[ -n "$(get_fm "${f}" held_for)" ]] || is_escalated "${f}"; then out="fix-main-${sha:0:7} waits on the lead: handle its held: or escalated: line"
    elif one_off_started "fix-main-${sha:0:7}" || [[ "$(fm "${f}" status)" == review ]]; then out="wait for fix-main-${sha:0:7}, whose build has started, to merge"
    elif buildable_story "${f}"; then
      if [[ -z "${pick}" || "${pick}" == "${sha}" ]]; then out="build fix-main-${sha:0:7}, which next names first"
      else out="build fix-main-${sha:0:7}, which next names after fix-main-${pick:0:7}"; fi
    else out="fix-main-${sha:0:7} is not one next builds: check its status and kind"; fi
    echo "main-red: ${sha:0:7} ${repo} ${base} ($(ci_data <<< "${checks}")), exit: ${out}"
  done < <(printf '%s\n' "${reds}"
    # FILENAME, not FNR == NR: the first file may be empty.
    awk 'FILENAME == ARGV[1] { if (NF) logged[$2 " " $3] = 1; next }
      $4 == "red" && !(($1 " " $2) in logged) { c = ""; for (i = 6; i <= NF; i++) c = c " " $i; print $3 " " $1 " " $2 c }' \
      <(printf '%s\n' "${reds}") "${LEAD_BASES}" 2>/dev/null)
}

# main_red_fix — for each base head the last heads pass read red (LEAD_BASES) that no main-red covers (key_reds
# live: none logged, or one a main-green has cleared), start `swarm.sh _fix-main <repo> <base> <sha>`
# (main_red_run), which writes its fix-main story. <repo> is the board's name for the repo (LEAD_REPOS, `.` for
# the project's own). The run is detached in a session of its own (setsid, as upgrade_detach), pinned to the
# project (SWARM_PROJECT), its log reads cut to LEAD_FIX_LOG_SECONDS, its output appended to
# .swarm/lead/fix-main-<short sha>.log, so neither wait --lead returning nor lead_lock stopping it ends it.
# None starts while a run for that head is alive, while ps shows a `swarm.sh merge` of a PR in that repo (ps
# shows neither the base nor the project, so any such merge holds it: its own fix_main may log the red), while
# ps cannot be read, or while this run has not resolved the repo's name. A run that is gone with the red still
# not logged failed, and a later poll starts the next, up to LEAD_FIX_TRIES a head; one alive past
# LEAD_FIX_SECONDS is stopped and counts as failed. Each stop and each failed run gets a line in the run's log,
# which a killed run leaves with nothing of its own. A run whose log ends `stale:` found the pass's read out of
# date (main_red_run) and counts as none; no run starts for that head again until a heads pass has rewritten
# LEAD_BASES since. One whose log ends `not required:` found the head red only on checks the base does not
# require, which the next pass clears at once (clear_red_main); it counts as none, and no run starts for that
# head again (state skip). One whose log ends `absent:` waited on a required check with no run: it counts, and
# the next starts only after a heads pass too, so a check that never reports ends in the lead's check. It writes `<owner/repo> <base> <sha> <at> <runs> <pid> <started> <state>` a head to
# LEAD_FIXES, for main_red_lines: <at> as LEAD_BASES has it, so a head read red again after it read green
# starts afresh, <runs> the runs that count, and <state> run, wait, stale, absent, skip or failed (every run failed). A
# repo this run has not named keeps its row's state, and no run starts for it. It reads LEAD_BASES, events.tsv,
# the logs' last lines and one ps (only when such a head is there), and calls no gh: the run does.
main_red_fix() {
  local nwo base sha v at x old runs pid started state name log ps="" got=0 psok=1 now rows
  rows="$(cat "${LEAD_BASES}" 2>/dev/null)" || rows=""
  [[ -n "${rows}" ]] || { rm -f "${LEAD_FIXES}"; return 0; }
  now="$(date +%s)"
  { : > "${LEAD_FIXES}.new"; } 2>/dev/null || return 0
  while read -r nwo base sha v at x; do
    [[ "${v}" == red && "${sha}" =~ ^[0-9a-f]{40}$ ]] || continue
    ! grep -qxF "${sha}" <<< "$(key_reds "${nwo} ${base}" live)" || continue
    old="$(awk -v k="${nwo} ${base} ${sha} ${at}" '$1 " " $2 " " $3 " " $4 == k { print $5, $6, $7, $8; exit }' "${LEAD_FIXES}" 2>/dev/null)" || old=""
    runs=0; pid=-; started=0; state="wait"; [[ -z "${old}" ]] || read -r runs pid started state <<< "${old}"
    log="${LEAD_DIR}/fix-main-${sha:0:7}.log"
    if (( got == 0 )); then got=1; ps="$(ps -A -ww -o pid=,command= 2>/dev/null)" || psok=0; fi
    if (( psok == 1 )) && awk -v p="${pid}" -v s="${sha}" '$1 == p && index($0, "swarm.sh _fix-main ") && index($0, s) { f = 1 } END { exit !f }' <<< "${ps}"; then
      state=run
      # Past its time: stop it, its session with it, once; the next poll counts it failed.
      if (( now - started >= LEAD_FIX_SECONDS )); then
        kill -TERM -- "-${pid}" 2>/dev/null || true
        x="wait --lead: stopped run ${runs} of ${LEAD_FIX_TRIES} after ${LEAD_FIX_SECONDS} s"
        [[ "$(tail -n 1 "${log}" 2>/dev/null)" == "${x}" ]] || echo "${x}" >> "${log}" 2>/dev/null || true
      fi
    elif (( psok == 1 )) && [[ "${state}" == run ]]; then
      # Gone since the last poll: failed, unless it found the pass's read out of date or the head red only on
      # checks the base does not require, which count as no run.
      case "$(tail -n 1 "${log}" 2>/dev/null)" in
        "stale: "*) runs=$((runs - 1)); state=stale ;;
        "not required: "*) runs=$((runs - 1)); state=skip ;;
        "absent: "*) state=absent ;;   # counted: the log says which required check never ran
        *) state="wait"; echo "wait --lead: run ${runs} of ${LEAD_FIX_TRIES} ended with no main-red logged: it failed" >> "${log}" 2>/dev/null || true ;;
      esac
    fi
    if (( psok == 0 )) || [[ "${state}" == run || "${state}" == skip ]]; then
      :   # alive, red only on checks the base does not require, or what is alive is not known: the row stays
    elif (( runs >= LEAD_FIX_TRIES )); then
      state=failed
    elif [[ ( "${state}" == stale || "${state}" == absent ) && ! "${LEAD_BASES}" -nt "${log}" ]]; then
      :   # until a heads pass reads the base again
    else
      name="$(awk -v r="${nwo}" 'tolower($2) == r && (n == "" || $1 == ".") { n = $1 } END { print n }' <<< "${LEAD_REPOS}")"
      if [[ -z "${name}" ]]; then
        # Its story's repo: is unknown (no story names it, or gh failed this run): no run, none counted, and the
        # row keeps this poll's state, so a gh failure does not change the line. A later pass that names it starts one.
        :
      elif awk -v u="https://github.com/${nwo}/pull/" \
          'index($0, "swarm.sh merge") { for (i = 1; i <= NF; i++) if (index(tolower($i), u) == 1) f = 1 } END { exit !f }' <<< "${ps}"; then
        state="wait"
      else
        runs=$((runs + 1)); started="${now}"; state=run
        echo "run ${runs} of ${LEAD_FIX_TRIES}, $(date -u +%Y-%m-%dT%H:%M:%SZ): swarm.sh _fix-main ${name} ${base} ${sha}" >> "${log}" 2>/dev/null || true
        SWARM_PROJECT="${PROJECT_DIR}" SWARM_FIX_MAIN_LOG_SECONDS="${LEAD_FIX_LOG_SECONDS}" \
          nohup python3 -I -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
          bash "${SWARM_HOME}/bin/swarm.sh" _fix-main "${name}" "${base}" "${sha}" >> "${log}" 2>&1 </dev/null &
        pid=$!
      fi
    fi
    echo "${nwo} ${base} ${sha} ${at} ${runs} ${pid} ${started} ${state}" >> "${LEAD_FIXES}.new"
  done <<< "${rows}"
  mv "${LEAD_FIXES}.new" "${LEAD_FIXES}" 2>/dev/null || true
}

# lead_bridge_reads <kind> [arg...] — the _lead-reads arm: the reads the lead's PR lines make of bash
# functions that other epics port, answered for the binary in one bash start, one `<key><TAB><value>`
# record a line (cmd/swarm/lead_reads.go reads them). Kinds:
#   holds                     `hold <PR URL> <what>` for each line protected_holds prints.
#   dropped-what <entry>...   `dropped-what <exit>` for each entry: dropped_lines_what's exit, 0 for a
#                             dropped-lines entry and 1 for any other.
#   review-pass <slug> <head>...  `review-pass <slug> <head> <exit>` for each pair: review_pass's exit, 0
#                             for a pass.
#   conductor <slug>...       `conductor <slug> <name>` for each slug: story_conductor's name.
#   label-record <label> <file>...  `label-record <file> <exit>` for each file: label_record's exit, 0
#                             when the record is the label's own or its numbered overflow's.
#   red-checks                `red-checks <checks>` for each line of stdin: red_names_only, then ci_data.
#   ci-data                   `ci-data <line>` for each line of stdin, through ci_data.
#   clear-red <key> <head> <why>  `clear-red <exit>`: clear_red_main's exit. It takes fix_main's lock and
#                             logs main-green itself; its output is dropped, as the heads pass drops it.
# A read that fails (protected_holds, story_conductor) dies naming it, so the binary never takes an
# empty answer for a failed one. It writes nothing but what clear-red writes. Dies on an unknown kind or
# a wrong count of arguments.
lead_bridge_reads() {
  local kind="${1:-}" line rc s
  shift || true
  case "${kind}" in
    holds)
      [[ $# -eq 0 ]] || die "_lead-reads holds: takes no arguments"
      line="$(protected_holds)" || die "_lead-reads holds: protected_holds failed"
      while IFS= read -r s; do [[ -z "${s}" ]] || printf 'hold\t%s\n' "${s}"; done <<< "${line}" ;;
    dropped-what)
      for s in "$@"; do rc=0; dropped_lines_what "${s}" || rc=$?; printf 'dropped-what\t%s\n' "${rc}"; done ;;
    review-pass)
      (( $# % 2 == 0 )) || die "_lead-reads review-pass: takes <slug> <head> pairs, not $# words"
      while [[ $# -gt 0 ]]; do
        rc=0; review_pass "$1" "$2" || rc=$?
        printf 'review-pass\t%s\t%s\t%s\n' "$1" "$2" "${rc}"
        shift 2
      done ;;
    conductor)
      for s in "$@"; do
        line="$(story_conductor "${s}")" || die "_lead-reads conductor: story_conductor ${s} failed"
        printf 'conductor\t%s\t%s\n' "${s}" "${line}"
      done ;;
    label-record)
      [[ $# -gt 0 ]] || die "_lead-reads label-record: takes <label> <file>..."
      s="$1"; shift
      for line in "$@"; do rc=0; label_record "${line}" "${s}" || rc=$?; printf 'label-record\t%s\t%s\n' "${line}" "${rc}"; done ;;
    red-checks|ci-data)
      [[ $# -eq 0 ]] || die "_lead-reads ${kind}: reads its lines on stdin and takes no arguments"
      while IFS= read -r line || [[ -n "${line}" ]]; do
        if [[ "${kind}" == red-checks ]]; then s="$(red_names_only "${line}" | ci_data)"; else s="$(ci_data <<< "${line}")"; fi
        printf '%s\t%s\n' "${kind}" "${s}"
      done ;;
    clear-red)
      [[ $# -eq 3 ]] || die "_lead-reads clear-red: takes <key> <head> <why>"
      rc=0; clear_red_main "$1" "$2" "$3" </dev/null >/dev/null 2>&1 || rc=$?
      printf 'clear-red\t%s\n' "${rc}" ;;
    *) die "_lead-reads: takes holds, dropped-what <entry>..., review-pass <slug> <head>..., conductor <slug>..., label-record <label> <file>..., red-checks, ci-data or clear-red <key> <head> <why>, not '${kind}'" ;;
  esac
}

# main_red_run <repo> <base> <sha> — swarm.sh _fix-main, which main_red_fix starts detached: CI on <base> of
# <repo> (the board's name for it, `.` for the project's own) is red at <sha>, and no main-red covers it. It
# resolves the repo's owner/repo (lead_nwo), reads <sha>'s CI again (ci_gate base, within BASE_CI_WAIT) for the
# red checks and their URLs (a red head's line holds those alone, not the checks still running), and hands them
# to fix_main with no merge named (MERGE_TARGET empty), which writes
# fix-main-<short sha> with <repo> as its repo: and logs main-red. First it reads <base>'s head (within
# BASE_HEAD_WAIT): the pass's read is out of date when the base has moved off <sha>, or <sha>'s CI reads green
# or pending now, and then it writes nothing and its last line is `stale: <why>`, which main_red_fix counts
# as no run. It writes nothing either when ci_gate fixed reads the head as its own red's fix (the base requires
# checks and each passed), as clear_red_main would on the next pass: its last line is then `not required:`.
# When none of the red checks is one the base requires (ci_gate required) and fixed waits on a required check, it
# writes nothing either: `absent: <checks>` for a required check with no run yet, which main_red_fix counts as a
# run, and `stale:` for one still running. It fails, writing nothing, on a bad argument, a repo it cannot resolve,
# or a head or CI it cannot read.
main_red_run() {
  local rc out head n why req hard names=()
  [[ "$3" =~ ^[0-9a-f]{40}$ ]] || die "_fix-main: '$3' is not a whole commit sha"
  [[ -n "$2" && ! "$2" =~ ${LEAD_REF_BAD} ]] || die "_fix-main: '$2' is not a branch name"   # loose-match: ok LEAD_REF_BAD is a regex on purpose
  rc=0; lead_nwo "$1" || rc=$?
  (( rc == 0 )) || die "_fix-main: cannot read the owner/repo of repo $1 ($( (( rc == 2 )) && echo "no clone or no origin" || echo "gh failed"))"
  head="$(within "${BASE_HEAD_WAIT}" gh api --jq .sha "repos/${LEAD_NWO}/commits/$2" </dev/null 2>/dev/null)" || head=""
  [[ "${head}" =~ ^[0-9a-f]{40}$ ]] || die "_fix-main: cannot read the head of $2; no fix-main story written"
  [[ "${head}" == "$3" ]] || { echo "stale: $2 is at ${head:0:7} now, not ${3:0:7}; no fix-main story written"; return 0; }
  rc=0; out="$(within "${BASE_CI_WAIT}" "$(gate_bin)" _ci-gate base "${LEAD_NWO}" "$3" </dev/null 2>/dev/null)" || rc=$?
  case ${rc} in
    1) ;;
    0) echo "stale: CI on $2 at ${3:0:7} reads green now; no fix-main story written"; return 0 ;;
    2) echo "stale: CI on $2 at ${3:0:7} reads pending now; no fix-main story written"; return 0 ;;
    *) die "_fix-main: CI on $2 at ${3:0:7} could not be read (exit ${rc}); no fix-main story written" ;;
  esac
  # The red checks' names, as clear_red_main takes them from main-red.
  while IFS= read -r n; do [[ -z "${n}" ]] || names+=("${n}"); done \
    <<< "$(awk '{ n = split($0, c, "; "); for (i = 1; i <= n; i++) { sub(" \\((" r ")\\)( .*)?$", "", c[i]); print c[i] } }' r="${CI_CONCLUSIONS}" <<< "${out%%$'\n'*}")"
  rc=0; why="$(within "${BASE_CI_WAIT}" "$(gate_bin)" _ci-gate fixed "${LEAD_NWO}" "$3" "$2" "$3" "$(board_paths)" \
    ${names[@]+"${names[@]}"} </dev/null 2>/dev/null)" || rc=$?
  if (( rc == 0 )); then
    echo "not required: CI on $2 at ${3:0:7} is red only on checks $2 does not require; no fix-main story written"; return 0
  fi
  # A red check the base requires (ci_gate required) is a red it requires, whatever fixed waits on: with a required
  # check absent, fixed counts every check, so its own red entries cannot tell. A list it cannot read names none.
  req="$(within "${BASE_CI_WAIT}" "$(gate_bin)" _ci-gate required "${LEAD_NWO}" "$2" </dev/null 2>/dev/null)" || req=""
  hard=""; for n in ${names[@]+"${names[@]}"}; do if grep -qxF -- "${n}" <<< "${req}"; then hard=1; fi; done
  why="$(tr ';' '\n' <<< "${why%%$'\n'*}")"
  if (( rc == 1 )) && [[ -z "${hard}" ]]; then
    # A required check with no run yet, none failed: `absent:`, which counts as a run, so one that never reports
    # on the base ends in the lead's check after LEAD_FIX_TRIES heads passes, never in an endless wait.
    if grep -qF '(required, absent)' <<< "${why}"; then
      n="$(awk '/[(]required, absent[)]$/ { sub(/^ /, ""); sub(/ [(]required, absent[)]$/, ""); print }' <<< "${why}" | paste -sd, -)"
      echo "absent: CI on $2 at ${3:0:7} has no run yet of ${n}, which $2 requires, and no check it requires has failed; no fix-main story written"
      return 0
    fi
    # A required check still running, none failed: whether the red is one the base requires is not known, so the
    # next heads pass decides again.
    if grep -qE ' [(](queued|in_progress|waiting|requested|pending)[)]$' <<< "${why}" \
      && ! grep -qE " [(](${CI_CONCLUSIONS})[)]" <<< "${why}"; then   # loose-match: ok CI_CONCLUSIONS is a regex on purpose
      echo "stale: CI on $2 at ${3:0:7} has a check $2 requires still running; no fix-main story written"; return 0
    fi
  fi
  # shellcheck disable=SC2034 # fix_main, in merge.sh, reads both
  MERGE_TARGET="" FIX_MAIN_REPO="$1"
  fix_main "${LEAD_NWO}" "$3" "$2" "${out%%$'\n'*}"
}

# reported_lines — `reported: <epic> (<n> stories still an agent's), exit: swarm.sh conduct <epic>` for each
# conductor report on disk (conductor_report) while its group still has agent work (agent_work_left), n being
# how many stories it counts. start_conductor removes an earlier run's report, so the one on disk is the
# newest run's. conduct-backlog.report.md is the backlog's (-), with exit `swarm.sh conduct --backlog`.
# Reports pile up until a new conduct, so one grep of the stories' epic: lines (epic is no SET_FM_KEYS key,
# so the file's line is fm's) skips a report whose group no story names before agent_work_left's walk; any
# fix-main story turns the skip off, as it counts for the group whose conductor started it. No herdr or gh call.
reported_lines() {
  local f epic group n run named bare fix_main=""
  set -- "${PROJECT_DIR}"/.swarm/conduct-*.report.md
  [[ -f "$1" ]] || return 0
  named="$(grep -h '^epic:' "${BOARD}"/stories/*.md 2>/dev/null || true)"
  [[ -z "${named}" ]] || named="$(sed 's/^epic: *//; s/^ *$/-/' <<< "${named}" | tr '\n' ' ')"
  named=" ${named} "
  # A story with no epic: line is the backlog's; the README has none either.
  bare="$(grep -L '^epic:' "${BOARD}"/stories/*.md 2>/dev/null || true)"
  [[ "${bare//${BOARD}\/stories\/README.md/}" != *.md* ]] || named+="- "
  ! compgen -G "${BOARD}/stories/fix-main-*.md" > /dev/null || fix_main=1
  for f in "$@"; do
    [[ -f "${f}" ]] || continue
    epic="${f##*/conduct-}"; epic="${epic%.report.md}"
    group="${epic}"; run="${epic}"
    [[ "${epic}" != backlog ]] || { group=-; run=--backlog; }
    [[ -n "${fix_main}" || "${named}" == *" ${group} "* ]] || continue
    n="$(agent_work_left "${group}" count)" || continue
    echo "reported: ${epic} (${n} stories still an agent's), exit: swarm.sh conduct ${run}"
  done
}

# SIGN_STATUS_WAIT: how many seconds each of sign_blocked_lines' git reads of one builder's worktree may take.
SIGN_STATUS_WAIT=10

# sign_blocked_lines — `sign-blocked: <slug>, <slug> (their signing key is locked; unsigned work in their
# worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell
# <slug> resume <file> for each`, one line for every builder that cannot sign its work: its newest
# sign-blocked or sign-clear incident in events.tsv (sign_held's, which the conductors' wait --stall
# writes) is a sign-blocked one, it still runs in a pane of the poll's herdr list (LEAD_AGENTS), its
# worktree still holds uncommitted work (git status --porcelain), and its last commit is still the one
# the incident names (sign_held's `unsigned work since <time>`): a builder that committed since has signed,
# and no probe logs sign-clear for a builder that is not stalled. Each git read runs with
# GIT_OPTIONAL_LOCKS=0, so one cut off after SIGN_STATUS_WAIT seconds leaves no index.lock to fail the
# builder's next commit. A read that fails or is cut off says nothing: the builder stays on the line when
# the line in LEAD_SEEN names it (sign_seen), and is left off otherwise. A worktree that is gone drops it.
# The slugs are sorted, so the line reads the same each poll for LEAD_SEEN. It asks no signer: the line
# comes once a builder's stall check has run, so up to stall_minutes late. A poll with no herdr list keeps
# the sign-blocked: line LEAD_SEEN has.
sign_blocked_lines() {
  local name slug since src wt st at slugs=""
  [[ -f "${EVENTS_LOG}" ]] || return 0
  [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
  if [[ -z "${LEAD_AGENTS_OK}" ]]; then grep '^sign-blocked: ' "${LEAD_SEEN}" 2>/dev/null || true; return 0; fi
  while IFS=$'\t' read -r name slug since; do
    [[ -n "$(list_field "${name}" pane_id <<< "${LEAD_AGENTS}")" ]] || continue
    src="$(repo_dir "$(fm "${BOARD}/stories/${slug}.md" repo 2>/dev/null)")" || continue
    wt="$(worktree_for "${src}" "${slug}")"
    [[ -d "${wt}" ]] || continue
    if ! st="$(within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 git -C "${wt}" status --porcelain </dev/null 2>/dev/null)"; then
      ! sign_seen "${slug}" || slugs+="${slug}"$'\n'
      continue
    fi
    [[ -n "${st}" ]] || continue
    if ! at="$(within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 TZ=UTC git -C "${wt}" log -1 --format=%cd \
          --date=format-local:%Y-%m-%dT%H:%M:%SZ </dev/null 2>/dev/null)"; then
      ! sign_seen "${slug}" || slugs+="${slug}"$'\n'
      continue
    fi
    [[ "${at}" == "${since}" ]] || continue
    slugs+="${slug}"$'\n'
  done < <(awk -F'\t' "${EVENT_OUTCOME_AWK}"'
    $2 == "incident" && (o = outcome($5)) ~ /^sign-(blocked|clear): / { l[$3] = o }
    END {
      for (n in l) if (l[n] ~ /^sign-blocked: /) {
        s = substr(l[n], 15); sub(/ .*/, "", s)
        t = l[n]; sub(/^[^(]*\(unsigned work since /, "", t); sub(/\)$/, "", t)
        print n "\t" s "\t" t
      }
    }' "${EVENTS_LOG}")
  [[ -n "${slugs}" ]] || return 0
  slugs="$(printf '%s' "${slugs}" | LC_ALL=C sort -u | paste -sd, - | sed 's/,/, /g')"
  echo "sign-blocked: ${slugs} (their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each"
}

# sign_seen <slug> — true when the sign-blocked: line in LEAD_SEEN names <slug>.
sign_seen() {
  awk -v s="$1" 'index($0, "sign-blocked: ") == 1 {
      l = substr($0, 15); sub(/ \(.*/, "", l); n = split(l, a, ", ")
      for (i = 1; i <= n; i++) if (a[i] == s) f = 1
    } END { exit !f }' "${LEAD_SEEN}" 2>/dev/null
}

# REFSPEC_MAPS_AWK: an awk program over a remote's fetch refspecs, one per line, that exits 0 when they map the
# branch ref b to the ref r as git's fetch and push do: a spec src:dst (a leading + dropped) whose src is b, dst
# then r, or whose src and dst each hold one *, the part of b the * covers put in dst's place; a ^src spec that
# matches b excludes it, whatever maps it.
# shellcheck disable=SC2016 # an awk program: its $ is awk's
REFSPEC_MAPS_AWK='
  function hit(src, dst,   p, q, pre, suf, mid) {
    if (!(p = index(src, "*"))) return src == b ? dst : ""
    pre = substr(src, 1, p - 1); suf = substr(src, p + 1)
    if (length(b) < length(pre) + length(suf) || substr(b, 1, length(pre)) != pre || substr(b, length(b) - length(suf) + 1) != suf) return ""
    mid = substr(b, length(pre) + 1, length(b) - length(pre) - length(suf))
    return (q = index(dst, "*")) ? substr(dst, 1, q - 1) mid substr(dst, q + 1) : ""
  }
  { sub(/^[+]/, "") }
  /^\^/ { if (hit(substr($0, 2), substr($0, 2)) == b) no = 1; next }
  (i = index($0, ":")) && hit(substr($0, 1, i - 1), substr($0, i + 1)) == r { f = 1 }
  END { exit !(f && !no) }'

# unpushed_lines — `unpushed: <slug> (codex clean <N> min ago, nothing pushed), exit: swarm.sh wait --idle <slug> &&
# swarm.sh tell <slug> nudge <file>, in the background` (the lead's nudge form: it waits for the builder's turn to end) for a builder that sits on work it has not pushed after a clean codex round, as one sat on a slow local
# test run. N is queue_minutes, never the minutes that passed, so the line reads the same on every poll and wakes
# the lead once (LEAD_SEEN dedupes whole lines, as stuck_lines' does). The story's last codex-review line in
# events.tsv (slug=, the story a builder's brief runs codex-review for) says codex or the fallback reviewed
# (codex=reviewed or fallback) with findings=0 (codex_end's count), queue_minutes or more ago; a line logged
# before findings= was, or with findings=-, is no clean round. Its story is on the board, ready or in review and
# one an agent builds (agent_kind), and its builder still runs in a pane of the poll's herdr list (LEAD_AGENTS),
# so the tell can reach it (under agent_name's form of the slug). Its worktree has work origin lacks: a change
# git status lists (new files too, whatever status.showUntrackedFiles says), or commits no remote-tracking
# branch reaches. And origin/story/<slug> has not moved since that codex line: no such ref, or its reflog's
# newest entry (a push from the worktree writes one) older than the line. A ref with no reflog says nothing
# of when it moved, so it is read as a failed read, and so is an origin whose fetch refspec maps no
# refs/heads/story/<slug> to that ref (a single-branch clone's), where a push moves no ref. Every read is local: no fetch, no ls-remote, no gh. Each
# git read runs as sign_blocked_lines' do (GIT_OPTIONAL_LOCKS=0, cut off after SIGN_STATUS_WAIT seconds), and
# one that fails keeps the line LEAD_SEEN has for the story. A poll with no herdr list keeps every unpushed:
# line LEAD_SEEN has. Bash for now: the port-lead-queue-agents epic moves it to Go with the queue's other agent lines.
unpushed_lines() {
  local slug at n f src wt line ref moved st ahead now
  [[ -f "${EVENTS_LOG}" ]] || return 0
  [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
  if [[ -z "${LEAD_AGENTS_OK}" ]]; then grep '^unpushed: ' "${LEAD_SEEN}" 2>/dev/null || true; return 0; fi
  now="$(date +%s)"
  while read -r slug at n; do
    [[ "${n}" == 0 ]] || continue
    (( now - at >= CFG_queue_minutes * 60 )) || continue
    f="${BOARD}/stories/${slug}.md"
    [[ -f "${f}" && "$(fm "${f}" status 2>/dev/null)" =~ ^(ready|review)$ ]] || continue
    agent_kind "$(fm "${f}" kind 2>/dev/null)" || continue
    # The builder runs under agent_name's form of its slug, which shortens a long one.
    [[ -n "$(list_field "$(agent_name "${slug}")" pane_id <<< "${LEAD_AGENTS}")" ]] || continue
    src="$(repo_dir "$(fm "${f}" repo 2>/dev/null)")" || continue
    wt="$(worktree_for "${src}" "${slug}")"
    [[ -d "${wt}" ]] || continue
    line="unpushed: ${slug} (codex clean ${CFG_queue_minutes} min ago, nothing pushed), exit: swarm.sh wait --idle ${slug} && swarm.sh tell ${slug} nudge <file>, in the background"
    ref="refs/remotes/origin/story/${slug}"
    # A push moves ${ref} only where origin's fetch refspec maps story/<slug> to it (a single-branch clone's does
    # not): with no such mapping, no ref says whether the work was pushed, so no new line.
    if ! within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 git -C "${wt}" config --get-all remote.origin.fetch </dev/null 2>/dev/null \
         | awk -v b="refs/heads/story/${slug}" -v r="${ref}" "${REFSPEC_MAPS_AWK}"; then
      grep -xF "${line}" "${LEAD_SEEN}" 2>/dev/null || true; continue
    fi
    # for-each-ref prints nothing and succeeds for a ref that is not there, and fails only when git cannot read.
    if ! moved="$(within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 git -C "${wt}" for-each-ref --format='%(refname)' "${ref}" \
         </dev/null 2>/dev/null)"; then
      grep -xF "${line}" "${LEAD_SEEN}" 2>/dev/null || true; continue
    fi
    if [[ -n "${moved}" ]]; then
      # %gd with --date=unix reads `<ref>@{<epoch>}`: when the ref last moved.
      moved="$(within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 git -C "${wt}" reflog show --date=unix -1 --format=%gd "${ref}" -- \
        </dev/null 2>/dev/null)" || moved=""
      moved="${moved##*@\{}"; moved="${moved%\}}"
      [[ "${moved}" =~ ^[0-9]+$ ]] || { grep -xF "${line}" "${LEAD_SEEN}" 2>/dev/null || true; continue; }
      (( moved < at )) || continue
    fi
    if ! st="$(within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 git -C "${wt}" status --porcelain --untracked-files=normal </dev/null 2>/dev/null)" \
       || ! ahead="$(within "${SIGN_STATUS_WAIT}" env GIT_OPTIONAL_LOCKS=0 git -C "${wt}" rev-list --count HEAD --not --remotes </dev/null 2>/dev/null)"; then
      grep -xF "${line}" "${LEAD_SEEN}" 2>/dev/null || true; continue
    fi
    [[ -n "${st}" || "${ahead}" != 0 ]] || continue
    echo "${line}"
  done < <(EVENT_SEP="${EVENT_SEP}" perl -MTime::Local=timegm -F'\t' -lane 'next unless $F[1] eq "codex-review" && $F[0] =~ /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)Z$/;
    # $o is column 5 whole: only its key=value tail, after the first EVENT_SEP, is read here.
    $e = timegm($6, $5, $4, $3, $2 - 1, $1); $o = $F[4]; $i = index($o, $ENV{EVENT_SEP}); next if $i < 0;
    %k = map { /^([^=]+)=(.*)$/ ? ($1, $2) : () } split / /, substr($o, $i + length $ENV{EVENT_SEP});
    next unless ($k{slug} // "") =~ /^[a-z0-9-]+$/;
    $t{$k{slug}} = "$e " . (($k{codex} // "") =~ /^(reviewed|fallback)$/ && ($k{findings} // "") =~ /^\d+$/ ? $k{findings} : "-");
    END { print "$_ $t{$_}" for sort keys %t }' "${EVENTS_LOG}" 2>/dev/null)
}

# prompt_lines — `prompt: <agent> (<kind>), exit: <exit>` for each agent in a pane this project opened
# (own_panes) that the poll's herdr list (lead_agents) shows blocked, idle or done, and whose pane
# the binary's _stuck-kinds (screen.LeadKind) finds stuck: on a prompt or dialog (prompt), an expired
# login (login), an API error (api-error) or manual mode (manual). An API error that is Claude Code's "Your computer went to
# sleep mid-response" is sleep, which it resumes itself (wait_lead_resume), and so is outage: one on a network
# error (ENOTFOUND, ECONNRESET, a timeout), which _stuck-kinds reads so only while the network answers. A prompt with the manual-mode footer under it is manual
# for a ready story's builder (manual_slug), whose restart clears both, and for any other agent a
# prompt whose exit also turns manual mode off. Skipped: a retired agent (<name>-done), one whose agents.tsv role is in CO_WRITER_ROLES, and
# one a swarm.sh command is delivering to (resend_busy, over the poll's one ps read, poll_ps: the list
# resend_pass read this poll, or a read of its own when resend_pass read none). While an upgrade runs
# (upgrade_holder) it reads nothing, as resend_pass. lead_wake runs it after resend_pass, inside that
# pass's read budget (LEAD_READ_DEADLINE: no read starts past it; RESEND_HERDR_WAIT seconds a read),
# and takes a pane resend_pass read this poll from LEAD_READS, never reading it twice; a pane
# resend_pass failed to read is not read again. LEAD_STUCK keeps each agent's key (herdr's status and
# the time of the newest own-work entry in its Claude session log, found by report.Logs.SessionLog and
# read by sessiontail.LastWork, - with no log or no such entry; a write to the log that is no
# work of the agent's, or work in its Task subagents' logs, leaves it as it was), what its pane showed, when it was last read
# and, for a prompt, when this stop was first found on it (a sixth field no other kind has). A prompt stop found
# question_minutes or more ago reads `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`, N the
# whole periods of question_minutes it has waited, so its line changes and wakes the lead once a period.
# A pane last found clear is read again only when its key changed or STUCK_RECHECK seconds have passed;
# one last found stuck is read every poll, as a user can clear it with no turn. Agents are read in the
# order of their last read, oldest first, so slow reads that use up the budget leave the rest first in
# line for the next poll; its first read goes even past the deadline, so each poll reads at least one. An api-error, sleep or outage line comes only while no `swarm.sh wait` naming the agent runs
# (resend_busy's wait mode, the same ps): a running wait resumes it, and ends once it stops resuming;
# meanwhile a line already in LEAD_SEEN stays, and the record keeps the key it had before the wait, so
# once the wait ends the stop is new only when the agent did own work since. An agent skipped, unread or whose read failed keeps its
# line from LEAD_SEEN; a herdr list, ps, list parse or read directory that failed keeps every prompt:
# line there (prompt_seen); so a missed read neither drops a line nor wakes the lead with it again. A
# new stop wakes the lead even when its line reads the same, since LEAD_SEEN forgets the old line: a
# prompt, login or api-error found in a pane with no record (the agent came back in a new pane), or in
# one last found stuck after a turn (new own work in its session log). Manual mode is a state, not a stop: a
# builder in it answering prompts wakes no one again, and while it works (no candidate) its manual
# record and line are kept (key carry), so a poll that sees it working does not end the state. A pane
# resend_pass sent Enter to this poll (<pane>.sent in LEAD_READS) is not classified: its read is gone. The exit: for a prompt, the user answers it in
# its pane; for login, the user runs /login, then a resume tell, except on Bedrock (bedrock_on), where
# /login renews nothing and a resumed agent keeps its dead token: a ready story's builder has its pane
# closed and then no_agent_exit's restart, so the new builder takes the lead's live token; any other
# builder goes to the user, since restart refuses a story that is not ready and a resume keeps the token;
# any other agent is started again by the lead's restart rule (commands/swarm.md), whose every route for
# it closes its pane first; for api-error, read the pane and tell
# the user; for sleep or outage, none: a new stop, or one with no resume on record, gets one resume (wait_lead_resume)
# and the line says so, or names the tell when the resume could not start, rebuilt the same way on each
# later poll of that stop; for manual, a ready story's builder has its pane closed and then no_agent_exit's restart
# (restart refuses a builder herdr still lists; cut_record finds its story), which starts a fresh
# session for a builder its manual line marked (manual_mark), and any other agent has the user turn
# manual mode off in its pane.
# STUCK_RECHECK: seconds after which a pane last found clear is read again with nothing changed: manual
# mode turned on, or a dialog opened at an idle box, needs no turn and no status change.
STUCK_RECHECK=300
# CO_WRITER_ROLES: the roles of agents that talk with the user in their own pane (/hld, /epic): their
# questions are the user's to answer there, never the lead's to pass on.
CO_WRITER_ROLES="hld epic"
LEAD_STUCK="${LEAD_DIR}/stuck"
LEAD_READS=""; LEAD_READ_DEADLINE=""
# prompt_wanted — true when the poll's herdr list may hold a pane this project opened (own_panes) whose
# agent is blocked, idle or done: one awk over the list's text, an object to a record, with no python.
# A record that names the pane but no status (an object a nested one split) counts, so it never skips
# a candidate; herdr's list covers every project's agents, so a status alone says nothing.
prompt_wanted() {
  local own
  own="$(own_panes | tr '\n' ' ')"
  [[ -n "${own// }" ]] || return 1
  awk -v own=" ${own} " 'BEGIN { RS = "{" }
    match($0, /"pane_id" *: *"[^"]*"/) {
      p = substr($0, RSTART, RLENGTH); sub(/^"pane_id" *: *"/, "", p); sub(/"$/, "", p)
      if (index(own, " " p " ") && ($0 !~ /"agent_status"/ || $0 ~ /"agent_status" *: *"(blocked|idle|done)"/)) { f = 1; exit }
    } END { exit !f }' <<< "${LEAD_AGENTS}"
}
# manual_slug <agent> — the story of a ready story's builder, the one full name its cut agent name maps
# to (cut_record, none when two share it); nothing for any other agent.
manual_slug() {
  local slug
  is_builder "$1" || return 0
  slug="$(cut_record "$1")" || return 0
  [[ -f "${BOARD}/stories/${slug}.md" && "$(fm "${BOARD}/stories/${slug}.md" status)" == ready ]] && echo "${slug}"
  return 0
}
# LEAD_MANUAL: one file per ready story's builder whose pane wait --lead last read in manual mode, named
# for the agent and holding the session agents.tsv's newest line for it records. .swarm/lead/stuck
# cannot carry it: each poll rebuilds that from the agents herdr lists, so it loses the builder once
# its pane is closed, before the restart its manual exit names. prompt_lines writes it with the manual
# line (manual_mark) and drops it once a read finds the agent's pane out of manual mode; restart_build
# starts a marked builder in a fresh session (manual_marked), since a resumed one comes back in manual
# mode, and drops the mark.
LEAD_MANUAL="${LEAD_DIR}/manual"
# manual_mark <agent> — mark <agent> in manual mode, in its agents.tsv session (- when none is recorded).
manual_mark() {
  local s
  s="$(awk -F'\t' -v n="$1" '$3 == n { s = $7 } END { print s }' "${AGENTS_LOG}" 2>/dev/null)" || s=""
  mkdir -p "${LEAD_MANUAL}" 2>/dev/null && printf '%s\n' "${s:--}" > "${LEAD_MANUAL}/$1" 2>/dev/null || true
}
# manual_marked <agent> <session> — succeed when <agent>'s manual mark names <session>: a mark of an
# earlier session (a step-up or restart since started another) is no longer its state.
manual_marked() {
  local s
  [[ -f "${LEAD_MANUAL}/$1" ]] || return 1
  s="$(cat "${LEAD_MANUAL}/$1" 2>/dev/null)" || return 1
  [[ -n "${s}" && "${s}" == "$2" ]]
}
# question_waits <herdr agent list> — `  question: <agent> waiting <N> min, exit: <exit>` for each agent
# whose LEAD_STUCK record, as wait --lead last wrote it, has it on a prompt first found question_minutes
# or more ago, while <herdr agent list> still shows it blocked, idle or done in that pane and its newest
# own work (prompt_lines' key, past the status) is still the record's: an agent that did work since was
# answered. Both come from prompt_lines' own rows (the binary's _stuck-rows entry) over <herdr agent
# list>: the agents it would read this poll, each with its key. N is the whole minutes since. <exit> is
# the one its prompt: line in LEAD_SEEN names (a prompt over the manual-mode footer adds turning manual
# mode off), else the user answers it in its pane. status lists these under Waiting on you. Nothing when
# there is no record, or a read does not parse.
question_waits() {
  local rows
  [[ -s "${LEAD_STUCK}" && -n "$1" ]] || return 0
  # With no binary, binary_run's die ends only the $(...): no rows, so no question.
  rows="$(binary_run _stuck-rows "${AGENTS_LOG}" "${CLAUDE_PROJECTS}" "${LEAD_STUCK}" "$(own_panes)" "${CO_WRITER_ROLES}" \
    <<< "$1" 2>/dev/null)" || return 0
  # shellcheck disable=SC2154 # CFG_question_minutes is assigned in swarm.sh
  python3 -I -c '
import sys
stuck, seen, rows = sys.argv[1:4]
now, limit = int(sys.argv[4]), int(sys.argv[5]) * 60
# Each agent _stuck-rows keys by its stop (not a carry), and its newest own work: the key past the status.
work, exits = {}, {}
for l in rows.split("\n"):
    f = l.split("\t")
    if len(f) == 3 and ":" in f[2]:
        work[(f[0], f[1])] = f[2].split(":", 1)[1]
try:
    for l in open(seen, encoding="utf-8", errors="replace"):
        l = l.rstrip("\n")
        if l.startswith("prompt: ") and ", exit: " in l:
            exits[l[8:].split(" ", 1)[0]] = l.split(", exit: ", 1)[1]
except OSError:
    pass
for l in open(stuck, encoding="utf-8", errors="replace"):
    f = l.rstrip("\n").split("\t")
    if len(f) != 6 or f[3] != "prompt" or not f[5].isdigit() or now - int(f[5]) < limit or (f[0], f[1]) not in work:
        continue
    if work[(f[0], f[1])] != f[2].split(":", 1)[-1]:
        continue
    print("  question: %s waiting %d min, exit: %s" % (f[0], (now - int(f[5])) // 60,
          exits.get(f[0], "the user answers it in pane " + f[1])))
' "${LEAD_STUCK}" "${LEAD_SEEN}" "${rows}" "$(date +%s)" "${CFG_question_minutes}" 2>/dev/null || true
}
# prompt_seen — the prompt: lines in LEAD_SEEN: what prompt_lines prints when it cannot check, so a
# stop already seen stays seen.
prompt_seen() { awk 'index($0, "prompt: ") == 1' "${LEAD_SEEN}" 2>/dev/null || true; }
# bedrock_on — true when the session running swarm.sh uses Bedrock: CLAUDE_CODE_USE_BEDROCK is 1 or true,
# the same rule agent_env_names passes Bedrock's token on by.
bedrock_on() { [[ "${CLAUDE_CODE_USE_BEDROCK:-}" == 1 || "${CLAUDE_CODE_USE_BEDROCK:-}" == true ]]; }
prompt_lines() {
  local rows name pane key last lkey lkind lat lsince since sixth waited at kind out slug footer hid mfoot readk dir n=0 tried=0 text state="" files=() kinds=() i backlog now new had readf sum rc
  [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
  [[ -n "${LEAD_AGENTS_OK}" ]] || { prompt_seen; return 0; }
  if [[ -f "${UPGRADE_PID}" ]] && [[ -n "$(upgrade_holder)" ]]; then prompt_seen; return 0; fi
  # The candidates, oldest read first (LEAD_STUCK's time; never read, 0), then in herdr's order: the
  # binary's _stuck-rows entry (cmd/swarm/stuck_rows.go, internal/stuckrows). With no binary, binary_run's
  # die ends only the $(...), and the poll keeps the prompt: lines it had.
  rows="$(binary_run _stuck-rows "${AGENTS_LOG}" "${CLAUDE_PROJECTS}" "${LEAD_STUCK}" "$(own_panes)" "${CO_WRITER_ROLES}" \
    <<< "${LEAD_AGENTS}" 2>/dev/null)" \
    || { prompt_seen; return 0; }
  [[ -n "${rows}" ]] || { rm -f "${LEAD_STUCK}"; return 0; }
  # With no process list, a delivery or a wait under way cannot be ruled out.
  poll_ps || { prompt_seen; return 0; }
  dir="${LEAD_READS:-${LEAD_DIR}/reads}"
  mkdir -p "${dir}" 2>/dev/null || { prompt_seen; return 0; }
  backlog="$(conductor_name backlog)"; now="$(date +%s)"
  # Each agent's kind: - for a clear pane taken as it was, @<n> for a read to classify below, unread to keep.
  while IFS=$'\t' read -r name pane key; do
    last="$(awk -F'\t' -v n="${name}" -v p="${pane}" '$1 == n && $2 == p { print $3 "\t" $4 "\t" $5 "\t" $6; exit }' "${LEAD_STUCK}" 2>/dev/null)" || last=""
    lkey="" lkind="" lat="" lsince=""; [[ -z "${last}" ]] || IFS=$'\t' read -r lkey lkind lat lsince <<< "${last}"
    kind=unread; text=""; at="${lat:-0}"
    if [[ "${key}" == carry ]] || resend_busy "${name}" "$([[ "${name}" != "${backlog}" ]] || echo 1)"; then :
    # resend_pass submitted the brief in this pane this poll: what it read is gone; the next poll reads.
    elif [[ -e "${dir}/${pane}.sent" ]]; then :
    elif [[ -f "${dir}/${pane}" ]]; then text="$(cat "${dir}/${pane}")"; at="${now}"
    elif [[ -e "${dir}/${pane}.fail" ]]; then at="${now}"
    elif [[ "${lkey}" == "${key}" && "${lkind}" == - && $((now - ${lat:-0})) -lt ${STUCK_RECHECK} ]]; then kind=-
    # The poll's first read of its own always goes, past the deadline too: with the oldest read first, a
    # poll whose budget went before it read anything (a loaded machine) still moves on by one.
    elif (( ! tried || SECONDS < ${LEAD_READ_DEADLINE:-$((SECONDS + 1))} )); then
      tried=1; at="${now}"; text="$(within "${RESEND_HERDR_WAIT}" herdr agent read "${pane}" --source recent-unwrapped </dev/null 2>/dev/null)" || text=""
    fi
    if [[ -n "${text}" ]]; then n=$((n + 1)); printf '%s' "${text}" > "${dir}/@${n}"; files+=("${dir}/@${n}"); kind="@${n}"; fi
    state+="${name}"$'\t'"${pane}"$'\t'"${key}"$'\t'"${kind}"$'\t'"${at}"$'\t'"${lkey:--}"$'\t'"${lkind:--}"$'\t'"${lsince:--}"$'\n'
  done <<< "${rows}"
  # The binary's _stuck-kinds classifies every pane read (screen.LeadKind): its stuck kind, manual-prompt
  # for a prompt over the manual-mode footer (a builder in manual mode is nearly always on a permission
  # prompt), sleep for an API error stop that is the machine's sleep, outage for one on a network error
  # while the network answers (an api-error while it does not), - for none; with :m after it when
  # the manual-mode footer shows below the last reply, whatever the kind (a command running, a login or
  # an API error stop come first), so a manual mark goes only once it is gone.
  if [[ ${n} -gt 0 ]]; then
    while IFS= read -r i; do kinds+=("${i}"); done < <(binary_run _stuck-kinds "${files[@]}" 2>/dev/null)
  fi
  # The new record: what each read found and when; an agent left unread keeps its last kind and key, so
  # its next poll reads it again, with its read time moved on only when a read was tried.
  : > "${LEAD_STUCK}.tmp" 2>/dev/null || true
  while IFS=$'\t' read -r name pane key kind at lkey lkind lsince; do
    [[ -n "${name}" ]] || continue
    mfoot=""; readk=""; readf=""
    if [[ "${kind}" == @* ]]; then readf="${dir}/${kind}"; kind="${kinds[$((${kind#@} - 1))]:-unread}"; readk=1; fi
    if [[ "${kind}" == *:m ]]; then kind="${kind%:m}"; mfoot=1; fi
    # A prompt over the manual-mode footer: manual for a ready story's builder, whose restart clears both;
    # for any other agent a prompt the user answers, turning manual mode off too, so each new one reminds.
    # A login on Bedrock needs the slug too: its exit restarts a ready story's builder.
    slug=""; footer=""
    if [[ "${kind}" == manual* ]] || { [[ "${kind}" == login ]] && bedrock_on; }; then slug="$(manual_slug "${name}")"; fi
    if [[ "${kind}" == manual-prompt ]]; then if [[ -n "${slug}" ]]; then kind=manual; else kind=prompt; footer=1; fi; fi
    # A ready story's builder in manual mode is marked for a fresh restart; only a read this poll whose
    # pane shows no manual-mode footer drops an agent's mark. One not read (at work, skipped, taken as
    # last found clear, its read failed) keeps it.
    if [[ "${kind}" == manual && -n "${slug}" ]]; then manual_mark "${name}"
    elif [[ -n "${readk}" && -z "${mfoot}" && "${kind}" != unread && -e "${LEAD_MANUAL}/${name}" ]]; then rm -f "${LEAD_MANUAL}/${name}"; fi
    # An api-error, sleep or outage stop a running wait naming the agent hides: that wait is still resuming it (it
    # reads a sleep stop as an API error). Its record keeps the old key, so the stop it hides is judged
    # against the one before the wait once the wait ends.
    hid=""; if [[ "${kind}" =~ ^(api-error|sleep|outage)$ ]] && resend_busy "${name}" "" wait; then hid=1; fi
    # A new stop: no record for this pane, or a stuck pane read again after a turn. A status change alone
    # (done, then idle) is the same stop, and manual mode is no stop.
    new=""
    if [[ "${kind}" != manual ]] && { [[ "${lkey}" == - ]] \
         || [[ "${lkind}" =~ ^(prompt|login|api-error|sleep|outage|manual)$ && "${key#*:}" != - && "${lkey#*:}" != "${key#*:}" ]]; }; then new=1; fi
    # When a prompt stop was first found (its record's sixth field): kept while the same stop stays a
    # prompt, so its line can say how long it has waited. A record of any other kind has no sixth field.
    since=-
    if [[ "${kind}" == prompt ]]; then
      since="${now}"; [[ -n "${new}" || "${lkind}" != prompt || ! "${lsince}" =~ ^[0-9]+$ ]] || since="${lsince}"
    fi
    if [[ "${kind}" == unread ]]; then
      sixth=""; [[ "${lsince}" == - ]] || sixth=$'\t'"${lsince}"
      [[ "${at}" == 0 && "${lkey}" == - ]] || printf '%s\t%s\t%s\t%s\t%s%s\n' "${name}" "${pane}" "${lkey}" "${lkind/#-/unread}" "${at}" "${sixth}" >> "${LEAD_STUCK}.tmp" 2>/dev/null || true
    else
      [[ -z "${hid}" || "${lkey}" == - ]] || key="${lkey}"
      sixth=""; [[ "${since}" == - ]] || sixth=$'\t'"${since}"
      printf '%s\t%s\t%s\t%s\t%s%s\n' "${name}" "${pane}" "${key}" "${kind}" "${at}" "${sixth}" >> "${LEAD_STUCK}.tmp" 2>/dev/null || true
    fi
    [[ -z "${hid}" ]] || kind=unread
    case "${kind}" in
      prompt) out="the user answers it in pane ${pane}${footer:+, and turns manual mode off there}" ;;
      login)
        if ! bedrock_on; then out="the user runs /login, then swarm.sh tell ${name} resume <file>"
        elif [[ -n "${slug}" ]]; then out="herdr pane close ${pane} then $(no_agent_exit "${slug}")"
        elif is_builder "${name}"; then out="tell the user: /login renews no Bedrock token, and no command starts a fresh builder for a story that is not ready"
        else out="start ${name} again by the restart rule in commands/swarm.md, which closes its pane first"; fi ;;
      api-error) out="herdr agent read ${name}, then tell the user what it shows" ;;
      # Resumed once per stop: one with no resume on record for it (wait_lead_resumed: the same own-work
      # time and the same pane and stop, sleep_sum; a new stop after a resume ends a turn that resume
      # started, and a stop a
      # running wait hid has none). The line is rebuilt from that record each poll, so for the same stop
      # it reads the same and wakes the lead once; once the resume's tell has ended without saying it sent
      # it (wait_lead_resume_outcome), it names the tell, or, when herdr may have sent it, the pane read.
      # An outage (a network error stop, read once the network answers) is resumed as a sleep stop is.
      sleep|outage)
        sum="$(sleep_sum "${readf}" "${pane}")" || sum=""
        # A resume on record for this own-work time but another stop (a resumed turn that hit the error
        # again before any work of its own) makes this stop new to the lead's queue too.
        had=""; rc=0; [[ -n "${new}" || "${lkind}" != "${kind}" ]] || wait_lead_resumed "${name}" "${key#*:}" "${sum}" || rc=$?
        if [[ -z "${new}" && "${lkind}" == "${kind}" ]]; then [[ ${rc} -ne 0 ]] || had=1; [[ ${rc} -ne 2 ]] || new=1; fi
        if [[ -n "${had}" ]] && [[ "$(wait_lead_resume_outcome "${name}")" == failed ]]; then
          out="swarm.sh tell ${name} resume <file>, since wait --lead's resume did not go (${LEAD_RESUME}/${name}.out)"
        elif [[ -n "${had}" ]] && [[ "$(wait_lead_resume_outcome "${name}")" == unsure ]]; then
          out="herdr agent read ${name}, then swarm.sh tell ${name} resume <file> only if it is still on the ${kind} stop, since wait --lead's resume may have reached it (${LEAD_RESUME}/${name}.out)"
        elif [[ -n "${had}" ]] || wait_lead_resume "${name}" "${key#*:}" "${sum}" "${kind}"; then out="none, wait --lead resumed it (swarm.sh tell ${name} resume <file>)"
        else out="swarm.sh tell ${name} resume <file>, which wait --lead could not start"; fi ;;
      manual)
        if [[ -n "${slug}" ]]; then out="herdr pane close ${pane} then $(no_agent_exit "${slug}")"
        else out="the user turns manual mode off in pane ${pane}"; fi ;;
      unread) awk -v p="prompt: ${name} (" 'index($0, p) == 1 { print; exit }' "${LEAD_SEEN}" 2>/dev/null || true; continue ;;
      *) continue ;;
    esac
    if [[ -n "${new}" ]]; then
      if awk -v p="prompt: ${name} (" 'index($0, p) != 1' "${LEAD_SEEN}" > "${LEAD_SEEN}.drop" 2>/dev/null; then
        mv -f "${LEAD_SEEN}.drop" "${LEAD_SEEN}" 2>/dev/null || true
      fi
      rm -f "${LEAD_SEEN}.drop"
    fi
    # A prompt stop waiting question_minutes or more names its wait, in whole periods of it, so the line
    # changes, and wakes the lead again, once each period.
    waited=""
    if [[ "${since}" =~ ^[0-9]+$ ]] && (( now - since >= CFG_question_minutes * 60 )); then
      # shellcheck disable=SC2017 # the division rounds down to whole periods on purpose
      waited=" waiting $(( (now - since) / (CFG_question_minutes * 60) * CFG_question_minutes )) min"
    fi
    echo "prompt: ${name} (${kind})${waited}, exit: ${out}"
  done <<< "${state}"
  mv -f "${LEAD_STUCK}.tmp" "${LEAD_STUCK}" 2>/dev/null || true
}

# LEAD_RESUME: wait --lead's resumes of agents whose turn the machine's sleep cut off (wait_lead_resume),
# one set of files an agent: <agent>.md, the text its tell sends; <agent>.out, that tell's output;
# <agent>.pid, its pid, the stop it resumes and the pane read's sleep_sum; and <agent>.lock, held
# while a resume is started.
LEAD_RESUME="${LEAD_DIR}/resume"
# SLEEP_RESUME_MSG: what wait_lead_resume tells the agent.
SLEEP_RESUME_MSG="wait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped."
# OUTAGE_RESUME_MSG: what it tells an agent whose turn ended on a network error (the outage kind).
OUTAGE_RESUME_MSG="wait --lead: your last turn ended on a network error, as the machine this swarm runs on could not reach the API; it answers again now. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped."
# wait_lead_resume <agent> <stop> <sum> [<kind>] — prompt_lines' resume of <agent>, whose turn ended on Claude
# Code's "API Error: Your computer went to sleep mid-response" (its sleep kind), or on a network error
# once the network answers (<kind> outage), <stop> the time of its
# newest own work (its LEAD_STUCK key past the status) and <sum> the pane read's sleep_sum: write
# SLEEP_RESUME_MSG (OUTAGE_RESUME_MSG for an outage) and the time to LEAD_RESUME/<agent>.md and run
# `swarm.sh tell <agent> resume` with it, detached, as review_restart runs its start, so the poll never
# waits on it. The tell logs its own tell:resume line. Under <agent>'s lock (mkdir, tried once), as two
# polls overlap while a new wait --lead takes over: while the last such tell still runs (its pid alive),
# it starts none, and succeeds only when that tell was for <stop>. One that has ended succeeds too, starting
# none, when it was for <stop> and the same stop (same_sleep): a poll that overlapped it read the same
# stop. A new stop after a resume ends the turn that resume's prompt began, so its sum differs even when
# that turn wrote no own work. False, starting nothing, when the lock
# is held, a tell for an earlier stop still runs, or the file cannot be written: the lead's line then
# names the tell to run.
wait_lead_resume() {
  local f="${LEAD_RESUME}/$1" lock="${LEAD_RESUME}/$1.lock" pid="" stop="" psum="" rc=1 msg="${SLEEP_RESUME_MSG}"
  [[ "${4:-}" != outage ]] || msg="${OUTAGE_RESUME_MSG}"
  mkdir -p "${LEAD_RESUME}" 2>/dev/null || return 1
  perl -e 'mkdir shift or exit 1' "${lock}" 2>/dev/null || return 1
  read -r pid stop psum 2>/dev/null < "${f}.pid" || { pid=""; stop=""; psum=""; }
  if [[ "${pid}" =~ ^[0-9]+$ ]] && kill -0 "${pid}" 2>/dev/null; then [[ "${stop}" != "$2" ]] || rc=0
  elif [[ "${pid}" =~ ^[0-9]+$ && "${stop}" == "$2" ]] && same_sleep "${psum}" "$3"; then rc=0
  elif printf '%s (%s)\n' "${msg}" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "${f}.md" 2>/dev/null; then
    SWARM_PROJECT="${PROJECT_DIR}" nohup python3 -I -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
      "${BASH}" "${SWARM_HOME}/bin/swarm.sh" tell "$1" resume "${f}.md" </dev/null > "${f}.out" 2>&1 &
    echo "$! $2 $3" > "${f}.pid" 2>/dev/null || true
    rc=0
  fi
  rmdir "${lock}" 2>/dev/null || true
  return "${rc}"
}
# sleep_sum <file> <pane> — the sleep stop a pane read shows, as <pane>/<stop_id>: stop_id's checksums of
# the turn, from the last prompt above the stop (pane_stop) to the stop, and of the stop's line. Neither
# the input box and footer under it, whose text changes with no new turn, nor lines that scroll off above
# that prompt count. A stop in a new pane (the agent started again) is a new one, and so is one after a
# resume, whose prompt starts a new turn and carries the resume's time. Fails, printing nothing, when the
# read shows no stop.
sleep_sum() {
  local n k p line
  IFS=$'\t' read -r n k p line <<< "$(pane_stop < "$1" 2>/dev/null)" || return 1
  [[ "${n}" =~ ^[1-9][0-9]*$ && "${p}" =~ ^[0-9]+$ ]] || return 1
  printf '%s/%s\n' "$2" "$(stop_id "$(cat "$1")" "${n}" "${p}" "${line}")"
}
# same_sleep <recorded> <current> — true when two sleep_sum values name the same stop, as pane_check
# tells one stop from the next: the same pane, and the same turn or, with no prompt in either read (its
# turn is -, the window scrolled), the same stop line. True when either is empty: a sum that could not
# be read is no sign of a new stop.
same_sleep() {
  [[ -n "$1" && -n "$2" ]] || return 0
  local rpane="${1%%/*}" cpane="${2%%/*}" rturn rline cturn cline
  rturn="${1#*/}"; rline="${rturn#*/}"; rturn="${rturn%%/*}"
  cturn="${2#*/}"; cline="${cturn#*/}"; cturn="${cturn%%/*}"
  [[ "${rpane}" == "${cpane}" ]] || return 1
  if [[ "${cturn}" != - && "${rturn}" != - ]]; then [[ "${cturn}" == "${rturn}" ]]; else [[ "${cline}" == "${rline}" ]]; fi
}
# wait_lead_resumed <agent> <stop> <sum> — 0 when wait_lead_resume's last tell to <agent> was for
# <stop> and the same stop as <sum> (same_sleep); 2 when it was for <stop> but another stop; else 1.
wait_lead_resumed() {
  local pid="" stop="" psum=""
  read -r pid stop psum 2>/dev/null < "${LEAD_RESUME}/$1.pid" || return 1
  [[ "${pid}" =~ ^[0-9]+$ && "${stop}" == "$2" ]] || return 1
  same_sleep "${psum}" "$3" || return 2
}
# wait_lead_resume_outcome <agent> — once wait_lead_resume's last tell to <agent> has ended (its pid gone),
# print what its output says of the resume: nothing when it sent or queued it (tell's `told <agent>`, a
# `queued:` line the queue sends, a `replaced:` line for a newer tell of its kind, or deliver_prompt's
# warning that herdr sent it); unsure when it failed after herdr may have sent it (sent_note's "herdr sent
# it the brief" or "herdr's reply to the brief could not be read", or "may or may not have the brief");
# failed for any other end, which sent nothing. Nothing while it runs, or with no pid on record.
wait_lead_resume_outcome() {
  local f="${LEAD_RESUME}/$1" pid=""
  read -r pid _ 2>/dev/null < "${f}.pid" || return 0
  [[ "${pid}" =~ ^[0-9]+$ ]] || return 0
  ! kill -0 "${pid}" 2>/dev/null || return 0
  if grep -qxF "told $1" "${f}.out" 2>/dev/null || grep -qE "^(queued|replaced|warning): " "${f}.out" 2>/dev/null; then return 0; fi
  if grep -qE "herdr sent it the brief|herdr's reply to the brief could not be read|may or may not have the brief" "${f}.out" 2>/dev/null; then echo unsure
  else echo failed; fi
}

# lead_agents — read `herdr agent list` once into LEAD_AGENTS, for everything in this poll that asks
# which agents are live (no_agent_lines). line_holds reads it once more, on a poll that is about to
# print a line that says an agent is missing. LEAD_AGENTS_OK is set when herdr answered within
# SWARM_LEAD_LIST_WAIT seconds (default HERDR_LIST_WAIT); a hung herdr counts as a failed list, so the
# poll's other lines still wake the lead. Outside herdr (HERDR_ENV unset) it asks nothing.
LEAD_AGENTS=""; LEAD_AGENTS_OK=""; LEAD_AGENTS_READ=""
lead_agents() {
  LEAD_AGENTS=""; LEAD_AGENTS_OK=""; LEAD_AGENTS_READ=1
  [[ "${HERDR_ENV:-}" == 1 ]] || return 0
  if LEAD_AGENTS="$(within "${SWARM_LEAD_LIST_WAIT:-${HERDR_LIST_WAIT}}" herdr agent list </dev/null 2>/dev/null)"; then
    LEAD_AGENTS_OK=1
  else
    LEAD_AGENTS=""
  fi
}

# NO_AGENT_STARTS: the commands whose ok line starts an agent on a story, and whose failed line is a start
# that failed. NO_AGENT_ASKS: the commands that, while one runs for a slug, may start or answer its agent
# (a tell pending). Each answers with its own events.tsv line, written when it exits.
NO_AGENT_STARTS="story escalate agent step-up _step-up restart review-agent"
NO_AGENT_ASKS="tell story review-agent step-up _step-up restart agent"
# NO_AGENT_LIVE: the agent names the poll's herdr list shows in panes this project opened (no_agent_lines).
NO_AGENT_LIVE=""

# no_agent_name <var> <name> — set <var> to agent_name <name>, with no subshell for a name that is
# already one: the poll names every ready story twice.
no_agent_name() {
  if [[ "$2" =~ ^[a-z][a-z0-9_-]*$ && ${#2} -le ${AGENT_NAME_MAX} ]]; then printf -v "$1" '%s' "$2"
  else printf -v "$1" '%s' "$(agent_name "$2")"; fi
}

# no_agent_events <slug name review-name epic>... — per slug (epic - for none), from one read of
# events.tsv in order: "<slug> <build> <event> <name> <review-name>". build is 1 when a builder's ok start
# is newer than its last ok close, - when the slug has no start line at all (never started), else 0.
# An ok upgrade line (its target the epic, backlog, or - for every agent) restarted its agents, so it
# counts as a start for the stories in its scope, but never clears a reopen: it restarts only running
# agents, and a reopened story's builder was not one. event is the time of the newest event that
# explains why no agent is there (an ok close of the builder or review agent, a failed start, a
# no-agent line) when no sign of a live agent (an ok start, an ok tell) and no hold line came after it,
# else -. A slug whose newest reconcile reopen (its PR
# closed unmerged) has no ok start after it is left out: unblock --startable names it for the lead from
# that reopen being its last event, which a lead-woken, no-agent or hold line would hide.
no_agent_events() {
  local log="${EVENTS_LOG}"
  [[ -f "${log}" ]] || log=/dev/null   # BSD awk stops at a missing file before its END
  awk -F'\t' -v rows="$*" -v starts=" ${NO_AGENT_STARTS} " "${EVENT_OUTCOME_AWK}"'
    BEGIN {
      n = split(rows, w, " ")
      # A close names the review agent in full (review-<slug>), herdr and agent lines by its cut name.
      for (i = 1; i + 3 <= n; i += 4) {
        own[w[i]] = own[w[i + 1]] = own[w[i + 2]] = own["review-" w[i]] = w[i]
        rev[w[i + 2]] = rev["review-" w[i]] = 1; order[++k] = w[i]; name[w[i]] = w[i + 1]; rname[w[i]] = w[i + 2]
        epic[w[i]] = w[i + 3]
      }
    }
    { o = outcome($5) }
    NF == 5 && $2 == "upgrade" && o ~ /^ok/ {
      for (x in epic) if ($3 == "-" || $3 == epic[x] || ($3 == "backlog" && epic[x] == "-")) ev[x] = ""
      next
    }
    NF == 5 && ($3 in own) {
      s = own[$3]; c = $2; sub(/:.*/, "", c); ok = o ~ /^ok/
      if ($2 == "step-up:failed") ev[s] = $1
      else if (index(starts, " " c " ")) {
        if (!($3 in rev)) tried[s] = 1
        if (!ok) ev[s] = $1
        else { ev[s] = ""; reo[s] = 0; if (c != "review-agent" && !($3 in rev)) build[s] = 1 }
      } else if (c == "close") {
        if (ok) { ev[s] = $1; if (!($3 in rev)) build[s] = 0 }
      } else if ($2 == "reconcile" && o == "ok (reopened)") reo[s] = 1
      else if ($2 == "no-agent") ev[s] = $1
      else if ((c == "tell" && ok) || $2 == "hold") ev[s] = ""
    }
    END { for (i = 1; i <= k; i++) { s = order[i]; if (!reo[s]) print s, (tried[s] ? build[s] + 0 : "-"), (ev[s] == "" ? "-" : ev[s]), name[s], rname[s] } }' \
    "${log}" 2>/dev/null || true
}

# no_agent_busy <slug> <name> <urls> — true while a process runs that answers for <slug> though no agent
# is listed: a tell pending (a swarm.sh NO_AGENT_ASKS command naming <slug> or its builder's <name>) or a
# `swarm.sh wait-pr` or `swarm.sh merge` on one of <urls>. Reads NO_AGENT_PS, one `ps` read, and only matches it:
# a command line may hold a token, so none is ever printed.
no_agent_busy() {
  awk -v s="$1" -v n="$2" -v urls=" $3 " -v asks=" ${NO_AGENT_ASKS} " '{
    m = split($0, w, " ")
    for (i = 1; i < m; i++) {
      if (w[i] !~ /(^|\/)swarm\.sh$/) continue
      for (j = i + 2; j <= m; j++)
        if ((index(asks, " " w[i + 1] " ") && (w[j] == s || w[j] == n)) || ((w[i + 1] == "wait-pr" || w[i + 1] == "merge") && index(urls, " " w[j] " "))) { f = 1; exit }
    } } END { exit !f }' <<< "${NO_AGENT_PS}"
}

# no_review_events <slug review-name>... — per slug with a review start on record since its newest ok
# `story` start or reopen, from one read of events.tsv: "<slug> <ok> <url> <under> <wrote>". ok is 1 when
# the newest `review-agent <slug>` line is ok, else 0. An ok `review-agent:next` line (review-<slug>'s next
# round, run in its own session) counts as an ok start: the review agent owns the PR again, so a findings
# tell before it says nothing about this round, and the brief on record is the one that agent started
# with. A failed one started no round and changes nothing. url is the PR URL a failed line's message names,
# when review_agent took it as one (never from its "is not a PR URL" refusal), else -. under is 1 when a round is under way by the
# events: a findings round came after that line (the builder fixing what it was told: a findings tell
# that is ok or that herdr sent, or a findings step-up, as review_rounds counts them, but not its refused
# --recheck, which leaves the builder nothing to fix), or that line is a
# start refused because the builder is still at work (its worktree not at the PR's head, or with
# uncommitted changes) with a findings round on record. wrote is 1 when that start wrote
# .swarm/briefs/review-<slug>.md: an ok one, or one that failed after the brief (review_start_failed's
# messages, or its mktemp), else 0: a preflight that fails leaves an earlier attempt's brief. A refusal that leaves an earlier ok start of this build, not closed since, in place
# (review-<slug> still reviewing, or its name still held: free_agent_name's refusals name it) changes
# nothing; with no such start, the name is held by something else, and the refusal is a failed start. A
# refusal of a head whose findings file passes it changes nothing either, whatever came before it. A slug whose
# ok start an ok close of review-<slug> (full or cut name) followed is left out: the close is the
# conductor's own act.
no_review_events() {
  local log="${EVENTS_LOG}"
  [[ -f "${log}" ]] || log=/dev/null   # BSD awk stops at a missing file before its END
  awk -F'\t' -v rows="$*" -v q="'" "${EVENT_OUTCOME_AWK}"'
    BEGIN {
      n = split(rows, w, " "); pr = "https://[^ " q "]*/pull/[0-9]+"
      for (i = 1; i + 1 <= n; i += 2) { me[w[i]] = 1; rn[w[i]] = w[i + 1]; rv[w[i + 1]] = rv["review-" w[i]] = w[i]; order[++k] = w[i] }
    }
    NF != 5 { next }
    { o = outcome($5) }
    ($3 in me) && (($2 == "story" && o ~ /^ok/) || ($2 == "reconcile" && o == "ok (reopened)")) {
      s = $3; on[s] = 0; told[s] = 0; next
    }
    ($3 in me) && ($2 == "review-agent" || ($2 == "review-agent:next" && o ~ /^ok/)) {
      s = $3; ok1 = o ~ /^ok/
      if (!ok1 && on[s] && ok[s] && !shut[s] && (index(o, " is still reviewing ") || index(o, rn[s] ": ") == 1 || index(o, "review-" s ": ") == 1)) next
      # A refusal of a head that passed its review starts nothing and leaves that review in place.
      if (!ok1 && index(o, "review-agent: ") == 1 && index(o, " is a pass of ")) next
      on[s] = 1; ok[s] = ok1; shut[s] = 0; url[s] = "-"; after[s] = 0
      wrote[s] = ok1 || o == "review-agent: mktemp failed; nothing was started" ||
        index(o, "review-agent: review-" s " did not start") == 1 || index(o, "review-agent: review-" s q "s start was unclear") == 1 ||
        index(o, "review-agent: review-" s " took its brief") == 1
      atwork[s] = !ok1 && (o ~ /worktree is at .*, not the PR.s head/ || o ~ /worktree has uncommitted changes/)
      # Only a URL review_agent took as one: every message but its "is not a PR URL" refusal names
      # a URL that passed its check.
      if (!ok1 && !index(o, " is not a PR URL") && match(o, pr))
        url[s] = substr(o, RSTART, RLENGTH)
      next
    }
    # A findings round, counted as review_rounds counts it: a tell that is ok or that herdr sent, or a
    # findings step-up, whose brief carried the findings in place of a tell. A --recheck refused with a
    # full round due, which review_rounds counts too, is left out: the builder has nothing to fix, and
    # the review agent runs that round itself (--next), so with it gone no review is under way.
    ($3 in me) && ((($2 == "tell" || $2 == "tell:findings") && (o == "ok" || o ~ /herdr sent it the brief/)) ||
      ($2 == "escalate" && o ~ /^ok \(findings-[0-9]+:/)) { told[$3] = 1; after[$3] = 1; next }
    ($3 in rv) && $2 ~ /^close(:|$)/ && o ~ /^ok/ { shut[rv[$3]] = 1 }
    END {
      for (i = 1; i <= k; i++) {
        s = order[i]
        if (on[s] && !(ok[s] && shut[s])) print s, ok[s] + 0, url[s], (after[s] || (atwork[s] && told[s])) ? 1 : 0, wrote[s] + 0
      }
    }' "${log}" 2>/dev/null || true
}

# review_brief_url <slug> — the PR URL on the first line of .swarm/briefs/review-<slug>.md (review_brief
# writes `Review <PR URL>, the PR of story <slug>, ...`), or nothing.
review_brief_url() {
  sed -n '1s/^Review \(https:[^ ,]*\), the PR of story .*/\1/p' "${PROJECT_DIR}/.swarm/briefs/review-$1.md" 2>/dev/null || true
}

# no_review_pr <slug> <wrote> <prs> — the PR a review of <slug> is for, when no failed start named one:
# the URL on the first line of .swarm/briefs/review-<slug>.md when the newest start wrote that brief
# (<wrote> 1), else <prs> when it holds one URL, else nothing: a preflight that failed cannot be tied
# to an earlier attempt's brief, and with several PRs, not to one of them.
no_review_pr() {
  local u=""
  [[ "$2" != 1 ]] || u="$(review_brief_url "$1")"
  [[ -n "${u}" || "$3" == *" "* ]] || u="$3"
  printf '%s' "${u}"
}

# review_restart_try <slug> — whether a review-agent start of <slug> was cut short, from events.tsv since
# the newest ok `story` start or reopen, or ok `review-agent` start: `restart <N>` when the newest outcome is a
# start that ran nothing (a `review-agent` line ending (try N of STARTS_PER_REVIEW)) or wait --lead's
# restart (a `review-agent:restart` line), a trailing `interrupted` changing nothing, and fewer than
# STARTS_PER_REVIEW tries are spent; `unclear <N>` when try N began (its `review-agent:try` line) and has
# no outcome, so it may have sent the brief; else nothing. The tries spent are the highest try number
# on record, since each try takes the next: a restart's own command logs its try again, so a count of
# lines would count that try twice, and a restart line always raises the number, so the restarts stop.
review_restart_try() {
  local log="${EVENTS_LOG}"
  [[ -f "${log}" ]] || return 0
  awk -F'\t' -v s="$1" -v max="${STARTS_PER_REVIEW}" "${EVENT_OUTCOME_AWK}"'
    function num(t) { sub(/.*\(try /, "", t); sub(/ of .*/, "", t); return t + 0 }
    NF != 5 || $3 != s { next }
    { o = outcome($5) }
    ($2 == "story" && o ~ /^ok/) || ($2 == "reconcile" && o == "ok (reopened)") || ($2 == "review-agent" && o ~ /^ok/) {
      hi = 0; go = 0; open = 0; next
    }
    $2 == "review-agent:try" && o ~ /^\(try [0-9]+ of [0-9]+\) started$/ { n = num(o); if (n > hi) hi = n; open = n; next }
    $2 == "review-agent:restart" && o ~ /^started \(try [0-9]+ of [0-9]+\)$/ { n = num(o); if (n > hi) hi = n; go = 1; open = 0; next }
    $2 != "review-agent" || o == "interrupted" { next }
    o ~ / \(try [0-9]+ of [0-9]+\)$/ { n = num(o); if (n > hi) hi = n; go = 1; open = 0; next }
    { go = 0; open = 0 }
    END { if (open) print "unclear", open; else if (go && hi < max) print "restart", hi + 1 }' "${log}" 2>/dev/null || true
}

# review_restart <slug> <PR URL> <try> — wait --lead's restart of review-<slug> at try <try>: log it first
# (review-agent:restart, which review_restart_try counts, so a restart killed before its own line still
# spends its try), then run swarm.sh review-agent detached, as upgrade_detach runs its worker, pinned to
# this project, with SWARM_START_TRY for its first try and its output in .swarm/lead/review-<slug>.restart.
# The poll runs inside lead_queue's $(...): every stream of the child is a file, so the poll never waits
# on it, and while it runs no_agent_busy keeps the next poll quiet. Two polls can overlap while a new
# wait --lead takes over, and the second's ps read may come before the first's start. So it holds <slug>'s
# restart lock (mkdir, tried once), and under it starts nothing while the last restart's pid, in
# .swarm/lead/review-<slug>.restart.pid, is alive, or unless review_restart_try still says this try: the
# second poll reads the first one's restart line and pid. False when it started nothing. A poll killed
# holding the lock leaves it, as does a pid another process took since, and the story then gets its line
# with no restart until the lock is removed or that process ends.
review_restart() {
  local outf="${LEAD_DIR}/review-$1.restart" lock="${LEAD_DIR}/review-$1.restart.lock" pid rc=1
  mkdir -p "${LEAD_DIR}" 2>/dev/null || true
  perl -e 'mkdir shift or exit 1' "${lock}" 2>/dev/null || return 1
  pid="$(cat "${outf}.pid" 2>/dev/null)" || pid=""
  if ! { [[ "${pid}" =~ ^[0-9]+$ ]] && kill -0 "${pid}" 2>/dev/null; } && [[ "$(review_restart_try "$1")" == "restart $3" ]]; then
    record_event review-agent:restart "$1" "started (try $3 of ${STARTS_PER_REVIEW})"
    SWARM_START_TRY="$3" SWARM_PROJECT="${PROJECT_DIR}" nohup python3 -I -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
      "${BASH}" "${SWARM_HOME}/bin/swarm.sh" review-agent "$1" "$2" </dev/null > "${outf}" 2>&1 &
    echo "$!" > "${outf}.pid"; rc=0
  fi
  rmdir "${lock}" 2>/dev/null || true
  return "${rc}"
}

# no_review_line <slug> <fields> <prs repo> [record] — `no-review: <slug> <pr>, exit: swarm.sh review-agent
# <slug> <pr>, or the fallback reviewer` for a story whose review agent never started or started and
# went (no_agent_lines' review case), from <fields>, its no_review_events line past the slug, and the
# poll's NO_AGENT_LIVE list and NO_AGENT_PS. Nothing while a round is under way: review-<slug> listed,
# a round the events show (no_review_events' under), or a process that answers for the story: a tell,
# a start, or a wait-pr or merge on its PR, on prs:, or on its review brief's (no_agent_busy). Nothing either for an ok start with no
# .swarm/reviews/<slug>.head, or with a findings file that passes on that head (review_pass). A URL a
# failed line names counts only when <prs> is empty or holds it. With no PR known, the exit finds it
# first, as no_agent_exit's does. A start cut short (review_restart_try) takes its PR from its brief
# when that names one, over prs: and the rest: its command wrote that brief. With record (wait --lead's poll), one with
# tries left and a PR is started again at its next try (review_restart), and the line says
# ` (started <N> of STARTS_PER_REVIEW)` after the PR; next and status only read. A try cut off
# mid-start is never started again: its line says so and names the lead's check.
no_review_line() {
  local slug="$1" ok url under wrote prs repo rname f="${PROJECT_DIR}/.swarm/reviews/$1.md" head origin what n brief note="" check=""
  read -r ok url under wrote <<< "$2"; read -r repo prs <<< "$3"
  [[ "${repo}" != - ]] || repo=""
  no_agent_name rname "review-${slug}"
  ! grep -qxF -e "${rname}" <<< "${NO_AGENT_LIVE}" || return 0
  [[ "${under}" == 0 ]] || return 0
  if [[ "${ok}" == 1 ]]; then
    [[ -s "${f%.md}.head" ]] || return 0
    head="$(cat "${f%.md}.head")"
    ! review_pass "${slug}" "${head}" || return 0
  fi
  [[ "${url}" == - || -z "${prs}" || " ${prs} " == *" ${url} "* ]] || url=-
  [[ "${url}" != - ]] || url="$(no_review_pr "${slug}" "${wrote}" "${prs}")"
  # A wait-pr or merge on the PR of any earlier start of this review answers for the story too.
  ! no_agent_busy "${slug}" "${rname}" "${prs} ${url} $(review_brief_url "${slug}")" || return 0
  read -r what n <<< "$(review_restart_try "${slug}")"
  # A start cut short wrote its brief before its first try, so the brief names its PR, whatever prs: holds.
  [[ -z "${what}" ]] || { brief="$(review_brief_url "${slug}")"; [[ -z "${brief}" ]] || url="${brief}"; }
  if [[ "${what}" == restart && -n "${url}" && "${4:-}" == record ]]; then
    ! review_restart "${slug}" "${url}" "${n}" || note=" (started ${n} of ${STARTS_PER_REVIEW})"
  elif [[ "${what}" == unclear ]]; then
    note=" (try ${n} of ${STARTS_PER_REVIEW} was cut off mid-start and may have sent the brief)"
    check="check that no pane holds review-${slug} (swarm.sh status, then swarm.sh tidy for an empty one), then "
  fi
  if [[ -z "${url}" ]]; then
    origin="$(git -C "$(repo_dir "${repo}")" remote get-url origin 2>/dev/null)" || origin="<its repo's origin>"
    echo "no-review: ${slug}${note}, exit: ${check}gh pr list -R ${origin} --head story/${slug}, then swarm.sh review-agent ${slug} <PR URL>, or the fallback reviewer"
    return 0
  fi
  echo "no-review: ${slug} ${url}${note}, exit: ${check}swarm.sh review-agent ${slug} ${url}, or the fallback reviewer"
}

# pr_words <prs value> — a prs: value's URLs, space-separated: split on spaces and commas as pr_stories
# splits them, YAML's [ ] and quotes gone. No subshell, so the poll can split every story's.
PR_WORDS=""
pr_words() {
  local v="${1//[][\"\']/}" u
  PR_WORDS=""
  for u in ${v//,/ }; do PR_WORDS+="${PR_WORDS:+ }${u}"; done
}

# story_prs <story-file> — its prs: URLs, space-separated (pr_words).
story_prs() { pr_words "$(fm "$1" prs)"; printf '%s' "${PR_WORDS}"; }

# stories_fm <key>... — one line per story on the board, read in one pass: its slug, then each key's
# value, separated by \x1f (not a tab: read merges empty fields between tabs). A value is fm's: the
# state file's (BOARD_STATE_DIR) unless the front matter changed from its <key>@base: line, else the
# front matter's first <key>: line. A story file or state file that is there but unreadable when the
# board is listed is named on stderr, its story left out, and stories_fm fails. awk then opens each
# file itself (getline) and takes one it cannot open as gone since the list, saying nothing: a story
# file a merge deleted is left out, and a state file gone (emptied or dropped) is read as none. One
# made unreadable in that gap is left out too, and the next call's check names it (a wait --lead poll
# calls stories_fm more than once).
stories_fm() {
  local f s files=() n=0 rc=0
  for f in "${BOARD}"/stories/*.md; do
    [[ -e "${f}" && "${f##*/}" != README.md ]] || continue
    s="${f##*/}"; s="${BOARD_STATE_DIR}/stories/${s%.md}"
    [[ -r "${f}" ]] || { [[ ! -e "${f}" ]] || { echo "swarm: cannot read ${f}" >&2; rc=1; }; continue; }
    [[ ! -f "${s}" || -r "${s}" ]] || { echo "swarm: cannot read ${s}" >&2; rc=1; continue; }
    files+=("${f}"); n=$((n + 1))
    [[ ! -f "${s}" ]] || files+=("${s}")
  done
  [[ ${n} -gt 0 ]] || return "${rc}"
  awk -v keys="$*" -v sdir="${BOARD_STATE_DIR}/stories/" '
    function val(l, k) { l = substr(l, length(k) + 1); sub(/^ +/, "", l); sub(/\r$/, "", l); return l }
    function flush(   i, k, v, line) {
      if (slug == "") return
      line = slug
      for (i = 1; i <= nk; i++) { k = K[i]; v = ((k in st) && (!(k in base) || base[k] == own[k])) ? st[k] : own[k]; line = line "\x1f" v }
      print line
    }
    BEGIN {
      nk = split(keys, K, " ")
      for (a = 1; a < ARGC; a++) {
        # Read here alone: POSIX lets an awk whose BEGIN calls getline read ARGV after it.
        f = ARGV[a]; delete ARGV[a]
        if (index(f, sdir) == 1) {
          while (slug != "" && (getline l < f) > 0)
            for (i = 1; i <= nk; i++) {
              if (!(K[i] in st) && index(l, K[i] ":") == 1) st[K[i]] = val(l, K[i] ":")
              if (!(K[i] in base) && index(l, K[i] "@base:") == 1) base[K[i]] = val(l, K[i] "@base:")
            }
          close(f); continue
        }
        flush(); slug = f; sub(/.*\//, "", slug); sub(/\.md$/, "", slug)
        n = 0; got = 0; split("", own); split("", st); split("", base)
        while ((r = (getline l < f)) > 0) {
          got = 1
          if (l == "---") n++
          else if (n == 1) for (i = 1; i <= nk; i++) if (!(K[i] in own) && index(l, K[i] ":") == 1) own[K[i]] = val(l, K[i] ":")
        }
        close(f)
        # Gone since the list, or empty (no line, as before): left out.
        if (r < 0 || !got) slug = ""
      }
      flush()
    }' "${files[@]}" || return
  return "${rc}"
}

# no_agent_theirs <slug> <status> <prs> — true for a story in review that is the user's to merge: a PR
# held for their merge (pr_held, as costs_tag asks, on prs: split on commas too), or the story's own
# costs: or its parents' (money_walk), which also holds one whose prs: is still empty.
no_agent_theirs() {
  local u
  [[ "$2" == review ]] || return 1
  [[ -z "$(money_walk "$1")" ]] || return 0
  for u in $3; do [[ -z "$(pr_held "${u}")" ]] || return 0; done
  return 1
}

# no_agent_exit <slug> — what the lead does for a no-agent: line, never an unpinned merge. A ready story:
# `swarm.sh restart <slug>` (restart_build), or `swarm.sh hold <slug> <reason>`; only the hold when
# restart would refuse it as no_agent_lines lets it through: held_by:, no worktree (a branch left), or no
# builder in agents.tsv (a first start that failed before it was recorded). A story in review with one PR whose findings file is a pass on its
# 40-hex head: line (review_pass): `swarm.sh merge --head <sha> <pr>` (merge refuses a head that moved
# since, unless the move added only git's own clean merges of the base, or merges of it that leave the PR's own diff as it was, base_merges_only). With several PRs, which one head cannot pin, or no passing review, `swarm.sh review-agent
# <slug> <pr>` for each. A story in review with no PR URL: find it by hand in the story's repo (gh pr
# list -R <its origin> --head story/<slug>, as open_pr asks), then the review-agent exit; hold takes
# only a ready story, so it is never that.
no_agent_exit() {
  local f="${BOARD}/stories/$1.md" head u prs src out="" url
  prs="$(story_prs "${f}")"
  if [[ "$(fm "${f}" status)" != review ]]; then
    if [[ -z "$(get_fm "${f}" held_by)" && -n "$(builder_model "$1")" ]] && src="$(repo_dir "$(fm "${f}" repo)")" \
       && [[ -d "$(worktree_for "${src}" "$1")" ]]; then
      echo "swarm.sh restart $1, or swarm.sh hold $1 <reason>"
    else echo "swarm.sh hold $1 <reason>"; fi
    return 0
  fi
  if [[ -z "${prs}" ]]; then
    url="$(git -C "$(repo_dir "$(fm "${f}" repo)")" remote get-url origin 2>/dev/null)" || url="<its repo's origin>"
    echo "gh pr list -R ${url} --head story/$1, then swarm.sh review-agent $1 <PR URL>"; return 0
  fi
  head="$(sed -n 's/^head: *//p' "${PROJECT_DIR}/.swarm/reviews/$1.md" 2>/dev/null | head -1)"
  if [[ "${head}" =~ ^[0-9a-f]{40}$ && "${prs}" != *" "* ]] && review_pass "$1" "${head}"; then
    echo "swarm.sh merge --head ${head} ${prs}"; return 0
  fi
  for u in ${prs}; do out+="${out:+, then }swarm.sh review-agent $1 ${u}"; done
  echo "${out}"
}

# no_agent_granted <slug> — true when the agreed HLD over the story grants merge (granted_merge):
# under merge = human the lead, not the user, merges its PR once it is reviewed, so a review agent gone
# leaves it unreviewed with no one to act.
no_agent_granted() { [[ -n "$(granted_merge "$1")" ]]; }

# granted_merge <slug>... — each of these stories whose agreed HLD (item_hld) grants merge
# (hld_grants), one slug a line in their order: the binary's _reader item-grants, started once for
# them all, so a loop over stories asks it once. Board files only, no gh; a grants: that cannot be
# read grants nothing, and so does a binary that cannot run.
granted_merge() {
  local s g i=0 slugs=() files=()
  for s in "$@"; do slugs+=("${s}"); files+=("${BOARD}/stories/${s}.md"); done
  [[ ${#files[@]} -gt 0 ]] || return 0
  while IFS= read -r g && [[ ${i} -lt ${#slugs[@]} ]]; do
    [[ " ${g} " != *" merge "* ]] || echo "${slugs[i]}"
    i=$((i + 1))
  done < <(binary_run _reader item-grants "${files[@]}" 2> /dev/null)
}

# no_agent_lines [record] — `no-agent: <slug>, exit: <exit>` (no_agent_exit) for each started story that
# no agent works on and that is not the user's to move: status ready, or review under merge = agent;
# of a kind an agent builds, so never kind: lead, held or escalated; not kept: or costs: money
# (waiting_on_user hands those to the user); with a build record (an ok builder start no close ended,
# or, for a slug with a start line, its worktree or story/<slug> branch, build_exists); not in the
# scope of an upgrade running here (upgrade_holder), which stops and restarts agents; no pane this
# project opened (own_panes) listed under its builder's or review-<slug>'s name; no tell pending and no
# wait-pr or merge on its PR (no_agent_busy); and, for a ready story, no .swarm/briefs/<slug>.step-up
# marker. It prints one only when an event explains the agent's absence (no_agent_events); with record
# set, a story with none gets a `no-agent <slug>` events.tsv line, so the next poll prints it, and
# no_review_line may start a review agent again (its restart of a start cut short). A hold
# line answers the alert until a new event: the next poll writes one. A ready story with a .step-up
# marker gets `step-up failed: <slug>, exit: swarm.sh step-up --resume <slug>` instead, unless its
# step-up still runs (step_up_running), or a pane is listed under its builder's name while the marker
# does not say the old builder was closed (step_up_closed). Each story with a build record, whether
# its builder is listed or not, also gets no_review_line's `no-review:` line when its review agent
# never started or started and went (no_review_events): a build a close cleared has no PR to review.
# Under merge = human, a story in review whose HLD grants merge (granted_merge, read once for every such
# story, after the cheaper checks) gets that no-review: line only once its builder's build ended (an ok
# close after its newest start): its builder's close after the handover (swarm.sh review, then close)
# is the normal path, and the lead's merge: item covers the PR. A builder started again since, to fix
# a later review's findings, and gone with no close still gets its no-agent: line.
# Cost: the poll's herdr list (lead_agents, read here when the poll has none); every story's front
# matter in one pass (stories_fm), the review stories' epic chains and HLDs under merge = human in one
# start of the binary (granted_merge), events.tsv once (no_agent_events), then once more
# (no_review_events) for the stories with a build record, and once more for each that reaches its
# no-review: line (review_restart_try); per story only for one that passed those: its
# costs: walk (a review story), git (a start line but no current builder, or no-review: with no PR
# known), then herdr's JSON and one ps once a started story or a marker is left. No gh. A caller that holds herdr's list (no_agent_from) hands it in
# instead, in LEAD_AGENTS and LEAD_AGENTS_OK with LEAD_AGENTS_READ set, so it runs from outside a herdr
# pane too. Prints nothing and returns 2 when it could not check: no herdr list (outside a pane,
# unless a caller handed it one), or herdr's list, its JSON or ps failed. Returns 0 once it has checked,
# with or without lines.
no_agent_lines() {
  local live slug st kind held kept e repo prs rows="" data="" built="" build ev src name rname up="" d marked="" revs="" rv fields said="" revonly="" handed=""
  local fmrows g granted=" " ask=()
  [[ -n "${LEAD_AGENTS_READ}" ]] || lead_agents
  [[ -n "${LEAD_AGENTS_OK}" ]] || return 2
  if [[ -f "${UPGRADE_PID}" ]] && up="$(upgrade_holder)"; then up="${up%% *}"; else up=""; fi
  # stories_fm prints the stories it can read, and says on stderr which it cannot.
  fmrows="$(stories_fm status kind held_for kept epic repo prs)" || true
  # Under merge = human, the review stories that pass the cheaper checks below: their HLDs' merge
  # grants in one granted_merge, so a poll starts the binary once for them all.
  # shellcheck disable=SC2154 # CFG_merge is assigned in another file
  if [[ "${CFG_merge}" != agent ]]; then
    while IFS=$'\x1f' read -r slug st kind held kept _; do
      if [[ "${st}" == review && -z "${kept}" && -z "${held}" ]] && agent_kind "${kind}"; then ask+=("${slug}"); fi
    done <<< "${fmrows}"
    if [[ ${#ask[@]} -gt 0 ]]; then g="$(granted_merge "${ask[@]}")"; granted+="${g//$'\n'/ } "; fi
  fi
  while IFS=$'\x1f' read -r slug st kind held kept e repo prs; do
    # shellcheck disable=SC2154 # CFG_merge is assigned in another file
    case "${st}" in
      ready) ;;
      review) [[ -z "${kept}" ]] || continue ;;
      *) continue ;;
    esac
    # Not kind: lead, which every escalated story is (lead_block), and a held one too.
    agent_kind "${kind}" && [[ -z "${held}" ]] || continue
    # Under merge = human, a review story counts only under a merge grant. Its builder's line is dropped
    # once the handover closed it (handed, below), so it gets no-review: alone; a builder started again,
    # to fix a later review's findings, and gone with no close still gets its no-agent: line.
    if [[ "${st}" == review && "${CFG_merge}" != agent ]]; then
      [[ "${granted}" == *" ${slug} "* ]] || continue
      revonly+=" ${slug}"
    fi
    # A step-up runs only on a ready story, so only a ready one's marker is a failed step-up. It is
    # reported while an upgrade runs too: the upgrade restarts agents, and this story has none.
    if [[ "${st}" == ready && -e "${PROJECT_DIR}/.swarm/briefs/${slug}.step-up" ]]; then marked+=" ${slug}"; continue; fi
    e="${e:--}"
    [[ -z "${up}" || ( "${up}" != - && "${up}" != "${e}" && ! ( "${up}" == backlog && "${e}" == - ) ) ]] || continue
    no_agent_name name "${slug}"; no_agent_name rname "review-${slug}"; pr_words "${prs}"
    rows+=" ${slug} ${name} ${rname} ${e}"
    data+="${slug}"$'\x1f'"${st}"$'\x1f'"${repo}"$'\x1f'"${PR_WORDS}"$'\n'
  done <<< "${fmrows}"
  [[ -n "${rows}${marked}" ]] || return 0
  # shellcheck disable=SC2086 # rows: space-separated 4-tuples
  [[ -z "${rows}" ]] || while read -r slug build ev name rname; do
    # Never started (no start line): nothing more is read for it.
    [[ -n "${slug}" && "${build}" != - ]] || continue
    d="$(awk -F $'\x1f' -v s="${slug}" '$1 == s { print; exit }' <<< "${data}")"
    IFS=$'\x1f' read -r _ st repo prs <<< "${d}"
    ! no_agent_theirs "${slug}" "${st}" "${prs}" || continue
    if [[ "${build}" != 1 ]]; then
      src="$(repo_dir "${repo}")" || continue
      build_exists "${src}" "${slug}" || continue
    fi
    built+="${slug} ${ev} ${name} ${rname} ${prs}"$'\n'; revs+=" ${slug} ${rname}"
    # Its build ended: an ok close of the builder after its newest start, as the handover leaves it.
    [[ "${build}" == 1 || " ${revonly} " != *" ${slug} "* ]] || handed+=" ${slug}"
  done < <(no_agent_events ${rows})
  [[ -n "${built}${marked}" ]] || return 0
  # The review case reads events.tsv once more, for the stories with a build record only: a build a
  # close cleared (its worktree and branch removed) has no PR left to review.
  # shellcheck disable=SC2086 # revs: space-separated pairs
  [[ -z "${revs}" ]] || rv="$(no_review_events ${revs})"
  live="$(SWARM_PANES="$(own_panes)" json "'\n'.join(a.get('name') or '' for a in d['result']['agents'] if a.get('pane_id') in e['SWARM_PANES'].split())" <<< "${LEAD_AGENTS}" 2>/dev/null)" || return 2
  NO_AGENT_LIVE="${live}"
  # -ww: the whole command line, never cut at a width. With no process list a pending tell, wait-pr or
  # merge, or a running step-up, cannot be ruled out, so nothing is printed, as for herdr's list.
  NO_AGENT_PS="$(ps -A -ww -o pid=,command= 2>/dev/null)" || return 2
  for slug in ${marked}; do
    # A pane listed under the builder's name may be the old builder, never closed, unless the marker
    # says the close was done (step_up_closed): then it is the new rung's, kept or left behind.
    no_agent_name name "${slug}"
    ! grep -qxF -e "${name}" <<< "${live}" || step_up_closed "${slug}" || continue
    step_up_running "${slug}" || echo "step-up failed: ${slug}, exit: swarm.sh step-up --resume ${slug}"
  done
  [[ -z "${built}" ]] || while read -r slug ev name rname prs; do
    [[ -n "${slug}" && " ${handed} " != *" ${slug} "* ]] || continue
    ! grep -qxF -e "${name}" -e "${rname}" <<< "${live}" || continue
    ! no_agent_busy "${slug}" "${name}" "${prs}" || continue
    if [[ "${ev}" == - ]]; then
      [[ "${1:-}" != record ]] || record_event no-agent "${slug}"
      continue
    fi
    echo "no-agent: ${slug}, exit: $(no_agent_exit "${slug}")"; said+=" ${slug}"
  done <<< "${built}"
  # The review case: whether the builder is listed or not.
  while read -r slug fields; do
    [[ -n "${slug}" ]] || continue
    d="$(awk -F $'\x1f' -v s="${slug}" '$1 == s { print; exit }' <<< "${data}")"
    IFS=$'\x1f' read -r _ st repo prs <<< "${d}"
    # One line per story: its no-agent: exit comes first (a restart, or in review the review-agent
    # exit already), and the next poll brings no-review: once the builder is back.
    [[ " ${said} " != *" ${slug} "* ]] || continue
    no_review_line "${slug}" "${fields}" "${repo:--} ${prs}" "${1:-}"
  done <<< "${rv:-}"
  return 0
}

# no_agent_from <herdr agent list JSON> — no_agent_lines read from a list the caller already holds
# (status), so herdr is not asked again, with its exit (2: could not check). Read-only (no
# record). The list is local to the call, so it never reaches a later lead_agents.
no_agent_from() {
  # shellcheck disable=SC2034 # no_agent_lines reads them
  local LEAD_AGENTS="$1" LEAD_AGENTS_OK="${1:+1}" LEAD_AGENTS_READ=1
  no_agent_lines
}

# step_up_running <slug> — true while the process <slug>'s .step-up marker names on its `pid <n>` line
# (step_up_marker) is in NO_AGENT_PS as a swarm.sh step-up or _step-up naming <slug>. A marker with no
# pid line, or whose process is gone (a step-up that failed, or was killed before it could log that),
# is not running, whatever events.tsv or its lock says. A marker gone by now counts as running, and so
# does a pid missing from NO_AGENT_PS but alive now: a resume that rewrote the marker after the ps read.
step_up_running() {
  local k v pid="" rc=0
  # Gone since the poll listed it: the rung started (start_rung removes it), so nothing failed.
  [[ -e "${PROJECT_DIR}/.swarm/briefs/$1.step-up" ]] || return 0
  while read -r k v; do [[ "${k}" != pid ]] || pid="${v}"; done 2>/dev/null < "${PROJECT_DIR}/.swarm/briefs/$1.step-up" || true
  # No pid read: a marker with no pid line, or one start_rung removed since the check above.
  [[ "${pid}" =~ ^[0-9]+$ ]] || { [[ ! -e "${PROJECT_DIR}/.swarm/briefs/$1.step-up" ]]; return; }
  # 0: a step-up of <slug>; 1: the pid runs something else; 2: the pid is not in the list.
  awk -v pid="${pid}" -v s="$1" '$1 == pid { seen = 1; for (i = 2; i < NF; i++) if ($i ~ /(^|\/)swarm\.sh$/ && ($(i + 1) == "step-up" || $(i + 1) == "_step-up"))
      for (j = i + 2; j <= NF; j++) if ($j == s) { f = 1; exit } }
    END { exit f ? 0 : seen ? 1 : 2 }' <<< "${NO_AGENT_PS}" || rc=$?
  [[ ${rc} == 2 ]] || return "${rc}"
  kill -0 "${pid}" 2>/dev/null
}

# step_up_closed <slug> — <slug>'s .step-up marker has a `closed` line: the step-up that wrote it got
# past closing the old builder (step_up rewrites the marker then; a resume writes it, since a resume
# only follows a close). A pane herdr lists under the builder's name is then the new rung's, kept by
# start_rung or left by a step-up killed after start_agent opened it, and no reason to stay quiet: a
# resume's start_agent refuses the name while that pane's agent works or waits and retires it when
# idle (free_agent_name), so it starts no second builder beside a live one. Without the line the
# step-up stopped inside the close, so that pane may be the old builder, and the alert waits.
step_up_closed() {
  grep -qx closed "${PROJECT_DIR}/.swarm/briefs/$1.step-up" 2>/dev/null
}

# LEAD_RESENT: "<agent>\t<time>\t<command>\t<n>" per events.tsv delivery line resend_pass is done with,
# <n> telling apart lines alike to the second; the same with "\tpending" for an Enter about to go,
# "\tresent" once it went, and "\trechecked" once the read after it is done. RESEND_SLACK: how long, in seconds, before a tell's line
# a turn its prompt started can be stamped: tell sends nothing to a working agent (it queues the tell); each of deliver_prompt's two
# tries waits up to PROMPT_TIMEOUT_MS in herdr's prompt and as long again in prompt_settle; with goal on,
# findings_goal's send_goal waits two more; and one more covers the reads between them.
LEAD_RESENT="${LEAD_DIR}/resend"
RESEND_SLACK=$(( 7 * PROMPT_TIMEOUT_MS / 1000 ))
RESEND_HERDR_WAIT=10   # seconds each herdr read or key press of resend_pass may take, as pane_text gives a read
RESEND_PASS_WAIT=20    # seconds after which resend_pass starts no more pane reads, leaving them for the next poll

# POLL_PS: the poll's process list (ps -A -ww -o command=), which poll_ps reads once for resend_pass
# and prompt_lines; POLL_PS_OK is set while it holds this poll's read. resend_pass, the poll's first
# reader, clears POLL_PS_OK as it starts, so a poll never takes the last one's list.
POLL_PS=""; POLL_PS_OK=""
# poll_ps [fresh] — set NO_AGENT_PS to this poll's process list, reading ps only when the poll has none
# yet. fresh reads it again (resend_pass's re-check before an Enter) and keeps the new list for the
# poll's later readers. Fails when ps fails, keeping no list, so the next reader reads ps itself.
poll_ps() {
  if [[ -z "${1:-}" && -n "${POLL_PS_OK}" ]]; then NO_AGENT_PS="${POLL_PS}"; return 0; fi
  POLL_PS_OK=""
  POLL_PS="$(ps -A -ww -o command= 2>/dev/null)" || return 1
  POLL_PS_OK=1; NO_AGENT_PS="${POLL_PS}"
}

# resend_busy <name> [backlog] [wait] — true while a swarm.sh command that may deliver <name> a prompt runs:
# one of NO_AGENT_ASKS or conduct, with an argument that is <name> once made an agent name
# (agent_name's lower case, dashes and cut) as it is, as review-<arg> or as conduct-<arg>, or --backlog
# with backlog set (the backlog conductor); for a conductor, also any swarm.sh next or merge, which
# start conductors in their own process (conduct_ready). Reads NO_AGENT_PS; a command line may hold a
# token, so none is ever printed.
# With wait set, true instead while a `swarm.sh wait` naming <name> runs (prompt_lines' api-error and sleep check).
resend_busy() {
  awk -v n="$1" -v bl="${2:-}" -v wait="${3:-}" -v max="${AGENT_NAME_MAX}" -v asks=" ${NO_AGENT_ASKS} conduct " '
    function nm(x) { x = tolower(x); gsub(/[^a-z0-9_-]/, "-", x); if (x !~ /^[a-z]/) x = "s" x; return substr(x, 1, max) }
    {
    m = split($0, w, " ")
    for (i = 1; i < m; i++) {
      if (w[i] !~ /(^|\/)swarm\.sh$/) continue
      # wait: a swarm.sh wait naming <name>. A flag or a timeout is no name: nm makes --lead s--lead.
      if (wait != "") {
        if (w[i + 1] != "wait") continue
        for (j = i + 2; j <= m; j++) if (w[j] !~ /^(-|[0-9]+$)/ && nm(w[j]) == n) { f = 1; exit }
        continue
      }
      if (n ~ /^conduct-/ && (w[i + 1] == "next" || w[i + 1] == "merge")) { f = 1; exit }
      if (!index(asks, " " w[i + 1] " ")) continue
      for (j = i + 2; j <= m; j++)
        if (nm(w[j]) == n || nm("review-" w[j]) == n || nm("conduct-" w[j]) == n || (bl != "" && w[j] == "--backlog")) { f = 1; exit }
    } } END { exit !f }' <<< "${NO_AGENT_PS}"
}

# resend_pass — submit a brief left unsent in an idle agent's input box, once per delivery. For each
# agent this project opened that the poll's herdr list (lead_agents) shows idle, it takes the newest
# events.tsv line that delivered it a prompt: story, escalate, step-up or tell for <slug> (not a note,
# which goes to the inbox, its wake prompt one line that is never a collapsed paste), review-agent for
# review-<slug>, conduct for conduct-<epic>, restart for <slug>, agent for an agent started by name, each mapped as
# agent_name maps it. Its outcome is ok, or deliver_prompt's failure after herdr sent (or may have
# sent) the prompt (a brief never taken up ends its command so); a tell that failed before sending
# delivered nothing and is passed over, while a start that did skips its agent (it may have opened the
# pane and recorded the session that turn_since reads). A line not yet in LEAD_RESENT gets one pane
# read. Each herdr call has RESEND_HERDR_WAIT seconds (within), and no read starts past
# LEAD_READ_DEADLINE, RESEND_PASS_WAIT seconds after lead_wake set it (the rest wait for the next poll),
# so a hung herdr cannot hold the poll. Each read's text, or its failure, goes in LEAD_READS for
# prompt_lines, which reads no pane twice in a poll. When
# the box holds a collapsed paste (the binary's _resend-box) and no turn started since the prompt went
# out (in the session log: for a start, which opens its own session, any turn in it; for a tell, one later than
# RESEND_SLACK before the line), it sends the pane Enter and logs `resend <agent>`. A turn that started
# and ended in those seconds before a tell reads as the tell taken up: the log cannot tell them apart,
# so that tell is left alone, never submitted on a guess. The line goes in LEAD_RESENT once the pane is
# read and needs nothing, or once the Enter went; before the Enter it goes in marked pending, which is
# not done, and with no pending line written there is no Enter: an unreadable pane, a paste with no
# session log to say whether a turn ran (sent nothing), or an Enter herdr failed to send (logged as the
# resend's outcome), is tried again next poll. An agent that a swarm.sh command is delivering to as the
# poll runs (resend_busy over one ps read, poll_ps, which prompt_lines then shares) is skipped, checked
# again with a fresh ps just before an
# Enter (which is also skipped, for the next poll, when events.tsv has grown since rows read it), and
# while an upgrade runs (upgrade_holder) the pass reads nothing: its new line is not written yet, and
# an Enter could submit the brief deliver_prompt is sending. Never a tell or deliver_prompt: a second
# tell:findings line would count a review round twice. The first read after an Enter (the delivery's
# line marked resent, not yet rechecked) that still finds the paste in the box and no turn since writes
# the agent's .unsent marker (unsent_marker), for a builder, a review agent or a conductor; the read is
# done once, for an idle agent, and needs nothing more. An .unsent marker goes when herdr no longer
# lists its agent in its pane, lists it working, blocked or done, or a read finds its box clear or a
# turn since the brief; an
# idle marked agent's pane is read each poll, as one read with any delivery of its own. Prints nothing;
# outside herdr, or with no list, it does nothing.
resend_pass() {
  local rows pane name at cmd k stem role mode marked text since rc backlog line size deadline="${LEAD_READ_DEADLINE:-$((SECONDS + RESEND_PASS_WAIT))}"
  # The poll's first poll_ps reader: the last poll's list is not this one's.
  POLL_PS_OK=""
  [[ -n "${LEAD_AGENTS_OK}" ]] || return 0
  # No idle agent in the list and no .unsent marker, no work: return before any process starts, as most polls do.
  [[ "${LEAD_AGENTS}" == *idle* && -s "${EVENTS_LOG}" ]] || compgen -G "${PROJECT_DIR}/.swarm/briefs/*.unsent" >/dev/null || return 0
  backlog="$(conductor_name backlog)"
  # events.tsv's size as rows reads it: a line added before an Enter may be a newer delivery.
  size=$(( $(wc -c < "${EVENTS_LOG}" 2>/dev/null || echo 0) ))
  # The binary's _resend-rows entry (cmd/swarm/resend_rows.go) picks the rows and removes the markers that
  # go: one process start. With no binary, its die ends only this $(...), so the pass does nothing this poll.
  rows="$(binary_run _resend-rows "${EVENTS_LOG}" "${LEAD_RESENT}" "${PROJECT_DIR}/.swarm/briefs" "$(own_panes)" \
    "${backlog}" "${AGENT_NAME_MAX}" <<< "${LEAD_AGENTS}" 2>/dev/null)" || return 0
  [[ -n "${rows}" ]] || return 0
  # An upgrade restarts agents in its own process and logs them only at its end, as no_agent_lines skips them.
  [[ ! -f "${UPGRADE_PID}" ]] || [[ -z "$(upgrade_holder)" ]] || return 0
  # With no process list, a delivery under way cannot be ruled out, so nothing is read.
  poll_ps || return 0
  mkdir -p "${LEAD_DIR}" 2>/dev/null || return 0
  while IFS=$'\t' read -r pane name at cmd k stem role mode marked; do
    [[ -n "${pane}" ]] || continue
    (( SECONDS < deadline )) || break
    ! resend_busy "${name}" "$([[ "${name}" != "${backlog}" ]] || echo 1)" || continue
    # pane_text's read, with its failure kept: an empty or failed read is no clear box.
    text="$(within "${RESEND_HERDR_WAIT}" herdr agent read "${pane}" --source recent-unwrapped </dev/null 2>/dev/null)" && [[ -n "${text}" ]] \
      || { [[ -z "${LEAD_READS}" ]] || : > "${LEAD_READS}/${pane}.fail"; continue; }
    # prompt_lines reads the pane from here, not from herdr again.
    [[ -z "${LEAD_READS}" ]] || printf '%s' "${text}" > "${LEAD_READS}/${pane}"
    since="${at}"; [[ "${cmd}" == tell* ]] || since=-
    # The binary's _resend-box entry (cmd/swarm/resend_box.go) checks the box and the session log.
    # 10: a paste in the box and no turn since the prompt went out; 11: a clear box; 13: a paste, but a turn
    # since. Anything else (12, a paste with no session log to say whether a turn ran, or the binary's own
    # error exit) is tried again next poll.
    rc=0; printf '%s' "${text}" | binary_run _resend-box \
      "${AGENTS_LOG}" "${name}" "${CLAUDE_PROJECTS}" "${since}" "${RESEND_SLACK}" 2>/dev/null || rc=$?
    # A clear box, or a turn since the brief went out, takes the agent's .unsent marker down.
    [[ ( ${rc} -ne 11 && ${rc} -ne 13 ) || "${marked}" == - ]] || rm -f "${PROJECT_DIR}/.swarm/briefs/${marked}.unsent"
    line="${name}"$'\t'"${at}"$'\t'"${cmd}"$'\t'"${k}"
    if [[ ${rc} -eq 10 && "${mode}" != - ]]; then
      # A delivery that began after the first ps read would take this Enter, or be read as the brief left
      # unsent: read ps again.
      poll_ps fresh || continue
      ! resend_busy "${name}" "$([[ "${name}" != "${backlog}" ]] || echo 1)" || continue
      # A delivery that began and ended while the pane was read left a line rows has not seen.
      [[ $(( $(wc -c < "${EVENTS_LOG}" 2>/dev/null || echo 0) )) -eq ${size} ]] || continue
    fi
    case "${mode}" in
      after)
        # The read after the Enter: the paste still there, with no turn since, is a brief it did not send.
        case "${rc}" in
          10) [[ "${stem}" == - ]] || unsent_marker "${stem}" "${name}" "${pane}" "${role}" || continue ;;
          11|13) ;;
          *) continue ;;
        esac
        printf '%s\trechecked\n' "${line}" >> "${LEAD_RESENT}" 2>/dev/null || true
        continue ;;
      new) ;;
      *) continue ;;
    esac
    [[ ${rc} -ne 13 ]] || rc=11
    [[ ${rc} -eq 10 || ${rc} -eq 11 ]] || continue
    if [[ ${rc} -eq 10 ]]; then
      # Pending first, which counts as not done: a run stopped before the Enter, or an Enter that failed,
      # is tried again next poll, which reads the box again. A file it cannot write gets no Enter.
      printf '%s\tpending\n' "${line}" >> "${LEAD_RESENT}" 2>/dev/null || continue
      # The text read above is no longer the pane's once Enter may have gone: prompt_lines leaves it.
      [[ -z "${LEAD_READS}" ]] || : > "${LEAD_READS}/${pane}.sent"
      if ! within "${RESEND_HERDR_WAIT}" herdr pane send-keys "${pane}" Enter </dev/null >/dev/null 2>&1; then
        record_event resend "${name}" "herdr could not send Enter to ${pane}"
        size=$(( $(wc -c < "${EVENTS_LOG}" 2>/dev/null || echo 0) ))   # past its own line, as below
        continue
      fi
      record_event resend "${name}"
      size=$(( $(wc -c < "${EVENTS_LOG}" 2>/dev/null || echo 0) ))   # past its own line
      printf '%s\tresent\n' "${line}" >> "${LEAD_RESENT}" 2>/dev/null || true
    fi
    printf '%s\n' "${line}" >> "${LEAD_RESENT}" 2>/dev/null || true
  done <<< "${rows}"
}

# unsent_marker <stem> <agent> <pane> <role> — write .swarm/briefs/<stem>.unsent, the marker of a brief
# resend_pass's Enter did not send, in step_up_marker's format: its first line <agent> <pane> <role>
# (builder, review or conductor), then `pid <n>`, the wait --lead that wrote it. <stem> is the brief's
# file stem: the slug, review-<slug> or conduct-<epic> (conduct-backlog for the backlog's conductor).
unsent_marker() {
  local f="${PROJECT_DIR}/.swarm/briefs/$1.unsent"
  mkdir -p "${f%/*}" && printf '%s %s %s\npid %s\n' "$2" "$3" "$4" "$$" > "${f}.tmp" && mv "${f}.tmp" "${f}"
}

# unsent_lines — `unsent brief: <stem>, exit: <exit>` per .unsent marker (unsent_marker). The exit starts
# the agent again, or for a builder whose story is not ready, keeps it. A ready story's builder has its
# pane closed with herdr, since swarm.sh close would count a failed build and clear the worktree restart
# needs, then no_agent_exit's exit (restart); any other builder (a story in review, its findings left in
# the box) is told a nudge once a wait on it returns (the form every nudge instruction gives), which
# herdr types after the paste and sends with it. A review agent gets
# swarm.sh close, then review-agent for each of its story's PRs; a conductor swarm.sh close, then conduct. Like no_agent_lines' marker lines, printed only with the poll's
# herdr list (LEAD_AGENTS_OK). wait --lead reads them after resend_pass, which writes and removes markers.
unsent_lines() {
  local m stem agent pane role slug u out
  [[ -n "${LEAD_AGENTS_OK}" ]] || return 0
  for m in "${PROJECT_DIR}/.swarm/briefs/"*.unsent; do
    [[ -f "${m}" ]] || continue
    { read -r agent pane role; } 2>/dev/null < "${m}" || continue
    stem="${m##*/}"; stem="${stem%.unsent}"
    case "${role}" in
      builder)
        if [[ ! -f "${BOARD}/stories/${stem}.md" ]]; then out="herdr pane close ${pane}"
        elif [[ "$(fm "${BOARD}/stories/${stem}.md" status)" == ready ]]; then out="herdr pane close ${pane} then $(no_agent_exit "${stem}")"
        else out="swarm.sh wait --idle ${stem} && swarm.sh tell ${stem} nudge <a file asking it to act on the brief in its input box>"; fi ;;
      review)
        slug="${stem#review-}"; out=""
        [[ ! -f "${BOARD}/stories/${slug}.md" ]] || for u in $(story_prs "${BOARD}/stories/${slug}.md"); do
          out+="${out:+, then }swarm.sh review-agent ${slug} ${u}"
        done
        out="swarm.sh close ${stem} then ${out:-swarm.sh review-agent ${slug} <PR URL>}" ;;
      conductor)
        # The backlog's conductor is closed by its agent name: conduct-backlog names no epic.
        if [[ "${stem}" == conduct-backlog ]]; then out="swarm.sh close ${agent} then swarm.sh conduct --backlog"
        else out="swarm.sh close ${stem} then swarm.sh conduct ${stem#conduct-}"; fi ;;
      *) continue ;;
    esac
    echo "unsent brief: ${stem}, exit: ${out}"
  done
}

# LEAD_QUIET: the kinds of wait --lead line (the text before a line's first ": ") that another command
# already shows (status, next), so a first read with no LEAD_SEEN saves them without printing them.
LEAD_QUIET="held: escalated: kept: merge: idle:"

# lead_quiet <line> — true when <line>'s kind is in LEAD_QUIET.
lead_quiet() { [[ " ${LEAD_QUIET} " == *" ${1%%: *}: "* ]]; }

# lead_line_slug <line> — set LEAD_LINE_SLUG to the word a queue line names: after its first ": ", up to a
# comma or a space. lead_wake logs it and drops a merged story's lines by it.
lead_line_slug() { LEAD_LINE_SLUG="${1#*: }"; LEAD_LINE_SLUG="${LEAD_LINE_SLUG%%,*}"; LEAD_LINE_SLUG="${LEAD_LINE_SLUG%% *}"; }

# line_holds <line> — false when <line> says an agent is missing and a second read of herdr's agent list
# shows that agent in a pane this project opened (own_panes), with each name mapped by no_agent_name as
# its producer maps it: <slug>'s builder or review-<slug> for `no-agent: <slug>` (no_agent_lines'
# test), review-<slug> for `no-review: <slug>` (no_review_line's), and the builder for `idle: <slug> is
# ready with no build` (touches_rows.py --idle reads no herdr list, so this read is that line's only
# one). Each producer reads the poll's first list (lead_agents), and an agent can start after it.
# lead_wake asks only about a line it is about to print, so herdr is read again only on a poll with such
# a line, and once per poll: the read lands in LEAD_RECHECK_READ, LEAD_RECHECK_OK and LEAD_RECHECK_LIVE,
# which lead_wake makes local. True for any other line; for a `no-review:` line whose note says
# `(started `, since this poll started that review agent (no_review_line's restart) and its line is the
# lead's word of it; and when no second read is made, because the poll's first read failed or timed out
# (LEAD_AGENTS_OK empty: a hung herdr would cost the poll a second wait) or the poll runs outside herdr,
# or when the read fails, takes longer than lead_agents allows, or gives JSON that does not parse: the
# line stands.
LEAD_RECHECK_READ=""; LEAD_RECHECK_OK=""; LEAD_RECHECK_LIVE=""
line_holds() {
  local list name rname
  case "$1" in
    "no-review: "*" (started "*", exit: "*) return 0 ;;
    "no-agent: "* | "no-review: "* | "idle: "*" is ready with no build, "*) ;;
    *) return 0 ;;
  esac
  [[ -n "${LEAD_AGENTS_OK}" ]] || return 0
  if [[ -z "${LEAD_RECHECK_READ}" ]]; then
    LEAD_RECHECK_READ=1
    if [[ "${HERDR_ENV:-}" == 1 ]] && list="$(within "${SWARM_LEAD_LIST_WAIT:-${HERDR_LIST_WAIT}}" herdr agent list </dev/null 2>/dev/null)" \
       && LEAD_RECHECK_LIVE="$(SWARM_PANES="$(own_panes)" json "'\n'.join(a.get('name') or '' for a in d['result']['agents'] if a.get('pane_id') in e['SWARM_PANES'].split())" <<< "${list}" 2>/dev/null)"; then
      LEAD_RECHECK_OK=1
    fi
  fi
  [[ -n "${LEAD_RECHECK_OK}" ]] || return 0
  lead_line_slug "$1"
  no_agent_name name "${LEAD_LINE_SLUG}"; no_agent_name rname "review-${LEAD_LINE_SLUG}"
  case "$1" in
    "no-agent: "*) ! grep -qxF -e "${name}" -e "${rname}" <<< "${LEAD_RECHECK_LIVE}" ;;
    "no-review: "*) ! grep -qxF -e "${rname}" <<< "${LEAD_RECHECK_LIVE}" ;;
    *) ! grep -qxF -e "${name}" <<< "${LEAD_RECHECK_LIVE}" ;;
  esac
}

# usage_line — with usage_warn_percent set, wait --lead's `usage: estimate <N>% of the week from <YYYY-MM-DD> and <M>% of
# Fable's own limit, ...` line the first time either estimate reaches it in a usage week, and nothing on any
# other poll of that week (the binary's _usage-estimate, over CLAUDE_PROJECTS and USAGE_READING, reading the time
# lead_wake records in LEAD_DIR once it prints the line, usage_warned). It reads the logs at most once every USAGE_EVERY seconds. A warning, never a gate: nothing
# stops or slows on it. A read that fails, or takes over USAGE_WAIT seconds, warns on stderr and prints no line.
# within execs a file, so the binary runs from binary_exe's path, with no frame: with none (exit 127), it warns too.
# In a git checkout, binary_exe may build the binary first, outside USAGE_WAIT, as every binary_run does; an
# installed copy never builds.
usage_line() {
  local rc=0
  within "${USAGE_WAIT}" "$(binary_exe)" _usage-estimate "${CLAUDE_PROJECTS}" --warn "${CFG_usage_warn_percent}" \
    --state "${LEAD_DIR}" --every "${USAGE_EVERY}" --reading "${USAGE_READING}" < /dev/null || rc=$?
  (( rc == 0 )) || echo "warning: wait --lead could not read the usage estimate (exit ${rc}), so this poll has no usage: line" >&2
}

# usage_warned — once a usage: line printed, make the time its estimate was made (_usage-estimate's
# LEAD_DIR/usage-pending, or now without one) LEAD_DIR/usage-warned: usage_line prints nothing more while that
# time is inside the current usage week, whatever the reading says.
usage_warned() {
  mv -f "${LEAD_DIR}/usage-pending" "${LEAD_DIR}/usage-warned" 2>/dev/null || date +%s > "${LEAD_DIR}/usage-warned"
}

# lead_wake [quiet] — read the lead's queue once, taking herdr's agent list for it (lead_agents)
# and running a heads pass first when this run has none yet, LEAD_HEADS_EVERY seconds have passed
# since its last, or events.tsv gained a merge line since the last poll (lead_events) (lead_heads,
# open_story_prs, queue_dropped_read, lead_bases), start a fix-main story's writer for each red base
# head none covers (main_red_fix), run resend_pass off that list, add the .unsent markers' lines
# (unsent_lines) after it, then prompt_lines', which share resend_pass's reads and budget, then, after
# handing on the queued tells whose check stopped (tell_queue_strays), the `tell undelivered:` or
# `tell goal failed:` line of each queued tell no check delivered (tell_undelivered), and usage_line's, drop every line
# whose word (lead_line_slug) is a story that merged (lead_merged), which keeps its file until reconcile,
# drop a no-agent:, no-review: or `idle: ... is ready with no build` line it would print whose agent a
# second read of herdr's list shows (line_holds), and save the rest of the queue as LEAD_SEEN. Print
# each item that was not in LEAD_SEEN before and log `lead-woken <slug>`
# for it, its kind in the outcome (`ok (no-agent)`); true when there was one. quiet saves the lines
# of a kind in LEAD_QUIET without printing them, and prints every other line: each is an alert.
lead_wake() {
  local now line new="" u merged="" gone kept="" LEAD_RECHECK_READ="" LEAD_RECHECK_OK="" LEAD_RECHECK_LIVE="" prs_start
  lead_agents
  # A merge changes the PR state the heads pass reads: read it on this poll, not up to LEAD_HEADS_EVERY later.
  if lead_events; then merged=1; fi
  if [[ -z "${LEAD_HEADS_AT}" || -n "${merged}" ]] || (( SECONDS - LEAD_HEADS_AT >= LEAD_HEADS_EVERY )); then
    LEAD_HEADS_AT=${SECONDS}; lead_heads
    # The open story PRs pr_lines reads each poll, on the heads pass's cadence: its gh reads come with the pass's.
    # When the pass started, for restack_lines: a head it read is no newer than that.
    prs_start="$(date +%s)"
    open_story_prs > "${LEAD_PRS}.new" && mv "${LEAD_PRS}.new" "${LEAD_PRS}" && LEAD_PRS_AT="${prs_start}"
    # The open story PRs the merge queue dropped, for queue_dropped_lines, over the repos open_story_prs listed.
    queue_dropped_read
    # Each base's head and its CI, for main_red_lines, over the repos open_story_prs has just resolved.
    lead_bases > /dev/null
  fi
  # A fix-main story writer for each red base head none covers, started detached here, never in lead_queue's $(...).
  main_red_fix
  # A queue read that failed (a die inside it) is no empty queue: lead_poll ends the run with its status,
  # and LEAD_SEEN keeps what the last good read saw.
  now="$(lead_queue)" || { LEAD_QUEUE_RC=$?; return 1; }
  # One read budget and one read per pane for resend_pass and prompt_lines. The reads sit in
  # .swarm/lead/reads, emptied at each poll's start and end, never in TMPDIR. lead_lock stops an earlier
  # run's bash, but not a $(prompt_lines) it had started: that subshell runs to its end (up to the read
  # budget), writing into the reads directory and over LEAD_SEEN and LEAD_STUCK after the new run has, so
  # a stop it moves out of LEAD_SEEN can wake the lead a second time. Each poll empties the directory first.
  LEAD_READ_DEADLINE=$((SECONDS + RESEND_PASS_WAIT))
  LEAD_READS="${LEAD_DIR}/reads"; rm -rf "${LEAD_READS}"; mkdir -p "${LEAD_READS}" 2>/dev/null || LEAD_READS=""
  resend_pass >/dev/null 2>&1 || true
  # No marker, no subshell: most polls have none.
  u=""; ! compgen -G "${PROJECT_DIR}/.swarm/briefs/*.unsent" >/dev/null || u="$(unsent_lines)"
  now="${now}${now:+${u:+$'\n'}}${u}"
  # No pane of this project's that herdr shows blocked, idle or done (prompt_wanted), and no prompt: line
  # to keep or drop: no subshell, as on most polls while agents work.
  u=""; [[ -n "${LEAD_AGENTS_OK}" ]] && ! prompt_wanted && ! grep -q '^prompt: ' "${LEAD_SEEN}" 2>/dev/null \
    || u="$(prompt_lines)"
  now="${now}${now:+${u:+$'\n'}}${u}"
  [[ -z "${LEAD_READS}" ]] || rm -rf "${LEAD_READS}"
  LEAD_READS=""
  tell_queue_strays 2>/dev/null || true   # a queued tell whose check stopped goes to the lead, never sits unseen
  u=""; ! compgen -G "${TELL_QUEUE}/*.undelivered" >/dev/null || u="$(cat "${TELL_QUEUE}"/*.undelivered 2>/dev/null)" || true
  now="${now}${now:+${u:+$'\n'}}${u}"
  # Off (the key empty), no subshell and no read of the session logs.
  u=""; [[ -z "${CFG_usage_warn_percent}" ]] || u="$(usage_line)"
  now="${now}${now:+${u:+$'\n'}}${u}"
  # A merged story names no line, whatever the producer: its file stays on the board until reconcile. A
  # usage: line names no story, so a story named as its first word does not drop it.
  gone="$(while IFS= read -r line; do [[ "${line}" == "usage: "* ]] && continue; lead_line_slug "${line}"; echo "${LEAD_LINE_SLUG}"; done <<< "${now}" | lead_merged)"
  if [[ -n "${gone}" ]]; then
    while IFS= read -r line; do
      lead_line_slug "${line}"
      [[ "${line}" == "usage: "* ]] || ! grep -qxF -- "${LEAD_LINE_SLUG}" <<< "${gone}" || continue
      kept+="${line}"$'\n'
    done <<< "${now}"
    now="${kept%$'\n'}"
  fi
  # A line about to print that says an agent is missing goes when herdr, read once more, lists it
  # (line_holds). It is left out of LEAD_SEEN too, so a later poll prints it if it still holds then.
  kept=""
  while IFS= read -r line; do
    [[ -n "${line}" ]] || continue
    if ! grep -qxF "${line}" "${LEAD_SEEN}" 2>/dev/null && ! { [[ -n "${1:-}" ]] && lead_quiet "${line}"; }; then
      line_holds "${line}" || continue
      new+="${line}"$'\n'
    fi
    kept+="${line}"$'\n'
  done <<< "${now}"
  now="${kept%$'\n'}"
  printf '%s\n' "${now}" > "${LEAD_SEEN}.tmp" && mv "${LEAD_SEEN}.tmp" "${LEAD_SEEN}"
  [[ -n "${new}" ]] || return 1
  LEAD_ENDED=1   # lines are printed: a failure after them adds no wait-failed: line (lead_exit)
  while IFS= read -r line; do
    echo "${line}"; lead_line_slug "${line}"
    [[ "${line}" != "usage: "* ]] || usage_warned
    record_event lead-woken "${LEAD_LINE_SLUG}" "ok (${line%%: *})"
  done <<< "${new%$'\n'}"
}

# lead_holder — the pid in LEAD_PID when it is a live wait --lead, else nothing.
lead_holder() {
  local pid
  pid="$(cat "${LEAD_PID}" 2>/dev/null)" || return 0
  if [[ "${pid}" =~ ^[0-9]+$ ]] && ps -p "${pid}" -o command= 2>/dev/null | grep -q -- 'swarm.sh wait --lead'; then echo "${pid}"; fi
}

# pid_lock <pid-file> <line> <holder> — link a file holding <line> (this run's pid first) into
# <pid-file>, so it is never seen half written. Fails while <holder>, a function, prints a live
# holder, whose file stays. A dead holder's file is removed under <pid-file>.reclaim, made with perl's
# mkdir (uutils' mkdir lets two racers both through), and only while it still
# holds what was read before its holder was found dead: another run may have reclaimed it and
# linked its own in between, and that one is never removed.
pid_lock() {
  local tmp="$1.$$" n=0 stale
  { mkdir -p "${1%/*}" && printf '%s\n' "$2" > "${tmp}"; } || die "cannot write ${tmp}"
  until ln "${tmp}" "$1" 2>/dev/null; do
    [[ -e "$1" ]] || { rm -f "${tmp}"; die "cannot write $1"; }
    stale="$(cat "$1" 2>/dev/null)" || stale=""
    [[ -z "$("$3")" ]] || { rm -f "${tmp}"; return 1; }
    if perl -e 'mkdir shift or exit 1' "$1.reclaim"; then
      [[ -z "${stale}" || "$(cat "$1" 2>/dev/null)" != "${stale}" ]] || rm -f "$1"
      rmdir "$1.reclaim"
    else
      ((++n < 50)) || { rm -f "${tmp}"; die "$1.reclaim stays; remove it if nothing holds $1"; }
      sleep 0.1
    fi
  done
  rm -f "${tmp}"
}

# LEAD_ENDED: set once this wait --lead run has said why it ends (a queue line, the timeout: line or
# the replaced: line) or ends silent by design (wait --lead 0), so lead_exit adds no wait-failed: line.
# LEAD_SLEEP: the pid of the poll's sleep while it runs (lead_sleep). LEAD_QUEUE_RC: the status of the
# last poll's lead_queue when it failed, else 0 (lead_wake, lead_poll).
LEAD_ENDED=""
LEAD_SLEEP=""
LEAD_QUEUE_RC=0

# lead_exit <status> — wait --lead's EXIT trap: kill the poll's sleep, remove the pid file while it
# still names this run, and, for a non-zero <status> with nothing said (LEAD_ENDED), print
# `wait-failed: exit <status>, exit: swarm.sh wait --lead` on stdout. The run's exit code stays <status>, even
# when that write fails (a HUP from a closed terminal leaves no stdout): under set -e a failed echo would make it 1.
lead_exit() {
  trap '' USR1 TERM INT HUP   # a signal now would add a second line
  [[ -z "${LEAD_SLEEP}" ]] || kill "${LEAD_SLEEP}" 2>/dev/null || true
  [[ "$(cat "${LEAD_PID}" 2>/dev/null)" != "$$" ]] || rm -f "${LEAD_PID}"
  (( $1 == 0 )) || [[ -n "${LEAD_ENDED}" ]] || echo "wait-failed: exit $1, exit: swarm.sh wait --lead" || true
}

# lead_signal <status> [replaced] — wait --lead's USR1, TERM, INT and HUP traps, set before its argument
# checks. USR1 comes only from a newer run's lead_lock: print `replaced: a newer wait --lead watches now`.
# A TERM, INT or HUP is anyone else's (a tool's timeout, a kill by hand, Ctrl-C, a closed terminal): print
# nothing here, so lead_exit's wait-failed: line says it. Each kills the poll's sleep and exits <status>:
# 143 for USR1 and TERM, as a TERM did before, 130 for INT and 129 for HUP (128 plus the signal's number).
# Untrapped, bash 3.2 still ran the EXIT trap, but with a $? that is not the signal's: an INT printed
# `wait-failed: exit 129` and exited 129, a HUP printed nothing. A run that has already said why it ends (LEAD_ENDED) ignores them all: one more line would follow its own.
lead_signal() {
  [[ -z "${LEAD_ENDED}" ]] || return 0
  [[ -z "${LEAD_SLEEP}" ]] || kill "${LEAD_SLEEP}" 2>/dev/null || true
  LEAD_SLEEP=""
  # A failed write (no stdout) still exits <status>, as lead_exit's does.
  [[ -z "${2:-}" ]] || { LEAD_ENDED=1; echo "replaced: a newer wait --lead watches now" || true; }
  exit "$1"
}

# lead_sleep <seconds> — sleep in the background and wait for it, so a signal runs lead_signal at once:
# bash runs a trap only once the foreground command it cut into ends.
lead_sleep() { sleep "$1" & LEAD_SLEEP=$!; wait "${LEAD_SLEEP}"; LEAD_SLEEP=""; }

# lead_traps — wait --lead's EXIT, USR1, TERM, INT and HUP traps (lead_exit, lead_signal). wait_command sets
# them as soon as its arguments name --lead, before any check of them, so a flag it refuses (--past with
# --lead) ends with the wait-failed: line too; wait_lead sets them again, for a call from anywhere else.
lead_traps() {
  trap 'lead_exit $?' EXIT; trap 'lead_signal 143 replaced' USR1; trap 'lead_signal 143' TERM
  trap 'lead_signal 130' INT; trap 'lead_signal 129' HUP
}

# lead_gone — true once LEAD_PID names no live wait --lead, within 5 s.
lead_gone() {
  local i
  for ((i = 0; i < 50; i++)); do [[ -n "$(lead_holder)" ]] || return 0; sleep 0.1; done
  [[ -z "$(lead_holder)" ]]
}

# lead_lock — make this run the one wait --lead (pid_lock): stop any live holder of LEAD_PID (an
# earlier run, whose output may go unread) and take it. The holder gets a USR1, which its lead_signal
# answers at once while it sleeps (a run from before USR1 had a trap simply ends on it); one still there
# 5 s later is in a slow read that holds its trap back, and gets a KILL, which ends it with nothing
# printed. The pid file goes on exit (lead_exit, wait_lead's EXIT trap), only while it still names this run.
lead_lock() {
  local pid
  until pid_lock "${LEAD_PID}" "$$" lead_holder; do
    pid="$(lead_holder)"
    [[ -n "${pid}" ]] || continue
    echo "swarm: wait --lead: stopping the earlier run (pid ${pid}); this one watches now" >&2
    kill -USR1 "${pid}" 2>/dev/null || true
    lead_gone && continue
    [[ "$(lead_holder)" != "${pid}" ]] || kill -KILL "${pid}" 2>/dev/null || true
    lead_gone || die "wait --lead: the earlier run (pid ${pid}) did not stop"
  done
}

# lead_drive — one tick of the drive, the binary's `_drive tick` (cmd/swarm/drive.go), unless
# SWARM_LEAD_DRIVE is off. It passes --load-held when load_hold would hold a new build; load_hold runs
# in a subshell with its stderr dropped, so its die never ends the wait. The entry keeps the timer, the
# lock, the forms (reconcile, unblock, collect, wake, finish, review, tidy) and the need lines, so on
# most polls it finds no tick due and prints nothing. Its `drive:` and `need:` lines go to stdout as it
# prints them, and its forms' output and warnings to stderr. It runs in a subshell, so a die in
# binary_run (no binary) ends only the tick. True when the entry exited DRIVE_NEED, having printed a
# need: line; any other failure says so on stderr, and the wait goes on.
lead_drive() {
  local rc=0 held=""
  [[ "${LEAD_DRIVE}" == on ]] || return 1
  ( load_hold drive ) 2>/dev/null || held=--load-held
  ( binary_run _drive tick ${held:+"${held}"} ) || rc=$?
  (( rc != DRIVE_NEED )) || return 0
  (( rc == 0 )) || echo "warning: wait --lead: the drive's tick failed (exit ${rc}); the wait goes on" >&2
  return 1
}

# lead_poll [quiet] — one poll: a tick of the drive (lead_drive), then one read of the lead's queue
# (lead_wake). True when either printed a line for the lead: a need: line of the drive's, or a queue
# item; the drive's drive: lines alone do not end the wait. A read whose lead_queue failed ends the run
# with lead_queue's status, which lead_exit reports, unless the drive printed a need: line this poll.
lead_poll() {
  local need=""
  LEAD_QUEUE_RC=0
  # Lines are printed: a failure after them adds no wait-failed: line (lead_exit).
  if lead_drive; then need=1; LEAD_ENDED=1; fi
  ! lead_wake "$@" || return 0
  [[ -z "${need}" ]] || return 0
  (( LEAD_QUEUE_RC == 0 )) || exit "${LEAD_QUEUE_RC}"
  return 1
}

# wait_lead [timeout-ms] — wait --lead: one run at a time, the newest (lead_lock). It polls every
# LEAD_POLL seconds (longer while GitHub's REST budget is low, and until just past its reset while it is
# nearly spent: rate_backoff, never past the timeout). Each poll runs a tick of the drive, unless
# SWARM_LEAD_DRIVE is off (lead_drive), then reads the lead's queue, and it returns 0 as soon as the
# drive printed a need: line or the queue holds an item that LEAD_SEEN does not (lead_wake). The PR heads behind its merge: lines, the open story PRs behind its unmerged: and conflict:
# lines, and the base heads behind its main-red: lines are read only in a heads pass (lead_heads,
# open_story_prs, lead_bases), on its first read, then at most once every LEAD_HEADS_EVERY seconds, and
# on the poll after events.tsv gains a merge line (lead_events). The first read of a run reports what
# landed since the last run; with no LEAD_SEEN yet it notes the queue and reports only the alerts,
# every line whose kind is not in LEAD_QUIET. Every exit after the traps go on says why on stdout, in one
# line that is no queue item (never in LEAD_SEEN, never logged as lead-woken), and keeps its exit code; a
# die before them (no swarm project, a bad config line: exit 1, the cause on stderr) and the KILL lead_lock
# sends a run stuck in a slow read (exit 137, nothing on stderr) print nothing:
#   timeout: nothing new in <N> min, exit: swarm.sh wait --lead   at the timeout (default an hour), N its
#     minutes rounded up; exit 1. wait --lead 0, a single read, prints nothing here and exits 1.
#   replaced: a newer wait --lead watches now   a newer run stopped this one (lead_lock's USR1, lead_signal);
#     exit 143.
#   wait-failed: exit <rc>, exit: swarm.sh wait --lead   any other non-zero exit with nothing printed (an
#     invalid argument, a lock it cannot take, a failed queue read, a die, a TERM, INT or HUP), from its
#     EXIT trap (lead_exit); exit <rc>, 143 for a TERM, 130 for an INT, 129 for a HUP.
# The EXIT, USR1, TERM, INT and HUP traps (lead_traps) are set before the argument checks: by wait_command as soon as
# its arguments name --lead, ahead of its own check of --past with --lead, and here again.
# Its own bash edits
# no board file but to retire a red base's unstarted fix-main stories once that base reads fixed (lead_bases,
# clear_red_main) and, through a detached run, to write a red base head's fix-main story (main_red_fix), and
# nudges no one but to submit an unsent brief (resend_pass). Every other change is the drive's tick's, which
# runs reconcile and unblock itself.
wait_lead() {
  local timeout="${1:-3600000}" start left pause
  lead_traps
  [[ "${timeout}" =~ ^[0-9]+$ ]] || die "wait --lead: the timeout is in milliseconds, not '${timeout}'"
  timeout=$((10#${timeout}))   # 090000 is not octal
  [[ "${LEAD_POLL}" =~ ^[1-9][0-9]*$ ]] || die "SWARM_LEAD_POLL is whole seconds, at least 1, not '${LEAD_POLL}'"
  [[ "${LEAD_HEADS_EVERY}" =~ ^[1-9][0-9]*$ ]] || die "SWARM_LEAD_HEADS_EVERY is whole seconds, at least 1, not '${LEAD_HEADS_EVERY}'"
  [[ "${USAGE_EVERY}" =~ ^[0-9]+$ ]] || die "SWARM_USAGE_EVERY is whole seconds, not '${USAGE_EVERY}'"
  [[ "${LEAD_DRIVE}" == on || "${LEAD_DRIVE}" == off ]] || die "SWARM_LEAD_DRIVE is on or off, not '${LEAD_DRIVE}'"
  lead_lock
  start=${SECONDS}
  if [[ -f "${LEAD_SEEN}" ]]; then ! lead_poll || return 0; else ! lead_poll quiet || return 0; fi
  while (( (SECONDS - start) * 1000 < timeout )); do
    left=$(( (timeout + 999) / 1000 - (SECONDS - start) ))
    # A low REST budget stretches the poll, or waits for its reset (rate_backoff), never past the timeout.
    rate_backoff "wait --lead"
    pause=$(( RATE_WAIT > 0 ? RATE_WAIT : LEAD_POLL * RATE_TIMES ))
    lead_sleep $(( left < pause ? left : pause ))
    ! lead_poll || return 0
  done
  LEAD_ENDED=1
  (( timeout == 0 )) || echo "timeout: nothing new in $(( (timeout + 59999) / 60000 )) min, exit: swarm.sh wait --lead"
  return 1
}

# UPGRADE_WAIT_MS: the run's time limit, from its start: no round starts after it, and the end
# (upgrade_end) names the agents still on an old version.
UPGRADE_WAIT_MS="${SWARM_UPGRADE_WAIT_MS:-7200000}"
# UPGRADE_GRACE_MS: how much longer it waits for a conductor it gave up on to go idle, to withdraw
# the request by prompt; less than UPGRADE_STOP_MS, so the end has time left to send it.
UPGRADE_GRACE_MS="${SWARM_UPGRADE_GRACE_MS:-60000}"
# UPGRADE_STOP_MS: how long past the limit the work under way may still take before the run is
# stopped there, whatever a herdr call or a round takes (UPGRADE_HALT, upgrade_stopped): a restart
# begun before the limit, whose herdr agent start may take UPGRADE_START_MS, and the end's prompts and
# conductor restarts. SWARM_UPGRADE_STOP_MS sets it when it is a whole number of milliseconds.
UPGRADE_STOP_MS=120000
[[ ! "${SWARM_UPGRADE_STOP_MS:-}" =~ ^[1-9][0-9]*$ ]] || UPGRADE_STOP_MS="${SWARM_UPGRADE_STOP_MS}"
# UPGRADE_READ_MS: how long each of upgrade's reads of herdr's agent list and of Claude Code's list of
# its sessions may take before within cuts it off (upgrade_read_herdr, upgrade_herdr, upgrade_skip_closed,
# upgrade_claude), so a machine too loaded to answer holds no round for long. SWARM_UPGRADE_READ_MS sets
# it when it is a whole number of milliseconds, UPGRADE_READ_MIN_MS or more: within gives a relative
# deadline at least a second, so a shorter one would not hold as its line says.
UPGRADE_READ_MS=20000
UPGRADE_READ_MIN_MS=1000
[[ ! "${SWARM_UPGRADE_READ_MS:-}" =~ ^[1-9][0-9]*$ ]] || ((SWARM_UPGRADE_READ_MS < UPGRADE_READ_MIN_MS)) || UPGRADE_READ_MS="${SWARM_UPGRADE_READ_MS}"
# UPGRADE_READ_CUT: within's exit code when the deadline cut a read off.
UPGRADE_READ_CUT=142
# UPGRADE_CLOSED_UNREAD: _upgrade-closed's exit code when Claude Code's list it was given is no list
# (upgradeClosedUnread in cmd/swarm/upgrade_closed.go).
UPGRADE_CLOSED_UNREAD=3
# UPGRADE_KILL_SECONDS: how long a stopped process group has to end on a TERM before it gets a KILL.
UPGRADE_KILL_SECONDS=1
# UPGRADE_UNWIND_SECONDS: how long a stop has, once the rounds are stopped, to tell the conductors it
# paused to carry on (upgrade_unwind), so a herdr that hangs then holds the run a few seconds at most.
UPGRADE_UNWIND_SECONDS=10
# UPGRADE_PID: the running upgrade's pid, scope (its epic, - for every agent) and log, one upgrade
# per project. UPGRADE_DIR: that run's own records, a file per agent name: epic- (upgrade_epic), hand-
# (its handover file), asked- (prompt or note), ready- (idle with its handover in, this round), done-
# (moved, or a conductor already on the version told to carry on), left- (left on its old version),
# kept- (already on the version, with a problem), busy- (busy when its restart came), rheld- (the
# review-agent hold that kept a builder back in its last round, upgrade_hold's), hint- (how to
# resume it, while a restart is under way), closed- (skipped as closed, upgrade_closed: the pane and
# session it saw), storygone- (skipped as its story or epic left the board, upgrade_skip_gone), closing- (its session gone by upgrade_one's idle check, for upgrade_restart to
# skip it), unanswered- (when its state first read unknown, upgrade_unanswered's), noanswer- (left
# when that went on too long); herdr.json and claude.json, the two lists the closed check read (upgrade_skip_closed);
# stories, the round's table of the board's stories (upgrade_stories);
# summary, the lines it prints at the end; closed, the names skipped as closed; checked,
# made once the closed check ran (upgrade_reread); why, a failed restart's; limit, made when the
# rounds reach UPGRADE_WAIT_MS; and ended, made when they ran to their end (upgrade_work). UPGRADE_SAID: how
# upgrade_say sent its last text, prompt or note. UPGRADE_HERDR: herdr's agent list, read once per
# round (upgrade_herdr).
# UPGRADE_REOPENED: the conductors the last reread reopened (upgrade_reopen), space-separated.
# UPGRADE_WANT and UPGRADE_NEW: the run's agents (upgrade_want) and version.
# UPGRADE_HALT: the run's end, in milliseconds since the epoch: its start plus UPGRADE_WAIT_MS and
# UPGRADE_STOP_MS. UPGRADE_WORK: the pid of the rounds (upgrade_work), which
# leads their process group. UPGRADE_ALARM: the pid of the alarm that stops them at UPGRADE_HALT.
# UPGRADE_GUARD: the pid of the guard of the group upgrade_group started last (upgrade_guard).
UPGRADE_PID="${PROJECT_DIR}/.swarm/upgrade.pid"
UPGRADE_DIR=""
UPGRADE_SAID=""
UPGRADE_HERDR=""
UPGRADE_REOPENED=""
UPGRADE_WANT=""
UPGRADE_NEW=""
UPGRADE_SHELL=""   # the pid of the shell the run's traps belong to (upgrade_mine)
UPGRADE_HALT=""
UPGRADE_WORK=""
UPGRADE_ALARM=""
UPGRADE_GUARD=""

# upgrade_agents [<epic>|backlog] [--foreground] — after `claude plugin update`, move <epic>'s Claude
# agents (its conductor, builders and review agents; backlog's, the stories with no epic; with
# neither, every one this project started) to this swarm.sh's version, each restarted in its own pane
# with --resume, so it keeps its context; a builder with no session to resume starts fresh from a
# handover brief (upgrade_fresh). Unless --foreground (or as the detached worker,
# SWARM_UPGRADE_WORKER=1), it runs itself again detached (upgrade_detach) and prints that run's pid,
# log and `will move:` line; while an upgrade runs here, it starts nothing
# and names that one, failing when that one's scope does not cover this one's. Its rounds run in a
# process group of their own (upgrade_work) while this shell waits, the first one's `will move:` line
# naming the agents it moves, closed ones left out (upgrade_will_move): until no agent waits, or until
# UPGRADE_WAIT_MS has passed (upgrade_end). It then prints
# one line per agent: `<name>: <old> -> <new>`, `<name>: left on <old>: <why>`, or already on this
# version (an agent whose story or epic left the board gets only a `skipped (story gone): <name>` line, at once, upgrade_skip_gone), then one `skipped (closed):` line naming the agents it skipped as closed (upgrade_closed),
# and last a tally (upgrade_tally), so a log that stops before it was cut off. At the run's end
# (UPGRADE_HALT, an alarm's USR1), on a TERM or an INT, or when the rounds fail, it stops that whole
# group at once, however long a herdr call or a round takes, names the agents it had not moved and
# tells each conductor it paused, but one skipped as closed, to carry on (upgrade_stopped). A run that never read herdr's list fails, saying no agent was moved. Worktrees are never touched. Fails when any agent was left on its old version.
upgrade_agents() {
  local epic="" fg="" a new log end rc=0
  [[ "${SWARM_UPGRADE_WORKER:-}" != 1 ]] || fg=1
  unset SWARM_UPGRADE_WORKER
  for a in "$@"; do
    case "${a}" in
      --foreground) fg=1 ;;
      *) [[ -z "${epic}" ]] || die "upgrade: one epic at a time: swarm.sh upgrade [<epic>|backlog] [--foreground]"; epic="${a}" ;;
    esac
  done
  [[ "${epic}" != --backlog ]] || epic=backlog
  [[ -z "${epic}" || "${epic}" == backlog || ( "${epic}" =~ ^[a-z0-9-]+$ && -f "${BOARD}/epics/${epic}.md" ) ]] \
    || die "upgrade: no epic ${BOARD}/epics/${epic}.md (backlog moves the stories with no epic)"
  require_herdr_version
  new="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json")"
  log="${PROJECT_DIR}/.swarm/upgrade-${new}.log"
  upgrade_busy "${epic}" || rc=$?
  case "${rc}" in 0) return 0 ;; 2) return 1 ;; esac
  rc=0
  [[ -n "${fg}" ]] || { upgrade_detach "${log}" "${epic}"; return; }
  upgrade_lock "${log}" "${epic}" || { [[ $? -eq 1 ]] && return 0; return 1; }
  UPGRADE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/swarm-upgrade-run.XXXXXX")" || { upgrade_unlock; die "upgrade: cannot make a folder in ${TMPDIR:-/tmp}"; }
  UPGRADE_NEW="${new}"; UPGRADE_WANT="$(upgrade_want "${epic}")"
  # The traps act only in this shell (upgrade_mine): a subshell bash has just forked, a pipeline's
  # included, can run a trap it inherited before it resets them, and must neither clean up nor report
  # the run. Each cuts the wait below short at once. No HUP: the worker runs under nohup, which ignores
  # HUP for good, and a --foreground run's swarm.sh turns a HUP, and an INT, into a TERM to this shell
  # (main_signal), which as a background job ignores INT itself.
  # Its own output on fds 7 and 8 too: a trap runs with the redirections of the command it cut into
  # (a 2>/dev/null, a > list), and upgrade_stopped writes the summary back here.
  exec 7>&1 8>&2
  UPGRADE_SHELL="$(exec sh -c 'echo "${PPID}"')"
  trap 'upgrade_mine || exit; upgrade_halt; rm -rf "${UPGRADE_DIR}"; upgrade_unlock' EXIT
  trap 'upgrade_mine || exit 143; upgrade_stopped "was stopped" stopped 143' TERM INT
  trap 'upgrade_mine || exit 143; upgrade_stopped "reached its time limit" "stopped (time limit)"' USR1
  echo "swarm.sh upgrade${epic:+ ${epic}} to ${new}: pid $$, started $(date '+%F %T')"
  end=$(($(now_ms) + UPGRADE_WAIT_MS))
  UPGRADE_HALT=$((end + UPGRADE_STOP_MS))
  upgrade_alarm "${UPGRADE_HALT}" USR1 "${UPGRADE_SHELL}" &
  UPGRADE_ALARM=$!
  upgrade_group upgrade_work "${new}" "${end}"
  UPGRADE_WORK="${UPGRADE_GROUP}"
  upgrade_wait_work || rc=$?
  if [[ ! -e "${UPGRADE_DIR}/ended" ]]; then
    # A signal to the rounds themselves is a stop too: main_signal's kill_tree reaches them before this shell.
    ((rc <= 128)) || upgrade_stopped "was stopped" stopped 143
    upgrade_stopped "failed (exit ${rc})" "stopped (failed)" "${rc}"
  fi
  trap '' TERM INT USR1   # the rounds ran to their end: what is left only prints
  UPGRADE_WORK=""   # and what they left running (a tell's wake check) is not the run's to stop
  upgrade_halt
  cat "${UPGRADE_DIR}/summary" 2>/dev/null || true
  rc="$(upgrade_rc)"
  if [[ -e "${UPGRADE_DIR}/limit" ]]; then upgrade_tally "stopped (time limit)" "${rc}"; else upgrade_tally "done" "${rc}"; fi
  return "${rc}"
}

# upgrade_work <version> <end-ms> — the run's rounds, in a process group of their own: upgrade_round
# until no agent waits or <end-ms> has passed, then the end (upgrade_end), its mark limit made first;
# then one line per agent of the run already on <version> that the run did not touch, and last the mark
# ended, so upgrade_agents tells rounds that ran to their end from rounds that were cut off.
upgrade_work() {
  local name pane role cur
  until upgrade_round "${UPGRADE_WANT}" "$1" "$2"; do
    if (($(now_ms) >= $2)); then : > "${UPGRADE_DIR}/limit"; upgrade_end "${UPGRADE_WANT}" "$1"; break; fi
    nap 5
  done
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${cur}" == new ]] || continue
    upgrade_pending "${name}" || continue
    echo "${name}: already on $1"
  done <<< "$(upgrade_list "${UPGRADE_WANT}" "$1")"
  : > "${UPGRADE_DIR}/ended"
}

# UPGRADE_TICK_SECONDS: how often upgrade_wait_work reads the clock while the rounds run.
UPGRADE_TICK_SECONDS=1

# upgrade_wait_work — wait for the rounds (UPGRADE_WORK) to end, and return their exit code. It waits on
# a sleep of its own, UPGRADE_TICK_SECONDS at a time, and once UPGRADE_HALT has passed it stops the run
# there itself (upgrade_stopped), as the alarm's USR1 would. Without that, the alarm's one signal is all
# that ends a run whose herdr call hangs: a run whose USR1 went unanswered waited on that call long past
# its end. A TERM, an INT or the USR1 still cuts each wait short. Stderr is off, so bash prints no
# "Terminated" line for a killed job.
upgrade_wait_work() {
  local t halt
  halt=$((SECONDS + (UPGRADE_HALT - $(now_ms) + 999) / 1000))   # SECONDS, so each tick reads the clock without a process
  while jobs -rp | grep -qx "${UPGRADE_WORK}"; do
    ((SECONDS < halt)) || upgrade_stopped "reached its time limit" "stopped (time limit)"
    sleep "${UPGRADE_TICK_SECONDS}" &
    t=$!
    { wait "${t}"; } 2>/dev/null || true
  done
  { wait "${UPGRADE_WORK}"; } 2>/dev/null
}

# upgrade_pending <name> — succeed while this run has neither moved, left, kept nor skipped <name>.
upgrade_pending() {
  [[ ! -e "${UPGRADE_DIR}/done-$1" && ! -e "${UPGRADE_DIR}/left-$1" && ! -e "${UPGRADE_DIR}/kept-$1" && ! -e "${UPGRADE_DIR}/closed-$1" && ! -e "${UPGRADE_DIR}/storygone-$1" ]]
}

# upgrade_mine — succeed in the shell that set the run's traps (UPGRADE_SHELL): bash 3.2 has no
# BASHPID, and BASH_SUBSHELL does not count a pipeline's subshells, so the shell's own pid is read as
# the parent of a process it execs.
upgrade_mine() { [[ "$(exec sh -c 'echo "${PPID}"')" == "${UPGRADE_SHELL}" ]]; }

# upgrade_group <function> [args] — run <function> in the background, in a process group of its own
# (set -m) and with stdin from /dev/null, so one kill reaches every process it starts, one a dead
# parent left behind too; UPGRADE_GROUP is its pid, which is the group's id, and UPGRADE_GUARD the pid
# of its guard (upgrade_guard). TERM and INT go back to their defaults in it: a stop ignores them
# (upgrade_stopped), and every process it starts would too.
upgrade_group() {
  set -m
  ( set +m; trap - TERM INT; "$@" ) </dev/null &
  UPGRADE_GROUP=$!
  set +m
  upgrade_guard "${UPGRADE_GROUP}" "${UPGRADE_SHELL}" &
  UPGRADE_GUARD=$!
}

# upgrade_guard <pgid> <pid> — run in the background, as a child of <pid>, this run's shell: join
# process group <pgid>, and KILL that whole group once <pid> is no longer its parent, read every
# second. A KILL to that shell, or to the process group it runs in, runs no trap, and would leave the
# group running on its own. A TERM ends the guard with exit 0, as does a group already gone.
upgrade_guard() {
  exec perl -e '$SIG{TERM} = sub { exit 0 };
    my ($g, $p) = @ARGV;
    setpgrp(0, $g) or exit 0;
    sleep 1 while getppid == $p;
    kill "KILL", -$g' -- "$@"
}

# upgrade_alarm <at-ms> <signal> <pid> [kill-seconds] — run in the background: send <pid> (a process
# group, as -<pgid>) <signal> once <at-ms>, in milliseconds since the epoch, has passed, and with
# [kill-seconds] a KILL that much later, for what did not end on <signal>. It reads the clock at least
# every 5 seconds, so a machine that slept fires it on waking; a TERM ends it with exit 0, so killing
# it prints no "Terminated" line.
upgrade_alarm() {
  exec perl -MTime::HiRes=time,sleep -e '$SIG{TERM} = sub { exit 0 };
    my ($at, $sig, $pid, $after) = @ARGV;
    while ((my $t = $at / 1000 - time) > 0) { sleep($t < 5 ? $t : 5) }
    kill $sig, $pid;
    if (defined $after) { sleep $after; kill "KILL", $pid }
    exit 0' -- "$@"
}

# upgrade_halt — stop the run's alarm (UPGRADE_ALARM) and the guard of its rounds (UPGRADE_GUARD),
# then every process of its rounds while they run (UPGRADE_WORK's group, upgrade_end_group).
upgrade_halt() {
  upgrade_quit "${UPGRADE_ALARM}"; UPGRADE_ALARM=""
  upgrade_quit "${UPGRADE_GUARD}"; UPGRADE_GUARD=""
  [[ -z "${UPGRADE_WORK}" ]] || { upgrade_end_group "${UPGRADE_WORK}"; UPGRADE_WORK=""; }
}

# upgrade_quit [pid] — TERM an alarm or guard of this shell's, which exits 0 on it, and reap it
# (upgrade_reap), giving it UPGRADE_KILL_SECONDS to end.
upgrade_quit() {
  [[ -n "${1:-}" ]] || return 0
  kill "$1" 2>/dev/null || true
  upgrade_reap "$1" $((UPGRADE_KILL_SECONDS * 10)) || true
}

# upgrade_reap <pid> <tenths> — reap <pid>, a job of this shell, once it has ended, with stderr off, so
# bash prints no "Terminated" line for it, and return its exit code. It waits only once bash's job table
# no longer lists the job as running, read every tenth of a second, and gives up with 1 after <tenths>
# reads, or at once when the job is listed as running but its process is gone. A plain wait can block
# for good: when a trap cuts a wait short just as a child ends (the alarm's USR1, sent as it exits),
# bash 5 reaps that child without recording it and lists it as running from then on, and a wait on its
# pid returns only once every other child of the shell has ended. A stop blocked there, with TERM, INT
# and USR1 ignored, left a run going past its end, deaf to a TERM.
upgrade_reap() {
  local i
  for ((i = 0; ; i++)); do
    jobs -rp | grep -qx "$1" || break
    if ! kill -0 "$1" 2>/dev/null; then
      jobs -rp | grep -qx "$1" || break   # it ended between the two reads, and bash recorded it
      return 1                            # gone, and still listed as running: bash lost its exit
    fi
    ((i < $2)) || return 1
    sleep 0.1
  done
  wait "$1"
} 2>/dev/null   # bash 3.2 can print the line when the jobs read finds the job ended

# upgrade_end_group <pgid> — TERM process group <pgid>; KILL what is still in it after
# UPGRADE_KILL_SECONDS (a call that does not end on a TERM), and return once it is empty, read every
# tenth of a second, or UPGRADE_KILL_SECONDS after that. Its leader, a job of this shell, is reaped
# (upgrade_reap), so bash prints no "Terminated" line for it.
upgrade_end_group() {
  local i n=$((UPGRADE_KILL_SECONDS * 10))
  kill -TERM -- "-$1" 2>/dev/null || true
  for ((i = 0; i < n; i++)); do kill -0 -- "-$1" 2>/dev/null || break; sleep 0.1; done
  kill -KILL -- "-$1" 2>/dev/null || true
  for ((i = 0; i < n; i++)); do kill -0 -- "-$1" 2>/dev/null || break; sleep 0.1; done
  upgrade_reap "$1" "${n}" || true
}

# upgrade_rc — the run's exit code: 1 when it left an agent on its old version, or never read herdr's
# list and so moved none; else 0.
upgrade_rc() {
  local f
  [[ -e "${UPGRADE_DIR}/list" ]] || { echo 1; return; }
  for f in "${UPGRADE_DIR}"/left-*; do [[ ! -e "${f}" ]] || { echo 1; return; }; done
  echo 0
}

# upgrade_tally <label> <exit> — the log's last line, `upgrade <label>: <n> moved, <m> left (exit
# <exit>)`: how many agents this run moved to a new version (their `<old> -> <new>` lines) and how many
# it left on an old one. A label but done (a stop) adds `; not moved: <names>`, those it left: none
# when it left none, not known when herdr's list was never read. The agents it skipped as closed
# (upgrade_closed) count as neither: they are named on one line just before it.
upgrade_tally() {
  local f moved left=0 unmoved=""
  [[ ! -s "${UPGRADE_DIR}/closed" ]] || echo "skipped (closed):$(cat "${UPGRADE_DIR}/closed")"
  moved="$(grep -c ' -> ' "${UPGRADE_DIR}/summary" 2>/dev/null)" || moved=0
  for f in "${UPGRADE_DIR}"/left-*; do [[ -e "${f}" ]] || continue; left=$((left + 1)); unmoved+=" ${f##*/left-}"; done
  if [[ "$1" == "done" ]]; then echo "upgrade done: ${moved} moved, ${left} left (exit $2)"; return; fi
  if [[ -z "${unmoved}" && -e "${UPGRADE_DIR}/list" ]]; then unmoved=" none"
  elif [[ -z "${unmoved}" ]]; then unmoved=" not known, as herdr's agent list was never read"; fi
  echo "upgrade $1: ${moved} moved, ${left} left (exit $2); not moved:${unmoved}"
}

# upgrade_stopped <phrase> <label> [exit] — end the run early, however long a herdr call or a round
# takes: on a TERM or an INT (`was stopped`, exit 143), at the run's end (UPGRADE_HALT, `reached its
# time limit`) or when the rounds failed. Every process of the rounds is stopped first (upgrade_halt).
# Then each agent in the last round's list still on its old version and not paused is left, for "the
# upgrade <phrase>", with its resume hint when its restart was cut off (a hint- file names it even when
# the list does not). The reads and prompts that follow run in a process group of their own, stopped
# after UPGRADE_UNWIND_SECONDS, or at once on another TERM or INT (upgrade_unwind): herdr's list read again, for an agent the last round's list
# missed, then each conductor this run asked for a handover that has neither moved nor been skipped as
# closed is told which of its builders were restarted and to carry on as before, and its pause marker
# removed, so none stays paused with nobody to wake it. One not told by then loses its marker too, and
# is named, to tell by hand. One skipped as closed (upgrade_closed) is told nothing, and stays skipped.
# Then the summary and the tally (upgrade_tally <label>), and it exits [exit], by default upgrade_rc's.
# A KILL or a reboot leaves them paused: the marker stops holding back tell's wake prompt once it is
# an hour old.
upgrade_stopped() {
  local f n name pane role cur u a g rc=0
  trap '' TERM INT USR1   # one stop at a time
  exec 1>&7 2>&8   # the run's own output, not that of the command the signal cut into
  set +e   # a signal can land where errexit holds; a stop must run to its end regardless
  upgrade_halt
  if [[ -f "${UPGRADE_DIR}/list" ]]; then
    while IFS=$'\t' read -r name pane role cur; do
      [[ -n "${name}" && "${cur}" == old && ! -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
      upgrade_epic "${name}" "${role}" >/dev/null
      upgrade_left "${name}" "the upgrade $1$(upgrade_hint "${name}")"
    done <<< "$(upgrade_open < "${UPGRADE_DIR}/list")"
  fi
  for f in "${UPGRADE_DIR}"/hint-*; do
    n="${f##*/hint-}"
    [[ -e "${f}" && ! -e "${UPGRADE_DIR}/hand-${n}" ]] || continue
    upgrade_pending "${n}" || continue
    upgrade_left "${n}" "the upgrade $1$(upgrade_hint "${n}")"
  done
  upgrade_group upgrade_unwind "$1"
  u="${UPGRADE_GROUP}"; g="${UPGRADE_GUARD}"; UPGRADE_GUARD=""
  upgrade_alarm $(($(now_ms) + UPGRADE_UNWIND_SECONDS * 1000)) TERM "-${u}" "${UPGRADE_KILL_SECONDS}" &
  a=$!
  trap : TERM INT   # another stop cuts the wait short, and the wind-down with it
  wait "${u}" 2>/dev/null || rc=$?
  trap '' TERM INT
  upgrade_quit "${a}"; upgrade_quit "${g}"
  ((rc <= 128)) || upgrade_end_group "${u}"   # cut off: KILL what did not end on the TERM
  for f in "${UPGRADE_DIR}"/hand-*; do
    n="${f##*/hand-}"
    [[ -e "${f}" ]] || continue
    upgrade_pending "${n}" || continue
    rm -f "$(upgrade_paused "${n}")"
    upgrade_left "${n}" "the upgrade $1, and it could not be told to carry on in time: tell it by hand$(upgrade_hint "${n}")"
  done
  cat "${UPGRADE_DIR}/summary" 2>/dev/null || true
  rc="${3:-$(upgrade_rc)}"
  upgrade_tally "$2" "${rc}"
  exit "${rc}"
}

# upgrade_unwind <phrase> — a stop's reads and prompts, which upgrade_stopped bounds: each agent of the
# run in herdr's list now, still on its old version, not paused and not yet left, is left for "the
# upgrade <phrase>"; then each conductor this run asked for a handover that has neither moved nor been
# skipped as closed is told which of its builders were restarted and to carry on as before, and its
# pause marker removed.
upgrade_unwind() {
  local f n name pane role cur about
  UPGRADE_HERDR=""
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${cur}" == old && ! -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
    upgrade_epic "${name}" "${role}" >/dev/null
    upgrade_left "${name}" "the upgrade $1$(upgrade_hint "${name}")"
  done <<< "$(upgrade_list "${UPGRADE_WANT}" "${UPGRADE_NEW}" | upgrade_open)"
  for f in "${UPGRADE_DIR}"/hand-*; do
    n="${f##*/hand-}"
    [[ -e "${f}" ]] || continue
    upgrade_pending "${n}" || continue
    pane="$(agent_field "${n}" pane_id)"
    about="$(upgrade_about "$(upgrade_epic "${n}" conduct)" "${UPGRADE_NEW}")"
    upgrade_say "${n}" "${pane}" "swarm.sh upgrade $1 before it moved you. ${about} Ignore its request, and carry on as before, on the version you run." \
      || echo "${n}: could not be told to carry on; tell it by hand" >> "${UPGRADE_DIR}/summary"
    rm -f "$(upgrade_paused "${n}")"
    upgrade_left "${n}" "the upgrade $1, told to carry on as before$(upgrade_hint "${n}")"
  done
}

# upgrade_hint <name> — `; <how to resume it>` while <name>'s restart is under way or failed once its
# claude had exited (upgrade_one's hint- file), else nothing.
upgrade_hint() { [[ ! -s "${UPGRADE_DIR}/hint-$1" ]] || printf '; %s' "$(cat "${UPGRADE_DIR}/hint-$1")"; }

# upgrade_detach <log> [epic] — run upgrade again as its worker (SWARM_UPGRADE_WORKER=1, which main
# logs as the run's one event), detached: nohup, in a session and so a process group of its own
# (setsid), its output appended to <log>, and INT back to its default: a background job ignores INT,
# and so would the worker, though an INT to its pid stops it. Once the worker holds this project's upgrade (upgrade_lock),
# print its pid and log, then the agents it will move (upgrade_detach_list); a worker that exits first, as one that finds another upgrade running does,
# has its lines printed here and its exit code returned, so what is printed is the working run's.
upgrade_detach() {
  local pid from=0 rc i
  mkdir -p "${1%/*}" || die "upgrade: cannot make ${1%/*}"
  [[ ! -f "$1" ]] || from=$(($(wc -c < "$1")))
  SWARM_UPGRADE_WORKER=1 nohup python3 -I -c 'import os, signal, sys; signal.signal(signal.SIGINT, signal.SIG_DFL); os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
    bash "${SWARM_HOME}/bin/swarm.sh" upgrade ${2:+"$2"} >> "$1" 2>&1 </dev/null &
  pid=$!
  for ((i = 0; i < 300; i++)); do
    if [[ "$(upgrade_holder)" == *" pid ${pid}, "* ]]; then
      echo "swarm.sh upgrade runs detached until every agent is moved: pid ${pid}, log $1"
      upgrade_detach_list "$1" "${from}" "${pid}"; return 0
    fi
    if ! kill -0 "${pid}" 2>/dev/null; then
      rc=0; wait "${pid}" || rc=$?
      tail -c "+$((from + 1))" "$1"
      return "${rc}"
    fi
    sleep 0.1
  done
  die "upgrade: its worker (pid ${pid}) has not started in 30s; see $1"
}

# UPGRADE_LIST_TENTHS: how long upgrade_detach waits for its worker's `will move:` line, in tenths of a
# second: the worker's first reads of herdr's and Claude Code's lists come before it.
UPGRADE_LIST_TENTHS=300

# upgrade_detach_list <log> <from> <pid> — print the `will move:` line the detached worker <pid> writes
# to <log> past byte <from>, once it is there, after the block of what changed the worker wrote before
# it (upgrade_detach_whats_new); when the worker ends or UPGRADE_LIST_TENTHS passes first, say that its
# log names them.
upgrade_detach_list() {
  local i line
  for ((i = 0; i < UPGRADE_LIST_TENTHS; i++)); do
    if line="$(tail -c "+$(($2 + 1))" "$1" 2>/dev/null | grep -m1 '^will move:')"; then
      upgrade_detach_whats_new "$1" "$2"
      printf '%s\n' "${line}"; return 0
    fi
    kill -0 "$3" 2>/dev/null || break
    sleep 0.1
  done
  echo "will move: not read yet; its log names the agents once it has read herdr's list"
}

# upgrade_detach_whats_new <log> <from> — print the blocks upgrade_whats_new wrote to <log> past byte
# <from>, which the worker writes before its `will move:` line: from its `What changed from ` line up
# to its `Release pages: ` line, then the lead-notes report from its `Lead notes on swarm-dev, ` line
# up to its `Lead notes: ` line. It prints nothing when there is none.
upgrade_detach_whats_new() {
  tail -c "+$(($2 + 1))" "$1" 2>/dev/null | awk '/^will move:/ { exit } /^What changed from |^Lead notes on swarm-dev, / { p = 1 } p { print } /^Release pages: |^Lead notes: / { p = 0 }'
}

# upgrade_holder — the scope (- for every agent), pid and log of the upgrade running in this project
# (UPGRADE_PID): `<scope> pid <pid>, log <log>`. Fails when none runs: the file is gone, or its pid
# is not a swarm.sh upgrade now (it exited, and the pid may have gone to another process).
upgrade_holder() {
  local pid scope log
  read -r pid scope log 2>/dev/null < "${UPGRADE_PID}" || return 1
  [[ "${pid}" =~ ^[0-9]+$ && "$(ps -p "${pid}" -o command= 2>/dev/null)" == *"swarm.sh upgrade"* ]] || return 1
  echo "${scope} pid ${pid}, log ${log}"
}

# upgrade_busy [epic] — say which upgrade runs in this project (upgrade_holder): exits 0 when it moves
# [epic]'s agents too, 2 when it does not, so [epic] was not moved; fails with 1 when none runs.
upgrade_busy() {
  local h s
  h="$(upgrade_holder)" || return 1
  s="${h%% *}"; h="${h#* }"
  if [[ "${s}" == - || "${s}" == "${1:--}" ]]; then echo "swarm.sh upgrade already runs here (${h}); this one started nothing"; return 0; fi
  echo "swarm.sh upgrade already runs here for ${s} (${h}): ${1:-the whole project} was not moved; run it again once the running one ends"
  return 2
}

# upgrade_lock <log> [epic] — take this project's upgrade (pid_lock): UPGRADE_PID gets this run's pid,
# scope and <log>. While another runs it names that one (upgrade_busy) and fails: 1 when that one
# covers [epic], 2 when not.
upgrade_lock() {
  local rc=0
  pid_lock "${UPGRADE_PID}" "$$ ${2:--} $1" upgrade_holder && return 0
  upgrade_busy "${2:-}" || rc=$?
  return $((rc == 2 ? 2 : 1))
}

# upgrade_unlock — let this project's upgrade go, if this run still holds it.
upgrade_unlock() {
  local pid
  read -r pid _ 2>/dev/null < "${UPGRADE_PID}" || return 0
  [[ "${pid}" != "$$" ]] || rm -f "${UPGRADE_PID}"
}

# upgrade_status — status's lines on agents' versions. First, under the Agents rows, one line per
# running agent on an older plugin than this one: the binary's _old-version entry
# (cmd/swarm/old_version.go) over status_report's `agents` and `sessions`, herdr's agent list and
# Claude Code's as it read them, which this reads as its caller's locals. Then, while an upgrade runs
# here, its scope, pid and log, and the agents in its scope not yet on the version it moves them to.
upgrade_status() {
  local h s v old
  # In a subshell, so with no binary binary_run's die ends only it, and status goes on.
  ( binary_run _old-version "${STATE_DIR}" "${EVENTS_LOG}" "${agents:-}" "${AGENTS_LOG}" "${sessions:-}" ) || true
  h="$(upgrade_holder)" || return 0
  s="${h%% *}"; [[ "${s}" != - ]] || s=""
  v="${h##*/upgrade-}"; v="${v%.log}"   # the running upgrade's version, from its log's name
  old="$(upgrade_list "$(upgrade_want "${s}")" "${v}" | awk -F'\t' '$4 == "old" { printf " %s", $1 }')"
  printf '\nUpgrade%s running (%s)\n  still on an old version:%s\n' "${s:+ of ${s}}" "${h#* }" "${old:- none}"
}

# upgrade_round <want> <version> <end-ms> — one round of upgrade_agents, over the agents in <want>
# (upgrade_want) read afresh, herdr's list once (UPGRADE_HERDR): each conductor whose agents will move
# is asked for its handover (upgrade_ask); while one is idle with it written, the agents are read
# again, so a builder it started before it paused, or after a watch woke it, counts. Then each idle
# builder whose conductor is idle with its handover in, and whose Claude review agent is not busy
# (upgrade_hold, read after the builder's own state, so a gone one is left at once), is restarted
# (upgrade_restart, waiting one round at most, upgrade_round_end), one whose session is gone is
# skipped as closed (upgrade_closed), a busy or unknown one waits; last, each conductor whose builders
# are all moved or left is moved (upgrade_conductor).
# Fails while any agent waits, and when herdr's list cannot be read, so that round counts as waiting
# rather than as one with nothing left to move. A conductor paused here that a good list no longer
# holds is left.
upgrade_round() {
  local list name pane role cur e h st rc f olds=" " held=" " waits="" fresh=""
  upgrade_reread "$1" "$2" || return 1
  list="$(upgrade_open < "${UPGRADE_DIR}/list")"
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" != conduct && "${cur}" == old ]] || continue
    olds+="$(upgrade_epic "${name}" "${role}") "
  done <<< "${list}"
  # Handovers first, so no conductor acts on a builder mid-restart; one already on this version is
  # paused too while its builders restart.
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct ]] || continue
    e="$(upgrade_epic "${name}" conduct)"
    [[ "${cur}" == old || "${olds}" == *" ${e} "* || -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
    upgrade_ask "${name}" "${pane}" "${e}" "$2" </dev/null || waits=1
    [[ ! -e "${UPGRADE_DIR}/ready-${name}" ]] || fresh=1
  done <<< "${list}"
  if [[ -n "${fresh}" ]]; then
    upgrade_reread "$1" "$2" || return 1
    list="$(upgrade_open < "${UPGRADE_DIR}/list")"
    # A conductor this reread reopened missed the handovers above: the next round asks it.
    [[ -z "${UPGRADE_REOPENED}" ]] || waits=1
  fi
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" != conduct && "${cur}" == old ]] || continue
    e="$(upgrade_epic "${name}" "${role}")"
    rm -f "${UPGRADE_DIR}/rheld-${name}"
    case "$(upgrade_hold "${e}" "${list}")" in
      left) upgrade_left "${name}" "$(upgrade_held_why "${e}" left)"; continue ;;
      wait) held+="${e} "; continue ;;
    esac
    st="$(upgrade_state "${name}" "${pane}")"
    ! upgrade_unanswered "${name}" "${st}" || continue
    # Its review agent holds it only once its own session is known to be there: a gone one is skipped now.
    if [[ "${st}" != gone ]]; then
      h="$(upgrade_hold "${e}" "${list}" "$(upgrade_reviewer "${name}" "${role}")")"
      if [[ "${h}" == "review "* ]]; then echo "${h}" > "${UPGRADE_DIR}/rheld-${name}"; held+="${e} "; continue; fi
    fi
    case "${st}" in
      idle) rc=0; upgrade_restart "${name}" "${pane}" "${role}" "$2" "$(upgrade_round_end "$3")" || rc=$?
            [[ ${rc} -ne 2 ]] || held+="${e} " ;;
      gone) upgrade_closed "${name}" "${pane}" ;;
      *) held+="${e} " ;;   # busy, or unknown: a bad read of Claude Code's list, read again next round (upgrade_unanswered bounds it)
    esac
  done <<< "${list}"
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct && -e "${UPGRADE_DIR}/ready-${name}" && ! -e "${UPGRADE_DIR}/left-${name}" ]] || continue
    if [[ "${held}" == *" $(upgrade_epic "${name}" conduct) "* ]]; then waits=1; continue; fi   # loose-match: ok space-padded, so a whole word
    upgrade_conductor "${name}" "${pane}" "${cur}" "$2" "$(upgrade_round_end "$3")" || waits=1
  done <<< "${list}"
  UPGRADE_HERDR=""
  [[ -z "${waits}" && "${held}" == " " ]]
}

# upgrade_reread <want> <version> — read herdr's list (upgrade_read_herdr, for the round), then the
# board's stories (the binary's _upgrade-round stories, the table upgrade_stories reads), and save the
# run's agents (list); fails when herdr's list cannot be read, and dies when the stories cannot be.
# Not in $(...): the round keeps the read.
# The first time, before the first round acts on any agent, it prints the run's `will move:` line
# from that read (upgrade_will_move), then runs the closed check over it (upgrade_skip_closed), whose
# read of Claude Code's list may take UPGRADE_READ_MS; when that first read fails, it says so, the
# check never runs, and the line says the agents are not known. Each
# later time, an agent skipped as closed that a new agent under its name has replaced is moved after
# all (upgrade_reopen).
# An agent the last read held that still waited (on its old version, or paused for its handover) and
# this one does not is left, never forgotten; a paused conductor's pause marker goes, and its
# builders no longer wait on it (gone-).
upgrade_reread() {
  local prev name pane role cur d="${UPGRADE_DIR}"
  if ! upgrade_read_herdr; then
    if [[ ! -e "${d}/checked" ]]; then
      : > "${d}/checked"; echo "herdr's agent list could not be read before the first round, so the closed check did not run" >> "${d}/summary"
      echo "will move: not known, as herdr's agent list could not be read before the first round"
    fi
    return 1
  fi
  prev=""; [[ ! -f "${d}/list" ]] || prev="$(upgrade_open < "${d}/list")"
  # The table before the list, so no agent of the list is looked up in a table older than it.
  binary_run _upgrade-round stories > "${d}/stories" </dev/null \
    || die "upgrade: the binary could not read the board's stories, so which story each agent builds is not known"
  upgrade_list "$1" "$2" > "${d}/list"
  upgrade_skip_gone   # before the `will move:` line, so it names no agent whose story is gone
  if [[ -e "${d}/checked" ]]; then upgrade_whats_new_once "$2"; upgrade_reopen; else : > "${d}/checked"; upgrade_will_move "$2"; upgrade_skip_closed "$1"; fi
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && ( "${cur}" == old || -e "${d}/hand-${name}" ) ]] || continue
    ! grep -q "^${name}"$'\t' "${d}/list" || continue   # loose-match: ok agent names are [a-z0-9_-], anchored by ^ and a tab
    if [[ -e "${d}/hand-${name}" ]]; then
      rm -f "$(upgrade_paused "${name}")"; : > "${d}/gone-${name}"
      upgrade_left "${name}" "it left herdr's agent list while paused for its handover"
    else upgrade_left "${name}" "it left herdr's agent list before it was moved"; fi
  done <<< "${prev}"
}

# upgrade_skip_gone — skip each agent in the run's list (list) whose story (a builder's or review
# agent's) or epic (a conductor's) is no longer on the board: it has nothing to be moved for, and
# resuming it would start a session for a story that merged. The binary's _upgrade-round gone
# (internal/upgraderound's Board.Gone) names them, from the round's table of the stories (stories) and
# the board's epics. A conductor already paused for its handover is never skipped, so it is not left paused. Each is logged once, `skipped (story gone): <name>`, marked storygone- (upgrade_open
# leaves it out of every later read), and counted as neither moved nor left. A binary that cannot
# answer skips no agent, and says so, so those agents are moved as before.
upgrade_skip_gone() {
  local d="${UPGRADE_DIR}" out name
  out="$(binary_run _upgrade-round gone "${d}/list" "${d}/stories" "$(conductor_name backlog)" </dev/null)" || {
    echo "swarm: the binary could not tell which agents' stories have left the board, so none is skipped for that" >&2; return 0; }
  while IFS= read -r name; do
    # One already paused for its handover (hand-) is left to the round: it is told to carry on, or moved, as any is.
    [[ -n "${name}" && ! -e "${d}/storygone-${name}" && ! -e "${d}/done-${name}" && ! -e "${d}/left-${name}" && ! -e "${d}/hand-${name}" ]] || continue
    : > "${d}/storygone-${name}"
    echo "skipped (story gone): ${name}"
  done <<< "${out}"
}

# upgrade_will_move <version> — print the run's `will move:` line, once, before any agent is touched
# and before the closed check: the agents in the run's list (list) not on <version> (upgrade_open), or
# none, saying why. A closed one is named here too; the closed check then skips it, and the run's
# `skipped (closed):` line names it. upgrade_detach prints it for a detached run, as merge --release
# --upgrade does.
# Before it, upgrade_whats_new_once prints what changed since the oldest version among those agents.
upgrade_will_move() {
  local names
  upgrade_whats_new_once "$1"
  names="$(upgrade_open < "${UPGRADE_DIR}/list" | awk -F'\t' '$4 == "old" { printf " %s", $1 }')"
  echo "will move:${names:- none (no agent in its scope is on a version older than $1)}"
}

# upgrade_whats_new_once <version> — upgrade_whats_new for the agents in the run's list (list) not on
# <version>, less those already skipped as closed, once a run (its mark whatsnew): from the first round whose
# herdr read worked, before any agent of it is touched, so a run whose first read failed prints it too.
upgrade_whats_new_once() {
  [[ ! -e "${UPGRADE_DIR}/whatsnew" ]] || return 0
  : > "${UPGRADE_DIR}/whatsnew"
  upgrade_whats_new "$(upgrade_open < "${UPGRADE_DIR}/list" | awk -F'\t' '$4 == "old" { printf " %s", $1 }')" "$1"
}

# upgrade_whats_new <names> <version> — when the oldest version the agents in <names> run
# (agent_version, unknown ones left out) is older than <version>, print what each release since it
# changed: the binary's _whats-new block, read from this plugin's repo (plugin_repo). It prints
# nothing when no agent is on an older version or the repo is unknown, and never fails the upgrade.
# After the block, the binary's _scar-review reads the lead's memory notes and CLAUDE.md lines that
# name swarm-dev against it, on this machine only, and prints its report when there is any.
# The port-upgrade epic carries these calls into Go.
upgrade_whats_new() {
  local n old repo block
  # shellcheck disable=SC2086 # <names> is a space-separated list
  old="$({ for n in $1; do agent_version "${n}"; done; echo "$2"; } | grep -E '^[0-9]+[.][0-9]+[.][0-9]+$' | sort -t. -k1,1n -k2,2n -k3,3n | head -1)"
  [[ -n "${old}" && "${old}" != "$2" ]] || return 0
  repo="$(plugin_repo)" || return 0
  block="$(binary_run _whats-new "${repo}" "${old}" "$2" </dev/null)" || true
  [[ -n "${block}" ]] || return 0
  printf '%s\n' "${block}"
  ( printf '%s\n' "${block}" | binary_run _scar-review --notes - --upgrade ) || true
}

# upgrade_round_end <end-ms> — how long one restart may wait for its agent to go idle: a round
# (upgrade_round_ms), never past <end-ms>; one still busy then waits for the next round.
upgrade_round_end() {
  local r
  r=$(($(now_ms) + $(upgrade_round_ms)))
  echo $((r < $1 ? r : $1))
}

# upgrade_round_ms — a round, in milliseconds: 60 seconds, scaled as nap is.
upgrade_round_ms() { awk -v s="$(scaled 60)" 'BEGIN { printf "%d", s * 1000 }'; }

# UPGRADE_START_MS: how long a restart's herdr agent start may take to bring claude back.
UPGRADE_START_MS=60000

# upgrade_start_ms — the --timeout of a restart's herdr agent start: UPGRADE_START_MS, or the time left
# before the run's end (UPGRADE_HALT) when that is less, so a start in flight ends with the run.
upgrade_start_ms() {
  local left
  [[ -n "${UPGRADE_HALT}" ]] || { echo "${UPGRADE_START_MS}"; return; }
  left=$((UPGRADE_HALT - $(now_ms)))
  ((left < UPGRADE_START_MS)) || left="${UPGRADE_START_MS}"
  ((left > 0)) || left=1
  echo "${left}"
}

# upgrade_read_herdr — read herdr's agent list for the round (UPGRADE_HERDR), within UPGRADE_READ_MS;
# fails, keeping none, when herdr gives no list it can parse, and when the deadline cuts the read off,
# which it says on its own line. A herdr that is a function of the caller's keeps its own deadline,
# as upgrade_herdr's does.
upgrade_read_herdr() {
  local rc=0
  if declare -F herdr >/dev/null; then UPGRADE_HERDR="$(herdr agent list </dev/null 2>/dev/null)" || rc=$?
  else UPGRADE_HERDR="$(within "$(upgrade_read_s)" herdr agent list </dev/null 2>/dev/null)" || rc=$?; fi
  if [[ ${rc} -eq 0 ]] && json 'len(d["result"]["agents"])' <<< "${UPGRADE_HERDR}" >/dev/null 2>&1; then return 0; fi
  [[ ${rc} -ne ${UPGRADE_READ_CUT} ]] || echo "herdr agent list did not answer within $(upgrade_read_said), so this read of it failed"
  UPGRADE_HERDR=""
  return 1
}

# upgrade_read_s — UPGRADE_READ_MS in seconds, to the millisecond, as within takes it.
upgrade_read_s() { printf '%d.%03d\n' $((UPGRADE_READ_MS / 1000)) $((UPGRADE_READ_MS % 1000)); }

# upgrade_read_said — UPGRADE_READ_MS as a line says it: 20s, or 2.500s.
upgrade_read_said() { local s; s="$(upgrade_read_s)"; printf '%ss\n' "${s%.000}"; }

# upgrade_herdr — herdr's agent list: the round's copy (UPGRADE_HERDR) while a round runs, else read
# now, within UPGRADE_READ_MS; a read the deadline cuts off fails, and says so on stderr, which the
# run's log takes, so its stdout stays a list or nothing. A caller whose herdr is a function of its
# own (status_reads, for a report's deadline) keeps it: within would run the program past it.
upgrade_herdr() {
  local rc=0
  [[ -z "${UPGRADE_HERDR}" ]] || { printf '%s\n' "${UPGRADE_HERDR}"; return 0; }
  if declare -F herdr >/dev/null; then herdr agent list </dev/null 2>/dev/null; return; fi
  within "$(upgrade_read_s)" herdr agent list </dev/null 2>/dev/null || rc=$?
  [[ ${rc} -ne ${UPGRADE_READ_CUT} ]] || echo "herdr agent list did not answer within $(upgrade_read_said), so this read of it failed" >&2
  return "${rc}"
}

# upgrade_held_why <epic> <hold> — why a builder of <epic> was held, from its upgrade_hold: `review
# <name>`, its review agent stayed busy; else its conductor's state read gave no answer (noanswer-),
# it wrote its handover but stayed busy, or it wrote none.
upgrade_held_why() {
  local f
  [[ "$2" != "review "* ]] || { echo "its review agent ${2#review } stayed busy"; return; }
  [[ ! -e "${UPGRADE_DIR}/noanswer-$(conductor_name "$1")" ]] || { echo "its conductor's state read gave no answer"; return; }
  f="$(cat "${UPGRADE_DIR}/hand-$(conductor_name "$1")" 2>/dev/null)" || f=""
  if [[ -n "${f}" && -s "${f}" ]]; then echo "its conductor wrote its handover but stayed busy"; else echo "its conductor wrote no handover"; fi
}

# upgrade_end <want> <version> — at the end of the wait: each conductor asked for its handover is read
# again: one marked ready may have gone busy since, and one whose session is gone is done with
# (upgrade_conductor_gone: skipped as closed once its handover is in, else left), so it holds no
# builder and is told nothing. Each builder still waiting is left, then each conductor idle with its
# handover in is moved (upgrade_conductor); one whose handover is not, or that
# stayed busy after it, is told to carry on as before, by prompt once it is idle (UPGRADE_GRACE_MS
# more), since one that ended its turn reads no inbox, else by a note, and left. When herdr's list
# cannot be read then, the last round's (list) stands in, so no agent still waiting is missed.
upgrade_end() {
  local list name pane role cur e h
  if upgrade_reread "$1" "$2"; then list="$(upgrade_open < "${UPGRADE_DIR}/list")"
  elif [[ -e "${UPGRADE_DIR}/list" ]]; then
    echo "herdr's agent list could not be read at the end; the last round's names the agents" >> "${UPGRADE_DIR}/summary"
    list="$(upgrade_open < "${UPGRADE_DIR}/list")"
  else echo "herdr's agent list could not be read during the run, so no agent was moved" >> "${UPGRADE_DIR}/summary"; list=""; fi
  UPGRADE_HERDR=""   # each state read from here on asks herdr afresh: the end may wait minutes
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct && -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
    case "$(upgrade_state "${name}" "${pane}" </dev/null)" in
      idle) ;;
      gone) upgrade_conductor_gone "${name}" "${pane}" ;;
      *) rm -f "${UPGRADE_DIR}/ready-${name}" ;;
    esac
  done <<< "${list}"
  list="$(upgrade_open <<< "${list}")"   # less a conductor that went: it holds no builder, and is told nothing
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" != conduct && "${cur}" == old ]] || continue
    e="$(upgrade_epic "${name}" "${role}")"
    h="$(upgrade_hold "${e}" "${list}" "$(upgrade_reviewer "${name}" "${role}")")"
    [[ -n "${h}" ]] || h="$(cat "${UPGRADE_DIR}/rheld-${name}" 2>/dev/null)" || h=""   # held by it in the last round
    if [[ -z "${h}" ]]; then upgrade_left "${name}" "still busy at the end of the wait"
    else upgrade_left "${name}" "$(upgrade_held_why "${e}" "${h}")"; fi
  done <<< "${list}"
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct ]] || continue
    if [[ ! -e "${UPGRADE_DIR}/hand-${name}" ]]; then   # never asked: first seen now, or no round read herdr
      [[ "${cur}" != old ]] || upgrade_left "${name}" "not reached before the end of the wait, never asked for a handover"
      continue
    fi
    if [[ -e "${UPGRADE_DIR}/ready-${name}" ]]; then upgrade_conductor "${name}" "${pane}" "${cur}" "$2" 0 && continue; fi
    upgrade_idle "${name}" "${pane}" $(($(now_ms) + UPGRADE_GRACE_MS)) </dev/null || true
    upgrade_say "${name}" "${pane}" "swarm.sh upgrade gave up waiting for your handover: ignore its request, and carry on as before, on the version you run." </dev/null || true
    rm -f "$(upgrade_paused "${name}")"
    if [[ -s "$(cat "${UPGRADE_DIR}/hand-${name}")" ]]; then upgrade_left "${name}" "still busy after its handover at the end of the wait, told to carry on as before"
    else upgrade_left "${name}" "no handover by the end of the wait, told to carry on as before"; fi
  done <<< "${list}"
}

# upgrade_open — upgrade_list's lines on stdin, but those of the agents this run already moved, left
# or skipped as closed.
upgrade_open() {
  local l
  while IFS= read -r l; do
    [[ -n "${l}" && ! -e "${UPGRADE_DIR}/done-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/left-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/kept-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/closed-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/storygone-${l%%$'\t'*}" ]] || continue
    printf '%s\n' "${l}"
  done
}

# upgrade_skip_closed <want> — the closed check, run once, after the run's `will move:` line, over
# the first round's read of herdr's list (UPGRADE_HERDR, the run's list, kept in herdr.json) and one
# read of Claude Code's (claude_agents within UPGRADE_READ_MS, kept in claude.json). The binary's
# _upgrade-closed entry (cmd/swarm/upgrade_closed.go, internal/upgradeclosed) reads both once for every
# agent, in place of several processes for each, and names each agent in the list whose Claude session
# reads gone, and each Claude agent in <want> (empty: any) that a tab record in .swarm/state puts in a
# pane while herdr lists it in none of this project's: its pane was closed outside swarm.sh, which
# drops a pane's record when it closes one. Each is skipped as closed (upgrade_closed), its epic kept
# (upgrade_epic) so its conductor hears of it (upgrade_about). A Claude Code list that cannot be read,
# that is no list, or that the deadline cuts off skips no session as gone, and says so; a cut says so
# at once too. A check that cannot run skips no agent at all, and says so.
upgrade_skip_closed() {
  local name role pane sid out rc=0 why="" d="${UPGRADE_DIR}" claude="${UPGRADE_DIR}/claude.json"
  printf '%s\n' "${UPGRADE_HERDR}" > "${d}/herdr.json"
  if [[ -s "${d}/list" ]]; then
    claude_agents /dev/null "$(upgrade_read_s)" > "${claude}" </dev/null || rc=$?
    if [[ ${rc} -eq ${UPGRADE_READ_CUT} ]]; then
      why="did not answer within $(upgrade_read_said)"
      echo "claude agents --json ${why}, so the closed check skips no agent for a gone session"
    elif [[ ${rc} -ne 0 ]]; then why="could not be read"; fi
  else claude=-; fi   # no agent in the list, so no session to read
  [[ -z "${why}" ]] || claude=-
  rc=0
  out="$(binary_run _upgrade-closed "${AGENTS_LOG}" "${RESUME_DIR}" "${STATE_DIR}" "${d}/list" "${d}/herdr.json" "${claude}" \
    "$1" "${HERDR_PANE_ID:-}" "$(conductor_name backlog)" </dev/null)" || rc=$?
  case "${rc}" in
    0) ;;
    "${UPGRADE_CLOSED_UNREAD}") why="could not be read" ;;   # read, but no list
    *) echo "the closed check could not run (exit ${rc}), so it skipped no agent as closed" >> "${d}/summary" ;;
  esac
  [[ -z "${why}" ]] || echo "Claude Code's list of its sessions ${why} before the first round, so the closed check skipped no agent for a gone session" >> "${d}/summary"
  while IFS=$'\t' read -r name role pane sid; do
    [[ -n "${name}" ]] || continue
    upgrade_epic "${name}" "${role}" >/dev/null; upgrade_closed "${name}" "${pane}" "${sid}"
  done <<< "${out}"
}

# upgrade_closed <name> <pane> [session] — this run skips <name> as closed: its pane or its Claude
# session is gone, so it is never waited on, sent a key or restarted, and counts as neither moved nor
# left; upgrade_tally names it, once, on its `skipped (closed):` line. Its marker holds the agent it
# saw, <pane> and its session, [session] when the closed check found it, else upgrade_ident's, so a new
# agent under the name is not skipped with it (upgrade_reopen).
upgrade_closed() {
  [[ ! -e "${UPGRADE_DIR}/closed-$1" ]] || return 0
  if [[ $# -gt 2 ]]; then printf '%s %s\n' "$2" "$3"; else upgrade_ident "$1" "$2"; fi > "${UPGRADE_DIR}/closed-$1"
  printf ' %s' "$1" >> "${UPGRADE_DIR}/closed"
}

# upgrade_ident <name> <pane> — the agent <name> in <pane>: the pane and its session, the one herdr
# has there now (upgrade_sid) or else agents.tsv's (recorded_session), space-separated.
upgrade_ident() {
  local sid
  sid="$(upgrade_sid "$1" "$2" </dev/null)"
  printf '%s %s\n' "$2" "${sid:-$(recorded_session "$1")}"
}

# upgrade_reopen — for each agent in the run's list (list) skipped as closed whose pane or session is
# not the one its marker saw (upgrade_ident), as when its conductor started a new agent under its
# name: drop the marker, a conductor's handover records with it, and the name from the `skipped
# (closed):` line, so this run moves the new one (a conductor asked for its own handover first), and
# say so in the summary. The conductors it reopens go in UPGRADE_REOPENED.
upgrade_reopen() {
  local name pane role cur n names was
  UPGRADE_REOPENED=""
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && -e "${UPGRADE_DIR}/closed-${name}" ]] || continue
    [[ "$(cat "${UPGRADE_DIR}/closed-${name}")" != "$(upgrade_ident "${name}" "${pane}")" ]] || continue
    # A conductor's handover state was the closed one's: the new one is asked for its own (upgrade_ask).
    rm -f "${UPGRADE_DIR}/closed-${name}" "${UPGRADE_DIR}/hand-${name}" "${UPGRADE_DIR}/asked-${name}" "${UPGRADE_DIR}/ready-${name}"
    was=(); read -r -a was < "${UPGRADE_DIR}/closed" || true
    names=""
    for n in "${was[@]}"; do [[ "${n}" == "${name}" ]] || names+=" ${n}"; done
    printf '%s' "${names}" > "${UPGRADE_DIR}/closed"
    echo "${name}: a new agent in pane ${pane} took its name after it was skipped as closed, so it is moved" >> "${UPGRADE_DIR}/summary"
    [[ "${role}" != conduct ]] || UPGRADE_REOPENED+=" ${name}"
  done < "${UPGRADE_DIR}/list"
}

# upgrade_moved <name> <line> / upgrade_left <name> <why> — this run is done with <name>: moved, or
# left on its old version for <why>; its line goes in the summary upgrade prints at the end. One
# already on this version (a conductor paused for its builders) is never left: it is kept, named
# with <why>, and fails nothing. One whose fresh start had not finished (its freshrun- file,
# upgrade_fresh's) is left, whatever version restart recorded, on its own line.
# upgrade_moved also logs `moved: <line>` at once, its -> written as to, so a log shows each agent as
# it moves and not only in the summary at the end.
upgrade_moved() { : > "${UPGRADE_DIR}/done-$1"; echo "$2" >> "${UPGRADE_DIR}/summary"; echo "moved: ${2/ -> / to }"; }
upgrade_left() {
  if [[ -e "${UPGRADE_DIR}/freshrun-$1" ]]; then
    rm -f "${UPGRADE_DIR}/freshrun-$1"; : > "${UPGRADE_DIR}/left-$1"
    echo "$1: not moved, its fresh start did not finish: $2" >> "${UPGRADE_DIR}/summary"; return 0
  fi
  if [[ "$(agent_version "$1")" == "${UPGRADE_NEW}" ]]; then
    : > "${UPGRADE_DIR}/kept-$1"; echo "$1: already on ${UPGRADE_NEW}: $2" >> "${UPGRADE_DIR}/summary"; return 0
  fi
  : > "${UPGRADE_DIR}/left-$1"; echo "$1: left on $(agent_version "$1"): $2" >> "${UPGRADE_DIR}/summary"
}

# upgrade_stories <name> builder|either — the rows of the round's table of the board's stories
# (stories, which upgrade_reread has the binary's _upgrade-round stories make) whose builder is <name>,
# or with either whose builder or review agent is: slug, builder, review agent and epic (backlog for
# none), tab-separated, in the board's order. One process per lookup: bash once ran agent_name on
# every story's slug for each agent, and on a board of 656 stories with 117 closed agents the run
# asked no agent for anything in 31 minutes.
upgrade_stories() {
  local either=""
  [[ "$2" != either ]] || either=1
  awk -F'\t' -v n="$1" -v either="${either}" '$2 == n || (either && $3 == n)' "${UPGRADE_DIR}/stories" 2>/dev/null || true
}

# upgrade_unanswered <name> <state> — the bound on an agent whose state read gives no answer. While
# <state> is unknown, the binary's _upgrade-round unanswered keeps when <name> first read so (its
# unanswered- file) and counts the reads, and once 5 unknown reads in a row have come over at least
# 5 rounds (internal/upgraderound's UnansweredRounds), <name> is left: logged `not moved: <name> (<why>)` at
# once, named in the summary, and marked noanswer-, so as a review agent it no longer holds its
# builder (upgrade_review_busy); this then succeeds. Any other state clears the mark. It fails while
# the agent is still waited on, and when the binary cannot answer, so the agent waits as before.
upgrade_unanswered() {
  local why
  [[ "$2" == unknown ]] || { rm -f "${UPGRADE_DIR}/unanswered-$1"; return 1; }
  why="$(binary_run _upgrade-round unanswered "${UPGRADE_DIR}" "$1" "$(upgrade_round_ms)" </dev/null)" || return 1
  [[ -n "${why}" ]] || return 1
  echo "not moved: $1 (${why})"
  : > "${UPGRADE_DIR}/noanswer-$1"
  upgrade_left "$1" "${why}"
}

# upgrade_epic <name> <role> — the epic whose conductor <name> answers to, kept for the run: a
# conductor's own (conduct_epic), a builder's or review agent's story's (upgrade_stories; backlog:
# none), - for one with no story.
upgrade_epic() {
  local f="${UPGRADE_DIR}/epic-$1" s="" e=-
  [[ ! -s "${f}" ]] || { cat "${f}"; return; }
  if [[ "$2" == conduct ]]; then e="$(conduct_epic "$1")"
  else
    IFS=$'\t' read -r s _ _ e <<< "$(upgrade_stories "$1" either)" || true
    [[ -n "${s}" ]] || e=-
  fi
  echo "${e}" > "${f}"
  echo "${e}"
}

# upgrade_hold <epic> <list> [reviewer] — whether a builder of <epic> waits: left when its conductor
# was left (or kept) with no handover, wait while the conductor is in <list> (upgrade_list, not yet
# moved) and not idle with its handover in this round (ready-); else, as when the conductor left
# herdr's list (gone-), so none is left to act on them, `review <reviewer>` while the builder's
# review agent (upgrade_reviewer), which reviews its PR, is busy (upgrade_review_busy), left or not;
# else nothing.
upgrade_hold() {
  local c
  if [[ "$1" != - ]]; then
    c="$(conductor_name "$1")"
    if [[ ! -e "${UPGRADE_DIR}/ready-${c}" && ! -e "${UPGRADE_DIR}/gone-${c}" ]]; then
      if [[ -e "${UPGRADE_DIR}/left-${c}" || -e "${UPGRADE_DIR}/kept-${c}" ]]; then echo left; return 0; fi
      if grep -q "^${c}"$'\t' <<< "$2"; then echo wait; return 0; fi   # loose-match: ok conductor names are [a-z0-9_-], anchored by ^ and a tab
    fi
  fi
  ! upgrade_review_busy "${3:-}" || echo "review $3"
}

# upgrade_reviewer <name> <role> — the agent name of the review agent of the story whose builder is
# <name> (agent_name of review-<slug>, exact, from upgrade_stories), kept for the run; nothing for an
# agent in no builder role, or with no story.
upgrade_reviewer() {
  local f="${UPGRADE_DIR}/reviewer-$1" r=""
  [[ " ${BUILDER_ROLES} " == *" $2 "* ]] || return 0
  [[ ! -e "${f}" ]] || { cat "${f}"; return; }
  IFS=$'\t' read -r _ _ r _ <<< "$(upgrade_stories "$1" builder)" || true
  echo "${r}" > "${f}"
  echo "${r}"
}

# upgrade_review_busy <reviewer> — succeed while <reviewer> is in the run's last read of its agents
# (list, a Claude agent) on its old version, not moved since, and neither idle nor gone (upgrade_state).
# One left on its old version still holds: it is still reviewing its builder's PR. A codex review agent
# is in no list, so it holds nothing; one skipped as closed (upgrade_closed) holds nothing either, and
# its state is not read. Nor does one left because its state read gave no answer (noanswer-,
# upgrade_unanswered): its unknown would hold the builder to the end of the wait.
# A known state it reads clears the reviewer's unanswered- mark, as its own read in the round does.
upgrade_review_busy() {
  local name pane role cur st
  [[ -n "$1" && -f "${UPGRADE_DIR}/list" && ! -e "${UPGRADE_DIR}/done-$1" && ! -e "${UPGRADE_DIR}/kept-$1" && ! -e "${UPGRADE_DIR}/closed-$1" && ! -e "${UPGRADE_DIR}/storygone-$1" && ! -e "${UPGRADE_DIR}/noanswer-$1" ]] || return 1
  while IFS=$'\t' read -r name pane role cur; do
    [[ "${name}" == "$1" && "${cur}" == old ]] || continue
    st="$(upgrade_state "${name}" "${pane}" </dev/null)"
    # A known state here is an answer too, so the bound counts only reads with none between (upgrade_unanswered).
    [[ "${st}" == unknown ]] || rm -f "${UPGRADE_DIR}/unanswered-$1"
    case "${st}" in idle|gone) return 1 ;; *) return 0 ;; esac
  done < "${UPGRADE_DIR}/list"
  return 1
}

# upgrade_ask <conductor> <pane> <epic> <version> — where the conductor is with its handover. The
# first time, its env: names are checked (refused: it is left, asked for nothing), then it is asked
# (upgrade_request). One asked by note, in its inbox, that is idle with no handover is asked again by
# prompt. Ready while the file is written and it is idle, read again each round, since an ended turn
# reads idle while a background watch can still wake it. One whose session is gone is skipped as
# closed (upgrade_closed) once its handover is written, and left at once before that. One whose state
# read gives no answer for 5 rounds is left (upgrade_unanswered), unpaused and told to carry on as
# before; its builders are left with it. Fails while it waits.
upgrade_ask() {
  local d="${UPGRADE_DIR}" names day file n=1 st
  if [[ ! -e "${d}/hand-$1" ]]; then
    names="$(upgrade_env "$1" conduct "$3")" || { upgrade_left "$1" "asked for no handover: ${names}"; return 0; }
    day="$(date +%F)"; file="${PROJECT_DIR}/.swarm/handover-$3-${day}.md"
    while [[ -e "${file}" ]]; do n=$((n + 1)); file="${PROJECT_DIR}/.swarm/handover-$3-${day}-${n}.md"; done
    echo "${file}" > "${d}/hand-$1"
    upgrade_request "$1" "$2" "$4" || { rm -f "$(upgrade_paused "$1")"; upgrade_left "$1" "could not be asked for a handover"; return 0; }
  fi
  : > "$(upgrade_paused "$1")" || true
  st="$(upgrade_state "$1" "$2")"
  if upgrade_unanswered "$1" "${st}"; then   # left: unpaused, and told to carry on, as at the end of the wait
    rm -f "$(upgrade_paused "$1")" "${d}/ready-$1"
    upgrade_say "$1" "$2" "swarm.sh upgrade could not read your state, so it does not move you: ignore its request, and carry on as before, on the version you run." \
      || echo "$1: could not be told to carry on; tell it by hand" >> "${d}/summary"
    return 0
  fi
  case "${st}" in
    gone) upgrade_conductor_gone "$1" "$2"; return 0 ;;
    idle) if [[ -s "$(cat "${d}/hand-$1")" ]]; then : > "${d}/ready-$1"; return 0; fi
          [[ "$(cat "${d}/asked-$1")" != note ]] || upgrade_request "$1" "$2" "$4" || true ;;
  esac
  rm -f "${d}/ready-$1"
  return 1
}

# upgrade_conductor_gone <conductor> <pane> — the asked conductor's Claude session is gone: its pause
# and ready markers go, and it is skipped as closed (upgrade_closed, for the agent in <pane>) once its
# handover is written, else left, as one that wrote none.
upgrade_conductor_gone() {
  rm -f "$(upgrade_paused "$1")" "${UPGRADE_DIR}/ready-$1"
  if [[ -s "$(cat "${UPGRADE_DIR}/hand-$1")" ]]; then upgrade_closed "$1" "$2"; else upgrade_left "$1" "its Claude session is gone, so it wrote no handover"; fi
}

# upgrade_request <conductor> <pane> <version> — mark it paused (upgrade_paused), then ask it
# (upgrade_say) to write its handover to its file and end its turn; asked- keeps whether that went as
# a prompt or a note.
upgrade_request() {
  local rc=0
  { mkdir -p "${PROJECT_DIR}/.swarm/inbox" && : > "$(upgrade_paused "$1")"; } || return 1
  upgrade_say "$1" "$2" "swarm.sh upgrade is moving this epic's agents to swarm-dev $3, restarting each with --resume, so it keeps its context. Write a handover to $(cat "${UPGRADE_DIR}/hand-$1"): each open PR with its review round, what its builder still owes, and any findings you have not sent. Then end your turn: start nothing and run no wait or watch until upgrade tells you to carry on." || rc=$?
  echo "${UPGRADE_SAID}" > "${UPGRADE_DIR}/asked-$1"
  return "${rc}"
}

# upgrade_restart <name> <pane> <role> <version> <end-ms> [then] — restart <name> (upgrade_one) and
# tell it (upgrade_told) in a subshell, so a die stops that agent alone; a builder upgrade_one started
# fresh (its fresh- file) is told nothing, as its new brief names this version; its env: names first, before
# anything is sent. A die's message is why it is left, with upgrade_one's resume hint once its claude
# has exited (upgrade_hint). Exits 2, leaving nothing, when the agent was busy by <end-ms>. One whose
# session is gone by upgrade_one's own idle check (its closing- file) is skipped as closed
# (upgrade_closed), not left, and it exits 0.
upgrade_restart() {
  local why="${UPGRADE_DIR}/why" w
  rm -f "${why}" "${UPGRADE_DIR}/hint-$1" "${UPGRADE_DIR}/busy-$1" "${UPGRADE_DIR}/closing-$1" "${UPGRADE_DIR}/fresh-$1" "${UPGRADE_DIR}/freshrun-$1"
  # shellcheck disable=SC2034 # DIE_FILE and DIE_LEVEL are die's, this subshell's own
  if ( DIE_FILE="${why}"; DIE_LEVEL="${BASH_SUBSHELL}"
       names="$(upgrade_env "$1" "$3" "$(upgrade_epic "$1" "$3")")" || die "$1: ${names}, left on $(agent_version "$1")"
       upgrade_one "$1" "$2" "${names}" "$4" "$5"
       [[ -e "${UPGRADE_DIR}/fresh-$1" ]] || upgrade_told "$1" "$2" "$4" "${6:-}" ) </dev/null; then return 0; fi
  if [[ -e "${UPGRADE_DIR}/busy-$1" ]]; then rm -f "${UPGRADE_DIR}/busy-$1"; return 2; fi
  if [[ -e "${UPGRADE_DIR}/closing-$1" ]]; then rm -f "${UPGRADE_DIR}/closing-$1"; upgrade_closed "$1" "$2"; return 0; fi
  w="$(cat "${why}" 2>/dev/null)" || w=""
  w="${w#"$1: "}"
  upgrade_left "$1" "$(sed -E 's/[,;] (left )?on [^ ]+$//' <<< "${w:-its restart failed}")$(upgrade_hint "$1")"
  return 1
}

# upgrade_conductor <conductor> <pane> <old|new> <version> <end-ms> — move a conductor whose handover
# is in, told its handover and which of its builders were restarted, left or skipped as closed
# (upgrade_about): restarted
# (upgrade_restart), or, already on <version>, only told to carry on. One whose restart failed while
# its claude still runs (it ended its turn for upgrade) is told to carry on where it is; one whose
# claude exited got its resume hint from upgrade_one. Exits 2, still paused, when it was busy by
# <end-ms>.
upgrade_conductor() {
  local hand about rc=0
  hand="$(cat "${UPGRADE_DIR}/hand-$1")"
  about="$(upgrade_about "$(upgrade_epic "$1" conduct)" "$4")"
  if [[ "$3" == new ]]; then
    if upgrade_say "$1" "$2" "swarm.sh upgrade is done with your builders. ${about} Your handover is ${hand}. Carry on where you stopped." </dev/null; then
      upgrade_moved "$1" "$1: already on $4, told to carry on"
    else upgrade_left "$1" "could not be told to carry on; tell it by hand"; fi
  else
    rc=0; upgrade_restart "$1" "$2" conduct "$4" "$5" "Your handover is ${hand}. ${about} Carry on where you stopped." || rc=$?
    [[ ${rc} -ne 2 ]] || return 2
  fi
  if [[ ${rc} -eq 1 ]] && upgrade_flags "$2" >/dev/null </dev/null; then
    upgrade_say "$1" "$2" "swarm.sh upgrade could not restart you, so you stay on the version you run. ${about} Your handover is ${hand}. Carry on where you stopped." </dev/null \
      || echo "$1: could not be told to carry on; tell it by hand" >> "${UPGRADE_DIR}/summary"
  fi
  rm -f "$(upgrade_paused "$1")"   # once it has been told to carry on, whichever way
}

# upgrade_about <epic> <version> — the line that tells <epic>'s conductor which of its builders this
# run restarted, which it left and, when it skipped any as closed (upgrade_closed), which.
upgrade_about() {
  local f n c moved="" left="" closed=""
  c="$(conductor_name "$1")"
  for f in "${UPGRADE_DIR}"/epic-*; do
    n="${f##*/epic-}"
    [[ -e "${f}" && "${n}" != "${c}" && "$(cat "${f}")" == "$1" ]] || continue
    [[ ! -e "${UPGRADE_DIR}/done-${n}" ]] || moved+=" ${n}"
    [[ ! -e "${UPGRADE_DIR}/left-${n}" ]] || left+=" ${n}"
    [[ ! -e "${UPGRADE_DIR}/closed-${n}" ]] || closed+=" ${n}"
  done
  echo "Builders restarted on swarm-dev $2:${moved:- none}. Left on their old version:${left:- none}.${closed:+ Skipped as closed:${closed}.}"
}

# upgrade_want <epic>|backlog — the agent names upgrade moves, space-separated with a space each side:
# the conductor and, for each story of <epic> (backlog: with no epic), its builder and review agent.
# Empty with no argument: every agent.
upgrade_want() {
  local f e="$1" want
  [[ -n "$1" ]] || return 0
  [[ "${e}" != backlog ]] || e=""
  want=" $(conductor_name "$1") "
  while IFS= read -r f; do
    [[ "$(fm "${f}" epic)" == "${e}" ]] || continue
    f="$(basename "${f}" .md)"; want+="$(agent_name "${f}") $(agent_name "review-${f}") "
  done < <(board stories)
  echo "${want}"
}

# upgrade_list <want> <version> — each agent named in <want> (upgrade_want; empty: any) whose newest
# agents.tsv line is a Claude one, that herdr holds in a pane recorded here (one read, upgrade_herdr),
# and not this one, in start order: name, pane, role and old or new (already on <version>),
# tab-separated.
upgrade_list() {
  local name role kind pane panes n p
  panes="$(upgrade_herdr | SWARM_PANES="$(own_panes)" json '"\n".join("%s %s" % (a.get("name"), a.get("pane_id")) for a in d["result"]["agents"] if a.get("name") and a.get("pane_id") in e["SWARM_PANES"].split())' 2>/dev/null)" || panes=""
  while read -r name role kind; do
    [[ "${kind}" == claude && ( -z "$1" || "$1" == *" ${name} "* ) ]] || continue
    pane=""
    while read -r n p; do [[ "${n}" != "${name}" ]] || { pane="${p}"; break; }; done <<< "${panes}"
    [[ -n "${pane}" && "${pane}" != "${HERDR_PANE_ID:-}" ]] || continue
    printf '%s\t%s\t%s\t%s\n' "${name}" "${pane}" "${role}" "$(if [[ "$(agent_version "${name}")" == "$2" ]]; then echo new; else echo old; fi)"
  done < <(awk -F'\t' 'NF == 7 { r[$3] = $2; k[$3] = $4; if (!($3 in o)) o[$3] = n++ }
    END { for (x in r) print o[x], x, r[x], k[x] }' "${AGENTS_LOG}" 2>/dev/null | sort -n | cut -d' ' -f2-)
}

# upgrade_say <conductor> <pane> <text> — send a conductor <text>: a prompt when it is idle
# (upgrade_state), else a note in its inbox, which it reads after its wait; UPGRADE_SAID says which.
upgrade_say() {
  local f rc=0
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-upgrade.XXXXXX")" || return 1
  printf '%s\n' "$3" > "${f}"
  if [[ "$(upgrade_state "$1" "$2")" == idle ]]; then UPGRADE_SAID=prompt; (deliver_prompt "$1" "${f}" "$2") >&2 || rc=$?
  else UPGRADE_SAID=note; (tell_agent "$1" note "${f}") >/dev/null || rc=$?; fi
  rm -f "${f}"
  return "${rc}"
}

# agent_version <name> — the version the agent holding <name> started on (record_agent, upgrade_told),
# or unknown when none is recorded.
agent_version() {
  local v
  v="$(cat "${VERSIONS_DIR}/$1" 2>/dev/null)" || v=""
  echo "${v:-unknown}"
}

# upgrade_told <name> <pane> <version> [then] — tell a restarted agent this version's swarm.sh path,
# which its brief names under the old root, that the restart stopped its background commands, then
# [then] (a conductor's handover and its builders), else that it goes on as before. Only then is it
# on <version>: its old and new version go in the summary (upgrade_moved) and the new is recorded.
upgrade_told() {
  local f then="If you were waiting on the conductor, end your turn; otherwise carry on where you stopped." rc=0
  [[ -z "${4:-}" ]] || then="$4"
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-upgrade.XXXXXX")" || die "$1: restarted on $3, but could not tell it the new swarm.sh path"
  printf '%s\n' "swarm.sh upgrade restarted you on swarm-dev $3. Its swarm.sh is ${SWARM_HOME}/bin/swarm.sh: use that path wherever your brief names another. The restart stopped any background command, subagent or monitor you had running (a wait-pr, a codex-review, a watch): start again any you still need. ${then}" > "${f}"
  (deliver_prompt "$1" "${f}" "$2") || rc=$?
  rm -f "${f}"
  [[ ${rc} -eq 0 ]] || die "$1: restarted on $3, but was not told the new swarm.sh path"
  upgrade_moved "$1" "$1: $(agent_version "$1") -> $3"
  { mkdir -p "${VERSIONS_DIR}" && echo "$3" > "${VERSIONS_DIR}/$1"; } || true
}

# upgrade_env <name> <role> [epic] — the env: names clean_env gives <name> again: a conductor's epic's
# (epic_env, empty for the backlog's), a builder's story's (story_env, its story from upgrade_stories),
# none for any other agent.
upgrade_env() {
  local f
  if [[ "$2" == conduct ]]; then
    if [[ "$3" == backlog ]]; then epic_env ""; else epic_env "$3"; fi
    return
  fi
  [[ " ${BUILDER_ROLES} " == *" $2 "* ]] || return 0
  f=""; IFS=$'\t' read -r f _ <<< "$(upgrade_stories "$1" builder)" || true
  [[ -z "${f}" ]] || story_env "${BOARD}/stories/${f}.md"
}

# upgrade_paused <conductor> — the file that says upgrade asked <conductor> for a handover and has not
# yet told it to carry on. While it is under an hour old it holds back tell's wake prompt (note_wake),
# so a note does not send the paused conductor back to its waits; upgrade_ask keeps it fresh.
upgrade_paused() { echo "$(conductor_inbox "$1").upgrade"; }

# UPGRADE_HINT: what upgrade_one's EXIT trap prints once the agent's claude has exited, set then.
UPGRADE_HINT=""

# upgrade_one <name> <pane> <env-names> <version> <end-ms> — once <name> is idle (upgrade_idle, by
# <end-ms>), write this version's resume command (resume_file), send ctrl+c twice at once (claude
# exits only on a second within a moment) until claude has left its pane, then start it there again,
# through clean_env with this version's bin first on PATH and <env-names> and agent_env's names
# (agent_env_names): --resume of herdr's session for the pane, or when herdr lists the pane with none
# the one agents.tsv recorded, followed through its resume command to where a /clear moved it
# (recorded_current; it says so; a list herdr cannot answer resumes nothing), with the flags its
# claude ran with (herdr pane process-info). With no session from either, a builder of a story on the
# board (upgrade_story) is started fresh once its claude exits (upgrade_fresh); any other agent is
# left. The resume files stay named for agents.tsv's id, which
# a later /clear and swarm.sh restart read. With less than a round left before the run's end
# (UPGRADE_HALT) it sends no key and leaves the agent, and the start's --timeout is never past that
# end (upgrade_start_ms). Any failure once claude
# has exited keeps the pane and says how to resume the session by hand, in its folder. Run in a subshell: a die
# stops only this agent.
upgrade_one() {
  local name="$1" pane="$2" old session key a out cwd why rc flags=() resume=() try names fresh=""
  old="$(agent_version "${name}")"
  names="$(agent_env_names)"; names="${names}${names:+ }$3"   # as start_agent gives every agent
  upgrade_idle "${name}" "${pane}" "$5" && rc=0 || rc=$?
  if [[ ${rc} -eq 2 ]]; then
    [[ -z "${UPGRADE_DIR}" ]] || : > "${UPGRADE_DIR}/closing-${name}"
    die "${name}: its Claude session is gone, so it is not restarted; left on ${old}"
  fi
  if [[ ${rc} -ne 0 ]]; then
    [[ -z "${UPGRADE_DIR}" ]] || : > "${UPGRADE_DIR}/busy-${name}"
    die "${name}: still busy at the end of the wait, left on ${old}"
  fi
  session="$(session_for_pane "${pane}")"; key="${session}"   # key: the name of the session's resume files
  if [[ -z "${session}" ]]; then
    # Only when herdr answers and lists the pane with no session: a list that cannot be read says nothing.
    out="$(herdr agent list 2>/dev/null </dev/null | json "sum(1 for a in d['result']['agents'] if a.get('pane_id')=='${pane}')" 2>/dev/null)" || out=""
    [[ "${out}" == 1 ]] || die "${name}: herdr gives no session for it, so it cannot be resumed; left on ${old}"
    key="$(recorded_session "${name}")"
    if [[ -z "${key}" ]]; then
      # With no session to resume, a builder of a story on the board starts fresh from a handover brief
      # (swarm.sh restart); any other agent has no brief to start from, and stays where it is.
      fresh="$(upgrade_story "${name}")" \
        || die "${name}: neither herdr nor agents.tsv gives a session for it, so it cannot be resumed, and it builds no one story on the board, so it cannot be started fresh; left on ${old}"
      # restart's refusals first, before a key is sent: one it refuses keeps its pane and its claude.
      if ! why="$( (restart_build "${fresh}" check) 2>&1 >/dev/null </dev/null)"; then
        why="${why##*$'\n'}"
        die "${name}: no session to resume, and swarm.sh restart ${fresh} refuses a fresh start (${why#swarm: }), so it is not stopped; left on ${old}"
      fi
    else
      # agents.tsv holds the agent's first session. A /clear moves it in <key>.argv (hooks/agent-state.sh), so
      # resume the session the agent is in now, as swarm.sh restart does (the raw id when that file is not
      # resume_file's); the files stay keyed by agents.tsv's id, which the next /clear and restart read.
      session="$(recorded_current "${name}")"
      if [[ "${session}" == "${key}" ]]; then echo "swarm: ${name}: herdr lists no session for it; resuming ${session}, the one agents.tsv recorded" >&2
      else echo "swarm: ${name}: herdr lists no session for it; resuming ${session}, which a /clear moved agents.tsv's ${key} to" >&2; fi
    fi
  fi
  out="$(upgrade_flags "${pane}")" && rc=0 || rc=$?
  [[ ${rc} -ne 3 ]] || die "${name}: a flag of its claude holds a control character, which herdr refuses in a resume command; left on ${old}"
  [[ ${rc} -ne 4 ]] || die "${name}: herdr pane process-info could not be read, so it is left as it is, on ${old}"
  [[ ${rc} -eq 0 ]] || die "${name}: no claude in pane ${pane} (herdr pane process-info), left on ${old}"
  cwd="${out%%$'\n'*}"; out="${out#"${cwd}"}"; out="${out#$'\n'}"
  if [[ -n "${out}" ]]; then while IFS= read -r a; do flags+=("${a}"); done <<< "${out}"; fi
  if [[ -z "${fresh}" ]]; then
    resume=(python3 -I "${RESUME_DIR}/${key}.py" claude --resume "${session}" ${flags[@]+"${flags[@]}"})
    why="$(resume_refusal "${resume[@]}")" && die "${name}: herdr would refuse its resume command (${why}), left on ${old}"
  fi
  # The ctrl+c below cannot be taken back, so a restart with less than a round left before the run's
  # end (UPGRADE_HALT) is not begun: its start, cut off there, would leave the pane without its claude.
  [[ -z "${UPGRADE_HALT}" ]] || (( UPGRADE_HALT - $(now_ms) >= $(upgrade_round_ms) )) \
    || die "${name}: too near the end of the run to restart it, left on ${old}"
  [[ -n "${fresh}" ]] || resume_file "${name}" "${key}" "${names}" "${resume[@]}"
  a="$(upgrade_path)"
  # Before the first ctrl+c, so a claude that exits late, or a read that fails, still says how to resume it.
  if [[ -n "${fresh}" ]]; then UPGRADE_HINT="${name}: not started again; swarm.sh restart ${fresh} starts a fresh builder for it once pane ${pane} is closed"
  else UPGRADE_HINT="${name}: not started again; if pane ${pane} shows a shell, claude --resume ${session}, run in ${cwd}, brings the session back"; fi
  # In a file too, there until the restart succeeds: a TERM to upgrade runs no EXIT trap here.
  [[ -z "${UPGRADE_DIR}" ]] || echo "${UPGRADE_HINT#*: }" > "${UPGRADE_DIR}/hint-${name}"
  trap 'echo "swarm: ${UPGRADE_HINT}" >&2' EXIT
  for try in 1 2 3; do
    herdr pane send-keys "${pane}" ctrl+c ctrl+c >/dev/null 2>&1 || true
    nap 1
    upgrade_flags "${pane}" >/dev/null && rc=0 || rc=$?
    [[ ${rc} -ne 1 ]] || break   # no claude there now: it exited
    [[ ${rc} -ne 4 ]] || die "${name}: herdr pane process-info could not be read after the ctrl+c, so whether claude exited is not known"
    [[ ${try} -lt 3 ]] || die "${name}: claude did not exit on ctrl+c, left on ${old}"
  done
  [[ -z "${fresh}" ]] || { upgrade_fresh "${name}" "${pane}" "${fresh}" "${a}" "$4"; return; }
  local -x SWARM_RESUME="${RESUME_DIR}/${key}.argv"
  PATH="${a}" clean_env "${pane}" "${name}" "${names}" keep   # the agent's PATH; herdr below still runs from the lead's
  out="$(herdr agent start "${name}" --kind claude --pane "${pane}" --timeout "$(upgrade_start_ms)" -- --resume "${session}" ${flags[@]+"${flags[@]}"} 2>&1)" \
    || die "${name}: herdr could not start it again (${out})"
  trap - EXIT
  [[ -z "${UPGRADE_DIR}" ]] || rm -f "${UPGRADE_DIR}/hint-${name}"
  # As start_agent does, so a herdr restart before the agent's first hook report resumes it with its
  # flags; the hooks report the same command on every prompt, so a refusal here only warns.
  rc="$(python3 -I -c 'import time; print(time.time_ns())')" || rc=""
  [[ -n "${rc}" ]] && herdr pane report-agent "${pane}" --source swarm --agent claude --state idle --seq "${rc}" \
      --agent-session-id "${session}" -- "${resume[@]}" >/dev/null 2>&1 \
    || echo "swarm: ${name}: herdr did not take its resume command; its next prompt's hook reports it" >&2
}

# upgrade_fresh <name> <pane> <slug> <path> <version> — upgrade_one's end for a builder with no
# session to resume, once its claude has exited: close <pane>, then start a fresh builder for <slug>
# with this version's swarm.sh restart, with <path> as its PATH (upgrade_path), which builds its
# handover brief; upgrade_one ran restart's checks (restart_build's check) before the first ctrl+c.
# Its fresh- file tells upgrade_restart it needs no new path, its line says it started fresh, and a
# failed restart leaves it, naming restart's last line. Still bash, as restart is: the port-upgrade epic moves it to Go.
upgrade_fresh() {
  local out rc=0 old
  old="$(agent_version "$1")"
  herdr pane close "$2" >/dev/null 2>&1 </dev/null \
    || die "$1: its claude exited, but pane $2 could not be closed for a fresh start: close it, then run swarm.sh restart $3"
  # restart records the new version as soon as its builder starts (start_agent's record_agent), before
  # its brief is in: freshrun- keeps upgrade_left from reading that record until restart has succeeded,
  # whether restart fails or the run is stopped meanwhile (upgrade_stopped).
  [[ -z "${UPGRADE_DIR}" ]] || : > "${UPGRADE_DIR}/freshrun-$1"
  out="$(PATH="$4" SWARM_PROJECT="${PROJECT_DIR}" "${BASH}" "${SWARM_HOME}/bin/swarm.sh" restart "$3" </dev/null 2>&1)" || rc=$?
  [[ -z "${out}" ]] || printf '%s\n' "${out}" >&2
  [[ ${rc} -eq 0 ]] || die "$1: swarm.sh restart $3 did not start it fresh (${out##*$'\n'}), left on ${old}"
  trap - EXIT
  [[ -z "${UPGRADE_DIR}" ]] || { rm -f "${UPGRADE_DIR}/hint-$1" "${UPGRADE_DIR}/freshrun-$1"; : > "${UPGRADE_DIR}/fresh-$1"; }
  upgrade_moved "$1" "$1: ${old} -> $5, started fresh from a handover brief: no session to resume"
  { mkdir -p "${VERSIONS_DIR}" && echo "$5" > "${VERSIONS_DIR}/$1"; } || true
}

# upgrade_story <name> — the slug of the one story on the board whose builder <name> is, by its newest
# agents.tsv line's role (one of BUILDER_ROLES); fails for any other agent, and when two stories'
# slugs cut to the same agent name (agent_name keeps 32 characters), as which one it builds is not known.
# The stories are the round's table (upgrade_stories).
upgrade_story() {
  local rows role
  role="$(awk -F'\t' -v n="$1" 'NF == 7 && $3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" || role=""
  [[ -n "${role}" && " ${BUILDER_ROLES} " == *" ${role} "* ]] || return 1
  rows="$(upgrade_stories "$1" builder)"
  [[ -n "${rows}" && "${rows}" != *$'\n'* ]] || return 1
  printf '%s\n' "${rows%%$'\t'*}"
}

# upgrade_flags <pane> — claude_flags over herdr pane process-info for <pane>; exits 4 when herdr's
# answer cannot be read, as claude_flags does for one it cannot parse.
upgrade_flags() {
  local info
  info="$(herdr pane process-info --pane "$1" 2>/dev/null </dev/null)" || return 4
  claude_flags <<< "${info}"
}

# upgrade_state <name> <pane> — idle, busy, or gone or unknown for a session that will not come back
# on its own: Claude Code's own state for the session herdr has in <pane> now (upgrade_herdr; the one
# upgrade_one resumes; a /clear moves it from the one agents.tsv recorded), else, with herdr listing
# none (herdr 0.9.5) and a /clear having moved agents.tsv's session, the one it moved to
# (recorded_current), as upgrade_one resumes it, else read_state's, over agents.tsv's session; a turn stopped on
# an API error is idle, as tell reads it (api_stopped), as is one whose last assistant entry ended its
# turn though background shells keep Claude Code saying busy (turn_over, on that same session's log);
# one waiting on a prompt, or on a tool call's result, is busy.
# upgrade_sid finds that session and upgrade_session reads its state, by the rules the closed check's
# Go (internal/upgradeclosed) keeps: for agents.tsv's session it is session_state's word, the one read_state gives,
# over upgrade_claude's list; when no session is recorded it is herdr's status for <pane>
# (upgrade_herdr_status), as read_state gives it, read afresh with a deadline.
# Every read it makes has a deadline (UPGRADE_READ_MS) or is the round's copy of herdr's list, so no hung
# claude or herdr holds the round: read_state and api_stopped read herdr with none.
upgrade_state() {
  local s sid
  sid="$(upgrade_sid "$1" "$2")"
  s="$(upgrade_session "$1" "${sid}" </dev/null)"
  [[ "${s}" != herdr ]] || s="herdr:$(upgrade_herdr_status "$2")"   # no session anywhere: herdr's status
  case "${s}" in
    idle|herdr:idle|herdr:done) echo idle ;;
    gone|unknown|herdr:unknown) echo "${s#herdr:}" ;;
    busy|herdr:working) if upgrade_api_stopped "$2" || turn_over "${sid:-$(recorded_session "$1")}"; then echo idle; else echo busy; fi ;;
    *) echo busy ;;
  esac
}

# upgrade_herdr_status <pane> — herdr's agent_status for <pane> in its agent list, read now within
# UPGRADE_READ_MS, never the round's copy (UPGRADE_HERDR): upgrade_one's last idle check before its
# ctrl+c must see a builder that went busy since the round began. Unknown when the list cannot be read
# or has no status for the pane. A herdr that is a function of the caller's keeps its own deadline.
upgrade_herdr_status() {
  local st list rc=0
  if declare -F herdr >/dev/null; then list="$(herdr agent list </dev/null 2>/dev/null)" || rc=$?
  else list="$(within "$(upgrade_read_s)" herdr agent list </dev/null 2>/dev/null)" || rc=$?; fi
  [[ ${rc} -eq 0 ]] || { echo unknown; return; }
  st="$(json "next((a.get('agent_status') or '' for a in d['result']['agents'] if a.get('pane_id')=='$1'),'')" <<< "${list}" 2>/dev/null)" || st=""
  echo "${st:-unknown}"
}

# upgrade_api_stopped <pane> — api_stopped (stop_kind) with its reads bounded: succeed when <pane>'s
# text, read within UPGRADE_READ_MS, ends its turn on an api-error or model-error stop (pane_stop) and
# herdr says the agent is done or idle (upgrade_herdr_status). A read the deadline cuts off is no stop.
# A herdr that is a function of the caller's keeps its own deadline, as upgrade_herdr's does.
upgrade_api_stopped() {
  local text k
  if declare -F herdr >/dev/null; then text="$(herdr agent read "$1" --source recent-unwrapped </dev/null 2>/dev/null)" || text=""
  else text="$(within "$(upgrade_read_s)" herdr agent read "$1" --source recent-unwrapped </dev/null 2>/dev/null)" || text=""; fi
  k="$(printf '%s\n' "${text}" | pane_stop | cut -f2)"
  [[ "${k}" =~ ^(api|model)-error$ && "$(upgrade_herdr_status "$1")" =~ ^(done|idle)$ ]]
}

# upgrade_sid <name> <pane> — the session herdr has in <pane> now (upgrade_herdr); with none listed
# (herdr 0.9.5), the one a /clear moved agents.tsv's session to (recorded_current), as upgrade_one
# resumes it; nothing when neither, so agents.tsv's session stands (session_state).
upgrade_sid() {
  local sid cur
  sid="$(upgrade_herdr </dev/null | json "next(((a.get('agent_session') or {}).get('value','') for a in d['result']['agents'] if a.get('pane_id')=='$2'),'')" 2>/dev/null)" || sid=""
  if [[ -z "${sid}" ]]; then   # herdr lists none (0.9.5): agents.tsv's, followed to where a /clear moved it, as upgrade_one resumes
    cur="$(recorded_current "$1")"
    [[ "${cur}" == "$(recorded_session "$1")" ]] || sid="${cur}"
  fi
  printf '%s\n' "${sid}"
}

# upgrade_claude — Claude Code's list of its sessions, read now (claude_agents) within UPGRADE_READ_MS;
# a read the deadline cuts off fails, and says so on stderr, which the run's log takes, so its stdout
# stays a list or nothing.
upgrade_claude() {
  local rc=0
  claude_agents /dev/null "$(upgrade_read_s)" </dev/null || rc=$?
  [[ ${rc} -ne ${UPGRADE_READ_CUT} ]] || echo "claude agents --json did not answer within $(upgrade_read_said), so this read of an agent's state is unknown" >&2
  return "${rc}"
}

# upgrade_session <name> <sid> — Claude Code's own state for session <sid> (upgrade_claude), unknown
# when its list cannot be read (the read fails, or gives no list) and gone when the list has no such
# session; with no <sid>, the state session_state gives for agents.tsv's session over that same list,
# herdr when none is recorded.
upgrade_session() {
  local s
  if [[ -z "$2" ]]; then
    s="$(upgrade_claude)" || s=""   # a failed read is no list, whatever it printed: unknown, never gone
    session_state "$1" "${s}"; return
  fi
  s="$(upgrade_claude | python3 -I -c '
import json, sys
try:
    d = json.load(sys.stdin)
except ValueError:
    print("unknown"); sys.exit()
e = next((x for x in d if isinstance(x, dict) and x.get("sessionId") == sys.argv[1]), None) if isinstance(d, list) else None
print("unknown" if not isinstance(d, list) else "gone" if e is None else e.get("status") or "unknown")' "$2")" || s=unknown
  echo "${s}"
}

# turn_over <session> — succeed when <session>'s log ends on an assistant message that ended its turn
# (the binary's _turn-over entry, cmd/swarm/turn_over.go, over internal/sessiontail's Ended); fails
# with no session or log. In a subshell, so a die in binary_run (no binary) ends only it, and fails:
# busy.
turn_over() { [[ -n "$1" ]] && ( binary_run _turn-over "${CLAUDE_PROJECTS}" "$1" ); }

# upgrade_idle <name> <pane> <end-ms> — succeed once <name> is idle (upgrade_state; herdr's wait is
# only the wake-up, as for settle); a busy one is waited on at least once, and fails when it is
# still busy at <end-ms>; exits 2 at once when its session is gone or unknown.
upgrade_idle() {
  local left st
  while :; do
    st="$(upgrade_state "$1" "$2")"
    case "${st}" in idle) return 0 ;; gone) return 2 ;; esac   # busy or unknown: wait on
    left=$(($3 - $(now_ms))); ((left > 0)) || left=1
    herdr agent wait "$2" --until idle --until "done" --timeout "${left}" </dev/null >/dev/null 2>&1 || true
    nap 10   # herdr may say idle at once while Claude Code still says busy
    [[ "$(upgrade_state "$1" "$2")" != idle ]] || return 0
    (($(now_ms) < $3)) || return 1
  done
}

# claude_flags — from herdr pane process-info on stdin, the folder of the pane's claude (argv[0]
# claude, or an npm install's node running its claude link or @anthropic-ai/claude-code/cli.js as
# argv[1]) on the first line, then its arguments but its --session-id or --resume and their value,
# one a line; fails when no claude runs there, exits 3 when an argument or the folder holds a
# control character, which a line cannot carry and herdr refuses anyway, and 4 on input it cannot read.
claude_flags() {
  python3 -I -c '
import json, os, sys
try:
    procs = json.load(sys.stdin)["result"]["process_info"].get("foreground_processes") or []
except (ValueError, KeyError, TypeError, AttributeError):
    sys.exit(4)
for p in procs:
    a = p.get("argv") or []
    if a and os.path.basename(a[0]) == "claude": rest = a[1:]
    elif len(a) > 1 and (os.path.basename(a[1]) == "claude" or a[1].endswith("/@anthropic-ai/claude-code/cli.js")): rest = a[2:]
    else: continue
    out, skip = [p.get("cwd") or "its folder"], False
    for x in rest:
        if skip: skip = False
        elif x in ("--session-id", "--resume"): skip = True
        else: out.append(x)
    if any(c < " " or c == "\x7f" for x in out for c in x): sys.exit(3)
    print("\n".join(out)); sys.exit(0)
sys.exit(1)'
}

# upgrade_path — PATH with this version's bin first and every other plugin root's bin (a folder with
# swarm.sh beside a .claude-plugin/plugin.json: an older version's) gone.
upgrade_path() {
  local d dirs out="${SWARM_HOME}/bin"
  IFS=: read -r -a dirs <<< "${PATH}"
  for d in ${dirs[@]+"${dirs[@]}"}; do [[ -z "${d}" || ( -x "${d}/swarm.sh" && -f "${d}/../.claude-plugin/plugin.json" ) ]] || out+=":${d}"; done
  echo "${out}"
}

# past_target <slug> <sha> <name> — wait --past's refusals, each naming the form, then PAST_SHA,
# PAST_WT, PAST_BRANCH and PAST_ORIGIN for past_pushed. Dies, waiting on nothing, on a <sha> that is not
# 40 hex characters, on a conductor or a review agent (<name>, as wait_command reads them), and on a
# <slug> with no story file on the board or no worktree (worktree_for).
past_target() {
  local f src form="wait [--stall] --past <sha> <slug>"
  [[ "$2" =~ ^[0-9a-f]{40}$ ]] || die "${form}: <sha> is a full 40-character commit sha, not '$2'"
  [[ "$3" != conduct-* || "$3" =~ -done[0-9]*$ ]] || die "${form} waits on a builder, not the conductor $3"
  [[ ! "$1" =~ ^review-[a-z0-9-]+$ || "$(awk -F'\t' -v n="$3" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" != review ]] \
    || die "${form} waits on a builder, not the review agent $3"
  f="${BOARD}/stories/$1.md"
  [[ "$1" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ && -f "${f}" ]] || die "${form} waits on a story's builder: no story file ${f}"
  src="$(repo_dir "$(fm "${f}" repo)")" || die "${form}: $1: ${src}"
  PAST_WT="$(worktree_for "${src}" "$1")"
  [[ -d "${PAST_WT}" ]] || die "${form} waits on a story's builder: $1 has no worktree at ${PAST_WT}"
  # shellcheck disable=SC2034 # read in another file (past_pushed)
  PAST_ORIGIN="$(git -C "${src}" remote get-url origin 2>/dev/null)" || die "${form}: $1: ${src} has no origin to read the PR's head from"
  # shellcheck disable=SC2034 # read in another file (past_pushed)
  PAST_BRANCH="story/$1" PAST_SHA="$2"
}

# conductor_watch [--epic <slug>|--backlog] [repo...] — the watch command: watch_prs. With
# wake_action_floor on, a conductor's watch (--epic or --backlog) asks the binary's _wake-delay how long to
# hold the line it found (internal/sections/wake_delay.go decides, and holds no line that needs action).
# It then polls on until that many seconds have passed (watch_prs's WATCH_UNTIL, which cuts its last pause
# to what is left), prints the held line and any line that poll found, so a later line is never held, and
# logs wake-held <conductor> with reason= and seconds= (held_logged). A binary that cannot answer holds
# nothing. With the floor off, or for the lead's bare watch, it is watch_prs. Each watch_prs runs in the background
# (watch_into), and one TERM, INT and HUP trap covers the whole watch (watch_stop): it stops the watch_prs
# running and prints every line found so far, which watch-seen already marks, so a stop loses none. The
# watch-switch port story moves the hold to Go with watch.
conductor_watch() {
  local dir rc=0 name delay reason start watch_pid="" held=""
  # shellcheck disable=SC2154 # assigned in another file
  if [[ "${CFG_wake_action_floor}" == off || ( "${1:-}" != --epic && "${1:-}" != --backlog ) ]]; then watch_prs "$@"; return; fi
  if [[ "$1" == --backlog ]]; then name="$(conductor_name backlog)"; else name="$(conductor_name "${2:-}")"; fi
  # A folder of its own, so no other user can plant either file in a shared TMPDIR.
  dir="$(mktemp -d "${TMPDIR:-/tmp}/swarm-watch.XXXXXX")" || { watch_prs "$@"; return; }
  trap 'watch_stop "${dir}"; exit 143' TERM
  trap 'watch_stop "${dir}"; exit 130' INT
  trap 'watch_stop "${dir}"; exit 129' HUP
  watch_into "${dir}/first" "" "$@" || rc=$?
  if (( rc == 0 )) && [[ -s "${dir}/first" ]]; then
    # The hold runs from the line, so the lookup's own seconds count in it.
    start="$(date +%s)"
    read -r delay reason <<< "$(binary_run _wake-delay "${AGENTS_LOG}" "${EVENTS_LOG}" "${CLAUDE_PROJECTS}" "${SESSIONS_DIR}" "$(<"${dir}/first")" 2>/dev/null)" || true
    if [[ "${delay:-}" =~ ^[1-9][0-9]*$ ]]; then
      held=1
      watch_into "${dir}/more" "$((start + delay))" "$@" || true
      held_logged
    fi
  fi
  watch_pid=""
  # Printed before the trap goes: a stop meanwhile prints the lines again rather than none.
  watch_lines "${dir}"
  trap - TERM INT HUP
  rm -rf "${dir}"
  return "${rc}"
}

# watch_into <file> <until> <watch args...> — watch_prs, with WATCH_UNTIL <until> ("" for none), its stdout
# into <file>, in the background, and its exit. It leaves its pid in conductor_watch's watch_pid while it
# runs, for watch_stop.
watch_into() {
  local f="$1" until="$2" rc=0
  shift 2
  WATCH_UNTIL="${until}" watch_prs "$@" > "${f}" &
  watch_pid=$!
  wait "${watch_pid}" || rc=$?
  watch_pid=""
  return "${rc}"
}

# held_logged — log conductor_watch's hold, once: wake-held <name> with reason= and seconds= since start.
# A stop during the hold logs it too (watch_stop), so event-to-action time still counts what it held.
held_logged() {
  [[ -n "${held}" ]] || return 0
  held=""
  record_event wake-held "${name}" ok "reason=${reason}" "seconds=$(( $(date +%s) - start ))"
}

# watch_stop <dir> — conductor_watch's trap: stop the watch_prs at watch_pid, if one runs, and wait for it;
# then log a hold it cut short (held_logged), print the lines found so far (watch_lines) and remove <dir>.
watch_stop() {
  # The killed watch's wait returns 143, which set -e would take as a failure and exit on, before the lines.
  if [[ -n "${watch_pid}" ]]; then kill "${watch_pid}" 2>/dev/null || true; wait "${watch_pid}" 2>/dev/null || true; fi
  held_logged
  watch_lines "$1"
  rm -rf "$1"
}

# watch_lines <dir> — conductor_watch's lines: the first watch's, then the hold's, each when there.
watch_lines() {
  [[ ! -f "$1/first" ]] || cat "$1/first"
  [[ ! -f "$1/more" ]] || cat "$1/more"
}

# wait_command [--stall] [--idle] [--past <sha>] | --until-report <name> [timeout-ms] | --lead [timeout-ms]
# — the wait command: a conductor's wait, with no timeout under --until-report, any other agent's, or the
# lead's (wait_lead). --idle, on an agent that is not a conductor or review agent, exits WAIT_NOT_IDLE when the
# wait ends 0 on anything but idle or done (auth, waiting, gone, stepped up: or stepping up:), so
# `wait --idle <slug> && tell <slug> nudge <file>` tells only an agent whose turn is over. Its wait_agent
# runs with WAIT_IDLE set, so a builder whose turn is over as tell reads it (turn_idle) ends the wait
# idle, though background shells keep its session busy. On a conductor,
# --idle also ends the wait with idle or done, report or not, once its turn is over with no background task live
# (wait_conductor's idle, turn_stopped). --past <sha>,
# on a builder only (past_target refuses the rest, with --until-report and --lead), also ends the wait
# with `pushed <new sha>` and 0 once the builder pushed past <sha> (past_pushed). A wait --lead's traps go on
# first (lead_traps), so its refusal of --past with --lead ends with the wait-failed: line as well.
# Every other wait runs in the background (wait_stoppable), so a signal ends the herdr wait it started too.
wait_command() {
  local a past="" other=""
  for a in "$@"; do case "${a}" in --past) past=1 ;; --lead|--until-report) other="${a}" ;; esac; done
  [[ "${other}" != --lead ]] || lead_traps   # every exit of a wait --lead says why, the check below included (lead_exit)
  [[ -z "${past}" || -z "${other}" ]] || die "wait [--stall] --past <sha> <slug> waits on a builder; it takes no ${other}"
  [[ "${1:-}" != --lead ]] || { wait_lead "${2:-}"; return; }
  wait_stoppable wait_body "$@"
}

# wait_stoppable <function> [args] — run <function> in the background and wait for it, with INT, TERM and
# HUP trapped (wait_signal). wait is read-only, so main runs it with no trap of its own, and bash runs a
# trap only once the foreground command it cut into ends: untrapped, a signal ended this shell at once and
# left its herdr agent wait running. In the background, with stdin kept, as main runs a logged command.
# wait_child, its local, is the subshell's pid: a trap runs inside this function while it waits, so
# wait_signal reads it there.
wait_stoppable() {
  local rc=0 wait_child=""
  trap 'wait_signal INT' INT; trap 'wait_signal TERM' TERM; trap 'wait_signal HUP' HUP
  ( "$@" ) <&0 &
  wait_child=$!
  wait "${wait_child}" || rc=$?
  trap - INT TERM HUP
  return "${rc}"
}

# wait_signal <INT|TERM|HUP> — wait_stoppable's traps: stop the wait's subshell and everything under it
# (kill_tree), wait for it, so its EXIT trap (wait_claim's release) has run, and die of the same signal, so
# the exit status stays 128+N. A signal before the subshell started has nothing to stop.
# shellcheck disable=SC2317,SC2329 # invoked by the signal traps
wait_signal() {
  if [[ -n "${wait_child}" ]]; then kill_tree "${wait_child}"; wait "${wait_child}" 2>/dev/null || true; fi
  trap - "$1"
  kill -"$1" "$$"
}

# wait_body [--stall] [--idle] [--past <sha>] | --until-report <name> [timeout-ms] — wait_command's every
# form but --lead, run by wait_stoppable.
wait_body() {
  local stall until idle n out rc a past="" sha=""
  for a in "$@"; do [[ "${a}" != --past ]] || past=1; done
  require_herdr; stall=""; until=""; idle=""
  case "${1:-}" in --until-report) until=1; shift ;; esac
  while :; do case "${1:-}" in
    --stall) stall=--stall; shift ;;
    --idle) idle=1; shift ;;
    --past) sha="${2:-}"; shift; [[ $# -eq 0 ]] || shift ;;
    *) break ;;
  esac; done
  n="$(agent_name "${1:?name}")"
  [[ -z "${past}" ]] || past_target "$1" "${sha}" "${n}"
  if [[ -n "${until}" ]]; then
    [[ "${n}" == conduct-* && ! "${n}" =~ -done[0-9]*$ ]] || die "wait --until-report waits only on a conductor (conduct-<epic>), not ${n}"
    wait_conductor "${n}" 0
  elif [[ "${n}" == conduct-* && ! "${n}" =~ -done[0-9]*$ ]]; then wait_conductor "${n}" "${2:-3600000}" "" "${idle}"
  # A review agent by its recorded role (a builder's slug may start review-), and its findings file by
  # the full slug given here: the agent name may be cut at 32 characters.
  # An idle one whose file never came fails, so a caller never takes a timeout for a finished review.
  elif [[ "$1" =~ ^review-([a-z0-9-]+)$ && "$(awk -F'\t' -v n="${n}" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" == review ]]; then
    local f="${PROJECT_DIR}/.swarm/reviews/${BASH_REMATCH[1]}.md" out rc=0
    out="$(wait_conductor "${n}" "${2:-3600000}" "${f}")" || rc=$?
    echo "${out}"
    [[ ${rc} -ne 0 || "${out}" != idle || -f "${f}" ]] || { echo "swarm: ${n}: idle with no findings file (${f}) at the timeout" >&2; return 1; }
    return "${rc}"
  elif [[ -z "${idle}" ]]; then wait_agent "${n}" "${2:-3600000}" "${stall}"
  else
    rc=0; out="$(WAIT_IDLE=idle wait_agent "${n}" "${2:-3600000}" "${stall}")" || rc=$?
    [[ -z "${out}" ]] || printf '%s\n' "${out}"
    [[ ${rc} -eq 0 ]] || return "${rc}"
    [[ "${out##*$'\n'}" =~ ^(idle|done)$ ]] || return "${WAIT_NOT_IDLE}"
  fi
}
