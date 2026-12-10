# shellcheck shell=bash

# fm <file> <key> — <key>'s value in the item's state file (state_value), else the first line for
# <key> anywhere in <file>, or nothing. A <file> that is gone has no value, and says nothing on stderr
# (item_gone); one that is there but cannot be read fails, with sed's error. During a report it answers
# from the board's snapshot when it can (board_snap_read), starting no process.
fm() {
  board_snap_read F "$1" "$2" && return 0
  state_value "$1" "$2" || sed -n "s/^$2: *//p" "$1" 2>/dev/null | head -1 \
    || item_gone "$1" sed -n "s/^$2: *//p" "$1" | head -1 || gone_ok $?
}

# BOARD_SNAP: while a report's snapshot of the board stands (board_snapshot), the BOARD and
# BOARD_STATE_DIR it was taken of, joined by a tab; empty when there is none. Not exported: a swarm.sh
# a report starts reads the board for itself.
BOARD_SNAP=""
# BOARD_SNAP_MARK: the file a board-state write during the report makes (board_snap_written), so a
# shell that took the snapshot drops it, a write in a $( ) subshell included; report_cleanup removes it on exit.
BOARD_SNAP_MARK=""
# BOARD_SNAP_RE: the names of the snapshot's variables, which board_snapshot checks each one against
# before it sets it: _BS_<s|e|h>_<the file's name, encoded> marks a file in it, with __F_<key> (fm's
# value) or __G_<key> (get_fm's) after it for a key's value.
BOARD_SNAP_RE='^_BS_[seh]_[A-Za-z0-9_]+$'

# board_snapshot <mark-file> — report_start's one read of the board: every story, epic and HLD file
# and its state file (BOARD_STATE_DIR), in one awk, into shell variables that fm and get_fm_or_gone
# answer from (board_snap_read) until the report ends or a board-state write drops them. Per file it
# keeps each key's first line anywhere (fm's rule) and its front-matter value (get_fm's), with a
# SET_FM_KEYS value from the state file over both where state_read would take it (its @base rule).
# bash 3.2 has no associative arrays, so each value is a variable of its own, named for the file and
# key (BOARD_SNAP_RE): _ - and . in a file's name are encoded as _5f, _2d and _2e. A file whose name
# has any other character, or that cannot be read, and an item whose state file cannot be read, are
# left out, so they are read as before (and fail as before). <mark-file> becomes BOARD_SNAP_MARK.
# Then it indexes each story's epic from that read (board_snap_index), which epic_stories answers from;
# that starts the binary once when a lead story may wait on its epic. Last it reads each story's and
# epic's lists (board_snap_lists), in three starts of the binary at most.
# Fails, with no snapshot, when awk does; every read then goes to the files.
board_snapshot() {
  local d f s line out files=()
  board_snap_drop
  [[ -z "${BOARD_SNAP_MARK}" || ! -e "${BOARD_SNAP_MARK}" ]] || rm -f "${BOARD_SNAP_MARK}"
  BOARD_SNAP_MARK="$1"
  # awk takes an operand like k=v for an assignment; one that starts with / never is.
  [[ "${BOARD}" == /* && "${BOARD_STATE_DIR}" == /* ]] || return 1
  for d in stories epics hld; do
    for f in "${BOARD}/${d}"/*.md; do
      [[ -f "${f}" && -r "${f}" && "${f##*/}" =~ ^[A-Za-z0-9._-]+\.md$ ]] || continue
      s="${BOARD_STATE_DIR}/${d}/${f##*/}"; s="${s%.md}"
      if [[ "${d}" == hld || ! -f "${s}" ]]; then files+=("${f}")
      elif [[ -r "${s}" ]]; then files+=("${f}" "${s}"); fi
    done
  done
  # With no file, awk would read stdin: a report's caller's input, or the terminal.
  [[ ${#files[@]} -gt 0 ]] || return 0
  # shellcheck disable=SC2016 # $0 is awk's
  out="$(SNAP_BOARD="${BOARD}" SNAP_STATE="${BOARD_STATE_DIR}" SNAP_KEYS="${SET_FM_KEYS}" awk '
    function val(l, p) { l = substr(l, p + 1); sub(/^ +/, "", l); return l }
    function put(k, v) { print k0 "__" k "=" v }
    BEGIN { split(ENVIRON["SNAP_KEYS"], K, " "); for (j in K) setk[K[j]] = 1
      B = ENVIRON["SNAP_BOARD"]; S = ENVIRON["SNAP_STATE"]
      t["stories"] = "s"; t["epics"] = "e"; t["hld"] = "h"
      for (j = 1; j < ARGC; j++) { f = ARGV[j]; d = f; sub(/\/[^\/]*$/, "", d); n = substr(f, length(d) + 2)
        x = d; sub(/^.*\//, "", x); r = substr(d, 1, length(d) - length(x) - 1)
        if (r == B && n ~ /^[A-Za-z0-9._-]+\.md$/) { sub(/\.md$/, "", n); st[f] = 0 }
        else if (r == S && n ~ /^[A-Za-z0-9._-]+$/) st[f] = 1
        else { ARGV[j] = ""; continue }
        gsub(/_/, "_5f", n); gsub(/-/, "_2d", n); gsub(/\./, "_2e", n); key[f] = "_BS_" t[x] "_" n
        if (!st[f]) { items[++ni] = key[f]; print key[f] "=1" } } }
    FNR == 1 { m = 0; k0 = key[FILENAME] }
    st[FILENAME] { if ((p = index($0, ":")) > 1) { k = substr($0, 1, p - 1)
        if (k ~ /@base$/) { k = substr(k, 1, length(k) - 5); if (!((k0, k) in b)) b[k0, k] = val($0, p) }
        else if (!((k0, k) in sv)) { sv[k0, k] = val($0, p); hs[k0] = hs[k0] " " k } }
      next }
    $0 ~ /^---$/ { m++; next }
    match($0, /^[A-Za-z_][A-Za-z0-9_]*:/) { k = substr($0, 1, RLENGTH - 1)
      if (!((k0, k) in fa)) { fa[k0, k] = val($0, RLENGTH); ks[k0] = ks[k0] " " k }
      if (m == 1 && !((k0, k) in fv)) fv[k0, k] = val($0, RLENGTH) }
    END { for (i = 1; i <= ni; i++) { k0 = items[i]; delete used; n = split(ks[k0] hs[k0], L, " ")
        for (j = 1; j <= n; j++) { k = L[j]; if (k in used) continue; used[k] = 1
          if ((k0, k) in sv && k in setk && k0 !~ /^_BS_h_/ && !((k0, k) in b && b[k0, k] != fv[k0, k])) {
            if (sv[k0, k] != "") { put("F_" k, sv[k0, k]); put("G_" k, sv[k0, k]) } }
          else { if ((k0, k) in fa) put("F_" k, fa[k0, k]); if ((k0, k) in fv) put("G_" k, fv[k0, k]) } } } }' \
    "${files[@]}" < /dev/null)" || return 1
  while IFS= read -r line; do
    [[ "${line%%=*}" =~ ${BOARD_SNAP_RE} ]] || { board_snap_drop; return 1; }  # loose-match: ok BOARD_SNAP_RE is a fixed regex, meant to be read as one
    printf -v "${line%%=*}" '%s' "${line#*=}"
  done <<< "${out}"
  BOARD_SNAP="${BOARD}"$'\t'"${BOARD_STATE_DIR}"
  board_snap_index
  board_snap_lists
}

# board_snap_index — board_snapshot's story-to-epic index, read from the snapshot it has just taken:
# for each story it holds, _BS_s_<name>__I is the epic the story counts in (epic_stories' rule: its
# epic:, but none for an after_story), empty for none. epic_stories answers from it during the report,
# so one report reads each story's epic once, not once per epic. It goes with the rest of the snapshot
# (board_snap_drop), so a board-state write that changes a story's kind, after or epic drops it too.
# The after: values of the stories that may wait on their epic (may_wait_on_epic) are read in one
# start of the binary (fm_list_each), so the index costs one start however many stories the board has.
board_snap_index() {
  local f v e i files=() vars=() epics=() afters=()
  for f in "${BOARD}/stories"/*.md; do
    board_snap_var s "${f##*/}" || continue
    v="${BOARD_SNAP_VAR}"
    [[ -n "${!v:-}" ]] || continue
    e="$(fm "${f}" epic)"
    printf -v "${v}__I" '%s' "${e}"
    may_wait_on_epic "$(get_fm "${f}" kind)" "$(get_fm "${f}" after)" "${e}" || continue
    files+=("${f}"); vars+=("${v}"); epics+=("${e}")
  done
  [[ ${#files[@]} -gt 0 ]] || return 0
  # A read that fails leaves each one counted in its epic, which is then not finished without it.
  list_lines fm_list_each after "${files[@]}" || return 0
  afters=("${LIST_LINES[@]}")
  for i in "${!files[@]}"; do
    ! slugs_name "${afters[i]-}" "${epics[i]}" || printf -v "${vars[i]}__I" '%s' ""
  done
}

# board_snap_lists — the lists a report reads one item at a time, read once for the files the snapshot
# holds: each story's story_deps as _BS_s_<name>__D, and each epic's depends_on and parent: (fm_list)
# as _BS_e_<name>__L_depends_on and __L_parent. That is one start of the binary for the stories and two
# for the epics, however many there are. item_deps and epic_list answer from them, so a loop that reads
# one story's list at a time (waiting_on_user's blocked_why, agent_work_left's lead_held) starts no
# binary during the report: fm_list read the snapshot there before the binary held its rule. A read
# that fails (list_lines) leaves no entry and says nothing here: each reader then runs the binary
# itself, and says what failed. The entries go with the rest of the snapshot (board_snap_drop).
board_snap_lists() {
  local f v i k sfiles=() svars=() efiles=() evars=()
  for f in "${BOARD}/stories"/*.md; do
    board_snap_var s "${f##*/}" || continue
    v="${BOARD_SNAP_VAR}"
    [[ -z "${!v:-}" ]] || { sfiles+=("${f}"); svars+=("${v}"); }
  done
  for f in "${BOARD}/epics"/*.md; do
    board_snap_var e "${f##*/}" || continue
    v="${BOARD_SNAP_VAR}"
    [[ -z "${!v:-}" ]] || { efiles+=("${f}"); evars+=("${v}"); }
  done
  if [[ ${#sfiles[@]} -gt 0 ]] && list_lines story_deps "${sfiles[@]}" 2>/dev/null; then
    for i in "${!svars[@]}"; do printf -v "${svars[i]}__D" '%s' "${LIST_LINES[i]-}"; done
  fi
  [[ ${#efiles[@]} -gt 0 ]] || return 0
  for k in depends_on parent; do
    list_lines fm_list_each "${k}" "${efiles[@]}" 2>/dev/null || continue
    for i in "${!evars[@]}"; do printf -v "${evars[i]}__L_${k}" '%s' "${LIST_LINES[i]-}"; done
  done
}

# board_snap_list <s|e> <entry> <file> — set BOARD_SNAP_LIST to the entry board_snap_lists holds for a
# story (s) or epic (e) file and succeed. It sets a variable, not output, so it costs no subshell and
# starts no process. Fails, setting it to nothing, with no snapshot (or one a write dropped:
# board_snap_live), for a file gone since or not in it, and for one with no such entry.
board_snap_list() {
  local n
  BOARD_SNAP_LIST=""
  board_snap_live && [[ -e "$3" ]] && board_snap_var "$1" "${3##*/}" || return 1
  n="${BOARD_SNAP_VAR}__$2"
  [[ -n "${!n+x}" ]] || return 1
  BOARD_SNAP_LIST="${!n}"
}

# board_snap_live — true while this shell holds a report's snapshot of the board it reads now. When a
# board-state write made the mark (board_snap_written), in this shell or a subshell, or BOARD or
# BOARD_STATE_DIR is another, it drops the snapshot first and fails.
board_snap_live() {
  [[ -n "${BOARD_SNAP:-}" ]] || return 1
  [[ -e "${BOARD_SNAP_MARK}" || "${BOARD_SNAP}" != "${BOARD}"$'\t'"${BOARD_STATE_DIR}" ]] || return 0
  board_snap_drop
  return 1
}

# board_snap_var <s|e|h> <file-name> — set BOARD_SNAP_VAR to the variable that marks a story, epic or
# HLD file named <file-name> in the snapshot (BOARD_SNAP_RE's encoding). Fails, setting it to nothing,
# for a name board_snapshot leaves out. It sets a variable, not output, so it costs no subshell.
board_snap_var() {
  local n="$2"
  BOARD_SNAP_VAR=""
  [[ "${n}" =~ ^[A-Za-z0-9._-]+\.md$ ]] || return 1
  n="${n%.md}"; n="${n//_/_5f}"; n="${n//-/_2d}"; BOARD_SNAP_VAR="_BS_$1_${n//./_2e}"
}

# board_snap_read <F|G> <file> <key> — print <key>'s value for <file> from the report's snapshot (F:
# fm's rule, G: get_fm's) and succeed, starting no process: only builtins and parameter expansion.
# Fails, so the caller reads <file> itself, with no snapshot (or one of another board), for a <file>
# not in it (made after it, or not a story, epic or HLD file named as board_snapshot lists them), a
# <file> now gone (its caller reads that as no value), or a <key> that is not a plain name. When a
# board-state write made the mark (board_snap_written), in this shell or a subshell, it drops the
# snapshot first, so every read after the write sees it.
board_snap_read() {
  board_snap_live || return 1
  local n t
  case "${2%/*}" in
    "${BOARD}/stories") t=s ;;
    "${BOARD}/epics") t=e ;;
    "${BOARD}/hld") t=h ;;
    *) return 1 ;;
  esac
  [[ "$3" =~ ^[A-Za-z_][A-Za-z0-9_]*$ && -e "$2" ]] && board_snap_var "${t}" "${2##*/}" || return 1
  n="${BOARD_SNAP_VAR}"
  [[ -n "${!n:-}" ]] || return 1
  n+="__$1_$3"
  [[ -z "${!n+x}" ]] || printf '%s\n' "${!n}"
}

# board_snap_drop — end the snapshot in this shell: its variables go, and every read goes to the files.
board_snap_drop() {
  BOARD_SNAP=""
  # shellcheck disable=SC2046 # the names split on purpose; BOARD_SNAP_RE allows no space
  unset $(compgen -v _BS_ || true)
}

# board_snap_written — after a board-state write (state_set, state_drop) during a report: make the mark,
# so every shell that holds the snapshot drops it at its next read, and drop it here. A mark that cannot
# be made is said on stderr: a shell that took the snapshot before this one could then still read the
# value from before the write.
board_snap_written() {
  [[ -n "${BOARD_SNAP:-}" ]] || return 0
  : 2>/dev/null > "${BOARD_SNAP_MARK}" \
    || echo "warning: board state written, but ${BOARD_SNAP_MARK} could not be made: reads later in this run may show the value from before" >&2
  board_snap_drop
}

# ITEM_GONE: item_gone's status when the file it read is gone. Neither sed nor awk exits 3.
ITEM_GONE=3

# item_read <file> <command>... — run <command>, a read of <file> (- for stdin), with its stderr
# dropped; when it fails, item_gone.
item_read() { "${@:2}" 2>/dev/null || item_gone "$@"; }

# item_gone <file> <command>... — after <command>, a read of <file> with its stderr dropped, failed:
# when <file> is gone (a merge deleted it after the board was listed), return ITEM_GONE, saying
# nothing. When <file> is still there it cannot be read: run <command> again, so it prints its error
# and fails as it would have.
item_gone() {
  [[ "$1" == - || -e "$1" || -L "$1" ]] || return "${ITEM_GONE}"
  "${@:2}"
}

# gone_ok <status> — succeed for ITEM_GONE, else return <status>: fm and get_fm read a file that is
# gone as having no value.
gone_ok() { [[ "$1" -eq ${ITEM_GONE} ]] || return "$1"; }

# BOARD_STATE_DIR: where swarm.sh keeps the SET_FM_KEYS it writes for the board's items, a root of its
# own: STATE_DIR's files are tab records named after epic and story slugs.
BOARD_STATE_DIR="${PROJECT_DIR}/.swarm/board-state"

# state_path <item-file> [key] — set STATE_PATH to the file under BOARD_STATE_DIR (stories/<slug> or
# epics/<slug>) that holds the SET_FM_KEYS swarm.sh wrote for a story or epic on the board, or to
# nothing for any other file, one that is gone, or a [key] not in SET_FM_KEYS. It sets a variable,
# not output, so fm reads it without a subshell.
state_path() {
  state_name "$@"
  [[ -f "$1" ]] || STATE_PATH=""
}

# state_name <item-file> [key] — state_path, for an item file that may be gone.
state_name() {
  local d="${1%/*}" n="${1##*/}"
  STATE_PATH=""
  [[ -z "${2:-}" || " ${SET_FM_KEYS} " == *" $2 "* ]] || return 0
  [[ ( "${d}" == "${BOARD}/stories" || "${d}" == "${BOARD}/epics" ) && "${n}" == *.md ]] || return 0
  STATE_PATH="${BOARD_STATE_DIR}/${d##*/}/${n%.md}"
}

# state_drop <item-file> — delete the item's state file and its lock (state_name), and a story's
# escalated block (escalated_file), so a later item with its slug starts with no state. During a report
# it ends the board's snapshot first (board_snap_written), as state_set does.
state_drop() {
  board_snap_written
  state_name "$1"
  [[ -z "${STATE_PATH}" ]] || rm -rf "${STATE_PATH}" "${STATE_PATH}.lock"
  [[ "${STATE_PATH}" != "${BOARD_STATE_DIR}/stories/"* ]] || rm -f "$(escalated_file "${STATE_PATH##*/}")"
}

# state_value <item-file> <key> — print <key>'s value from the item's state file (state_path; nothing
# when the line is empty, which clears the key) and succeed; fail when the state file has no line for
# it, or the item file's front matter no longer has the value its <key>@base: line recorded (a later
# edit to the file wins over what swarm.sh wrote before it). Dies when the state file is there but
# cannot be read: the committed value could be stale (a story in review read as ready).
state_value() {
  state_path "$1" "$2"
  [[ -f "${STATE_PATH}" ]] || return 1
  [[ -r "${STATE_PATH}" ]] || die "board state: cannot read ${STATE_PATH}; make it readable, or remove it to read $1 as committed"
  state_read "${STATE_PATH}" "$1" "$2"
}

# state_read <state-file> <item-file> <key> — state_value's read of <key> from <state-file>, against
# <item-file>'s front matter (- for stdin): its value, failing when it has no line for <key> or its
# <key>@base: is no longer the item's value. It fails quietly when a file cannot be opened: every
# caller reads <item-file> next when it fails, and that read names one that cannot be read and reads
# one that is gone (a merge deleted it after state_path saw it) as no value.
state_read() {
  awk -v k="$3" 'function val(l, n) { l = substr(l, n + 1); sub(/^ +/, "", l); return l }
    FILENAME == ARGV[1] { if (!h && index($0, k ":") == 1) { v = val($0, length(k) + 1); h = 1 }
      if (!hb && index($0, k "@base:") == 1) { b = val($0, length(k) + 6); hb = 1 }
      next }
    /^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { t = val($0, length(k) + 1); exit }
    END { if (!h || (hb && t != b)) exit 1; if (v != "") print v }' "$1" "$2" 2>/dev/null
}

# board <dir> — the item files in <board>/<dir>/, never the README. A reader that stops early (a loop
# that found its item) ends it quietly: with SIGPIPE ignored, as under a python parent, echo would
# print a write error into the report.
board() {
  local f
  for f in "${BOARD}/$1"/*.md; do
    [[ -e "${f}" && "${f##*/}" != README.md ]] || continue
    echo "${f}" 2>/dev/null || return 0
  done
  return 0
}

# waits_on_epic <kind> <after> <epic> — the after: rule on a story's front-matter values: kind lead,
# and after: (slug_list) names its own epic, alone or in a list. Such a story waits on the epic, so it
# does not count in it (the epic goes, and reads as done, without it); it stays on the board and is
# listed with the lead's stories. An after: that does not name its own epic is ignored. after_story
# reads a story file with it, stories_finished and epic_deleted_here a deleted one.
waits_on_epic() { may_wait_on_epic "$@" && slugs_name "$(slug_list "$2")" "$3"; }

# may_wait_on_epic <kind> <after> <epic> — waits_on_epic's test before it reads <after>'s slugs: kind
# lead, an epic, and an after: value. An empty after: names no slug, so it starts no binary for one.
may_wait_on_epic() { [[ -n "$3" && -n "$2" && "$1" == lead ]]; }

# slugs_name <slugs> <slug> — true when <slug> is one of the words on <slugs>' first line, as
# waits_on_epic reads an after:'s slugs for its epic.
slugs_name() {
  local a list
  read -r -a list <<< "$1" || true
  for a in ${list[@]+"${list[@]}"}; do [[ "${a}" != "$2" ]] || return 0; done
  return 1
}

# after_story <story-file> — true for a story waits_on_epic holds for (kind and after: state-aware).
after_story() { waits_on_epic "$(get_fm "$1" kind)" "$(get_fm "$1" after)" "$(fm "$1" epic)"; }

# epic_stories <epic> — the story files that count in <epic>, any status: those naming it, but an
# after_story. Every test of an epic's stories reads them here, taken whole first (a loop that returns
# while reading it would close the pipe on it: a Broken pipe where SIGPIPE is ignored). During a report
# it walks the board's stories in board order, as board does, and takes each one's epic from the
# snapshot's index (board_snap_index) with no process, reading a story the index lacks (one made
# since the snapshot) as it would with no report.
epic_stories() {
  local s v
  # The index keeps no epic for a story with none and an after_story alike, so "" walks the board.
  if [[ -n "$1" ]] && board_snap_live; then
    for s in "${BOARD}/stories"/*.md; do
      [[ -e "${s}" && "${s##*/}" != README.md ]] || continue
      if board_snap_var s "${s##*/}" && v="${BOARD_SNAP_VAR}__I" && [[ -n "${!v+x}" ]]; then
        [[ "${!v}" != "$1" ]] || echo "${s}"
      elif [[ "$(fm "${s}" epic)" == "$1" ]] && ! after_story "${s}"; then echo "${s}"; fi
    done
    return 0
  fi
  while IFS= read -r s; do
    [[ "$(fm "${s}" epic)" == "$1" ]] && ! after_story "${s}" && echo "${s}"
  done < <(board stories)
  return 0
}

# epic_has_stories <epic> [<slug>] — true when a story counts in <epic> (epic_stories). With <slug>,
# one but <slug>: story_brief's test for the epic's last story.
epic_has_stories() {
  local s n list
  list="$(epic_stories "$1")"
  while IFS= read -r s; do
    n="${s##*/}"; [[ -z "${s}" || "${n%.md}" == "${2:-}" ]] || return 0
  done <<< "${list}"
  return 1
}

# epic_planned <epic> — true once code stories were planned for <epic>: one counts in it on the board
# (epic_stories, done ones too), one of them finished and left the board (stories_finished, from its
# repo's history) or was deleted and not committed yet (epic_deleted_here, as finish does on a board
# outside the repo), or the board has no history to read (not in git, or no commit yet), which never
# reads as unplanned.
epic_planned() {
  [[ -n "$(epic_stories "$1")" ]] && return 0
  git -C "${BOARD}" rev-parse -q --verify HEAD >/dev/null 2>&1 || return 0
  stories_finished | awk -F'\t' -v e="$1" '$2 == e && $3 > 0 { f = 1 } END { exit !f }' && return 0
  epic_deleted_here "$1"
}

# epic_deleted_here <epic> — true when a story file that counted in <epic> (its committed front matter:
# epic, and not waits_on_epic) is deleted from the board but the deletion is not committed.
epic_deleted_here() {
  local p text gone
  gone="$(git -C "${BOARD}" diff --name-only --diff-filter=D HEAD -- stories/ 2>/dev/null)" || return 1
  while IFS= read -r p; do
    [[ "${p}" == *.md ]] || continue
    text="$(git -C "${BOARD}" show "HEAD:${p}" 2>/dev/null)" || continue
    [[ "$(get_fm - epic <<< "${text}")" == "$1" ]] || continue
    waits_on_epic "$(get_fm - kind <<< "${text}")" "$(get_fm - after <<< "${text}")" "$1" || return 0
  done <<< "${gone}"
  return 1
}

# history_ref [dir] — in the repo at [dir] (default PROJECT_DIR), origin's default branch as last
# fetched (origin/HEAD; it never fetches), else HEAD.
history_ref() {
  if git -C "${1:-${PROJECT_DIR}}" rev-parse -q --verify origin/HEAD >/dev/null 2>&1; then echo origin/HEAD; else echo HEAD; fi
}

# stories_finished — "finished<TAB>epic<TAB>count" per epic, from the board's own repo (none when the
# board is not in git). A finished story's file is deleted, so these are the story files deleted on
# the first-parent history of that repo's base branch and HEAD: one git log, names only, commits split
# on NUL (no diff text, so diff.noprefix or color settings cannot change it), each deleted file read
# from the parent's tree by one git cat-file --batch, its keys from the front matter only. A slug is
# counted once, and not at all while its file is on the board here (an unpulled checkout, or a slug
# added again): it is open. It counts when any of its deletions closed the story: the deleting commit
# names story/<slug> (its own PR's merge), or is the story's own work (it also changes a file that is
# not the board's own (its stories/, epics/, hld/, .obsidian/, Board.base and README.md) nor a repo-root *.md, and its
# subject names no board/, close/ or epic/ branch: a squash-merged story PR, whose work may sit beside
# the board, as docs/operations.md does), the swarm finished it (finish, or reconcile "finished", in events.tsv), or
# the deleted file's last status was done or review (reconcile finishes only items in review) or it
# listed prs. A re-scope (a board/ PR, or a commit that edits only the board and root notes such as
# STATUS.md) has none of these, so it counts as nothing. An after: story (waits_on_epic, on the deleted
# version's front matter) never counts in its epic. The binary's _finished entry (cmd/swarm/finished.go)
# reads the history; a git that fails, or runs past 60 s, counts nothing.
stories_finished() {
  local prefix tag epic kind after
  prefix="$(git -C "${BOARD}" rev-parse --show-prefix 2>/dev/null)" || return 0
  { binary_run _finished "${BOARD}" "${prefix}" "$(history_ref "${BOARD}")" "${EVENTS_LOG}" 2>/dev/null || true; } \
    | while IFS=$'\t' read -r tag epic kind after; do
        if [[ "${tag}" == story ]] && ! waits_on_epic "${kind}" "${after}" "${epic}"; then printf '%s\n' "${epic}"; fi
      done | sort | uniq -c | awk '{ print "finished\t" $2 "\t" $1 }'
}

# FINISHED_NOW: stories_finished's lines epic_built reads, with FINISHED_SET set once they are read. Read
# in a subshell, they stay that subshell's.
FINISHED_NOW=""; FINISHED_SET=""

# epic_built <epic> — true for an active epic with no story file left on the board (none counts in it,
# epic_stories, and no after_story: epic_has_after) whose stories have all left it, on two reads of
# the board's history: a story under its slug finished at some time (stories_finished), and a story
# naming it was deleted, by a merge or a board-only drop, since the epic's file was last added
# (epic_story_gone over that range, for a file HEAD has); or one was deleted and not committed yet
# (epic_deleted_here). So a new epic that takes a finished epic's slug is planned, until a story of
# its own is dropped from the board. Unlike epic_planned, false on a board with no history to read
# (not in git, or no commit yet), so a never-planned epic there is planned as before. plannable_epics
# leaves it out, and next_step sends it to conduct while its report is missing or stale
# (epic_report_stale).
epic_built() {
  local added
  [[ "$(fm "${BOARD}/epics/$1.md" status 2>/dev/null)" == active ]] || return 1
  git -C "${BOARD}" rev-parse -q --verify HEAD >/dev/null 2>&1 || return 1
  [[ -z "$(epic_stories "$1")" ]] && ! epic_has_after "$1" || return 1
  # stories_finished reads the whole history: once a run, as NO_AGENT_NOW is read.
  if [[ -z "${FINISHED_SET}" ]]; then FINISHED_NOW="$(stories_finished)"; FINISHED_SET=1; fi
  if awk -F'\t' -v e="$1" '$2 == e && $3 > 0 { f = 1 } END { exit !f }' <<< "${FINISHED_NOW}"; then
    # The first-parent commit that last added the epic's file, for a file HEAD has: a new file not
    # committed yet (a finished epic's slug taken again) has no history of its own.
    added=""
    if git -C "${BOARD}" cat-file -e "HEAD:./epics/$1.md" 2>/dev/null; then
      # --no-patch: --diff-merges turns the patch on, and the hash alone is wanted.
      added="$(git -C "${BOARD}" log -1 --first-parent --diff-merges=first-parent --no-renames --diff-filter=A \
        --no-patch --format=%H HEAD -- "epics/$1.md" 2>/dev/null)" || added=""
    fi
    if [[ -n "${added}" ]] && epic_story_gone "$1" "${added}..HEAD"; then return 0; fi
  fi
  epic_deleted_here "$1"
}

# epic_story_gone <epic> <git log arg>... — true when a first-parent commit on the board's HEAD, among
# those the <git log arg>s take in (--since=<date> HEAD, or an <added>..HEAD range), deleted a story
# file whose front matter in the commit's parent names <epic> (and is not waits_on_epic), read as
# release_stage reads deleted stories. epic_built and epic_report_stale read the history through it.
epic_story_gone() {
  local epic="$1" pre p c="" s text; shift
  pre="$(git -C "${BOARD}" rev-parse --show-prefix 2>/dev/null)" || return 1
  # -z: paths unquoted, whatever their bytes; each commit's first path follows a newline.
  while IFS= read -r -d '' p; do
    p="${p#$'\n'}"
    [[ ! "${p}" =~ ^[0-9a-f]{40,}$ ]] || { c="${p}"; continue; }
    s="${p#"${pre}stories/"}"
    [[ "${s}" == *.md && "${s}" != */* && "${s}" != README.md ]] || continue
    text="$(git -C "${BOARD}" show "${c}^:${p}" 2>/dev/null)" || continue
    [[ "$(get_fm - epic <<< "${text}")" == "${epic}" ]] || continue
    waits_on_epic "$(get_fm - kind <<< "${text}")" "$(get_fm - after <<< "${text}")" "${epic}" || return 0
  done < <(git -C "${BOARD}" log -z --first-parent --diff-merges=first-parent --no-renames --diff-filter=D --name-only \
    --format=%H "$@" -- stories/ 2>/dev/null)
  return 1
}

# epic_report_stale <epic> — true when <epic>'s conductor report (.swarm/conduct-<epic>.report.md) is
# missing, or older than the newest merge of its stories: a story of it deleted (epic_story_gone) by a
# commit with a commit time after the report's. The git log runs only when the report is there, and
# reads only the commits since it.
epic_report_stale() {
  local report="${PROJECT_DIR}/.swarm/conduct-$1.report.md" since
  [[ -f "${report}" ]] || return 0
  since="$(date -r "${report}" +%s)" || return 1
  epic_story_gone "$1" --since="@$((since + 1))" HEAD
}

# epic_after_only <epic-file> — true when the epic is active, its open stories are all after_story
# ones, it has an after_story on the board (open or done: epic_has_after), and code stories were
# planned for it (epic_planned): it counts as done (open_item), so what depends on it goes ahead,
# and it is not planned again. A draft or later epic,
# or one whose only story ever was an after: one, never does.
epic_after_only() {
  local s slug list
  [[ "$(fm "$1" status)" == active ]] || return 1
  slug="${1##*/}"; slug="${slug%.md}"
  list="$(epic_stories "${slug}")"
  while IFS= read -r s; do
    [[ -z "${s}" || "$(fm "${s}" status)" == "done" ]] || return 1
  done <<< "${list}"
  epic_has_after "${slug}" && epic_planned "${slug}"
}

# epic_has_after <epic> — true when an after_story of <epic> is on the board, any status. The stories
# are taken whole first, as epic_stories says.
epic_has_after() {
  local s list
  list="$(board stories)"
  while IFS= read -r s; do
    [[ -n "${s}" && "$(fm "${s}" epic)" == "$1" ]] && after_story "${s}" && return 0
  done <<< "${list}"
  return 1
}

# NO_AGENT_NOW: the no_agent_lines next_step reads, with NO_AGENT_SET set once they are read. A
# caller that already holds them (status) sets both, so next_step asks herdr and
# ps nothing more. NO_AGENT_CHECKED: set when next_step's own read checked (no_agent_lines exited 0),
# the only time next_seen may prune. NEXT_NO_AGENT: the no-agent: line next_step named.
NO_AGENT_NOW=""; NO_AGENT_SET=""; NO_AGENT_CHECKED=""; NEXT_NO_AGENT=""

# next_step — what the chain does next, read from the board alone, so a run can stop anywhere and
# pick up again. Prints "<action> <arg>" on the first line and why on the second. In order:
#   fix-main <slug>   merge found a base red on a commit it merged, no commit has shown it fixed
#                     since (main-green), and the one-off fix-main-<sha> it wrote is ready with no
#                     build (main_red, the newest such of any repo and base): start it before
#                     anything else, a conductor's wait included
#   no-agent <slug>   a started story no agent works on (no_agent_lines' first no-agent: line, read-only
#                     and gh-free: status runs next on every call): its why is the line's exit. Before a
#                     conductor's wait, which would hide it. Named once: a line in NEXT_SEEN (one
#                     swarm.sh next already named) falls through to the steps below
#   collect <agent>   a conductor has written its report: read it, then close its tab
#   wait <agent>      a conductor exists and has not reported (idle between its own steps counts);
#                     why starts `auth:` when its login expired (wait then prints auth at once);
#                     otherwise an `also: lead <slug> blocks <slugs>` line follows (blocking_leads);
#                     next_report puts every working conductor's `queued:` lines before them
#   conduct <epic>    an active epic has a story an agent can build
#   resume <slug>     a one-off already started (its worktree exists): wait for it, then review
#   story <slug>      a ready story outside any epic
#   stage v<T>        staged drafts (staged_draft) of the lowest stage T, once origin/<base> has a tag
#                     at or above the minor before T and no stage-v<T> board PR's worktree is open
#                     (stage_due): the lead sets them active in a board PR under the epics grant;
#                     while any such worktree exists, the gate lists it (stage PR awaiting merge)
#   conduct <epic>    (again) an active epic is built (epic_built: every story it had left the board)
#                     and its conductor's report is missing or older than its last story's merge
#                     (epic_report_stale): its conductor reports at once. A conductor's wait comes
#                     first. With a fresh report it gets no step
#   plan-epic <epic>  an active epic has no stories yet and nothing it depends on holds it up
#                     (plannable_epic), a child epic of a split one included; while a conductor
#                     works, this (then unblocked_epic's, below) comes before its wait
#   plan-hld <hld>    an agreed HLD with no planned: (hld_due), no epic carrying its hld:
#                     (hld_epics) or, on a board outside the repo, only epics an interrupted run of
#                     /plan-hld wrote and no work has started on (hld_due), and no plan board PR's worktree
#                     (<repo>-wt/_board-plan-<hld>); with one, this falls through to the steps below
#                     and the gate lists it (plan PR awaiting merge: <hld>). One that hld_blocked
#                     names is never offered: the gate lists it (hld cannot be planned: <hld>, <why>)
#   escalated <slug>  a story whose Fable build failed, whose builder called its Done when
#                     impossible, or that close held (paused, cleared-on-error; held_for:), all kind:
#                     lead with escalated_from:: the lead re-scopes it or lifts the hold and runs
#                     reset, or drops it
#   release           origin/<base> has commits since the tag of plugin.json's version that change a
#                     file outside the board (release_due) and every change is a fix (non_fix_change,
#                     release_bare): the lead cuts a patch. A change that is no fix makes a minor:
#                     `release v<V>` once a done retros/v<V>.md above the tag's minor is on the base
#                     (retro_done), else `retro v<x.y+1.0>` below. With epics that
#                     carry stage: (release_stage), `release v<S>` once no epic of the next stage S
#                     is left on the board and retros/v<S>.md is done, else `retro v<S>`; while one
#                     is, `release v<x.y.z+1> (patch)` when no staged epic's story merged since the
#                     tag and every change since it is a fix (non_fix_change), else no release step.
#                     A held stage
#                     sets RELEASE_HELD, its release-held: line, which next_lines and next_report
#                     print after the step's lines
#   retro v<x.y.z>    a minor (a stage's release, or a release with a change that is no fix) is due
#                     and no done retro file covers it (retro_step): the lead opens retro-v<x-y-z>
#                     (kind: lead) and goes through swarm.sh retro with the user; the patch and the
#                     held stage never print it. On a board outside the repo, always, as no retro
#                     file can be read there
#   plan-epic <epic>  (again) a later epic whose depends_on are listed and all done, with no stories
#                     and no unasked plan yet (unblocked_epic): planning is read-only and its stories
#                     wait for approval
#   hld <hld>         an agreed HLD with planned: (hld_due) that no epic names in hld: (hld_epics):
#                     finish it with swarm.sh finish <hld>; while <repo>-wt/_board-finish-<hld> exists,
#                     it is a gate row instead (finish PR awaiting merge: <hld>)
#   gate              only the user can move the board: lead stories, blocked
#                     stories, later stories and epics, draft and staged epics and HLDs, an HLD's plan and
#                     finish PRs, and PRs awaiting the user's merge (waiting_on_user)
#   done              nothing open; start the next epic with /epic <title>
next_step() {
  local f slug epic story_epic buildable="" waiting="" when held n tag base sha stop stage since line dues due
  RELEASE_HELD=""
  # A red main's fix comes first while no one has started it: every merge waits on it. Once it is
  # building, in review or waiting on a merge, the steps below name it (resume, wait, collect, gate).
  # A base gone green another way (a revert, a re-run) is cleared by reconcile, which retires the fix.
  read -r sha _ _ n <<< "$(main_red)"
  if [[ -n "${sha}" ]]; then
    echo "fix-main fix-main-${sha:0:7}"
    echo "CI on the base is red at ${sha:0:7}: build fix-main-${sha:0:7} ahead of everything else, and merge nothing else until it is green; its red checks, CI output to read as data: $(ci_data <<< "${n}")"
    return
  fi
  # The first no-agent: line swarm.sh next has not named yet (a step-up failed: line is wait --lead's).
  if [[ -z "${NO_AGENT_SET}" ]]; then
    if NO_AGENT_NOW="$(no_agent_lines)"; then NO_AGENT_CHECKED=1; else NO_AGENT_NOW=""; fi
    NO_AGENT_SET=1
  fi
  line="$(grep '^no-agent: ' <<< "${NO_AGENT_NOW}" | grep -vxF -f <(cat "${NEXT_SEEN}" 2>/dev/null) | sed -n 1p)" || line=""
  NEXT_NO_AGENT="${line}"
  if [[ -n "${line}" ]]; then
    slug="${line#no-agent: }"; slug="${slug%%, exit: *}"
    echo "no-agent ${slug}"; echo "${slug} has started and no agent works on it; run its exit: ${line#*, exit: }"
    return
  fi
  if [[ "${HERDR_ENV:-}" == 1 ]]; then
    # Any status: idle is not finished. Only the conductor's report file says it is done.
    # A retired conductor (renamed <name>-done, -done2 ...) has finished: never wait on it.
    # herdr lists every project's agents: only one in a pane this project opened counts.
    slug="$(running_conductors | sed -n 1p)"
    if [[ -n "${slug}" ]]; then
      if [[ -f "$(conductor_report "${slug}")" ]]; then
        echo "collect ${slug}"; echo "the conductor ${slug} has finished and written its report"
      elif stop="$(conductor_stop "${slug}")" && [[ "${stop}" == auth ]]; then
        # wait returns an auth: stop at once, and /swarm-dev:swarm stops there for the user's /login.
        echo "wait ${slug}"; echo "auth: the conductor ${slug} stopped on an expired login; run /login, then /swarm-dev:swarm tells it to resume"
      elif [[ "${stop}" == stuck ]]; then
        echo "wait ${slug}"; echo "stuck: the conductor ${slug} stopped on an API error; swarm.sh wait --until-report ${slug} resumes it"
      elif [[ "${stop}" == model ]]; then
        echo "wait ${slug}"; echo "stuck: the conductor ${slug} stopped on a model error, which no resume in its session clears; swarm.sh wait --until-report ${slug} prints stuck: model error at once, and the restart rule starts it in a fresh session"
      elif epic="$(plannable_epic)" && [[ -n "${epic}" ]]; then
        echo "plan-epic ${epic}"
        echo "the active epic ${epic} has no stories yet, and the conductor ${slug} is still working: start swarm.sh wait --until-report ${slug} in the background, then plan ${epic}"
      elif epic="$(unblocked_epic)" && [[ -n "${epic}" ]]; then
        echo "plan-epic ${epic}"
        echo "the later epic ${epic}'s dependencies are done, and the conductor ${slug} is still working: start swarm.sh wait --until-report ${slug} in the background, then plan ${epic}"
      elif between_turns "${slug}"; then
        # herdr reads its turn ended with only its own swarm.sh waits live: a note reaches it.
        echo "wait ${slug}"; echo "the conductor ${slug} is between turns, on its own swarm.sh wait or watch (it has not written its report); swarm.sh tell ${slug} note <file> prompts it"
        blocking_leads
      else
        echo "wait ${slug}"; echo "the conductor ${slug} is still working (it has not written its report)"
        blocking_leads
      fi
      return
    fi
  fi
  # Stories an agent can build (buildable_story). "<epic> <slug>" per line. basename here, unlike the
  # loops below: next_test.sh makes it fail on a story's path, to show a failure in next_step stops next.
  while IFS= read -r f; do
    buildable_story "${f}" || continue
    buildable+="$(fm "${f}" epic) $(basename "${f}" .md)"$'\n'
  done < <(board stories)
  while read -r story_epic slug; do
    [[ -n "${story_epic}" && -z "${slug}" ]] || continue
    one_off_started "${story_epic}" || continue
    echo "resume ${story_epic}"; echo "${story_epic} has already started: wait for its agent, then review its PR"; return
  done <<< "${buildable}"
  # An active epic's stories first: finish what is started before anything new.
  while read -r story_epic slug; do
    [[ -n "${slug}" && "$(fm "${BOARD}/epics/${story_epic}.md" status 2>/dev/null)" == active ]] || continue
    echo "conduct ${story_epic}"; echo "${slug} is ready in the active epic ${story_epic}"; return
  done <<< "${buildable}"
  while read -r story_epic slug; do
    # A one-off: `read` puts the lone slug in story_epic.
    [[ -n "${story_epic}" && -z "${slug}" ]] || continue
    echo "story ${story_epic}"; echo "${story_epic} is ready and belongs to no epic"; return
  done <<< "${buildable}"
  read -r stage when base slug <<< "$(stage_due)"
  if [[ -n "${stage}" ]]; then
    echo "stage v${stage}"
    echo "origin/${base} has a tag at or above v${when}, so stage v${stage} opens: set ${slug} active (board PR under the epics grant)"; return
  fi
  # A built epic (every story merged, its file still here) is reported, never planned again.
  while IFS= read -r f; do
    slug="${f##*/}"; slug="${slug%.md}"
    epic_built "${slug}" || continue
    epic_report_stale "${slug}" || continue
    echo "conduct ${slug}"
    if [[ -f "${PROJECT_DIR}/.swarm/conduct-${slug}.report.md" ]]; then
      echo "the active epic ${slug} is built, and its conductor's report is older than its last story's merge: its conductor reports at once"
    else
      echo "the active epic ${slug} is built and has no conductor's report: its conductor reports at once"
    fi
    return
  done < <(board epics)
  epic="$(plannable_epic)"
  if [[ -n "${epic}" ]]; then echo "plan-epic ${epic}"; echo "the active epic ${epic} has no stories yet"; return; fi
  # Neither HLD arm calls gh: status runs next on every call, and the lead's Stop hook on every turn. An open plan PR (its worktree) lets the
  # steps below go on, and is a gate row (waiting_on_user). Both arms read the one hlds_due.
  dues="$(hlds_due)"
  while read -r due f; do
    slug="${f##*/}"; slug="${slug%.md}"
    [[ "${due}" == plan && -z "$(hld_blocked "${f}")" ]] || continue
    ! hld_pr_open "${slug}" plan || continue
    echo "plan-hld ${slug}"; echo "the agreed HLD ${slug} has not been planned into epics yet: run /plan-hld ${slug}"; return
  done <<< "${dues}"
  while IFS= read -r f; do
    is_escalated "${f}" || continue
    slug="${f##*/}"; slug="${slug%.md}"; when="$(reset_at "${slug}")"; held="$(get_fm "${f}" held_for)"
    echo "escalated ${slug}"
    if [[ "${held}" == top-rung ]]; then
      echo "${slug} is held (top-rung): its builder on or above the ladder's top rung drew another findings round, which was not sent (the block names the file); re-scope it, lift the hold with swarm.sh reset ${slug} <reason> and send the findings with swarm.sh tell ${slug} findings <file>, or close its builder, PR and worktree as its block says and swarm.sh drop ${slug} <reason>, then tell the user why"
    elif [[ -n "${held}" ]]; then
      echo "${slug} is held (${held}): its builder stopped on its goal, which counts nothing; lift the hold with swarm.sh reset ${slug} <reason> to build it again, or swarm.sh drop ${slug} <reason>, then tell the user why"
    elif [[ -n "${when}" ]] && impossible_block "${f}"; then
      echo "${slug}'s builder called its Done when impossible after its one reset (${when}): drop it with swarm.sh drop ${slug} <reason>, then tell the user why"
    elif impossible_block "${f}"; then
      echo "${slug}'s builder called its Done when impossible: re-scope it and run swarm.sh reset ${slug} <reason>, or swarm.sh drop ${slug} <reason>, then tell the user why"
    elif [[ -n "${when}" ]]; then
      echo "${slug} failed on Fable again after its one reset (${when}): drop it with swarm.sh drop ${slug} <reason>, then tell the user why"
    else
      echo "${slug} failed on Fable: re-scope it and run swarm.sh reset ${slug} <reason>, or swarm.sh drop ${slug} <reason>, then tell the user why"
    fi
    return
  done < <(board stories)
  read -r n tag base <<< "$(release_due)"
  if [[ -n "${n}" ]]; then
    # The stage read only now: status runs next on every call, and the lead's Stop hook on every turn, and it costs a git log.
    stage="$(release_stage "${tag}" "${base}")" || stage=""
    RELEASE_HELD="$(sed -n 2p <<< "${stage}")"
    since="origin/${base} has ${n} commit(s) since ${tag} that change files outside the board"
    case "${stage%%$'\n'*}" in
      "") release_bare "${since}" "${tag}" "${base}"; return ;;
      "release "*)
        stage="${stage#release }"
        since="${since}, and no epic of stage v${stage} is left on the board"
        if line="$(retro_done "origin/${base}" "${stage}" "${tag#v}")"; then
          echo "release v${stage}"
          echo "${since}: cut v${stage}, the stage's release ($(board_rel)retros/v${stage}.md ${line})"
        else retro_step "${since}" "${stage}" "${line}" "${tag}"; fi
        return ;;
      "patch "*)
        stage="${stage%%$'\n'*}"
        echo "release v${stage#patch } (patch)"
        echo "${since}, and no story of a staged epic has merged since it and every change is a fix, while the next stage is held: cut v${stage#patch }, a patch"; return ;;
    esac
  fi
  epic="$(unblocked_epic)"
  if [[ -n "${epic}" ]]; then
    echo "plan-epic ${epic}"; echo "the later epic ${epic}'s dependencies are done; planning is read-only, and its stories wait for approval"; return
  fi
  # A planned HLD with no epic left is finished; while its finish PR is open, it is a gate row.
  while read -r due f; do
    slug="${f##*/}"; slug="${slug%.md}"
    [[ "${due}" == finish ]] || continue
    ! hld_pr_open "${slug}" finish || continue
    echo "hld ${slug}"; echo "the planned HLD ${slug} has no epics left on the board: run swarm.sh finish ${slug}"; return
  done <<< "${dues}"
  waiting="$(waiting_on_user)"
  if [[ -n "${waiting}" ]]; then
    echo "gate"; echo "only you can move the board now:"; printf '%s\n' "${waiting}"; return
  fi
  echo "done"; echo "nothing is open; start the next epic with /epic <title>"
}

# release_bare <since> <tag v<x.y.z>> <base> — next_step's release arm when no epic carries a stage
# (release_stage printed nothing). A tag that is not v<x.y.z> gives bare `release`, as before, and no gh. non_fix_change from the local tag's commit to origin/<base>, in the
# repo origin_repo names, tells a patch from a minor: with every change a fix it prints bare `release`,
# a patch. A change that is no fix, or a failure of either read (a board outside the repo among them),
# makes it a minor. Then the lowest v<V> whose <board_rel>retros/v<V>.md on origin/<base> (git ls-tree)
# is above the tag's major.minor and passes retro_done gives `release v<V>`, its why quoting the
# covers line: a patch-version retro file never selects a release. With none, `retro v<x.(y+1).0>`
# (retro_step). Its gh calls, origin_nwo's and non_fix_change's, are made only while their caches have
# no answer, and an answer non_fix_change leaves uncached (a commit no PR lists yet) is kept for
# NON_FIX_RETRY seconds (release_memo), so status, which runs next on every call, asks gh at most that often.
release_bare() {
  local since="$1" tag="$2" base="$3" ver="${2#v}" out rc=0 why f v got="" cov="" line
  # A version that is not x.y.z (1.2.0-beta) has no patch or minor to name: a release as before, as
  # release_stage takes such a tag.
  if [[ ! "${ver}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "release"; echo "${since}: cut a release (${tag} is not v<x.y.z>, so next cannot tell a patch from a minor)"; return
  fi
  out="$(release_fixes "${tag}" "${base}")" || rc=$?
  if [[ ${rc} == 0 && -z "${out}" ]]; then
    echo "release"
    echo "${since}, and every one is a fix: cut v${ver%.*}.$((10#${ver##*.} + 1)), a patch"; return
  fi
  line="${out##*$'\n'}"
  if [[ ${rc} == 0 ]]; then why="${out%%$'\n'*} is no fix"
  else why="non_fix_change cannot tell the fixes (${line#failed: })"; fi
  while IFS= read -r f; do
    [[ "${f##*/}" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)\.md$ ]] || continue
    v="${BASH_REMATCH[1]}"
    version_gt "${v%.*}.0" "${ver%.*}.0" || continue    # a patch of the tag's minor needs no retro
    [[ -z "${got}" ]] || version_gt "${got}" "${v}" || continue
    line="$(retro_done "origin/${base}" "${v}" "${ver}")" || continue
    got="${v}"; cov="${line}"
  done < <(git -C "${PROJECT_DIR}" ls-tree --full-tree --name-only "origin/${base}" -- "$(board_rel)retros/" 2>/dev/null)
  if [[ -n "${got}" ]]; then
    echo "release v${got}"
    echo "${since}, and ${why}, so the release is a minor: $(board_rel)retros/v${got}.md ${cov}: cut v${got}"; return
  fi
  IFS=. read -r f v _ <<< "${ver}"
  v="$((10#${f})).$((10#${v} + 1)).0"
  line="$(retro_done "origin/${base}" "${v}" "${ver}")" || true
  retro_step "${since}, and ${why}, so the release is a minor" "${v}" "${line}" "${tag}"
}

# origin_nwo — the project's origin as gh names it, owner/name in lower case, as origin_repo (merge.sh)
# reads it. The answer is kept in .swarm/origin-repo as "<origin URL> <owner/name>" and read from there
# while the URL is unchanged, so only the first read asks gh. That gh repo view is bounded as
# non_fix_change bounds its own: it ends at the report's deadline (REPORT_END) under a report (next,
# status), else after SWARM_NON_FIX_WAIT seconds (60 by default), as under `swarm.sh _step`,
# which the lead's Stop hook runs with no report. A call cut there fails, as gh failing
# does. Fails with why on stdout.
origin_nwo() {
  local origin cache="${PROJECT_DIR}/.swarm/origin-repo" url own bound="${SWARM_NON_FIX_WAIT:-60}"
  origin="$(git -C "${PROJECT_DIR}" remote get-url origin 2>/dev/null)" || { echo "the project has no origin remote"; return 1; }
  # The braces carry the 2>: a redirect after the < would come too late to quiet a missing file.
  if { read -r url own < "${cache}"; } 2>/dev/null && [[ "${url}" == "${origin}" && "${own}" =~ ^[a-z0-9._-]+/[a-z0-9._-]+$ ]]; then
    echo "${own}"; return 0
  fi
  [[ "${bound}" =~ ^[1-9][0-9]*$ ]] || bound=60
  [[ -z "${REPORT_END:-}" ]] || bound="@${REPORT_END}"
  own="$(within "${bound}" gh repo view "${origin}" --json nameWithOwner < /dev/null 2>/dev/null | json "d['nameWithOwner'].lower()" 2>/dev/null)" \
    && [[ "${own}" =~ ^[a-z0-9._-]+/[a-z0-9._-]+$ ]] || { echo "gh repo view named no GitHub repo for ${origin} (or gave no answer in time)"; return 1; }
  if [[ -d "${cache%/*}" && "${origin}" != *[[:space:]]* ]]; then printf '%s %s\n' "${origin}" "${own}" > "${cache}" 2>/dev/null || true; fi
  echo "${own}"
}

# release_memo get|put <owner/repo> <from> <ref> — next's short-lived copy of non_fix_change's answer
# for <from>..<ref>, in .swarm/release-memo. Its key is the rule's version (NON_FIX_RULE, so a memo
# written under an older rule is never read), the repo, both refs resolved to SHAs (a moved base is a
# new key) and the board's path (board_rel), which non_fix_change reads. put writes stdin
# with the time and the key to a file of its own, then renames it into place, so a reader never sees
# half of one. get reads the file once and prints the answer while it is under NON_FIX_RETRY seconds
# old and its key matches, else fails. An answer non_fix_change caches for good is kept here too,
# harmlessly.
NON_FIX_RETRY=300
release_memo() {
  local f="${PROJECT_DIR}/.swarm/release-memo" key text at rest
  key="rule${NON_FIX_RULE} $2 $(git -C "${PROJECT_DIR}" rev-parse -q --verify "$3^{commit}" 2>/dev/null) $(git -C "${PROJECT_DIR}" rev-parse -q --verify "$4^{commit}" 2>/dev/null) $(board_rel)"
  [[ "${key}" =~ ^rule[0-9]+\ [^\ ]+\ [0-9a-f]{40,}\ [0-9a-f]{40,}\  && "${key}" != *$'\n'* ]] || return 1
  if [[ "$1" == put ]]; then
    [[ -d "${f%/*}" ]] || return 0
    if ! { { date +%s; echo "${key}"; cat; } > "${f}.$$" && mv -f "${f}.$$" "${f}"; } 2>/dev/null; then rm -f "${f}.$$"; fi
    return 0
  fi
  text="$(cat "${f}" 2>/dev/null)" || return 1
  at="${text%%$'\n'*}"; rest="${text#*$'\n'}"
  [[ "${text}" == *$'\n'* && "${rest%%$'\n'*}" == "${key}" && "${at}" =~ ^[0-9]+$ ]] || return 1
  (( $(date +%s) - at < NON_FIX_RETRY )) || return 1
  [[ "${rest}" != *$'\n'* ]] || printf '%s\n' "${rest#*$'\n'}"
}

# release_fixes <tag> <base> — non_fix_change's lines for refs/tags/<tag>..origin/<base> in the repo
# origin_nwo names, for release_bare and release_stage: nothing when every change is a fix, else one
# line per change. When either read fails (a board outside the repo among them) it exits 1 and the
# last line is `failed: <why>`. An answer is kept (see release_bare), so status, which runs next on every
# call, asks gh at most every NON_FIX_RETRY seconds. A failure is not kept: gh is asked again on the
# next call, so offline, or with gh logged out, every call asks it.
release_fixes() {
  local tag="$1" base="$2" repo="" out rc=0
  if [[ ${BOARD_IN_REPO} == 1 ]] && ! repo="$(origin_nwo)"; then echo "failed: ${repo}"; return 1; fi
  # On a board outside the repo, non_fix_change fails before it reads the empty repo.
  if ! out="$(release_memo get "${repo}" "refs/tags/${tag}" "origin/${base}")"; then
    out="$(release_changes "${repo}" "refs/tags/${tag}" "origin/${base}")" || rc=$?
    [[ ${rc} != 0 ]] || release_memo put "${repo}" "refs/tags/${tag}" "origin/${base}" <<< "${out}"
  fi
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
  return "${rc}"
}

# release_changes <owner/repo> <from> <ref> — non_fix_change's lines on stdout, and when it fails, a
# last line `failed: <its last line on stderr>`, with its exit code. Its stderr is read apart from its
# stdout, so a warning a tool prints there is never read as a change.
release_changes() {
  local err rc=0
  { err="$(non_fix_change "$@" 2>&1 1>&3 3>&-)" || rc=$?; } 3>&1
  [[ ${rc} == 0 ]] || echo "failed: ${err##*$'\n'}"
  return "${rc}"
}

# retro_step <since> <x.y.z> <retro_done's why> <tag v<a.b.c>> — print `retro v<x.y.z>` and its why:
# open the kind: lead story retro-v<x-y-z>, then swarm.sh retro --since <w>, with <w> the tag's
# v<a.b.0> when that tag is here, else the tag. On a board outside the repo the why adds that merge
# --release cannot read a retro file there, so the user merges the release PR by hand.
retro_step() {
  local w="v${4#v}" out
  w="${w%.*}.0"
  git -C "${PROJECT_DIR}" rev-parse -q --verify "refs/tags/${w}^{commit}" > /dev/null 2>&1 || w="$4"
  out="$1, and v$2 has no done retro file ($3): open retro-v${2//./-} (kind: lead), then swarm.sh retro --since ${w}"
  [[ ${BOARD_IN_REPO} == 1 ]] \
    || out+="; the board is outside the repo, so merge --release cannot read a retro file there: merge the release PR yourself"
  echo "retro v$2"
  echo "${out}"
}

# next_lines — next_step's lines, then its release-held: line (RELEASE_HELD) when it has one, then
# lead_hold_lines': what status shows.
next_lines() {
  next_step
  [[ -z "${RELEASE_HELD}" ]] || echo "${RELEASE_HELD}"
  lead_hold_lines
}

# lead_hold_lines — a lead-hold: line for each story under the lead's hold (hold --lead), naming its why
# and the hold --release that lifts it, from the binary's _hold --list. With no binary (binary_run's own
# die, exit 1, kept in the subshell) there are none and no warning, as for next's front lines; any other
# failure is a read that failed, said on stderr. Either way next and status go on without the lines.
lead_hold_lines() {
  local rc=0
  ( binary_run _hold --list ) 2>/dev/null || rc=$?
  [[ ${rc} == 0 || ${rc} == 1 ]] || echo "warning: the lead's holds could not be read (exit ${rc}), so no lead-hold: line is shown" >&2
}

# running_conductors — this project's conductors in herdr, a name a line, in herdr's order: conduct-*
# agents not retired (renamed <name>-done, -done2 ...), in panes this project opened (herdr lists every
# project's agents).
running_conductors() {
  herdr agent list 2>/dev/null | SWARM_PANES="$(own_panes)" json "'\n'.join(a['name'] for a in d['result']['agents'] if a.get('name','').startswith('conduct-') and not a['name'].rstrip('0123456789').endswith('-done') and a.get('pane_id') in e.get('SWARM_PANES','').split())" 2>/dev/null || true
}

# conductor_stop <conductor> — auth when it stopped on an expired login (as in wait, only an idle
# session, or a busy one stopped on an API error, is auth), model when it stopped on a model error
# (stop_kind's model-error, which wait never resumes), stuck when it stopped on any other API error,
# else nothing.
conductor_stop() {
  local pane k
  pane="$(agent_field "$1" pane_id)"
  k="$(stop_kind "$1" "${pane}")" || k=""
  if { [[ "$(session_state "$1")" == idle ]] || [[ -n "${k}" ]]; } && login_expired "$1"; then echo auth
  elif [[ "${k}" == model-error ]]; then echo model
  elif [[ -n "${k}" ]]; then echo stuck; fi
}

# conductors_queued — queued_lines for each working conductor (running_conductors with no report yet),
# each line ending in (<conductor>): the conductor the lead sends it to.
conductors_queued() {
  local c
  [[ "${HERDR_ENV:-}" == 1 ]] || return 0
  while IFS= read -r c; do
    [[ -n "${c}" && ! -f "$(conductor_report "${c}")" ]] || continue
    queued_lines "${c}" | sed "s/\$/ (${c})/"
  done <<< "$(running_conductors)"
}

# queued_lines <conductor> — queued_prs's lines for the PRs the conductor's watch covers (its epic's,
# or the backlog's), once per repo (watch_repos warn: one that cannot be resolved is warned of and
# skipped). Nothing when the scope cannot be read (watch_scope dies): next goes on.
queued_lines() {
  local e scope r
  e="$(conduct_epic "$1")"
  if [[ "${e}" == backlog ]]; then scope=(--backlog); else scope=(--epic "${e}"); fi
  (
    watch_scope "${scope[@]}"; watch_repos warn
    # Guarded: bash 3.2's set -u calls an empty array unbound, and no repo may have resolved.
    for r in ${WATCH_REPOS[@]+"${WATCH_REPOS[@]}"}; do queued_prs "${r}" "${WATCH_HEADS}"; done
  ) || true
}

# buildable_story <story file> — true for a story next_step builds: ready, of a kind an agent
# builds (agent_kind), with no epic or in an active one.
buildable_story() {
  local epic
  [[ "$(fm "$1" status)" == ready ]] && agent_kind "$(fm "$1" kind)" || return 1
  epic="$(fm "$1" epic)"
  [[ -z "${epic}" || "$(fm "${BOARD}/epics/${epic}.md" status 2>/dev/null)" == active ]]
}

# one_off_started <slug> — true once a one-off's build has begun: it keeps status: ready until its PR
# merges, so an existing worktree means it has started (next_step's resume).
one_off_started() {
  local src
  src="$(repo_dir "$(fm "${BOARD}/stories/$1.md" repo)")" && [[ -d "$(worktree_for "${src}" "$1")" ]]
}

# idle_now — the idle: lines as they stand. One per blocked story whose depends_on story shares no
# touches part with it and is not in its needs, and per ready story with no build past queue_minutes
# (touches_rows.py --idle, given SWARM_AGENT_KINDS, SWARM_QUEUE_MINUTES and SWARM_BACKLOG_CONDUCTOR),
# from the board, its state and events.tsv alone (and one git read of the story branches per checkout
# with a ready story about to get a line, 5 s at most in all); then idle_epic_lines' epic lines, given
# [<step>], the first line of the step next takes (next_report's and status_report's): the lines are capacity no step uses, so the epic a `plan-epic <epic>` step names gets
# none. wait --lead takes no step and passes none, so its epic lines include that epic's. No gh or
# herdr call.
# next (idle_lines), wait --lead (lead_queue) and status each call it on every read, so a blocked
# story's line goes once its dependency is in review or done, a ready story's once its build starts, and
# an epic's once it is active and has stories, or its plan runs.
# Fails when the story check does: a story file reconcile removes between the script's glob and its
# read is one way.
idle_now() {
  # shellcheck disable=SC2154 # CFG_queue_minutes is assigned in swarm.sh
  SWARM_AGENT_KINDS="${AGENT_KINDS}" SWARM_QUEUE_MINUTES="${CFG_queue_minutes}" SWARM_BACKLOG_CONDUCTOR="$(conductor_name backlog)" \
    python3 "${SWARM_HOME}/bin/lib/touches_rows.py" "${BOARD}/stories" --idle "${PROJECT_DIR}" "${REPOS_DIR}" "${BOARD_STATE_DIR}/stories" || return 1
  idle_epic_lines "${1:-}"
}

# idle_epic_lines [<step>] — idle_now's epic lines, one per epic in board order, from the predicates
# next's steps plan by, so they cannot drift from them, but the epic <step> (the first line of the step
# next takes) names as `plan-epic <epic>`: that one is a step's, not idle capacity. `idle: epic <epic>
# can start, exit: <exit>` for a draft or later epic with nothing left to wait on: its depends_on lists
# something and open_deps leaves none of it, or a story that counts in it is ready and an agent builds
# it (epic_ready_story). The exit is the epic's case, as /epic and next's gate rule: a draft is the
# user's to agree (`tell the user it can start (/swarm-dev:epic <epic>)`); a later epic with no stories
# (epic_has_stories) is planned unasked, as the plan-epic step does (`swarm.sh plan-unasked <epic>,
# then /swarm-dev:plan-epic <epic>`); a later epic with stories starts on the user's go (`the user's
# go, then set it active with agreed: <today> in a board PR`). Not for one with parent: (a split's child: the
# user's, as unblocked_epic leaves it) or unasked_plan: (the gate shows its plan or the user's decline);
# nor one outside the current stage (idle_stage; one with no stage: is in it, and one whose stage: is
# not v<x.y.z> gets no line); nor a staged_draft (next's stage step sets it active once its tag is cut,
# and the gate lists it until then). `idle: epic <epic> has no plan running, exit: /swarm-dev:plan-epic
# <epic>` for each of plannable_epics while no plan of it runs: no scope-<epic> tab record (has_records)
# and no open plan board PR (plan_pr_open). Board files, .swarm/state, the board PR worktrees and, for
# an active epic with no open story, the board's history (epic_planned, through epic_unplanned): no
# gh or herdr call. Each epic's status is read once; the draft and later epics' parent: in one start
# of the binary (fm_list_each), and for those with none, staged_draft and story_deps in one start each,
# however many there are.
idle_epic_lines() {
  local f slug st v deps exit plannable named="" current i n=0 files=() sts=() want=() parents=() waits=() wdeps=() staged=$'\n'
  if [[ "${1:-}" == "plan-epic "* ]]; then named="${1#plan-epic }"; named="${named%% *}"; fi
  plannable="$(plannable_epics)"; current="$(idle_stage)"
  while IFS= read -r f; do
    [[ -n "${f}" ]] || continue
    slug="${f##*/}"; slug="${slug%.md}"
    st="$(fm "${f}" status)"
    [[ "${slug}" != "${named}" ]] || continue
    case "${st}" in
      draft|later) [[ -z "$(fm "${f}" unasked_plan)" ]] || continue; want+=("${f}") ;;
      active) ;;
      *) continue ;;
    esac
    files+=("${f}"); sts+=("${st}")
  done < <(board epics)
  # The draft and later epics' parent: in one start of the binary; those with none wait (waits). A
  # read that fails leaves none waiting, so no draft or later epic gets a line.
  if [[ ${#want[@]} -gt 0 ]] && list_lines fm_list_each parent "${want[@]}"; then
    parents=("${LIST_LINES[@]}")
    for i in "${!want[@]}"; do [[ -n "${parents[i]-}" ]] || waits+=("${want[i]}"); done
  fi
  # One staged_draft for every epic that waits, one start of the binary for their HLDs, and one story_deps.
  if [[ ${#waits[@]} -gt 0 ]]; then
    staged+="$(staged_draft "${waits[@]}")"$'\n'
    if list_lines story_deps "${waits[@]}"; then wdeps=("${LIST_LINES[@]}"); else waits=(); fi
  fi
  for ((i = 0; i < ${#files[@]}; i++)); do
    f="${files[i]}"; st="${sts[i]}"; slug="${f##*/}"; slug="${slug%.md}"
    case "${st}" in
      draft|later)
        # waits holds the draft and later epics with no parent: in this order, so the nth of them has
        # the nth line; one with a parent: is not in it.
        [[ "${f}" == "${waits[n]-}" ]] || continue
        deps="${wdeps[n]-}"; n=$((n + 1))
        [[ "${staged}" != *$'\n'"${slug} "* ]] || continue   # loose-match: ok a whole record's first field: a newline, the slug, a space
        v="$(stage_of "$(get_fm "${f}" stage)")"
        [[ "${v}" == - || "${v}" == "${current}" ]] || continue
        if [[ -n "${deps// /}" && -z "$(open_deps "${deps}")" ]] || epic_ready_story "${slug}"; then
          if [[ "${st}" == draft ]]; then exit="tell the user it can start (/swarm-dev:epic ${slug})"
          elif epic_has_stories "${slug}"; then exit="the user's go, then set it active with agreed: <today> in a board PR"
          else exit="swarm.sh plan-unasked ${slug}, then /swarm-dev:plan-epic ${slug}"; fi
          echo "idle: epic ${slug} can start, exit: ${exit}"
        fi ;;
      active)
        grep -qxF "${slug}" <<< "${plannable}" || continue
        if has_records "scope-${slug}" || plan_pr_open "${slug}"; then continue; fi
        echo "idle: epic ${slug} has no plan running, exit: /swarm-dev:plan-epic ${slug}" ;;
    esac
  done
}

# idle_stage — the current stage, x.y.z: the lowest stage: (stage_of) an epic on the board carries,
# whatever its status, or nothing when none does.
idle_stage() {
  local f v low=""
  while IFS= read -r f; do
    [[ -n "${f}" ]] || continue
    v="$(stage_of "$(get_fm "${f}" stage)")"
    [[ "${v}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || continue
    if [[ -z "${low}" ]] || version_gt "${low}" "${v}"; then low="${v}"; fi
  done < <(board epics)
  printf '%s' "${low}"
}

# epic_ready_story <epic> — true when a story that counts in <epic> (epic_stories) is ready and an agent
# builds it (agent_kind): buildable_story's test but for the epic's status, which is not active here.
epic_ready_story() {
  local s list
  list="$(epic_stories "$1")"
  while IFS= read -r s; do
    [[ -n "${s}" && "$(fm "${s}" status)" == ready ]] || continue
    ! agent_kind "$(fm "${s}" kind)" || return 0
  done <<< "${list}"
  return 1
}

# plan_pr_open <epic> — true while the epic's plan board PR's worktree (<repo>-wt/_board-scope-<epic>,
# which board-pr start scope-<epic> makes) exists: its stories are in that PR, so its plan is running.
# A local directory test, no gh.
plan_pr_open() { [[ -e "$(worktree_for "${PROJECT_DIR}" "_board-scope-$1")" ]]; }

# idle_warned [<tail>] [<step>] — idle_now's lines, given <step> (idle_now's). When the check fails: no
# line, one `warning: the idle check failed (touches_rows.py --idle)[; <tail>]` line on stderr in place
# of Python's traceback, and exit 1, so a caller can keep what it last saw. next, wait --lead and
# status read it.
idle_warned() {
  local out
  out="$(idle_now "${2:-}" 2>/dev/null)" || { echo "warning: the idle check failed (touches_rows.py --idle)${1:+; $1}" >&2; return 1; }
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
}

# lead_bottleneck <step line> <idle lines> <herdr agent list> — the binary's lead-bottleneck: line
# (cmd/swarm/lead_bottleneck.go, its rules in internal/leadqueue/bottleneck.go), or nothing: the lead
# has worked past a limit since the last start or hand-off, nothing is startable and an agent is idle.
# next and status print it after their idle: lines. Advisory: with no binary it prints nothing, and a
# check that fails prints one warning on stderr. Always returns 0.
lead_bottleneck() {
  local out rc=0 caller=""
  # The pane that runs this, when no agent runs it: the lead, when the Stop hook logs no lead-stop line.
  [[ -n "${SWARM_AGENT:-}" || -n "${SWARM_GH_CALLER:-}" ]] || caller="${HERDR_PANE_ID:-}"
  out="$(SWARM_OWN="$(own_panes)" binary_run _lead-bottleneck "$1" "$2" "$3" "${CLAUDE_PROJECTS}" "${caller}" 2>/dev/null)" || rc=$?
  if (( rc != 0 )); then
    [[ ${rc} == 1 ]] || echo "warning: the lead-bottleneck check failed (exit ${rc})" >&2
    return 0
  fi
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
}

# idle_lines <step line> — what next prints after its step, given the step's first line: capacity no
# step uses. idle_now's lines, less the epic that line names. And when the step leaves the builders idle (gate, done, escalated, release, retro: no planning
# step, no conductor at work), no story is buildable (buildable_story) and there is an out-of-scope or
# deferred finding to offer (out_of_scope_findings), idle: "<project>" (quoted: a slug never starts
# with a quote, and a space stays in the name) with up to IDLE_CANDIDATES of them to file as a
# one-off, each labelled "<reason> finding:".
# Later stories are the user's (waiting_on_user), never offered here.
IDLE_CANDIDATES=5
idle_lines() {
  local f found
  # Advisory: a failed check warns (idle_warned), and never fails next.
  idle_warned "next's step above stands" "$1" || true
  case "${1%% *}" in gate|done|escalated|release|retro) ;; *) return 0 ;; esac
  while IFS= read -r f; do
    if buildable_story "${f}"; then return 0; fi
  done < <(board stories)
  # sed, not head: head can exit before the writers finish, and the broken pipe fails under pipefail.
  found="$(out_of_scope_findings | sed -n "1,${IDLE_CANDIDATES}p")"
  [[ -n "${found}" ]] || return 0
  echo "idle: \"$(basename "${PROJECT_DIR}")\""
  printf '%s\n' "${found}" | awk '{ sub(/\t/, " finding: "); print "  " $0 }'
}

# next_reads on|off — on: herdr, gh and claude in this shell, and in the subshells it starts, are
# report_wrappers' (merge.sh), so each read runs within the report's deadline and a cut one is named as
# status names it. Inside herdr, `herdr agent list` is answered from the one list next_report
# read (LEAD_AGENTS), and fails as that read did: every reader sees the same agents, so a later list cut
# at the deadline cannot hide a conductor an earlier one showed; herdr's other reads go on to
# report_herdr. off: the programs again (unset -f).
# shellcheck disable=SC2329 # herdr is called by the readers next_step and conductors_queued run
next_reads() {
  if [[ "$1" == off ]]; then unset -f herdr gh claude; return 0; fi
  report_wrappers
  herdr() {
    if [[ "$*" == "agent list" && "${HERDR_ENV:-}" == 1 ]]; then
      [[ -n "${LEAD_AGENTS_OK}" ]] || return 1
      printf '%s\n' "${LEAD_AGENTS}"; return 0
    fi
    report_herdr "$@"
  }
}

# next_queued — conductors_queued with ci_gate run through report_read too: its gh calls are the
# binary's, which next_reads' gh never sees. WATCH_SHARE set as watch sets it, so queued_line's ci_gate age reads
# take a running watch's check-run and status reads from the poll cache, and keep their own for it. In a
# subshell, so that ci_gate and WATCH_SHARE end with it.
# shellcheck disable=SC2329 # queued_line calls it
next_queued() (
  # shellcheck disable=SC2034 # queued_line reads it
  WATCH_SHARE="$(watch_share)"
  ci_gate() { report_read "ci_gate $1" "$(gate_bin)" _ci-gate "$@" </dev/null; }
  conductors_queued
)

# unlisted_prs — next's unlisted: lines: one per open PR in the project's origin that the gh user opened
# (gh pr list --author @me), whose head is no story/*, board/* or release/v* branch, and whose URL no
# story or epic lists on its prs: line (the match merge_pr makes). swarm.sh merge refuses such a PR (no
# story or epic lists), so without this line it waits unseen. One gh call, within the report's deadline
# (REPORT_END, so after report_start), but not through report_read: a cut read is named on its own
# not-checked line, and the skipped: line keeps naming only the reads the step was worked out without.
# next_step, which status runs on every call, never calls it. A check that cannot run prints one
# `unlisted: not checked (<why>)` line, never nothing: a gh read that fails or is cut at the deadline, or
# an answer that is not a list of PRs (a gh stub that does not know the call). A project with no origin
# has no PR on GitHub for merge to take, so it prints nothing and calls no gh. Returns 0.
UNLISTED_LIMIT=1000   # the most open PRs of the gh user's one list reads
unlisted_prs() {
  local origin json rows rc=0 why="" listed=" " f url head
  origin="$(git -C "${PROJECT_DIR}" remote get-url origin 2>/dev/null)" || return 0
  json="$(within "@${REPORT_END:?unlisted_prs: no report_start}" gh pr list -R "${origin}" --author @me --state open \
    --limit "${UNLISTED_LIMIT}" --json url,headRefName </dev/null 2>/dev/null)" || rc=$?
  if (( rc == 142 )); then why="gh pr list was cut at the report's ${REPORT_SECONDS} s deadline"
  elif (( rc != 0 )); then why="gh pr list failed, exit ${rc}"
  elif ! rows="$(python3 -I -c '
import json, re, sys
prs = json.load(sys.stdin)
if not isinstance(prs, list):
    sys.exit(1)
for p in prs:
    url, head = p["url"], p["headRefName"]
    if not re.fullmatch(r"https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/pull/[0-9]+", url) or not re.fullmatch(r"[^\s\x00-\x1f]+", head):
        sys.exit(1)
    if not head.startswith(("story/", "board/", "release/v")):
        print(url, head)
' <<< "${json}" 2>/dev/null)"; then why="gh pr list gave no list of PRs"
  fi
  if [[ -n "${why}" ]]; then
    echo "unlisted: not checked (${why}): an open PR of yours that no story or epic lists would not show here"
    return 0
  fi
  [[ -n "${rows}" ]] || return 0
  while IFS= read -r f; do listed+="$(fm "${f}" prs) "; done < <(board stories; board epics)
  while read -r url head; do
    [[ "${listed}" != *" ${url} "* ]] || continue
    echo "unlisted: ${url} (${head}): no story or epic lists it; list it under the kind: lead story that covers it with swarm.sh review <slug> ${url}, then swarm.sh merge ${url}; with none, it waits on the user"
  done <<< "${rows}"
  return 0
}

# next_report — swarm.sh next: first the binary's _next-front lines (a `conduct <epic>` for each active
# epic with its dependencies closed and no conductor's tab record, then a `held <slug> ...` for each
# held story; the held ones alone while main_red names a fix-main to build; then an idle: line for
# each conductor report the lead has not collected; then a `lead <slug> is ready and holds <epics>`
# line for each ready lead story that holds an epic open), worked out from the board, its state,
# .swarm/state, the report files and events.tsv alone and printed at once, before
# report_start and the herdr read, so no deadline can cut them; a failed read of them is a warning on
# stderr (with no binary, none and no warning). Then next_step's step (with conduct_ready's lines on a wait, then
# conductors_queued's, after its why), its release-held: line, lead_hold_lines' lead-hold: lines, unlisted_prs' unlisted: lines (the last
# read), report_skipped's skipped: line, then idle_lines' for it and lead_bottleneck's line. All are worked out first
# and written in one go with SIGPIPE ignored and a write error dropped, so a reader that stops after
# the step (`next | head -1`, `| grep -q`) leaves next exiting 0 with no warning. next_step runs in
# this shell into a temp file, never in a $(...), which turns errexit off: a failure in it stops next.
# Every read that can block, next_step's, conductors_queued's and conduct_ready's, runs with next_reads
# on, within REPORT_SECONDS of the start, and unlisted_prs' read, last, within it too. conduct_ready
# fails closed: after a cut read it starts no conductor and names each one it would have started (a
# cut read could hide a stopped conductor). Each start it makes runs without next_reads' forms, to its
# end however long it takes: a start cut partway would leave a pane with no conductor. The writes
# (next_seen's, conduct_ready's events) read nothing next_reads changes.
next_report() {
  local tmp step idle queued rest started skipped unlisted front red rc bottleneck holds
  # Local, so the list read below never reaches a later lead_agents.
  # shellcheck disable=SC2034 # no_agent_lines reads them
  local LEAD_AGENTS="" LEAD_AGENTS_OK="" LEAD_AGENTS_READ=1
  # A red main's fix-main (main_red, from the board and events.tsv alone) comes ahead of every build, so
  # while it is due the front lines are the held ones only.
  red="$(main_red)"
  # binary_run's own die (exit 1) is a copy with no binary: next goes on without its front lines, as
  # unblock goes on without _unblock-scan. Any other failure is a read that failed, and says so.
  front="$(binary_run _next-front ${red:+--held-only} 2>/dev/null)" || {
    rc=$?; front=""; [[ ${rc} == 1 ]] || echo "warning: next's front lines could not be read (exit ${rc})" >&2; }
  # In a subshell with SIGPIPE ignored, so a reader that stops after them leaves next running on.
  [[ -z "${front}" ]] || { ( trap '' PIPE; printf '%s\n' "${front}" ) 2>/dev/null || true; }
  tmp="$(mktemp)" || die "next: cannot make a temp file"
  report_start || die "next: cannot set the report's deadline (perl)"
  # shellcheck disable=SC2064 # the path is fixed now
  trap "rm -f '${tmp}'; report_cleanup" EXIT
  # herdr's agent list, read once, first: next_reads' herdr answers every later list from it, and
  # no_agent_lines takes it as a caller hands it one (lead_agents runs herdr through within, past the
  # deadline).
  # shellcheck disable=SC2034 # no_agent_lines reads them
  if [[ "${HERDR_ENV:-}" == 1 ]] && LEAD_AGENTS="$(report_read "herdr agent list" herdr agent list </dev/null 2>/dev/null)"; then
    LEAD_AGENTS_OK=1
  else LEAD_AGENTS=""; fi
  next_reads on
  next_step > "${tmp}"
  step="$(< "${tmp}")"
  # Every working conductor's queued: lines go after the why, here alone: status reads
  # next_step on every call, and these cost gh calls.
  queued="$(next_queued)"
  next_seen || true
  # Ready work no conductor holds gets one now, named after the wait's why (conduct_ready). A failure
  # keeps what it printed: its started: lines name conductors that run. A no-agent step while a
  # conductor works comes where that conductor's wait came, so it starts them too.
  if [[ "${step}" == "wait "* || ( "${step}" == "no-agent "* && "${HERDR_ENV:-}" == 1 && -n "$(running_conductors)" ) ]]; then
    started="$(conduct_ready)" || started+="${started:+$'\n'}warning: starting conductors for ready work failed (exit $?)"
    queued="${started}${started:+${queued:+$'\n'}}${queued}"
  fi
  next_reads off
  # Last of the reads, so a deadline the step's reads used up costs this line, not the step.
  unlisted="$(unlisted_prs)"
  skipped="$(report_skipped)"
  if [[ -n "${queued}" ]]; then
    rest="$(sed -n '3,$p' <<< "${step}")"
    step="$(sed -n 1,2p <<< "${step}")"$'\n'"${queued}${rest:+$'\n'"${rest}"}"
  fi
  [[ -z "${RELEASE_HELD}" ]] || step+=$'\n'"${RELEASE_HELD}"
  holds="$(lead_hold_lines)"
  [[ -z "${holds}" ]] || step+=$'\n'"${holds}"
  [[ -z "${unlisted}" ]] || step+=$'\n'"${unlisted}"
  [[ -z "${skipped}" ]] || step+=$'\n'"${skipped}"
  idle="$(idle_lines "${step%%$'\n'*}")"
  bottleneck="$(lead_bottleneck "${step%%$'\n'*}" "${idle}" "${LEAD_AGENTS}")"
  [[ -z "${bottleneck}" ]] || idle+="${idle:+$'\n'}${bottleneck}"
  # In a subshell too: bash 3.2 keeps a write that failed on a closed pipe in its stdout buffer, and the
  # next command substitution (run_time_end's now_ms) takes that text in front of its own.
  ( trap '' PIPE; printf '%s\n' "${step}" ${idle:+"${idle}"} ) 2>/dev/null || true
}

# next_seen — add the no-agent: line next_step named (NEXT_NO_AGENT) to NEXT_SEEN, and after a read
# that checked (NO_AGENT_CHECKED, inside herdr) keep only the lines that read still has: a line that
# leaves (an agent came back, a hold) is named again if it comes back. A read that returned early
# (fix-main) or could not check keeps the file as it is. Each run writes its own temp file; a write
# that fails is dropped, so next still prints its step. Always returns 0.
next_seen() {
  local keep tmp
  [[ "${HERDR_ENV:-}" == 1 ]] || return 0
  [[ -n "${NEXT_NO_AGENT}" || ( -n "${NO_AGENT_CHECKED}" && -f "${NEXT_SEEN}" ) ]] || return 0
  keep="$(cat "${NEXT_SEEN}" 2>/dev/null)" || keep=""
  if [[ -n "${NO_AGENT_CHECKED}" ]]; then
    keep="$(grep -xF -f <(grep '^no-agent: ' <<< "${NO_AGENT_NOW}") <<< "${keep}")" || keep=""
  fi
  mkdir -p "${LEAD_DIR}" 2>/dev/null && tmp="$(mktemp "${NEXT_SEEN}.XXXXXX" 2>/dev/null)" || return 0
  { printf '%s\n' ${keep:+"${keep}"} ${NEXT_NO_AGENT:+"${NEXT_NO_AGENT}"} > "${tmp}" && mv -f "${tmp}" "${NEXT_SEEN}"; } 2>/dev/null || rm -f "${tmp}"
  return 0
}

# blocking_leads — "also: lead <slug> blocks <slugs>" for each ready story of a kind no agent builds
# (kind: lead, or a legacy or unknown kind: agent_kind fails) that a blocked
# story's depends_on names: the lead's own work that holds an agent's story up while a conductor works.
# A blocked story with no depends_on (by hand: only the lead readies it) is named the same way, when
# its kind is one no agent builds: the lead runs it, then finishes it.
# An escalated story is left out (wait --lead hands it to the escalated step), and so is one with
# after: (it waits for its epic to finish, as epic_has_stories says). Only a blocked story an agent
# builds counts, and neither story may sit in an epic the user holds (epic_held).
# Each story's status is read once, and the blocked stories' story_deps in one start of the binary,
# which every lead story then reads: the board costs one start, not one a story for each lead story.
# When that read fails (list_lines) it prints no line.
blocking_leads() {
  local f b i k n=0 st slug blocks fdeps files=() sts=() bfiles=() bdeps=()
  while IFS= read -r f; do
    st="$(fm "${f}" status)"; files+=("${f}"); sts+=("${st}")
    [[ "${st}" != blocked ]] || bfiles+=("${f}")
  done < <(board stories)
  if [[ ${#bfiles[@]} -gt 0 ]]; then
    # A read that fails prints no line: which stories a lead story blocks cannot be told.
    list_lines story_deps "${bfiles[@]}" || return 0
    bdeps=("${LIST_LINES[@]}")
  fi
  for i in ${files[@]+"${!files[@]}"}; do
    f="${files[i]}"; st="${sts[i]}"
    # bfiles holds the blocked stories in this order, so the nth of them has the nth line.
    if [[ "${st}" == blocked ]]; then fdeps="${bdeps[n]-}"; n=$((n + 1)); fi
    [[ -z "$(get_fm "${f}" after)" ]] || continue
    case "${st}" in
      ready)
        if agent_kind "$(fm "${f}" kind)"; then continue; fi
        if is_escalated "${f}" || epic_held "${f}"; then continue; fi ;;
      blocked) by_hand_blocked "${f}" "${fdeps}" || continue
        if agent_kind "$(fm "${f}" kind)" || epic_held "${f}"; then continue; fi ;;
      *) continue ;;
    esac
    slug=$(basename "${f}" .md); blocks=""
    for k in ${bfiles[@]+"${!bfiles[@]}"}; do
      [[ " ${bdeps[k]-} " == *" ${slug} "* ]] || continue
      b="${bfiles[k]}"
      agent_kind "$(fm "${b}" kind)" || continue
      if epic_held "${b}"; then continue; fi
      blocks+=" $(basename "${b}" .md)"
    done
    if [[ -n "${blocks}" ]]; then echo "also: lead ${slug} blocks${blocks}"; fi
  done
}

# by_hand_blocked <story-file> [<its story_deps>] — true for a blocked story with no depends_on: no
# merge readies it, so only the lead does (blocked_why's "by hand"). A caller that has read the
# story's story_deps passes them, and no binary starts. A story whose deps cannot be read (item_deps)
# is not one: it is not known to have none.
by_hand_blocked() {
  local deps
  [[ "$(fm "$1" status)" == blocked ]] || return 1
  if [[ $# -gt 1 ]]; then deps="$2"; else deps="$(item_deps "$1")" || return 1; fi
  [[ -z "${deps// /}" ]]
}

# lead_blocked <story-file> [<its story_deps>] — true when the story is blocked and every depends_on
# still open is work no agent builds: a hand step (not a plain slug, such as operator:<x>), a story of
# a kind no agent builds (agent_kind fails) in any status, or a story blocked by hand. It waits on the
# lead, not on an agent. An open epic is not one: a conductor builds its stories. A caller that has
# read the story's story_deps passes them, and they are not read again. A story whose deps cannot be
# read (item_deps) is not one.
lead_blocked() {
  local open p f deps
  [[ "$(fm "$1" status)" == blocked ]] || return 1
  if [[ $# -gt 1 ]]; then deps="$2"; else deps="$(item_deps "$1")" || return 1; fi
  open="$(open_deps "${deps}")"
  [[ -n "${open}" ]] || return 1
  for p in ${open}; do
    [[ "${p}" =~ ^[a-z0-9-]+$ ]] || continue
    if open_item "${BOARD}/epics/${p}.md"; then return 1; fi
    f="${BOARD}/stories/${p}.md"
    [[ -f "${f}" ]] || return 1
    if agent_kind "$(fm "${f}" kind)" && ! by_hand_blocked "${f}"; then return 1; fi
  done
}

# reopened_ready <story-file> — true for a ready story whose last event is reconcile's reopen, after its
# PR closed unmerged: the lead's, not an agent's. agent_work_left skips it, and lead_held reads a story
# blocked only on it as the lead's too.
reopened_ready() {
  [[ "$(fm "$1" status)" == ready && "$(last_event "$(basename "$1" .md)")" == $'reconcile\tok (reopened)' ]]
}

# agent_work_left <epic> — true while a story of <epic> (- for the stories with no epic, the backlog's),
# of a kind an agent builds (agent_kind), is still an agent's: ready (to start, building, or with its PR
# open and not yet in review), unless reconcile reopened it after its PR closed unmerged (the lead's);
# blocked but not lead_held (it waits on the lead); or in review with a review agent still to act on it
# (review_agent_owns); a story in review is otherwise the user's. A fix-main story has no epic: it counts
# only for the group whose conductor started it (fix_main_owner), once its build has started
# (one_off_started), in any status until its PR merges; one not started yet is nobody's. Stories the
# brief has the conductor list for the lead without a board mark (a build that died, a not held: line)
# still count: the brief exempts them. conductor_note's finish: line is its negation.
# agent_work_left <epic> count — the same exit status, after printing how many such stories there are
# (reported_lines' n); without count it stops at the first.
agent_work_left() {
  local f slug e n=0 review=()
  while IFS= read -r f; do
    slug="$(basename "${f}" .md)"; e="$(fm "${f}" epic)"
    agent_kind "$(fm "${f}" kind)" || continue
    if [[ "${slug}" == fix-main-* && -z "${e}" ]]; then
      one_off_started "${slug}" && [[ "$(fix_main_owner "${slug}")" == "$1" ]] || continue
    else
      [[ "${e:--}" == "$1" ]] || continue
      case "$(fm "${f}" status)" in
        ready) ! reopened_ready "${f}" || continue ;;
        blocked) ! lead_held "${f}" || continue ;;
        # Read after the loop, in one review_agent_owns, which reads their HLDs' grants in one start.
        review) review+=("${f}"); continue ;;
        *) continue ;;
      esac
    fi
    [[ "${2:-}" == count ]] || return 0
    n=$((n + 1))
  done < <(board stories)
  if [[ ${#review[@]} -gt 0 ]]; then
    while IFS= read -r f; do
      [[ -n "${f}" ]] || continue
      [[ "${2:-}" == count ]] || return 0
      n=$((n + 1))
    done < <(review_agent_owns "${review[@]}")
  fi
  [[ "${2:-}" != count ]] || echo "${n}"
  [[ ${n} -gt 0 ]]
}

# fix_main_owner <slug> — the group (an epic, or - for the backlog) whose conductor started fix-main
# story <slug>: the pane of its last ok story line in events.tsv, named in a tab record of this project
# (.swarm/state) as a conductor. Nothing when the lead or an unknown pane started it.
fix_main_owner() {
  local pane name e
  pane="$(awk -F'\t' -v s="$1" "${EVENT_OUTCOME_AWK}"'$2 == "story" && $3 == s && index(outcome($5), "ok") == 1 { p = $4 } END { print p }' \
    "${EVENTS_LOG}" 2>/dev/null)"
  [[ -n "${pane}" && "${pane}" != - ]] || return 0
  name="$(awk -v p="${pane}" 'NF == 2 && $1 == p { n = $2 } END { print n }' "${STATE_DIR}"/* 2>/dev/null)"
  [[ "${name}" == conduct-* ]] || return 0
  e="$(conduct_epic "${name}")" || return 0
  if [[ "${e}" == backlog ]]; then echo -; else echo "${e}"; fi
}

# fix_main_wrote <slug> — true when swarm.sh wrote story <slug> as a fix-main story: <slug> is
# fix-main-<short sha>, and events.tsv has a main-red line for a sha that starts with it. fix_main logs
# that line only once the story is written, whether a merge or wait --lead's run called it. It is the
# record the rest of the red-main flow reads too (red_mains, key_reds): with it missing, nothing knows
# main is red, and the lead starts the story with plain story, which checks no slug. The binary's
# _fix-main-slug entry (cmd/swarm/fix_main_slug.go, rules in internal/fixmain) decides.
fix_main_wrote() { binary_run _fix-main-slug "$1" "${EVENTS_LOG}" > /dev/null; }

# fix_main_slug_why <slug> — why a planner's story may not take <slug>, or nothing when it may: a slug
# that starts with fix-main- is swarm.sh's own (fix_main), and ignore_fixes git-ignores
# <board>/stories/fix-main-*.md in the clone's info/exclude, which every worktree of it shares, so a
# git add skips such a story and says nothing. story --strict and board-pr open refuse it. The
# binary's _fix-main-slug entry prints the line, and exits 1 when fix_main did not write <slug>, which
# is no failure here.
fix_main_slug_why() { binary_run _fix-main-slug "$1" "${EVENTS_LOG}" || [[ $? -eq 1 ]]; }

# note_group <slug> <epic> — the group a note about story <slug> goes to: <epic> (- for none), or for a
# fix-main story its owner's (fix_main_owner) when one is known, since that conductor started it.
note_group() {
  local o=""
  [[ "$1" != fix-main-* ]] || o="$(fix_main_owner "$1")"
  echo "${o:-${2:--}}"
}

# lead_held <story-file> [seen] — true for a blocked story no agent can move until the lead acts: one
# blocked by hand (by_hand_blocked), or one whose every open depends_on is the lead's, as lead_blocked
# reads it (a hand step, or a story of a kind no agent builds or blocked by hand), or an agent's story
# that is itself lead_held, so a chain of agent stories under a lead story waits too, or a ready story
# reconcile reopened (reopened_ready), which the lead restarts. A depends_on
# cycle ([seen], space-separated slugs) waits on the lead as well: no merge can break it. Its
# story_deps is read once, for both tests (item_deps). A story whose deps cannot be read is not held:
# it stays an agent's work, so no epic ends on a read that failed.
lead_held() {
  local p f open seen deps
  seen="${2:-} $(basename "$1" .md)"
  [[ "$(fm "$1" status)" == blocked ]] || return 1
  deps="$(item_deps "$1")" || return 1
  ! by_hand_blocked "$1" "${deps}" || return 0
  open="$(open_deps "${deps}")"
  [[ -n "${open}" ]] || return 1
  for p in ${open}; do
    [[ "${p}" =~ ^[a-z0-9-]+$ && " ${seen} " != *" ${p} "* ]] || continue
    f="${BOARD}/stories/${p}.md"
    [[ -f "${f}" ]] || return 1
    agent_kind "$(fm "${f}" kind)" || continue
    ! reopened_ready "${f}" || continue
    lead_held "${f}" "${seen}" || return 1
  done
}

# review_agent_owns <story-file>... — each of these stories in review that a review agent has still
# to act on, one file a line: the kept ones first, then the rest in their order. A story with several
# PRs (story_prs) is the lead's, kept or not, as review_rule says: no review agent acts on it.
# Otherwise: one a close kept unreviewed (kept:) with one PR, which waits for its review agent, or one
# its review agent merges next, under merge = agent or an HLD merge grant (granted_merge, read for all
# of them in one start of the binary), unless it costs money (costs_tag) or swarm.sh merge has handed
# it to the user or the lead since its last review (merge_refused).
review_agent_owns() {
  local f slug n g granted=" " owns=() ask=()
  for f in "$@"; do
    n="$(story_prs "${f}" | wc -w)"
    [[ ${n} -le 1 ]] || continue
    if [[ -n "$(get_fm "${f}" kept)" ]]; then [[ ${n} -eq 0 ]] || echo "${f}"; continue; fi
    owns+=("${f}")
  done
  [[ ${#owns[@]} -gt 0 ]] || return 0
  # shellcheck disable=SC2154 # load_config assigns it with printf -v
  if [[ "${CFG_merge}" != agent ]]; then
    for f in "${owns[@]}"; do slug="${f##*/}"; ask+=("${slug%.md}"); done
    g="$(granted_merge "${ask[@]}")"; granted+="${g//$'\n'/ } "
  fi
  for f in "${owns[@]}"; do
    slug="${f##*/}"; slug="${slug%.md}"
    [[ "${CFG_merge}" == agent || "${granted}" == *" ${slug} "* ]] || continue
    [[ -z "$(costs_tag "${f}")" ]] || continue
    merge_refused "${slug}" || echo "${f}"
  done
}

# merge_refused <slug> — true when the last merge line for <slug> in events.tsv after its last ok
# review line hands the PR to the user or the lead: a hold (held:, costs money or a protected path), a
# merge left unconfirmed, the epic guard (with no ticket) or a PR that waits on the user's merge. Every
# other outcome is still the review agent's: base-merged (merge waits on the new head's CI), one that
# says to review the new head, the merge lock's run-again, a head not green yet. A new review clears it.
# Outcomes are read without their key=value tail (EVENT_OUTCOME_AWK).
merge_refused() {
  awk -F'\t' -v s="$1" "${EVENT_OUTCOME_AWK}"'$3 == s && $2 == "review" && index(outcome($5), "ok") == 1 { m = "" }
    $3 == s && $2 == "merge" { m = outcome($5) }
    END { exit !(m ~ /^(held:|unconfirmed)/ || m ~ /the user merges it|waits on the user.s merge|check it by hand|with no ticket/) }' "${EVENTS_LOG}" 2>/dev/null
}

# epic_held <story-file> — true when the story's epic is later or draft: the user has not started it.
epic_held() {
  local e
  e="$(fm "$1" epic)"; [[ -n "${e}" ]] || return 1
  case "$(fm "${BOARD}/epics/${e}.md" status 2>/dev/null)" in later|draft) return 0 ;; esac
  return 1
}

# plannable_epics — every epic planning waits for (epic_unplanned) whose depends_on holds nothing up
# (epic_holding_deps), one slug a line in board order. A split epic (status: split) is never planned:
# its child epics are. An epic an interrupted /plan-hld's rerun will overwrite waits for that rerun: on
# a board outside the repo, one whose hld: names an HLD file in the board's hld/ that hld_due says
# plan, read for every epic in one start of the binary's _reader hld-resuming (internal/hld's
# PlanBoard.Resuming); in the repo there is no such rerun, so the binary is not started. A built epic
# (epic_built) is left out: next's conduct step has it until it reports. The first is next's
# plan-epic step (plannable_epic); idle_epic_lines reads them all. The parent: and story_deps of the
# epics planning waits for are read in one start of the binary each, and none when there are none. When
# either read fails (list_lines), it names no epic.
plannable_epics() {
  local f r i=0 files=() unplanned=() parents=() udeps=() resuming=$'\n'
  while IFS= read -r f; do files+=("${f}"); done < <(board epics)
  [[ ${#files[@]} -gt 0 ]] || return 0
  if [[ ${BOARD_IN_REPO} != 1 ]]; then
    while IFS= read -r r && [[ ${i} -lt ${#files[@]} ]]; do
      [[ "${r}" != yes ]] || resuming+="${files[i]}"$'\n'
      i=$((i + 1))
    done < <(binary_run _reader hld-resuming "${files[@]}")
  fi
  for f in "${files[@]}"; do ! epic_unplanned "${f}" || unplanned+=("${f}"); done
  [[ ${#unplanned[@]} -gt 0 ]] || return 0
  # A read that fails names no epic: one whose depends_on cannot be read may still be held up.
  list_lines fm_list_each parent "${unplanned[@]}" || return 0
  parents=("${LIST_LINES[@]}")
  list_lines story_deps "${unplanned[@]}" || return 0
  udeps=("${LIST_LINES[@]}")
  for i in "${!unplanned[@]}"; do
    f="${unplanned[i]}"
    [[ -z "$(epic_holding_deps "${parents[i]-}" "${udeps[i]-}")" ]] || continue
    [[ "${resuming}" != *$'\n'"${f}"$'\n'* ]] || continue   # loose-match: ok a whole line: the file between newlines
    ! epic_built "$(basename "${f}" .md)" || continue
    basename "${f}" .md
  done
}

# plannable_epic — the first of plannable_epics, or nothing. sed, not head: head can exit before the
# writer finishes, and the broken pipe fails under pipefail.
plannable_epic() { plannable_epics | sed -n 1p; }

# unblocked_epic — the first later epic, in board order, whose depends_on lists something and is all
# done or gone (open_deps), with no unasked_plan: (plan_unasked), no parent: and no stories, or
# nothing: once planned unasked it is never offered again, and the gate says what to do with it
# (waiting_on_user). An active epic is plannable_epic's. A later epic with no depends_on waits on nothing but
# the user, and a split later epic's later children wait for the user to start them, so both stay
# the user's. Board files only, no gh: status runs next on every call, and the lead's Stop hook on every turn.
# The later epics' parent: and story_deps are read in one start of the binary each, however many there
# are; when either read fails (list_lines), it names no epic.
unblocked_epic() {
  local f slug deps i later=() parents=() ldeps=()
  while IFS= read -r f; do
    [[ "$(fm "${f}" status)" == later && -z "$(fm "${f}" unasked_plan)" ]] || continue
    later+=("${f}")
  done < <(board epics)
  [[ ${#later[@]} -gt 0 ]] || return 0
  # A read that fails names no epic, as in plannable_epics.
  list_lines fm_list_each parent "${later[@]}" || return 0
  parents=("${LIST_LINES[@]}")
  list_lines story_deps "${later[@]}" || return 0
  ldeps=("${LIST_LINES[@]}")
  for i in "${!later[@]}"; do
    f="${later[i]}"; deps="${ldeps[i]-}"
    [[ -z "${parents[i]-}" && -n "${deps// /}" && -z "$(open_deps "${deps}")" ]] || continue
    slug="$(basename "${f}" .md)"
    epic_has_stories "${slug}" && continue
    echo "${slug}"; return
  done
}


# plan_unasked [--declined] <epic> — swarm.sh plan-unasked: the lead records, before it starts the
# /plan-epic next offered unasked, that the later epic has had its plan (unasked_plan: <date>, in board
# state), so next offers it no more and the gate says what to do with it; with --declined, that the
# user declined it (unasked_plan: declined <date>), which the gate says instead.
plan_unasked() {
  local v="" e="" a f usage="swarm.sh plan-unasked [--declined] <epic>"
  for a in "$@"; do
    case "${a}" in
      --declined) v="declined " ;;
      *) [[ -z "${e}" ]] || die "plan-unasked: one epic only: ${usage}"; e="${a}" ;;
    esac
  done
  f="${BOARD}/epics/${e}.md"
  [[ "${e}" =~ ^[a-z0-9-]+$ && -f "${f}" ]] || die "plan-unasked: no epic ${f}: ${usage}"
  [[ "$(fm "${f}" status)" == later ]] || die "plan-unasked: ${e} is not a later epic"
  set_fm "${f}" unasked_plan "${v}$(date +%F)"
  echo "plan-unasked: ${e}, ${v:-planned unasked }on $(date +%F)"
}


# epic_unplanned <epic file> — true for an active epic with no stories (epic_has_stories; an after:
# story is none) that does not count as done (epic_after_only): the epics planning waits for.
epic_unplanned() {
  [[ "$(fm "$1" status)" == active ]] && ! epic_has_stories "$(basename "$1" .md)" && ! epic_after_only "$1"
}

# epic_holding_deps <parent> <deps> — of an epic_unplanned epic's <deps> (its story_deps), the slugs
# that still hold its planning up (dep_holds), space-separated, none when it can be planned. <parent>
# is its parent: (fm_list), which never holds it: the split parent is open for as long as the child is.
# plannable_epics reads both for every such epic in one start each.
epic_holding_deps() {
  local b held="" parent="$1"
  for b in $2; do
    [[ "${b}" != "${parent}" ]] && dep_holds "${b}" && held+=" ${b}"
  done
  printf '%s' "${held# }"
}

# dep_holds <slug> — true while an epic's depends_on slug holds up its planning: an open story, or an
# open epic with no stories or with one not yet in review. Stories are scoped against the code the
# dependency builds, and code in review is code that exists. Its stories are epic_stories.
dep_holds() {
  local f n=0 list
  open_item "${BOARD}/stories/$1.md" && return 0
  open_item "${BOARD}/epics/$1.md" || return 1
  list="$(epic_stories "$1")"
  while IFS= read -r f; do
    [[ -n "${f}" ]] || continue
    case "$(fm "${f}" status)" in review) n=1 ;; done) ;; *) return 0 ;; esac
  done <<< "${list}"
  [[ ${n} -eq 0 ]]
}

# release_due — "<commits> v<version> <base>" when the local origin/HEAD names <base>, origin/<base>
# has .claude-plugin/plugin.json, the tag v<its version> exists here and is on origin/<base>, and
# commits since it change a file outside the board (when the board is in the repo; at the root, outside
# its own paths, board_paths); else nothing. Local refs only: reconcile has just pulled.
release_due() {
  local base version q ex=() n
  base="$(git -C "${PROJECT_DIR}" symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null)" || return 0
  base="${base#origin/}"
  version="$(git -C "${PROJECT_DIR}" show "origin/${base}:.claude-plugin/plugin.json" 2>/dev/null | plugin_version 2>/dev/null)" || return 0
  git -C "${PROJECT_DIR}" merge-base --is-ancestor "refs/tags/v${version}" "origin/${base}" 2>/dev/null || return 0
  while IFS= read -r q; do ex+=("${q}"); done < <(board_excludes)
  n="$(git -C "${PROJECT_DIR}" rev-list --count "v${version}..origin/${base}" -- . ${ex[@]+"${ex[@]}"})" || return 0
  [[ ${n} -eq 0 ]] || echo "${n} v${version} ${base}"
}

# board_excludes — the :(exclude) pathspecs, one a line, that leave the board's files out of a git
# walk over the repo from its root: the board's folder (board_rel), or for a board at the root its own
# paths (board_paths), since an empty :(exclude) would exclude every path; nothing for a board outside
# the repo. release_due and non_fix_change both read them, so the two agree on what is a board file.
board_excludes() {
  local rel q
  rel="$(board_rel)"
  if [[ ${BOARD_IN_REPO} == 1 && -n "${rel}" ]]; then echo ":(exclude)${rel}"
  else while IFS= read -r q; do echo ":(exclude)${q}"; done < <(board_paths); fi
}

# release_stage <tag> <base> — which release the commits since <tag> (v<x.y.z>) on origin/<base> make,
# given the epics' `stage: v<x.y.z>`; next_step runs it only once release_due is due. S is the lowest
# stage above the tag among the epics on the board, whatever their status, the copies origin/<base>
# has of epics an edit here deleted or changed before it reached the base (a release ships the base),
# and the epic files deleted on origin/<base> since the tag, each read at its deleting commit's
# parent. An
# epic on the board, or still on the base, whose stage: is there but not v<x.y.z> holds the release
# too; a deleted one's is ignored. Prints nothing when no epic carries a stage, the board is outside
# the repo or the tag is not x.y.z: a release as today. Else its first line is
#   release <S>        no epic file carrying stage S is left on the board or the base
#   patch <x.y.z+1>    S is held, and above this patch of the tag's line, no staged work merged
#                      since the tag, and non_fix_change (release_fixes) finds every change since the
#                      tag a fix: what merged under an unstaged epic or none goes out in the patch
#   held               S is held and staged work merged since the tag: a story of a staged epic (its
#                      epic: chain) deleted since the tag (a story's PR deletes its file), or kept on
#                      the board at status: done when it was not done at the tag; or no staged work
#                      merged but a change since the tag is no fix, or non_fix_change failed: the
#                      release-held: line then ends `; no patch: <that change, or the failure>`
# and, unless release, the release-held: line next prints. One git log call.
release_stage() {
  local tag="${1#v}" pre f p c="" e v kind txt here="" map="" stories="" s="" open="" bad="" badl="" work="" held patch fixes rc nopatch=""
  [[ ${BOARD_IN_REPO} == 1 && "${tag}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || return 0
  pre="$(board_rel)"
  # map: "<epic> <stage> <parent>" a line, the epics here first, so a slug's first line wins; here:
  # the epics that hold a stage. Both read slug, stage: and parent:, |-separated: IFS whitespace (a
  # tab) would drop an empty stage: and read the parent as the stage.
  while IFS='|' read -r e v p; do
    here+="${e} $(stage_of "${v}")"$'\n'
    [[ "$(stage_of "${v}")" != bad ]] || badl+="${e}"$'\t'"${v}"$'\n'
    map+="${e} $(stage_of "${v}") $(first_slug "${p}")"$'\n'
  done < <(
    while IFS= read -r f; do
      printf '%s|%s|%s\n' "$(basename "${f}" .md)" "$(get_fm "${f}" stage)" "$(get_fm "${f}" parent)"
    done < <(board epics)
    # The epics origin/<base> has that this checkout deleted or changed, in an edit not pushed yet,
    # or not committed: the base still ships its copy, so that copy holds its stage too.
    while IFS= read -r p; do
      e="${p#"${pre}epics/"}"
      [[ "${e}" == *.md && "${e}" != */* && "${e}" != README.md ]] || continue
      txt="$(git -C "${PROJECT_DIR}" show "origin/$2:${p}" 2>/dev/null)" || continue
      printf '%s|%s|%s\n' "${e%.md}" "$(fm_text stage <<< "${txt}")" "$(fm_text parent <<< "${txt}")"
    done < <(git -C "${PROJECT_DIR}" diff --name-only --diff-filter=DM "origin/$2" -- "${pre}epics/" 2>/dev/null))
  # The malformed ones named once each: an epic read here and on the base is one epic.
  bad="$(awk -F'\t' -v q="'" '$1 != "" && !seen[$1]++ { printf " (%s%ss stage: %s%s%s is not v<x.y.z>)", $1, q, q, $2, q }' <<< "${badl}")"
  # -z: paths unquoted, whatever their bytes; each commit's first path follows a newline.
  while IFS= read -r -d '' p; do
    p="${p#$'\n'}"
    [[ ! "${p}" =~ ^[0-9a-f]{40,}$ ]] || { c="${p}"; continue; }
    e="${p#"${pre}"}"; kind="${e%%/*}"; e="${e#*/}"
    [[ "${e}" == *.md && "${e}" != */* && "${e}" != README.md ]] || continue
    txt="$(git -C "${PROJECT_DIR}" show "${c}^:${p}" 2>/dev/null)" || continue
    if [[ "${kind}" == epics ]]; then
      v="$(stage_of "$(fm_text stage <<< "${txt}")")"; [[ "${v}" != bad ]] || v=-   # a deleted one's malformed stage is ignored
      map+="${e%.md} ${v} $(first_slug "$(fm_text parent <<< "${txt}")")"$'\n'
    else
      stories+="$(first_slug "$(fm_text epic <<< "${txt}")")"$'\n'
    fi
  done < <(git -C "${PROJECT_DIR}" log -z --first-parent --diff-merges=first-parent --no-renames --diff-filter=D --name-only \
    --format=%H "refs/tags/$1..origin/$2" -- "${pre}epics/" "${pre}stories/" 2>/dev/null)
  while read -r e v _; do
    [[ "${v}" =~ ^[0-9] ]] || continue
    version_gt "${v}" "${tag}" || continue
    if [[ -z "${s}" ]] || version_gt "${s}" "${v}"; then s="${v}"; fi
  done <<< "${map}"
  [[ -n "${s}${bad}" ]] || return 0
  # The epics that hold S, or are malformed, once each, whichever copy (here, the base) says so.
  open="$(awk -v s="${s}" '$1 != "" && ($2 == "bad" || (s != "" && $2 == s)) && !seen[$1]++ { printf " %s", $1 }' <<< "${here}")"
  if [[ -z "${open}" ]]; then echo "release ${s}"; return 0; fi
  # Staged work merged since the tag: a deleted story under a staged epic, else a story the board
  # keeps at status: done under one, unless it was done at the tag already (merged before it).
  while IFS= read -r e; do
    if staged_chain "${e}" "${tag}" "${map}"; then work=1; break; fi
  done <<< "${stories}"
  if [[ -z "${work}" ]]; then
    while IFS= read -r f; do
      [[ "$(get_fm "${f}" status)" == "done" ]] || continue
      staged_chain "$(first_slug "$(get_fm "${f}" epic)")" "${tag}" "${map}" || continue
      [[ "$(git -C "${PROJECT_DIR}" show "refs/tags/$1:${pre}stories/$(basename "${f}")" 2>/dev/null | fm_text status)" == "done" ]] || { work=1; break; }
    done < <(board stories)
  fi
  held="release-held: v${s}"; [[ -n "${s}" ]] || held="release-held: no valid stage"
  # The patch only below S: with S one patch above the tag, it would be the stage's own version.
  patch="${tag%.*}.$((10#${tag##*.} + 1))"
  if [[ -n "${s}" ]] && ! version_gt "${s}" "${patch}"; then work=1; fi
  # A patch carries only fixes: the first change that is no fix, or a failed read, holds it.
  if [[ -z "${work}" ]]; then
    rc=0; fixes="$(release_fixes "$1" "$2")" || rc=$?
    if [[ ${rc} == 0 && -z "${fixes}" ]]; then echo "patch ${patch}"; nopatch=""
    elif [[ ${rc} == 0 ]]; then echo held; nopatch="; no patch: ${fixes%%$'\n'*}"
    else
      fixes="${fixes##*$'\n'}"
      echo held; nopatch="; no patch: non_fix_change cannot tell the fixes (${fixes#failed: })"
    fi
  else echo held; fi
  echo "${held}, open epics:${open}, patches only${bad}${nopatch}"
}

# staged_chain <epic> <tag x.y.z> <map> — true when <epic>, or an epic up its parent: chain in <map>
# (release_stage's "<epic> <stage> <parent>" lines; 8 deep at most, so a cycle ends), carries a stage
# above <tag>, or a malformed one.
staged_chain() {
  local e="$1" v p i
  for i in 1 2 3 4 5 6 7 8; do
    [[ -n "${e}" && "${e}" != - ]] || return 1
    read -r _ v p <<< "$(awk -v s="${e}" '$1 == s { print; exit }' <<< "$3")"
    if [[ "${v}" == bad ]] || { [[ "${v}" =~ ^[0-9] ]] && version_gt "${v}" "$2"; }; then return 0; fi
    e="${p}"
  done
  return 1
}

# non_fix_change <owner/repo> <from> <ref> — the one definition of a fix, for next and merge --release:
# each change in <from>..<ref> (a commit, or a ref git reads) that no fix made, one line each, oldest
# first; nothing when every change is a fix. A change is a commit on the first-parent line that touches
# a file outside the board (board_excludes, as release_due counts). --full-history keeps a --no-ff merge
# that is TREESAME to its second parent; today's git compares a first-parent walk's merge with its first
# parent alone, so the flag guards a git that does not. Its PR is the merged PR whose mergeCommit is that
# commit, from one gh pr list --repo <owner/repo> --state merged of the PRs merged from the day before
# <from>'s commit date (UTC), <limit> at most: a change whose PR is past that prints as having none.
# That call ends at the report's deadline (REPORT_END) under a report (next, status), else after <wait>
# seconds (SWARM_NON_FIX_WAIT, for tests); a call cut there is a failing gh.
# The change is a fix when that PR's head is story/fix-main-<sha7> exactly (a fix-main build: fix_main
# writes no other name, so a planner's slug such as fix-main-docs is no fix), or story/<slug> whose
# <board>/stories/<slug>.md has fix: true in its first front matter (fm_text; a trailing # comment and
# whitespace off, as stage_of takes them), read at the base the PR merged onto. For a merge commit (two
# parents or more) that is its first parent, which git names. Else it is the nearest commit before it
# on the first-parent line that is a merged PR's mergeCommit, else <from> when gh lists it as one (a
# release tag's commit is): for a squash, its parent; for a rebase merge, whose earlier commits no PR
# lists, the commit before the PR's first. With neither, <from> may sit inside the PR, so the base is
# not known: the change is no fix, and the answer is not cached. Other commits
# between that base and the commit's parent (a rebase merge's earlier ones, a direct push, or a PR gh's
# search has not listed yet) may not touch the file, save one that only deletes it: any other change
# to it there, adding fix: true or taking it away, makes the change no fix, and such an answer is not
# cached, as it rests on gh's list being whole. So the board is read as the planner left it: a PR
# cannot make its own feature a fix in any of its commits, and a PR that deleted its own file is read
# too. In any repo, a dependency bot's version bump is a fix too (bot_bump), whatever its head's story:
# gh names its author as the Dependabot or Renovate bot, its head starts with that bot's name and a /,
# and its diff from its first parent changes only dependency pins. It is judged as one commit, after the
# PR and shallow-edge checks. In this plugin's own repo (plugin_own; when plugin_repo cannot answer, the
# rule above alone) two more changes are fixes, each judged as one commit, so a rebase merge's commits
# are judged one by one.
# After the PR, shallow-edge and fix-main checks, a change whose diff from its first parent, the board's
# files aside, is all under tests/ is a fix, whatever its head. And a story/<slug> change whose story
# file's fix: is missing or empty and whose port: is true (trimmed as fix: is) passes the same base-to-merge check, then
# needs every tests/ path it changes (both sides of a rename) to be a file of this repo's in that
# file's touches, as touches_rows.py's entries() reads them (port_touches.py). fix: true wins over
# port:, and fix: x (any other value) is refused whatever port: says. Every other change prints one of
#   <sha7> #<n> <head>: <why>                its story is no fix, its file is missing, or its head is no story branch
#   <sha7>: no merged PR has this commit     a direct push, a rebase merge's earlier commits, or a PR the list missed
# It reads git at those commits alone, never the board's state, and the checkout only where entries()
# looks there to tell a bare file from a part, so a local edit changes no answer it gives in another
# repo. Exits 1, why on stderr, when the board is outside the repo (git holds no story history then),
# <owner/repo> is not one, git cannot read <from> or <ref>, or gh fails, is cut or gives no list. A
# caller counts exit 1 as a non-fix change. The answer is cached through non_fix_cache (GH_CACHE;
# SWARM_GH_FRESH set skips the cached read) under NON_FIX_RULE, the board's path and both SHAs, written only
# once git and gh both answered, no line says no merged PR, no read passed a commit no PR lists (gh's
# search can lag a fresh merge) and no change sits at a shallow clone's edge, which prints whatever its
# head: a merged commit's PR and a file at a commit never change, so next, which status runs on every call,
# pays one gh call per base move. A repo that merges PRs of several commits by rebase passes such
# commits, so there it pays one per call.
# NON_FIX_RULE: the rule's version, in the cache file's name and release_memo's key; a change to what
# counts as a fix bumps it, so no answer kept under the old rule is read.
NON_FIX_RULE=3
non_fix_change() {
  # limit: the most merged PRs the one gh pr list reads. wait: how long that call may take outside a
  # report. own: set in this plugin's own repo, where tests-only and port: true changes are fixes too.
  local rule="${NON_FIX_RULE}" limit=1000 wait="${SWARM_NON_FIX_WAIT:-60}" own=""
  local repo="$1" from="" to="" rel q ex=() changes all day bound rc json map rows c base prev n head p txt v at line why out="" keep=1
  [[ "${wait}" =~ ^[1-9][0-9]*$ ]] || wait=60
  [[ ${BOARD_IN_REPO} == 1 ]] || { echo "non_fix_change: the board is outside the repo, so git holds no story history to read" >&2; return 1; }
  [[ "${repo}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] || { echo "non_fix_change: '${repo}' is not <owner>/<repo>" >&2; return 1; }
  for q in "$2" "$3"; do
    if [[ "${q}" == -* ]] || ! c="$(git -C "${PROJECT_DIR}" rev-parse -q --verify "${q}^{commit}" 2>/dev/null)"; then
      echo "non_fix_change: git cannot read the commit '${q}'" >&2; return 1
    fi
    if [[ -z "${from}" ]]; then from="${c}"; else to="${c}"; fi
  done
  rel="$(board_rel)"
  if out="$(non_fix_cache get "${rule}" "${repo}" "${rel}" "${from}" "${to}" < /dev/null)"; then
    [[ -z "${out}" ]] || printf '%s\n' "${out}"
    return 0
  fi
  out=""
  while IFS= read -r q; do ex+=("${q}"); done < <(board_excludes)
  changes="$(git -C "${PROJECT_DIR}" rev-list --reverse --first-parent --full-history "${from}..${to}" -- . ${ex[@]+"${ex[@]}"} 2>/dev/null)" \
    || { echo "non_fix_change: git cannot list the commits in ${from:0:7}..${to:0:7}" >&2; return 1; }
  [[ -n "${changes}" ]] || return 0
  # Every commit on the first-parent line, each with its parents, to find each change's base in.
  all="$(git -C "${PROJECT_DIR}" rev-list --reverse --first-parent --parents "${from}..${to}" 2>/dev/null)" \
    || { echo "non_fix_change: git cannot list the commits in ${from:0:7}..${to:0:7}" >&2; return 1; }
  day="$(git -C "${PROJECT_DIR}" show -s --format=%ct "${from}" 2>/dev/null)" || day=""
  [[ "${day}" =~ ^[0-9]+$ ]] || { echo "non_fix_change: git cannot read the date of ${from:0:7}" >&2; return 1; }
  day="$(perl -MPOSIX -e 'print POSIX::strftime("%Y-%m-%d", gmtime($ARGV[0] - 86400))' "${day}")"
  bound="${wait}"; [[ -z "${REPORT_END:-}" ]] || bound="@${REPORT_END}"
  rc=0; json="$(within "${bound}" gh pr list --repo "${repo}" --state merged --search "merged:>=${day}" \
    --json number,headRefName,mergeCommit,author --limit "${limit}" < /dev/null 2>/dev/null)" || rc=$?
  if (( rc == 142 )) && [[ -n "${REPORT_END:-}" ]]; then
    echo "non_fix_change: gh pr list --repo ${repo} --state merged was cut at the report's ${REPORT_SECONDS:-} s deadline" >&2; return 1
  elif (( rc == 142 )); then
    echo "non_fix_change: gh pr list --repo ${repo} --state merged gave no answer within ${wait} s" >&2; return 1
  elif (( rc != 0 )); then
    echo "non_fix_change: gh pr list --repo ${repo} --state merged failed" >&2; return 1
  fi
  # One "<mergeCommit> <number> <head> <author>" line per merged PR, <author> its login as gh gives it
  # (app/<name> for a bot), - when there is none; one that does not read is left out, so its
  # commit prints as having no PR, and the answer is not cached.
  map="$(python3 -I -c '
import json, re, sys
prs = json.load(sys.stdin)
if not isinstance(prs, list):
    sys.exit(1)
for p in prs:
    m = p.get("mergeCommit") if isinstance(p, dict) else None
    oid, n, head = m.get("oid") if isinstance(m, dict) else None, p.get("number"), p.get("headRefName")
    if isinstance(oid, str) and re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", oid) and type(n) is int \
       and isinstance(head, str) and re.fullmatch(r"[^\s\x00-\x1f\x7f]+", head):
        a = p.get("author")
        who = a.get("login") if isinstance(a, dict) else None
        print(oid, n, head, who if isinstance(who, str) and re.fullmatch(r"[^\s\x00-\x1f\x7f]+", who) else "-")
' <<< "${json}" 2>/dev/null)" || { echo "non_fix_change: gh pr list --repo ${repo} gave no list of merged PRs" >&2; return 1; }
  # "<change> <base> <parent> [<number> <head> <author>]", oldest first: the parent is its first parent, - for
  # none (a shallow clone's edge); the base is that parent for a merge commit, else the last commit
  # before it, on the first-parent line, that the map names, else <from> when the map names it, else -.
  # Each input ends in a newline, so an empty one is still one line and its file is still counted.
  rows="$(awk -v from="${from}" 'FNR == 1 { f++ }
    f == 1 { if (NF == 4) { n[$1] = $2; h[$1] = $3; a[$1] = $4 }; next }
    f == 2 { if (!seen++) last = (from in n) ? from : "-"; if (NF) ch[$1] = 1; next }
    NF { p = (NF > 1) ? $2 : "-"
         if ($1 in ch) print $1, ((NF > 2) ? p : last), p, (($1 in n) ? n[$1] " " h[$1] " " a[$1] : "")
         if ($1 in n) last = $1 }' \
    <(printf '%s\n' "${map}") <(printf '%s\n' "${changes}") <(printf '%s\n' "${all}"))"
  if plugin_own "${repo}"; then own=1; fi
  while read -r c base prev n head author; do
    [[ -n "${c}" ]] || continue
    if [[ -z "${n}" ]]; then out+="${c:0:7}: no merged PR has this commit"$'\n'; keep=""; continue; fi
    line="${c:0:7} #${n} ${head}:"
    # A commit with no parent to read is a shallow clone's edge: the commits the clone never fetched,
    # between <from> and it, may hold non-fixes, so it prints whatever its head, and is not cached.
    if [[ "${prev}" == - ]]; then out+="${line} git cannot read the commit before it"$'\n'; keep=""; continue; fi
    [[ ! "${head}" =~ ^story/fix-main-[0-9a-f]{7}$ ]] || continue
    # The own repo's tests-only change: nothing outside tests/ and the board changed, and tests/ did. A
    # git that cannot answer (exit 128) leaves the change to the rules below.
    if [[ -n "${own}" ]] && tests_only "${prev}" "${c}" ${ex[@]+"${ex[@]}"}; then continue; fi
    if bot_bump "${prev}" "${c}" "${author}" "${head}" ${ex[@]+"${ex[@]}"}; then continue; fi
    if [[ ! "${head}" =~ ^story/([a-z0-9-]+)$ ]]; then out+="${line} not a story or fix-main branch"$'\n'; continue; fi
    p="${rel}stories/${BASH_REMATCH[1]}.md"
    # No listed PR's commit to stand on: <from> may be one of this PR's own commits.
    if [[ "${base}" == - ]]; then out+="${line} its base is not known: ${from:0:7} is no listed PR's commit"$'\n'; keep=""; continue; fi
    # A read that passes commits no PR lists rests on gh's list being whole: never cached.
    at="before the merge"; [[ "${prev}" == "${base}" ]] || { at="at ${base:0:7}, the last listed PR before it"; keep=""; }
    if ! txt="$(git -C "${PROJECT_DIR}" show "${base}:${p}" 2>/dev/null)"; then
      # A base git cannot read (a shallow clone) is no answer: printed, but not cached.
      if git -C "${PROJECT_DIR}" rev-parse -q --verify "${base}^{commit}" > /dev/null 2>&1; then out+="${line} no ${p} ${at}"$'\n'
      else out+="${line} git cannot read the commit before it"$'\n'; keep=""; fi
      continue
    fi
    v="$(fm_text fix <<< "${txt}")"; v="${v%%#*}"; v="${v%"${v##*[![:space:]]}"}"
    if [[ "${v}" == true ]]; then
      why="$(story_moved "${p}" "${base}" "${prev}")"
      [[ -z "${why}" ]] || out+="${line} ${why}"$'\n'
      continue
    fi
    if [[ -n "${v}" ]]; then out+="${line} ${p} had fix: ${v//[[:cntrl:]]/} ${at}, not true"$'\n'; continue; fi
    if [[ -z "${own}" ]]; then out+="${line} ${p} had no fix: true ${at}"$'\n'; continue; fi
    v="$(fm_text port <<< "${txt}")"; v="${v%%#*}"; v="${v%"${v##*[![:space:]]}"}"
    if [[ -z "${v}" ]]; then out+="${line} ${p} had no fix: true or port: true ${at}"$'\n'; continue; fi
    if [[ "${v}" != true ]]; then out+="${line} ${p} had port: ${v//[[:cntrl:]]/} ${at}, not true"$'\n'; continue; fi
    why="$(story_moved "${p}" "${base}" "${prev}")"
    if [[ -n "${why}" ]]; then out+="${line} ${why}"$'\n'; continue; fi
    # A port: true story's tests/ changes must all be files its touches list at the base.
    if ! why="$(port_unlisted "${prev}" "${c}" "${txt}")"; then
      out+="${line} port: true, but git cannot list the tests/ files it changes, or ${p}'s touches cannot be read"$'\n'; keep=""
    elif [[ -n "${why}" ]]; then out+="${line} port: true, but it changes ${why//[[:cntrl:]]/}, not in ${p}'s touches ${at}"$'\n'; fi
  done <<< "${rows}"
  out="${out%$'\n'}"
  if [[ -n "${keep}" ]]; then non_fix_cache put "${rule}" "${repo}" "${rel}" "${from}" "${to}" <<< "${out}" || true; fi
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
  return 0
}

# story_moved <story file> <base> <parent> — for non_fix_change: why the story file's fix: or port: at
# <base> does not stand for a change whose first parent is <parent>, or nothing when it does. It stands
# when <base> is <parent>, or no commit between them on the first-parent line touched the file, or the
# one that did deleted it.
story_moved() {
  local b
  [[ "$3" != "$2" ]] || return 0
  b="$(git -C "${PROJECT_DIR}" rev-list --first-parent --full-history "$2..$3" -- "$1" < /dev/null 2>/dev/null)" \
    || { echo "git cannot read $1's history before the merge"; return 0; }
  [[ -n "${b}" ]] || return 0
  [[ "${b}" == *$'\n'* ]] || git -C "${PROJECT_DIR}" rev-parse -q --verify "${b}:$1" > /dev/null 2>&1 < /dev/null || return 0
  echo "$1 changed between ${2:0:7} and the merge"
}

# tests_only <parent> <change> [<exclude pathspec>...] — true when <change>'s diff from <parent>, past the
# given excludes (board_excludes), changes files under tests/ and nothing else. False when git cannot
# answer.
tests_only() {
  local a="$1" c="$2" rc=0; shift 2
  git -C "${PROJECT_DIR}" diff-tree --quiet -r --no-renames "${a}" "${c}" -- . ':(exclude)tests/' "$@" < /dev/null > /dev/null 2>&1 || rc=$?
  [[ ${rc} == 0 ]] || return 1
  rc=0; git -C "${PROJECT_DIR}" diff-tree --quiet -r --no-renames "${a}" "${c}" -- tests/ < /dev/null > /dev/null 2>&1 || rc=$?
  [[ ${rc} == 1 ]]
}

# BOT_PIN_FILES: the lock and manifest files, by name at any depth, that a dependency bot's version bump
# may change beside the workflows and actions under .github/ (bot_bump).
BOT_PIN_FILES="go.mod go.sum package.json package-lock.json npm-shrinkwrap.json yarn.lock pnpm-lock.yaml
requirements.txt poetry.lock uv.lock Pipfile Pipfile.lock pyproject.toml Cargo.toml Cargo.lock Gemfile
Gemfile.lock composer.json composer.lock .terraform.lock.hcl"

# bot_bump <parent> <change> <author> <head> [<exclude pathspec>...] — true when <change> is a dependency
# bot's version bump: <author> is app/dependabot or app/renovate exactly (gh pr list's login for that
# bot), <head> starts with that bot's branch prefix (dependabot/, renovate/), and <change>'s diff from
# <parent>, past the given excludes (board_excludes), changes something and nothing but files under
# .github/workflows/ or .github/actions/ and files named in BOT_PIN_FILES. False when git cannot answer.
bot_bump() {
  local a="$1" c="$2" head="$4" pre f pins=() rc=0
  case "$3" in
    app/dependabot) pre=dependabot/ ;;
    app/renovate) pre=renovate/ ;;
    *) return 1 ;;
  esac
  shift 4
  [[ "${head}" == "${pre}"?* ]] || return 1   # loose-match: ok pre is quoted, a fixed prefix from the case above
  for f in ${BOT_PIN_FILES}; do pins+=(":(exclude,glob)**/${f}"); done
  git -C "${PROJECT_DIR}" diff-tree --quiet -r --no-renames "${a}" "${c}" -- . ':(exclude).github/workflows/' \
    ':(exclude).github/actions/' "${pins[@]}" "$@" < /dev/null > /dev/null 2>&1 || rc=$?
  [[ ${rc} == 0 ]] || return 1
  rc=0; git -C "${PROJECT_DIR}" diff-tree --quiet -r --no-renames "${a}" "${c}" -- . "$@" < /dev/null > /dev/null 2>&1 || rc=$?
  [[ ${rc} == 1 ]]
}

# port_unlisted <parent> <change> <story text> — the first tests/ path <change> changes from <parent>
# (--no-renames, so both sides of a rename) that is no file of this repo's in the story's touches, as
# port_touches.py reads them through touches_rows.py's entries(); nothing when every one is there.
# Fails when git or port_touches.py cannot answer.
port_unlisted() {
  git -C "${PROJECT_DIR}" diff-tree -r -z --no-renames --name-only "$1" "$2" -- tests/ < /dev/null 2>/dev/null \
    | python3 "${SWARM_HOME}/bin/lib/port_touches.py" "${PROJECT_DIR}" "${REPOS_DIR:-}" "$3"
}

# non_fix_cache get|put <rule> <owner/repo> <board rel> <from> <to> — non_fix_change's cached answer, through
# the binary's _non-fix-cache entry (cmd/swarm/non_fix_cache.go), with GH_CACHE as SWARM_GH_CACHE: get prints it
# and fails when there is none (or SWARM_GH_FRESH is set); put writes stdin, its last newline off. The file is
# <GH_CACHE>/<owner--repo>/non-fix/rule<rule>-<board>-<from>-<to>.json, <board> the board's path from the repo
# root (board_rel, which swarm.sh resolves from board_dir) with every byte but a-z, 0-9, ., _ and - as %XX. So
# it stays one file name, and two paths that differ only in case stay two files on a disk that ignores case.
# With no cache (GH_CACHE empty), or a get under SWARM_GH_FRESH, it fails at once, starting no process.
# binary_run runs in a subshell of its own: with no binary, or a build that fails, it dies, and that ends the
# subshell alone, so the cache fails and non_fix_change works its answer out.
non_fix_cache() {
  local fresh="${SWARM_GH_FRESH:-${GH_FRESH:-}}"
  [[ -n "${GH_CACHE:-}" && ( "$1" == put || -z "${fresh}" ) ]] || return 1
  ( export SWARM_GH_CACHE="${GH_CACHE}" SWARM_GH_FRESH="${fresh}"; binary_run _non-fix-cache "$@" ) 2>/dev/null
}

# stage_of <stage: value> — x.y.z for v<x.y.z> (a trailing # comment and whitespace off, as slug_list
# takes them, then a matching pair of quotes), - for none, bad for any other value, one with a quote
# and no match included.
stage_of() {
  local v="$1" dq='^"(.*)"$' sq="^'(.*)'\$"
  v="${v%%#*}"; v="${v%"${v##*[![:space:]]}"}"
  if [[ "${v}" =~ ${dq} || "${v}" =~ ${sq} ]]; then v="${BASH_REMATCH[1]}"; fi   # loose-match: ok dq and sq are fixed regexes
  if [[ -z "${v}" ]]; then echo -
  elif [[ "${v}" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)$ ]]; then echo "${BASH_REMATCH[1]}"
  else echo bad; fi
}

# first_slug <value> — the first slug slug_list finds in a front-matter value, or - for none. An
# empty value names no slug, and a value that is one bare word (letters, digits, . _ and -) is its own
# slug, since slug_list changes only a #, whitespace, brackets, commas and quotes. Neither starts the
# binary: release_stage reads every epic's parent: with it, and the epic: of every story merged since
# the tag, so its starts would grow with each merge.
first_slug() {
  local v=""
  if [[ "$1" =~ ^[A-Za-z0-9._-]+$ ]]; then v="$1"
  elif [[ -n "$1" ]]; then read -r v _ <<< "$(slug_list "$1")" || true; fi
  echo "${v:--}"
}

# fm_text <key> — get_fm's value of <key>, read from the item text on stdin.
fm_text() {
  awk -v k="$1" '/^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); print v; exit }'
}

# version_gt <a> <b> — true when x.y.z <a> is above <b>, field by field (bash 3.2 has no sort -V).
version_gt() {
  local a b i
  IFS=. read -r -a a <<< "$1"; IFS=. read -r -a b <<< "$2"
  for i in 0 1 2; do
    if ((10#${a[i]} > 10#${b[i]})); then return 0; fi
    if ((10#${a[i]} < 10#${b[i]})); then return 1; fi
  done
  return 1
}

# retro_done <ref> <version> <tag> — true when <board_rel>retros/v<version>.md at git <ref> is a done
# retro covering <version>: its first front-matter block (from line 1 to the next ---) has
# `done: YYYY-MM-DD` and `covers: v<a.b.c>..v<x.y.z>`, one line each, no quotes, nothing after the
# value, with x.y.z equal to <version> and a.b.c at or before <tag>. It reads the file with one git
# show at <ref> (next passes origin/<base>, merge --release RELEASE_BASE), never the checkout. On a pass
# it prints 'covers v<a.b.c>..v<x.y.z>, done <date>' on stdout; otherwise it prints why on one line,
# also on stdout, and fails. A board outside the repo has no retro file at any ref, so it always fails
# there. A file in retros/ with neither field is a note, and fails as one.
retro_done() {
  local ref="$1" ver="$2" tag="$3" path text d c
  [[ -n "${ref}" && "${ref}" != -* ]] || { echo "retro_done: '${ref}' is not a git ref"; return 1; }
  [[ "${ver}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && "${tag}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] \
    || { echo "retro_done: '${ver}' and '${tag}' must each be x.y.z"; return 1; }
  [[ ${BOARD_IN_REPO} == 1 ]] \
    || { echo "no retro file can be read at ${ref}: the board (${BOARD}) is outside the project's repo"; return 1; }
  path="$(board_rel)retros/v${ver}.md"
  text="$(git -C "${PROJECT_DIR}" show "${ref}:${path}" 2> /dev/null)" || { echo "no ${path} at ${ref}"; return 1; }
  d="$(retro_fm "done" <<< "${text}")"; c="$(retro_fm covers <<< "${text}")"
  if [[ -z "${d}" && -z "${c}" ]]; then
    echo "${path} at ${ref} has neither done: nor covers: in its front matter, so it is a note, not a retro"; return 1
  fi
  [[ -n "${d}" ]] || { echo "${path} at ${ref} has no done: in its front matter"; return 1; }
  [[ "${d}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || { echo "${path} at ${ref}: done: '${d}' is not YYYY-MM-DD"; return 1; }
  [[ -n "${c}" ]] || { echo "${path} at ${ref} has no covers: in its front matter"; return 1; }
  [[ "${c}" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)\.\.v([0-9]+\.[0-9]+\.[0-9]+)$ ]] \
    || { echo "${path} at ${ref}: covers: '${c}' is not v<a.b.c>..v<x.y.z>"; return 1; }
  [[ "${BASH_REMATCH[2]}" == "${ver}" ]] \
    || { echo "${path} at ${ref}: covers: ${c} ends at v${BASH_REMATCH[2]}, not v${ver}"; return 1; }
  ! version_gt "${BASH_REMATCH[1]}" "${tag}" \
    || { echo "${path} at ${ref}: covers: ${c} starts at v${BASH_REMATCH[1]}, after the last tag v${tag}"; return 1; }
  echo "covers ${c}, done ${d}"
}

# retro_fm <key> — <key>'s value in the front matter of the text on stdin: the block from a --- on line
# 1 to the next ---, its first line starting <key>:, the spaces after the colon off. Nothing when line 1
# is not ---, the block never closes, or no line in it has <key>.
retro_fm() {
  awk -v k="$1" 'NR == 1 { if ($0 != "---") exit; next }
    $0 == "---" { closed = 1; exit }
    !seen && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^[ \t]+/, "", v); seen = 1 }
    END { if (closed && seen) print v }'
}

# staged_draft <epic file>... — "<slug> <stage> <prev>" (x.y.z each) for each staged draft among the
# epic files, in their order: status: draft, a stage: v<x.y.z> (stage_of) whose minor is above 0, and
# its own hld: naming an agreed HLD whose grants: list epics (the ticket epic_unticketed reads, so the
# board PR that sets it active lands under it; a parent:'s hld: does not count). <prev> is the minor
# before the stage (v0.30.0 gives 0.29.0). Nothing for any other epic: a v<x>.0.0 stage has no minor
# before it, and a draft without the grant waits on /epic, as does every draft on a board outside the
# repo (board-pr refuses it, and release_stage reads none). The HLDs' grants are read in one start of
# the binary's _reader hld-grants for every file, and none when no file passes the checks before it;
# a grants: that cannot be read grants nothing. The drafts' hld: values, and then those HLDs' status:,
# are read in one start each too (fm_list_each), and a read of either that fails stages no draft.
staged_draft() {
  local f v minor h g slug i=0 cands=() crows=() named=() hfiles=() hrows=() hst=() rows=() hlds=()
  [[ ${BOARD_IN_REPO} == 1 ]] || return 0
  for f in "$@"; do
    [[ "$(fm "${f}" status)" == draft ]] || continue
    v="$(stage_of "$(get_fm "${f}" stage)")"
    [[ "${v}" =~ ^[0-9]+\.([0-9]+)\.[0-9]+$ ]] || continue
    minor=$((10#${BASH_REMATCH[1]}))
    [[ ${minor} -gt 0 ]] || continue
    slug="${f##*/}"; cands+=("${f}"); crows+=("${slug%.md} ${v} $((10#${v%%.*})).$((minor - 1)).0")
  done
  [[ ${#cands[@]} -gt 0 ]] || return 0
  # A read that fails stages no draft, as a grants: that cannot be read grants nothing.
  list_lines fm_list_each hld "${cands[@]}" || return 0
  named=("${LIST_LINES[@]}")
  for i in "${!cands[@]}"; do
    h="${named[i]-}"
    [[ "${h}" =~ ^[A-Za-z0-9._-]+$ ]] || continue   # item_hld's pattern: no /
    h="${BOARD}/hld/${h}.md"
    [[ -f "${h}" ]] || continue
    hfiles+=("${h}"); hrows+=("${crows[i]}")
  done
  [[ ${#hfiles[@]} -gt 0 ]] || return 0
  list_lines fm_list_each status "${hfiles[@]}" || return 0
  hst=("${LIST_LINES[@]}")
  for i in "${!hfiles[@]}"; do
    [[ "${hst[i]-}" == agreed ]] || continue
    rows+=("${hrows[i]}"); hlds+=("${hfiles[i]}")
  done
  [[ ${#hlds[@]} -gt 0 ]] || return 0
  i=0
  while IFS= read -r g && [[ ${i} -lt ${#rows[@]} ]]; do
    [[ " ${g} " != *" epics "* ]] || echo "${rows[i]}"
    i=$((i + 1))
  done < <(binary_run _reader hld-grants "${hlds[@]}" 2> /dev/null)
}

# stage_pr_open <x.y.z> — true while the stage's board PR's worktree (<repo>-wt/_board-stage-v<x-y-z>,
# the dots as dashes: a board-pr name has none) exists: a local directory test, no gh.
stage_pr_open() { [[ -e "$(worktree_for "${PROJECT_DIR}" "_board-stage-v${1//./-}")" ]]; }

# stage_due — "<T> <P> <base> <slug>..." when the staged drafts' (staged_draft) lowest stage T is due:
# the local origin/HEAD names <base>, the newest v<x.y.z> tag on origin/<base> (newest_tag, local
# refs) is at or above v<P>, the minor before T, and no stage_pr_open for T; the slugs are T's drafts.
# Else nothing. Reads no git while no draft is staged: status runs next on every call, and the lead's Stop hook on every turn.
stage_due() {
  local f s p t="" tp="" slugs="" base n files=()
  while IFS= read -r f; do files+=("${f}"); done < <(board epics)
  [[ ${#files[@]} -gt 0 ]] || return 0
  while read -r f s p; do
    [[ -n "${s}" ]] || continue
    if [[ -z "${t}" ]] || version_gt "${t}" "${s}"; then t="${s}"; tp="${p}"; slugs=""; fi
    [[ "${s}" != "${t}" ]] || slugs+=" ${f}"
  done < <(staged_draft "${files[@]}")
  [[ -n "${t}" ]] && ! stage_pr_open "${t}" || return 0
  base="$(git -C "${PROJECT_DIR}" symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null)" || return 0
  base="${base#origin/}"
  n="$(newest_tag "origin/${base}")"
  [[ -n "${n}" ]] && ! version_gt "${tp}" "${n}" || return 0
  echo "${t} ${tp} ${base}${slugs}"
}

# newest_tag <ref> — the highest x.y.z (version_gt) among the v<x.y.z> tags here that <ref> contains,
# or nothing. One git call.
newest_tag() {
  local t n=""
  while IFS= read -r t; do
    [[ "${t}" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)$ ]] || continue
    if [[ -z "${n}" ]] || version_gt "${BASH_REMATCH[1]}" "${n}"; then n="${BASH_REMATCH[1]}"; fi
  done < <(git -C "${PROJECT_DIR}" tag --merged "$1" --list 'v[0-9]*' 2>/dev/null)
  printf '%s' "${n}"
}

# stage_worktrees — the stage of each stage board PR's worktree (stage_pr_open's), x.y.z a line:
# what waiting_on_user lists until board-pr done removes it, whatever its epics' status now.
stage_worktrees() {
  local d v
  for d in "$(worktree_for "${PROJECT_DIR}" "_board-stage-v")"*; do
    [[ -e "${d}" ]] || continue
    v="${d##*/_board-stage-v}"
    [[ "${v}" =~ ^[0-9]+-[0-9]+-[0-9]+$ ]] && echo "${v//-/.}"
  done
  return 0
}

# is_escalated <story-file> — true for a story lead_block handed on: ready, kind: lead, with
# escalated_from:. It is the lead's to decide (next's escalated step), never the user's, impossible
# ones (impossible_block) included.
is_escalated() { [[ "$(fm "$1" status)" == ready && "$(fm "$1" kind)" == lead && -n "$(get_fm "$1" escalated_from)" ]]; }

# costs_money <item-file> — true when a story's costs: (costs_value) is money, or a value nothing here
# knows: merging its PR can spend money, so with merge = agent only the user merges it. costs: is a
# story's key; an epic's is ignored.
costs_money() {
  [[ "$1" == "${BOARD}/stories/"* ]] || return 1
  case "$(costs_value "$1")" in ""|none) return 1 ;; esac
}

# costs_value <story-file> — its costs: from the front matter, with the indented or "- " lines of a
# block list under it (blank and comment lines skipped), lowercased, with each line's # comment,
# quotes, brackets, commas, dashes and spaces gone (costs: [Money] and costs: then "  - money" are
# money): money, none, empty, or a value nothing here knows (unreadable for a file it cannot read),
# which costs_money holds (fails closed).
costs_value() {
  local v
  v="$(awk '/^---$/ && ++n == 2 { exit }
    n != 1 { next }
    on && /^[[:space:]]*(#.*)?$/ { next }
    on && /^([[:space:]]|-)/ { sub(/#.*/, ""); v = v $0; next }
    { on = 0 }
    !seen && index($0, "costs:") == 1 { seen = on = 1; v = substr($0, 7); sub(/#.*/, "", v) }
    END { print v }' "$1")" || { echo unreadable; return 0; }
  v="${v//[][[:space:]\"\',-]/}"
  tr '[:upper:]' '[:lower:]' <<< "${v}"
}

# pr_held <pr-url> [raw] — why the PR waits for the user's merge, or nothing: money_walk over the
# stories whose prs: lists it (pr_stories), or, when a story cannot be read, that (fails closed). With
# raw, money_why's walk, which costs_lifted does not empty: merge_hold's read, which says what it lifts.
pr_held() {
  local s
  s="$(pr_stories "$1")" || { echo "$1 (a story on the board cannot be read, so whether it costs money is unknown)"; return 0; }
  if [[ -n "${2:-}" ]]; then money_why "${s}"; else money_walk "${s}"; fi
}

# costs_lifted — true with merge = agent and merge_costs = on: swarm.sh merge merges a PR whose story,
# or a story it stacks on, has a costs: line (merge_hold), so no such PR waits on the user's merge. It
# never lifts a story that cannot be read (pr_held), and with merge = human it lifts nothing.
costs_lifted() {
  # shellcheck disable=SC2154 # assigned in another file
  [[ "${CFG_merge}" == agent && "${CFG_merge_costs}" == on ]]
}

# pr_stories <pr-url> — the slugs of the stories whose prs: (get_fm: their state file over their
# front matter; split on spaces and commas) lists the PR in any spelling: owner and repo in any case,
# the number with leading zeros. Fails when a story or its state file cannot be read. A story file
# gone between the board's list and its read (a merge deleted it) is no such story: it lists the board
# again, once, and reads it again; a story file on that list that is gone by its read fails. The
# binary's _reader pr-stories reads it (cmd/swarm/reader_storyprs.go, the rules in internal/storyprs).
pr_stories() { binary_run _reader pr-stories "$1"; }

# stories_prs — "<slug> <prs: value>" for each story on the board (get_fm_or_gone), failing at the
# first story it cannot read: with ITEM_GONE for one that is gone, else 1. The binary's _reader
# stories-prs reads it (cmd/swarm/reader_storyprs.go, the rules in internal/storyprs).
stories_prs() { binary_run _reader stories-prs; }

# hld_grants <hld file> — the grants in its front matter's grants: (get_fm, as a slug_list), one per
# line; none for an absent line. Any other value, a [ with no ] on its line, or a YAML block list
# (after blank or comment lines too), fails with the file and line on stderr, as a bad config dies.
# The binary's _reader hld-grants (internal/hld's Grants) reads them, on one line, space-separated.
hld_grants() { local g; g="$(binary_run _reader hld-grants "$1")" || return; [[ -z "${g}" ]] || printf '%s\n' "${g// /$'\n'}"; }

# raw_status — the status in stdin's bytes as fm reads it (the first status: line anywhere, as a
# slug_list), with no board-state override.
raw_status() { slug_list "$(awk 'sub(/^status: */, "") { print; exit }')"; }

# epic_unticketed <reader> <paths> [changed] — the slug of each <board>/epics/<slug>.md among <paths>
# (one a line; README.md excepted) that goes active with no ticket, one per line: status: active at
# the head (raw_status), absent at the base or at any status there but active (later, split, review
# and done too, as a draft, none or a typo), and none of an agreed: date the base did not already
# have, from today back AGREED_MAX_AGE days (epic_ticket_agreed), and that no epic the PR deletes had
# at the base (epic_agreed_reused), a parent: naming another epic that is active or split at the base,
# and at the head too when the PR changes it (epic_ticket_parent), or an hld: naming an HLD that is
# agreed and grants epics at both ends (hld_ticket). A slug refused for a deleted epic's agreed: is
# followed by a tab and the clause its refusal adds, naming that epic. Nothing with
# lead_epics = on. <reader> base|head <path> prints a file's bytes, failing 1 when it is absent and 2
# when it cannot be read; <reader> from <path> prints the old path a rename moved <path> from, nothing
# for none, failing when it cannot tell, asked only for an epic absent at the base: a renamed epic's
# base copy is read at its old path when that was an epic too, so its agreed: counts as already
# there, and its active carries over while the heading is the same at both ends (epic_heading); any
# other old path reads as new. [changed] is every path the PR changes, a renamed file's old path and
# a deleted file's path too, one a line (<paths> by default). A read error at either end, or an
# HLD's bad grants:, prints why and fails, so the caller refuses.
epic_unticketed() (
  local reader="$1" pre p s b o now was rc kept reused out="" changed_paths="${3:-$2}"
  # shellcheck disable=SC2154 # assigned in another file
  [[ "${CFG_lead_epics}" != on ]] || exit 0
  pre="$(board_rel)"
  # Not local: the EXIT trap runs once the locals are gone.
  t="$(mktemp)" || { echo "cannot make a temp file"; exit 1; }
  trap 'rm -f "${t}" "${t}.err"' EXIT
  while IFS= read -r p; do
    s="${p#"${pre}epics/"}"
    [[ "${p}" == "${pre}epics/"* && "${s}" =~ ^[^/]+\.md$ && "${s}" != README.md ]] || continue
    rc=0; now="$("${reader}" head "${p}")" || rc=$?
    [[ ${rc} -ne 1 ]] || continue
    [[ ${rc} -eq 0 ]] || { echo "cannot read ${p} at the head"; exit 1; }
    [[ "$(raw_status <<< "${now}")" == active ]] || continue
    kept=1; b="${p}"; rc=0; was="$("${reader}" base "${b}")" || rc=$?
    if [[ ${rc} -eq 1 ]]; then
      b="$("${reader}" from "${p}")" || { echo "cannot tell what ${p} was renamed from"; exit 1; }
      o="${b#"${pre}epics/"}"
      if [[ "${b}" == "${pre}epics/"* && "${o}" =~ ^[^/]+\.md$ && "${o}" != README.md ]]; then
        rc=0; was="$("${reader}" base "${b}")" || rc=$?
        # git and GitHub pair a rename by content, at half alike, so a deleted epic and a new one sharing
        # its front matter pair too: the old copy's active carries over only while the epic keeps its
        # heading (kept); its agreed: is compared under any heading, so a rename cannot launder it.
        o="$(epic_heading <<< "${now}")"
        [[ ${rc} -eq 0 && -n "${o}" && "${o}" == "$(epic_heading <<< "${was}")" ]] || kept=""
      fi
    fi
    [[ ${rc} -le 1 ]] || { echo "cannot read ${b} at the base"; exit 1; }
    [[ -z "${kept}" || "$(raw_status <<< "${was}")" != active ]] || continue
    s="${s%.md}"; reused=""
    if epic_ticket_agreed "${now}" "${was}"; then
      # A deleted epic's date is no ticket: a new epic git did not pair with it as a rename could carry it.
      rc=0; reused="$(epic_agreed_reused "${reader}" "${now}" "${p}" "${changed_paths}")" || rc=$?
      [[ ${rc} -ne 0 ]] || continue
      [[ ${rc} -eq 1 ]] || { echo "${reused}"; exit 1; }
      reused=$'\t'": the agreed: date it carries is ${reused}'s, an epic this PR deletes"
    fi
    rc=0; epic_ticket_parent "${reader}" "${now}" "${p}" "${changed_paths}" || rc=$?
    [[ ${rc} -ne 0 ]] || continue
    [[ ${rc} -eq 1 ]] || exit 1
    p="$(slug_list "$(get_fm - hld <<< "${now}")")"
    if [[ "${p}" =~ ^[A-Za-z0-9._-]+$ ]]; then   # item_hld's pattern: no /
      rc=0; hld_ticket "${reader}" "${pre}hld/${p}.md" "${t}" || rc=$?
      [[ ${rc} -ne 0 ]] || continue
      [[ ${rc} -eq 1 ]] || exit 1
    fi
    out+="${s}${reused}"$'\n'
  done <<< "$2"
  printf '%s' "${out}"
)

# epic_heading — the first "# " heading in stdin's bytes past the front matter (a "# " line inside it
# is a YAML comment), or nothing. An epic's title: a rename keeps it, an unrelated epic has its own.
epic_heading() { awk 'NR == 1 && /^---$/ { fm = 1; next } fm && /^---$/ { fm = 0; next } !fm && /^# / { print; exit }'; }

# epic_ticket_agreed <head bytes> <base bytes> — epic_unticketed's agreed: ticket: true when the
# epic's front matter at the head has an agreed: date that its base copy did not already have (an
# absent one has none), and that date is a real YYYY-MM-DD from today back AGREED_MAX_AGE days: one
# of those days as date prints them. One left on a draft, or on a later epic agreed before, is
# stale; an older one, or one after today, was not agreed for this PR. Today is the clock's, not the
# PR's merge base, which moves when the branch is updated from main. The shape check comes first,
# so a blank value (a PR that drops the line) never matches a date that failed to print.
AGREED_MAX_AGE=7
epic_ticket_agreed() {
  local d i
  d="$(slug_list "$(get_fm - agreed <<< "$1")")"
  [[ "${d}" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ && "${d}" != "$(slug_list "$(get_fm - agreed <<< "$2")")" ]] || return 1
  for ((i = 0; i <= AGREED_MAX_AGE; i++)); do
    [[ "${d}" != "$(date -v-"${i}"d +%F 2>/dev/null || date -d "${i} days ago" +%F)" ]] || return 0
  done
  return 1
}

# epic_agreed_reused <reader> <head bytes> <epic path> <changed paths> — epic_unticketed's check that
# an agreed: ticket is not a deleted epic's: fails 1, printing its slug, at the first epic among
# <changed paths> (one a line; <board>/epics/<slug>.md, not README.md or <epic path>) that reads absent
# at the head and present at the base through <reader>, and whose base copy has the same agreed: as
# <head bytes>; true when none has. A renamed epic's old path reads that way too, and is compared
# under the same rule. Prints why and fails 2 on a read error at either end, so the caller refuses.
epic_agreed_reused() {
  local d e s bytes rc pre
  pre="$(board_rel)"
  d="$(slug_list "$(get_fm - agreed <<< "$2")")"
  while IFS= read -r e; do
    s="${e#"${pre}epics/"}"
    [[ "${e}" != "$3" && "${e}" == "${pre}epics/"* && "${s}" =~ ^[^/]+\.md$ && "${s}" != README.md ]] || continue
    rc=0; "$1" head "${e}" > /dev/null || rc=$?
    [[ ${rc} -ne 0 ]] || continue   # still there: not deleted
    [[ ${rc} -eq 1 ]] || { echo "cannot read ${e} at the head"; return 2; }
    rc=0; bytes="$("$1" base "${e}")" || rc=$?
    [[ ${rc} -ne 1 ]] || continue   # on neither end
    [[ ${rc} -eq 0 ]] || { echo "cannot read ${e} at the base"; return 2; }
    [[ "$(slug_list "$(get_fm - agreed <<< "${bytes}")")" != "${d}" ]] || { echo "${s%.md}"; return 1; }
  done <<< "$4"
}

# epic_ticket_parent <reader> <head bytes> <epic path> <changed paths> — epic_unticketed's parent:
# ticket: true when the epic's parent: at the head names another epic (not the one at <epic path>),
# read through <reader> beside it, that is active or split at the base, so a PR cannot name a parent
# it adds, or a draft. When <changed paths> (one a line) holds the parent's path, it must be active
# or split at the head too, so the PR cannot take it out of either, by a status or by deleting or
# renaming it. A parent the PR leaves alone is read at the base only: the merge keeps the base's
# copy, while a branch cut before the parent went active still has the old one. Fails 1 when not
# (absent too); prints why and fails 2 on a read error.
epic_ticket_parent() {
  local p f end bytes rc
  p="$(slug_list "$(get_fm - parent <<< "$2")")"
  f="${3%/*}/${p}.md"
  [[ "${p}" =~ ^[a-z0-9][a-z0-9-]*$ && "${f}" != "$3" ]] || return 1
  for end in base head; do
    [[ "${end}" == base ]] || grep -qxF -- "${f}" <<< "$4" || return 0
    rc=0; bytes="$("$1" "${end}" "${f}")" || rc=$?
    [[ ${rc} -le 1 ]] || { echo "cannot read ${f} at the ${end}"; return 2; }
    case "$(raw_status <<< "${bytes}")" in active|split) ;; *) return 1 ;; esac   # absent: no status
  done
}

# hld_ticket <reader> <hld path> <tmp> — epic_unticketed's hld: ticket: true when the HLD is status:
# agreed with epics in its grants (hld_grants, which reads a file: <reader>'s bytes go through <tmp>)
# at both the base, so a PR cannot grant itself, and the head, so it cannot drop the grant either;
# fails 1 when it is not, or is absent at either end; prints why and fails 2 on a read error or a bad
# grants:, naming <hld path> and the end, never <tmp>.
hld_ticket() {
  local end rc g
  for end in base head; do
    rc=0; "$1" "${end}" "$2" > "$3" || rc=$?
    [[ ${rc} -ne 1 ]] || return 1
    [[ ${rc} -eq 0 ]] || { echo "cannot read $2 at the ${end}"; return 2; }
    [[ "$(slug_list "$(get_fm "$3" status)")" == agreed ]] || return 1
    if ! g="$(hld_grants "$3" 2> "$3.err")"; then
      g="$(cat "$3.err")"; g="${g#swarm: }"; echo "${g//"$3:"/$2 at the ${end}, line }"; return 2
    fi
    grep -qxF epics <<< "${g}" || return 1
  done
}

# board_reader <end> <path> — epic_unticketed's reader over the board as it is now, the same bytes at
# either end: prints <path>, failing 1 when it is absent and 2 when it cannot be read.
board_reader() { [[ -e "$2" ]] || return 1; cat "$2" 2> /dev/null || return 2; }

# stage_gate <reader> <paths> [changed] — board-pr open's and merge's refusal of an epic set active
# above the stage the base allows, whatever lead_epics says: for the first <board>/epics/<slug>.md among
# <paths> (one a line; README.md excepted) that goes active (status: active at the head, raw_status, and
# not at the base, epic_was_active, both read through <reader> as epic_unticketed reads them; an active
# epic the PR moves to another stage counts too) with a stage: that is malformed (stage_of) or that
# allowed_stage refuses, the line that says so, ending in
# the exit there is: for a minor stage under an hld: that grants epics (hld_ticket), next's stage step;
# else /swarm-dev:epic once the base has the tag. Nothing for an epic with no stage:. "<reader> ref"
# names the base, origin/<base> in the project's clone, fetched with its tags; it is asked once, and
# only once an epic going active has a stage:. [changed] is every path the PR changes (<paths> by
# default). A read error prints why and fails.
stage_gate() (
  local reader="$1" changed="${3:-$2}" pre p s now raw v rc why ref="" want tag ex h y t
  pre="$(board_rel)"
  while IFS= read -r p; do
    s="${p#"${pre}epics/"}"
    [[ "${p}" == "${pre}epics/"* && "${s}" =~ ^[^/]+\.md$ && "${s}" != README.md ]] || continue
    s="${s%.md}"
    rc=0; now="$("${reader}" head "${p}")" || rc=$?
    [[ ${rc} -ne 1 ]] || continue
    [[ ${rc} -eq 0 ]] || { echo "cannot read ${p} at the head"; exit 1; }
    [[ "$(raw_status <<< "${now}")" == active ]] || continue
    raw="$(fm_text stage <<< "${now}")"; v="$(stage_of "${raw}")"
    [[ "${v}" != - ]] || continue
    rc=0; why="$(epic_was_active "${reader}" "${p}" "${now}")" || rc=$?
    # One already active goes on at the stage it had; moved to another, it could open that stage early.
    [[ ${rc} -ne 0 || "${why}" != "${v}" ]] || continue
    [[ ${rc} -le 1 ]] || { echo "${why}"; exit 1; }
    [[ "${v}" != bad ]] || { echo "${s} goes active with stage: ${raw}, which is not v<x.y.z>; fix the line, or commit it as status: draft"; exit 0; }
    if [[ -z "${ref}" ]]; then ref="$("${reader}" ref)" || { echo "${ref:-cannot name the base}"; exit 1; }; fi
    rc=0; why="$(allowed_stage "${v}" "${ref}" "${changed}")" || rc=$?
    [[ ${rc} -ne 0 ]] || continue
    [[ ${rc} -eq 1 ]] || { echo "${why}"; exit 1; }
    read -r want tag <<< "${why}"
    why="newest tag v${tag}"; [[ "${tag}" != - ]] || why="no v<x.y.z> tag found"
    ex="commit it as status: draft, then run /swarm-dev:epic ${s} again once v${want} is tagged"
    # next's stage step sets a staged draft active (staged_draft): a minor above 0, under its own hld:.
    h="$(slug_list "$(fm_text hld <<< "${now}")")"; IFS=. read -r _ y _ <<< "${v}"
    if ((10#${y} > 0)) && [[ "${h}" =~ ^[A-Za-z0-9._-]+$ ]] && t="$(mktemp)"; then   # item_hld's pattern: no /
      if hld_ticket "${reader}" "${pre}hld/${h}.md" "${t}" > /dev/null; then
        ex="commit it as status: draft: next's stage step sets it active once v${want} is tagged"
      fi
      rm -f "${t}" "${t}.err"
    fi
    echo "${s} goes active at stage v${v}, above what ${ref#origin/} allows (${why}, below v${want}, and no v${v} epic active there); ${ex}"
    exit 0
  done <<< "$2"
)

# story_taken <reader> <paths> <epic> <body file> — board-pr open's refusal of a plan PR that writes
# over a story another plan owns: for the first <board>/stories/<slug>.md among <paths> (one a line;
# README.md excepted) that the base has, read through <reader> as epic_unticketed reads it, with an
# epic: other than <epic> or none, the line that says so, naming the slug and that epic. <epic> is the
# plan's own (scope-<epic>, an epic: made clean as board_pr_names does matching it too), empty for a
# plan-<hld>, which writes no story. A story the <body file>
# names on a line of its own, "Folds in: <slug>" (then a space and why, or nothing), passes: the
# plan's contradiction that folds it in on purpose. A read error prints why and fails.
# The Go port of board-pr open's checks (board-pr-checks-go) picks this up.
story_taken() {
  local pre p s rc was e
  pre="$(board_rel)"
  while IFS= read -r p; do
    s="${p#"${pre}stories/"}"
    [[ "${p}" == "${pre}stories/"* && "${s}" =~ ^[^/]+\.md$ && "${s}" != README.md ]] || continue
    s="${s%.md}"
    rc=0; was="$("$1" base "${p}")" || rc=$?
    [[ ${rc} -ne 1 ]] || continue
    [[ ${rc} -eq 0 ]] || { echo "cannot read ${p} at the base"; return 1; }
    e="$(slug_list "$(get_fm - epic <<< "${was}")")"
    # The plan's name is the epic's file name made clean, as board_pr_names reads it (H.dot: h-dot).
    [[ -z "$3" || -z "${e}" || ( "${e}" != "$3" \
      && "$(tr '[:upper:]' '[:lower:]' <<< "${e}" | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//')" != "$3" ) ]] || continue
    S="Folds in: ${s}" awk '$0 == ENVIRON["S"] || index($0, ENVIRON["S"] " ") == 1 { f = 1 } END { exit !f }' "$4" \
      && continue
    if [[ -n "${e}" ]]; then e="epic ${e}'s story"; else e="a story with no epic:"; fi
    echo "this plan changes ${s}, ${e} on $("$1" ref); give the plan's story another slug, or, to fold ${s} in on purpose, name it under the plan's contradictions and put the line \"Folds in: ${s}\" in the body file"
    return 0
  done <<< "$2"
}

# epic_was_active <reader> <path> <head bytes> — true when the epic at <path> is active at the base, as
# epic_unticketed reads it: at <path>, or, absent there, at the old path "<reader> from" names when that
# is an epic too and the epic keeps its heading (epic_heading); then it prints that base copy's stage
# (stage_of). Fails 1 when not (absent too); prints why and fails 2 on a read error.
epic_was_active() {
  local pre b="$2" o was rc=0
  pre="$(board_rel)"
  was="$("$1" base "$2")" || rc=$?
  if [[ ${rc} -eq 1 ]]; then
    b="$("$1" from "$2")" || { echo "cannot tell what $2 was renamed from"; return 2; }
    o="${b#"${pre}epics/"}"
    [[ "${b}" == "${pre}epics/"* && "${o}" =~ ^[^/]+\.md$ && "${o}" != README.md ]] || return 1
    rc=0; was="$("$1" base "${b}")" || rc=$?
  fi
  [[ ${rc} -ne 1 ]] || return 1
  [[ ${rc} -eq 0 ]] || { echo "cannot read ${b} at the base"; return 2; }
  [[ "$(raw_status <<< "${was}")" == active ]] || return 1
  if [[ "${b}" != "$2" ]]; then
    o="$(epic_heading <<< "$3")"
    [[ -n "${o}" && "${o}" == "$(epic_heading <<< "${was}")" ]] || return 1
  fi
  stage_of "$(fm_text stage <<< "${was}")"
}

# allowed_stage <x.y.z> <ref> <changed> — "<P> <T>", and true when the base at <ref> (origin/<base> in
# the project's clone) lets an epic go active at stage <x.y.z>: when T, the newest v<x.y.z> tag on <ref>
# (newest_tag; - for none, which counts as 0.0.0), is at or above P, the minor before the stage
# (v0.31.0's is 0.30.0: staged_draft's <prev>, stage_due's rule), or when an epic at <ref> that is not
# among <changed> (one a line) is active at the same stage (stage_rows). A v<x>.0.0 stage has no minor
# before it: its P is the highest v<x-1>.y.z stage an epic at <ref> carries, whatever its status
# (<x-1>.0.0 for none), and only a real tag reaches it. v0.0.0 has nothing before it. Fails 1 when the
# base does not allow it; prints why and fails 2 when git cannot read <ref>'s epics.
allowed_stage() {
  local x y p t rows v ok=""
  IFS=. read -r x y _ <<< "$1"; x=$((10#${x})); y=$((10#${y}))
  t="$(newest_tag "$2")"
  if ((y > 0 || x == 0)); then
    p="${x}.$((y > 0 ? y - 1 : 0)).0"
    if ! version_gt "${p}" "${t:-0.0.0}"; then echo "${p} ${t:--}"; return 0; fi
  fi
  # Read only when the tag alone does not decide.
  rows="$(stage_rows "$2" "$3")" || { echo "${rows}"; return 2; }
  if ((y == 0 && x > 0)); then
    p="$((x - 1)).0.0"
    while read -r _ v; do
      if [[ "${v%%.*}" == "$((x - 1))" ]] && version_gt "${v}" "${p}"; then p="${v}"; fi
    done <<< "${rows}"
    if [[ -n "${t}" ]] && ! version_gt "${p}" "${t}"; then ok=1; fi
  fi
  if [[ -z "${ok}" ]] && awk -v s="$1" '$1 == "active" && $2 == s { f = 1 } END { exit !f }' <<< "${rows}"; then ok=1; fi
  echo "${p} ${t:--}"
  [[ -n "${ok}" ]]
}

# stage_rows <ref> <changed> — "<status> <stage>" for each epic at <ref> in the project's clone
# (board_epics' paths): its raw_status (none for no status: line), or changed when <changed> (one a
# line) holds its path, and stage_of its stage:. Prints why and fails when git cannot list or read them.
stage_rows() {
  local list p b st
  list="$(git -C "${PROJECT_DIR}" ls-tree -r --name-only "$1" -- "$(board_rel)epics/" 2> /dev/null | board_epics)" \
    || { echo "cannot list the epics at $1"; return 1; }
  while IFS= read -r p; do
    [[ -n "${p}" ]] || continue
    b="$(git -C "${PROJECT_DIR}" show "$1:${p}" 2> /dev/null)" || { echo "cannot read ${p} at $1"; return 1; }
    st="$(raw_status <<< "${b}")"; st="${st// /,}"
    if grep -qxF -- "${p}" <<< "$2"; then st=changed; fi
    echo "${st:-none} $(stage_of "$(fm_text stage <<< "${b}")")"
  done <<< "${list}"
}

# draft_lead_why <epic file> — why the lead may set this draft epic active with no agreement, through
# the epic guard's own tickets over the board as it is (board_reader): "lead_epics = on", "parent <p>
# is <status>" (epic_ticket_parent) or "hld <h> grants epics" (hld_ticket). Nothing for a draft that
# needs the user's agreement, a read error included, or one with a stage:, whatever its tickets: a
# stage next can open gives it the staged line, and one it cannot open goes through /epic (reference-planning.md,
# Staged epics), never the lead unasked.
draft_lead_why() (
  local f="$1" now p rc
  [[ -z "$(slug_list "$(get_fm "${f}" stage)")" ]] || exit 0
  # shellcheck disable=SC2154 # assigned in another file
  [[ "${CFG_lead_epics}" != on ]] || { echo "lead_epics = on"; exit 0; }
  now="$(cat "${f}")" || exit 0
  # No changed paths: both ends are the board as it is, so the base read decides.
  if epic_ticket_parent board_reader "${now}" "${f}" "" > /dev/null; then
    p="$(slug_list "$(get_fm - parent <<< "${now}")")"
    echo "parent ${p} is $(raw_status < "${BOARD}/epics/${p}.md")"; exit 0
  fi
  p="$(slug_list "$(get_fm - hld <<< "${now}")")"
  [[ "${p}" =~ ^[A-Za-z0-9._-]+$ ]] || exit 0   # item_hld's pattern: no /
  t="$(mktemp)" || exit 0
  trap 'rm -f "${t}" "${t}.err"' EXIT
  rc=0; hld_ticket board_reader "${BOARD}/hld/${p}.md" "${t}" > /dev/null || rc=$?
  [[ ${rc} -ne 0 ]] || echo "hld ${p} grants epics"
)

# item_hld <story or epic file> [epics dir] [hld dir] — the agreed HLD file in [hld dir] (${BOARD}/hld)
# over it: a story's epic:, then each epic's parent:, up to the first epic with hld:, read in [epics
# dir] (${BOARD}/epics).
# A seen list ends a parent: cycle. Prints an empty line (fails closed) on a missing epic, a missing
# HLD file, a draft or superseded HLD, a story with no epic, or a cycle. The binary's _reader item-hld
# (cmd/swarm/reader_hld.go, internal/hld's ItemHLD) reads it.
item_hld() { binary_run _reader item-hld "${2:-}" "${3:-}" "$1"; }

# hld_epics <hld name> — the slugs of the board's epics whose front-matter hld: (get_fm, slug_list) is
# <hld name> exactly, with no .md, as item_hld reads it: space-separated in board order, on one line.
# The binary's _reader hld-epics (internal/hld's PlanBoard.Epics) reads them.
hld_epics() { binary_run _reader hld-epics "$1"; }

# hld_due <hld file>... — one line for each HLD file, in their order: for an agreed HLD that no epic
# names (hld_epics), plan with no planned: (one that holds a value once quotes, brackets and a
# trailing comment are gone, which /plan-hld's board PR sets; links under ## Epics decide nothing),
# finish with it. Else an empty line: an epic carrying its hld: means it was decomposed (an HLD
# planned through /epic before planned: existed too), and is not planned again. One exception, on a
# board outside the repo (BOARD_IN_REPO is not 1), where /plan-hld writes epics in place with no PR:
# an interrupted run leaves epics naming the HLD and no planned:, and when its marker
# (<project>/.swarm/<hld name>/writing-epics) lists each of them and no work has started on them
# (no story names one in epic:, no epic in parent:, and the events log has no conduct or finish line
# for one, or for an epic the marker lists) that is plan again, which overwrites them. The binary's
# _reader hld-due (internal/hld's PlanBoard.Due) reads them all in one start.
hld_due() { binary_run _reader hld-due "$@"; }

# hlds_due — `<plan|finish> <file>` for each HLD on the board that hld_due says is due, in board
# order: one start of the binary for them all, and none for a board with no HLD.
hlds_due() {
  local f d i=0 files=()
  while IFS= read -r f; do files+=("${f}"); done < <(board hld)
  [[ ${#files[@]} -gt 0 ]] || return 0
  while IFS= read -r d && [[ ${i} -lt ${#files[@]} ]]; do
    [[ -z "${d}" ]] || printf '%s %s\n' "${d}" "${files[i]}"
    i=$((i + 1))
  done < <(hld_due "${files[@]}")
}

# hld_blocked <hld file> — why /plan-hld cannot plan the HLD, or nothing. A name board-pr refuses (a
# character outside a-z, 0-9 and -, which grants and finish_item refuse too, or a leading -) would
# fail the run only at its end. On a board in the repo, an HLD whose last section is not ## Epics
# (epics_last) is planned to the end, but plan_hld puts its plan PR under no grant: it waits on a hand
# merge.
hld_blocked() {
  if [[ ! "$(basename "$1" .md)" =~ ^[a-z0-9][a-z0-9-]*$ ]]; then
    echo "its name needs only a-z, 0-9 and -, starting with a letter or digit: rename the file and every hld: that names it"
  elif [[ ${BOARD_IN_REPO} == 1 ]] && ! epics_last "$1"; then
    echo "end the HLD with a line that is exactly ## Epics, and after it only blank lines and lines - [<slug>](../epics/<slug>.md) naming epics on the board"
  fi
}

# hld_pr_open <hld name> <plan|finish> — true while the HLD's plan or finish board PR's worktree
# (<repo>-wt/_board-<plan|finish>-<hld>) exists: a local directory test, no gh.
hld_pr_open() { [[ -e "$(worktree_for "${PROJECT_DIR}" "_board-$2-$1")" ]]; }

# one_hld — the HLD named on every line of stdin (item_hld's answers, an empty line for an item under
# none), or nothing when there is none, an empty line, or two.
one_hld() { local u; u="$(sort -u)"; [[ -z "${u}" || "${u}" == *$'\n'* ]] || echo "${u}"; }

# hld_lines <hld file> — the HLD less its front matter's planned: lines.
hld_lines() { awk '/^---$/ && n < 2 { n++ } n == 1 && index($0, "planned:") == 1 { next } 1' "$1"; }

# hld_top <hld file> — hld_lines up to and including the last body line that is exactly ## Epics, the
# template's last section: what the board PR that plans the HLD leaves as it was. Nothing without one.
hld_top() {
  awk '/^---$/ && n < 2 { n++ } n == 1 && index($0, "planned:") == 1 { next }
    { l[++c] = $0 } n == 2 && $0 == "## Epics" { e = c } END { for (i = 1; i <= e; i++) print l[i] }' "$1"
}

# planned_lines <hld file> — its front matter's planned: lines, as they are.
planned_lines() { awk '/^---$/ && ++n == 2 { exit } n == 1 && index($0, "planned:") == 1' "$1"; }

# epic_links <epics dir> — true when every line of stdin is blank or exactly `- [<slug>](../epics/<slug>.md)`,
# the same slug both times and <slug>.md a file in <epics dir>: the links a plan PR may write after
# the HLD's last ## Epics, and nothing else, so no text, target or heading of its own gets into an
# agreed HLD under the grant.
epic_links() {
  local l re='^- \[([A-Za-z0-9._-]+)\]\(\.\./epics/([A-Za-z0-9._-]+)\.md\)$'
  while IFS= read -r l || [[ -n "${l}" ]]; do
    [[ -z "${l//[[:blank:]]/}" ]] && continue
    [[ "${l}" =~ ${re} && "${BASH_REMATCH[1]}" == "${BASH_REMATCH[2]}" && -f "$1/${BASH_REMATCH[2]}.md" ]] || return 1   # loose-match: ok re is a fixed regex
  done
}

# epics_last <hld file> — true when ## Epics is the HLD's last section: its body has a line that is
# exactly ## Epics, and after the last one (hld_top) only blank lines and links to the board's epics
# (epic_links), so no section after it is left for plan_head to leave open. The binary's _reader
# epics-last (internal/hld's PlanBoard.EpicsLast) reads it.
epics_last() { [[ "$(binary_run _reader epics-last "$1")" == yes ]]; }

# plan_head <hld file> <head copy> <epics dir> — true when <head copy> only plans <hld file>: one
# planned: line, exactly `planned: YYYY-MM-DD` (what /plan-hld writes, and planned as next reads it,
# hld_due), on an HLD the board has due a plan as next reads it (hld_due): no epic on the board
# names it and its planned: is empty there. A planned HLD, or one an epic carries, is never due a
# plan, so a second plan PR rides no grant. The board's hld_top as its first lines, and after them
# only blank lines and links to epics in <epics dir>, the board's with the PR's added ones over them
# (epic_links): the head adds links under the board's last ## Epics and nothing else.
plan_head() {
  local h n re='^planned: [0-9]{4}-[0-9]{2}-[0-9]{2}$'
  h="$(planned_lines "$2")"
  [[ "${h}" =~ ${re} ]] || return 1   # loose-match: ok re is a fixed regex
  [[ "$(hld_due "$1")" == plan ]] || return 1
  n=$(( $(hld_top "$1" | wc -l) ))
  cmp -s <(hld_top "$1") <(hld_lines "$2" | head -n "${n}") && hld_lines "$2" | tail -n +$((n + 1)) | epic_links "$3"
}

# draft_epics <files> <prefix> <view> — true when each epics/*.md in <files> (under the board's
# <prefix>) is draft in <view>, the PR's head: without the epics grant, an epic the plan adds waits
# on the user's /epic. (A plan PR only adds epics, plan_hld, so none has a board copy to keep.)
draft_epics() {
  local p
  while IFS= read -r p; do
    p="${p#"$2"}"
    [[ "${p}" =~ ^epics/[^/]+\.md$ ]] || continue
    [[ "$(get_fm "$3/${p}" status)" == draft ]] || return 1
  done <<< "$1"
}

# plan_hld <status lines> <prefix> — the agreed HLD in ${BOARD}/hld that a board PR plans into
# epics, or a failure. <status lines> are the PR's files (ci_gate files-status), "<status> <path>" one
# per line, each under the board's <prefix>: one hld/<H>.md, modified (an added, copied, renamed or
# removed HLD is no plan), at least one epics/*.md, every epic added (a modified, renamed or removed
# epic is no plan: the plan adds epics carrying hld: H), and the HLD agreed with ## Epics as its last
# section (epics_last). It reads no gh; pr_hld then checks the
# head (each file there, the HLD's copy plan_head's, each epic a draft without the epics grant:
# draft_epics) and reads each epic through item_hld, so one_hld still has to agree on H. The HLD's
# grants are the board's, so a PR cannot grant itself.
plan_hld() {
  local l st p h="" e=0 f
  while IFS= read -r l; do
    st="${l%% *}"; p="${l#* }"
    [[ "${p}" == "$2"* ]] || return 1   # loose-match: ok <prefix> is empty or ends in /
    p="${p#"$2"}"
    if [[ -z "${h}" && "${p}" =~ ^hld/([A-Za-z0-9._-]+)\.md$ && "${st}" == modified ]]; then h="${BASH_REMATCH[1]}"
    elif [[ "${p}" =~ ^epics/[^/]+\.md$ && "${st}" == added ]]; then e=$((e + 1))
    else return 1; fi
  done <<< "$1"
  f="${BOARD}/hld/${h}.md"
  [[ -n "${h}" && ${e} -gt 0 && -f "${f}" && "$(get_fm "${f}" status)" == agreed ]] || return 1
  epics_last "${f}" || return 1
  echo "${f}"
}

# own_repo <owner/repo> — whether <owner/repo> is this plugin's own repo (plugin_repo), in any case of
# letters, since a PR URL keeps the case it was written in: the binary's _reader own-repo
# (cmd/swarm/reader_protected.go). It exits 0 when it is, 1 when it is not, and 2 when plugin_repo
# cannot answer (plugin.json cannot be read or names no GitHub repository). A binary that fails
# exits as it does, so a 1 then reads as another repo: own_unknown, the one caller, then leaves out
# a note, and the hold it explains stands.
own_repo() { binary_run _reader own-repo "$1"; }

# protected_paths <owner/repo> [any-case] — the paths on stdin, one a line, that only the user changes
# in <owner/repo>, the PR's repo, in the order given: the binary's _reader protected
# (cmd/swarm/reader_protected.go), whose lists are internal/merge's (protected.go). Those are the
# paths under .claude/, .github/ or hooks/, and a root Makefile, GNUmakefile or makefile, in any repo
# (what checks a merge or what the agents may do); and in this plugin's own repo (own_repo), or in
# every repo when own_repo cannot answer, the own-repo directories (_reader own-dir --list). pr_hld
# puts a PR touching one under no HLD, the names as written, unless merge_protected lifts it
# (protected_unlifted); protected_hold holds a story PR touching one, with any-case in any case of
# letters, since a case-insensitive checkout (macOS's default) reads Hooks/x.sh as hooks/x.sh, unless
# merge_protected lifts the hold. It exits non-zero when the check could not run, and both callers
# then hold the PR as if it touched one (they fail closed).
protected_paths() { binary_run _reader protected "$@"; }

# protected_unlifted — the protected paths on stdin (protected_paths' output), one a line, that
# merge_protected does not lift, in the order given: the binary's _reader unlifted, internal/merge's
# Unlifted, the one copy of the filter. None under on, those outside the code directories (in any case
# of letters) under code, and every one under off. pr_hld and protected_hold both filter through it,
# so under merge = human an HLD merge grant covers a protected path exactly when merge = agent's hold
# lifts it. It exits non-zero when the filter could not run, and both callers then hold the PR.
protected_unlifted() { binary_run _reader unlifted; }

# pr_hld <pr-url> [<sha> <base>] — the one agreed HLD over a PR (one_hld), or nothing: over the stories whose prs:
# lists it (pr_stories) and, for a PR in the project's repo, over the epics/*.md and stories/*.md it
# touches, each as the board has it (a file the PR deletes too) and as the PR's head has it, read in a
# copy of the board's epics with the head's over them; the HLDs always the board's. A PR that touches
# a protected path (protected_paths) that merge_protected does not lift (protected_unlifted), or the
# board's hld/, is under none: only the user changes those.
# So is a PR whose protected-path check could not run (it fails closed).
# The one exception is the board PR that plans an HLD, under that HLD (plan_hld). A PR no story
# lists that touches any file but the board's epics and stories is under none too. With <sha> and
# <base>, the head and base branch merge pinned: the files are <base>...<sha>'s (300 at most, else it
# cannot list them all), and a PR whose head or base is not those prints "<head> <base>" and exits
# PR_MOVED.
PR_MOVED=3
pr_hld() (
  local s url repo n own="" info="" st="" head="" count base pre p rc view="" err plan="" g pin="${2:-}" at=() held=""
  url="$(tr '[:upper:]' '[:lower:]' <<< "$1")"
  trap 'rm -rf "${view}"' EXIT
  s="$(pr_stories "${url}")" || die "grants: a story on the board cannot be read"
  pre="$(board_rel)"
  # A URL pr_stories reads but this does not, or a board repo whose origin cannot be read, is under
  # none: the PR's files could not be checked.
  [[ "${url}" =~ ^https://github\.com/([a-z0-9._-]+/[a-z0-9._-]+)/pull/0*([0-9]+)$ ]] || return 0
  repo="${BASH_REMATCH[1]}"; n="${BASH_REMATCH[2]}"
  if [[ ${BOARD_IN_REPO} == 1 ]]; then
    p="$(git -C "${PROJECT_DIR}" remote get-url origin 2>/dev/null)" || return 0
    own="$(gh repo view "${p}" --json nameWithOwner 2>/dev/null | json "d['nameWithOwner'].lower()" 2>/dev/null)" || return 0
  fi
  # No story lists it and the board is not in its repo: nothing on the board is under it.
  [[ -n "${s}" || "${repo}" == "${own}" ]] || return 0
  # The head goes last, as it may be empty: a head gh cannot read, under none below, but never with a
  # pin. A null one fails here, as gh failing would. Only a pinned read uses the base.
  info="$(gh pr view "${n}" --repo "${repo}" --json headRefOid,changedFiles,baseRefName \
    | json "str(d['changedFiles']) + ' ' + (d.get('baseRefName') or '-') + ' ' + d['headRefOid']")" || die "grants: gh cannot read ${url}"
  read -r count base head <<< "${info}"
  [[ ( -z "${head}" && -z "${pin}" ) || "${head}" =~ ^[0-9a-f]{40}$ ]] || die "grants: gh gave no head SHA for ${url}"
  if [[ -n "${pin}" ]]; then
    [[ "${base}" != - ]] || die "grants: gh gave no base branch for ${url}"
    [[ "${head} ${base}" == "${pin} $3" ]] || { echo "${head} ${base}"; exit "${PR_MOVED}"; }
    at=("${base}" "${pin}")   # at the pin: the PR's files API lists whatever head it has by then
  fi
  st="$(ci_gate files-status "${repo}" "${n}" "${count}" ${at[@]+"${at[@]}"})" || die "grants: cannot list every file ${url} changes: ${st}"
  info="$(cut -d' ' -f2- <<< "${st}")"
  # A protected path merge_protected does not lift puts the PR under none, and so does a check that
  # could not run (it fails closed).
  held="$(protected_paths "${repo}" <<< "${info}" | protected_unlifted)" || return 0
  [[ -z "${held}" ]] || return 0
  if [[ "${repo}" != "${own}" ]]; then head=""   # the board is not in its repo, so none of its files is a board file
  # A PR that touches the board's hld/ is under none, but for the board PR that plans an HLD, whose
  # head can be read.
  elif [[ $'\n'"${info}" == *$'\n'"${pre}hld/"* ]]; then   # loose-match: ok a whole line's prefix, the board's hld/
    plan="$(plan_hld "${st}" "${pre}")" || return 0
    [[ -n "${head}" ]] || return 0
  fi
  view="$(mktemp -d)"; mkdir "${view}/epics" "${view}/stories" "${view}/hld"
  cp "${BOARD}/epics/"*.md "${view}/epics/" 2>/dev/null || true
  err="${view}/err"
  while [[ -n "${head}" ]] && IFS= read -r p; do
    [[ "${p}" == "${pre}"* ]] || continue   # loose-match: ok pre is empty or ends in /
    p="${p#"${pre}"}"
    [[ "${p}" =~ ^(epics|stories|hld)/[^/]+\.md$ ]] || continue
    # A 404 is a file the head does not have.
    rc=0; pr_contents "${repo}" "${head}" "${pre}${p}" > "${view}/${p}" 2> "${err}" || rc=$?
    [[ ${rc} -ne 0 ]] || continue
    [[ ${rc} -eq 1 ]] || die "grants: gh cannot read ${pre}${p} at ${url}'s head: $(tail -1 "${err}")"
    [[ -z "${plan}" ]] || return 0   # the plan PR deletes its HLD or an epic: under none
    rm -f "${view}/${p}"
  done <<< "${info}"
  if [[ -n "${plan}" ]]; then
    plan_head "${plan}" "${view}/hld/${plan##*/}" "${view}/epics" || return 0
    g="$(hld_grants "${plan}")" || exit 1
    [[ $'\n'"${g}"$'\n' == *$'\n'epics$'\n'* ]] || draft_epics "${info}" "${pre}" "${view}" || return 0
  fi
  {
    for p in ${s}; do printf '%s\n' "$(item_hld "${BOARD}/stories/${p}.md")"; done
    while [[ -n "${head}" ]] && IFS= read -r p; do
      [[ "${p}" != "${pre}hld/"* ]] || { echo "${plan}"; continue; }   # loose-match: ok the one HLD plan_hld passed
      [[ "${p}" == "${pre}"* && "${p#"${pre}"}" =~ ^(epics|stories)/[^/]+\.md$ ]] || { [[ -n "${s}" ]] || echo; continue; }   # loose-match: ok pre is empty or ends in /
      p="${p#"${pre}"}"
      [[ ! -f "${BOARD}/${p}" ]] || printf '%s\n' "$(item_hld "${BOARD}/${p}")"
      [[ ! -f "${view}/${p}" ]] || printf '%s\n' "$(item_hld "${view}/${p}" "${view}/epics")"
      [[ -f "${BOARD}/${p}" || -f "${view}/${p}" ]] || echo   # in neither: under none
    done <<< "${info}"
  } | one_hld
)

# grants <story | epic | hld | PR URL> — swarm.sh grants: the agreed HLD over it (item_hld, or pr_hld for a
# PR) and its grants (hld_grants), one per line, or none. A name that is no story or epic but an HLD
# in ${BOARD}/hld is that HLD: an agreed one prints itself and its grants, any other none.
grants() {
  local h g
  [[ $# -eq 1 ]] || die "usage: swarm.sh grants <story | epic | hld | PR URL>"
  if [[ "$1" == https://* ]]; then h="$(pr_hld "$1")" || exit 1
  # Keep this slug check and the story/epic lookups in step with item_file's.
  elif [[ "$1" =~ ^[a-z0-9-]+$ && ! -f "${BOARD}/stories/$1.md" && ! -f "${BOARD}/epics/$1.md" && -f "${BOARD}/hld/$1.md" ]]; then
    h="${BOARD}/hld/$1.md"   # a story or epic of the name wins; only then the HLD itself
    [[ "$(get_fm "${h}" status)" == agreed ]] || h=""
  else g="$(item_file "$1")" || exit 1; h="$(item_hld "${g}")"; fi
  [[ -n "${h}" ]] || { echo none; return 0; }
  g="$(hld_grants "${h}")" || exit 1
  printf '%s\n%s\n' "${h}" "${g:-none}"
}

# money_walk <slugs> — why their PRs wait for the user's merge, or nothing: money_why, unless
# costs_lifted, when swarm.sh merge merges them and nothing waits.
money_walk() { costs_lifted || money_why "$1"; }

# money_why <slugs> — the first of these stories, or of the open stories they depend on at any depth (a
# stacked PR carries its parents' commits), whose costs: holds its merge (costs_money), and why, or
# nothing. <slugs> is one string, split on spaces and newlines. A story whose depends_on cannot be read
# (open_parents) holds too, and the why says so: a parent it could not walk to may cost money.
money_why() {
  local todo=" ${1//$'\n'/ }" seen=" " s p f parents
  while [[ -n "${todo// /}" ]]; do
    todo="${todo# }"; s="${todo%% *}"; todo="${todo#"${s}"}"
    f="${BOARD}/stories/${s}.md"
    [[ -n "${s}" && "${seen}" != *" ${s} "* && -f "${f}" ]] || continue
    seen+="${s} "
    if costs_money "${f}"; then
      if [[ "$(costs_value "${f}")" == money ]]; then echo "${s} costs money"
      else echo "${s} has costs: $(costs_value "${f}"), not money or none"; fi
      return 0
    fi
    parents="$(open_parents "${f}")" \
      || { echo "${s} (its depends_on cannot be read, so whether a story it stacks on costs money is unknown)"; return 0; }
    for p in ${parents}; do todo+=" ${p}"; done
  done
}

# costs_tag <item-file> — " (costs money)" when a PR the item lists waits for the user's merge (pr_held).
costs_tag() {
  local u
  for u in $(fm "$1" prs); do
    [[ -z "$(pr_held "${u}")" ]] || { printf ' (costs money)'; return 0; }
  done
}

# protected_holds [urls] — `<PR URL> <what>` per PR that swarm.sh merge holds for the user under
# protected_hold: <what> is the protected path it changes, or `unreadable: <why>` when its files could not
# be read. It reads the protected: line in the board-state file of each story and epic on the board,
# entries `<PR URL> <head> <epoch seconds> <what>` joined by " | ", and never the item files, which carry
# no protected: line. An entry is stale, and left out, when the last heads pass of wait --lead
# (held_heads, LEAD_HELD) read the PR at another head and began after the hold: the builder pushed since,
# so the hold says nothing about the new head. With no such pass, or a PR it could not read, the entry
# stands. With urls, each entry's PR URL alone, stale or not. No gh call.
protected_holds() {
  local f held="/dev/null" files=()
  while IFS= read -r f; do
    state_path "${f}" protected
    [[ ! -f "${STATE_PATH}" ]] || files+=("${STATE_PATH}")
  done < <(board stories; board epics)
  [[ ${#files[@]} -gt 0 ]] || return 0
  # shellcheck disable=SC2154 # LEAD_HELD is lifecycle.sh's
  [[ "${1:-}" == urls || ! -f "${LEAD_HELD}" ]] || held="${LEAD_HELD}"
  awk -v lp="${held}" -v urls="${1:-}" 'FILENAME == lp { seen[$1] = $2; read[$1] = $3; next }
    index($0, "protected:") == 1 { v = substr($0, 11); sub(/^ +/, "", v); n = split(v, e, / \| /)
      for (i = 1; i <= n; i++) {
        if (split(e[i], w, " ") < 4 || w[1] !~ /^https:\/\//) continue
        if (urls != "") { print w[1]; continue }
        if ((w[1] in seen) && seen[w[1]] != w[2] && read[w[1]] + 0 > w[3] + 0) continue
        print w[1] " " substr(e[i], length(w[1]) + length(w[2]) + length(w[3]) + 4)
      } }' "${held}" "${files[@]}"
}

# protected_record <item-file> <pr-url> [<head> <what>] — set <pr-url>'s entry in the item's protected:
# state (protected_holds) to `<pr-url> <head> <now, epoch seconds> <what>`, or drop it with no <what>; no
# write for a drop when it has none. The read and the write are under one hold of the item's lock (state_lock, as
# state_set takes it), so two merges holding two of its PRs at once keep both entries. Dies naming the
# state file when a step fails.
protected_record() {
  local s rc=0
  state_path "$1"; s="${STATE_PATH}"
  [[ -n "${s}" ]] || die "protected_record: $1 is not a story or epic in ${BOARD}"
  { mkdir -p "${s%/*}" && [[ -w "${s%/*}" ]]; } || die "board state: cannot write ${s}: ${s%/*} cannot be made or written"
  state_lock "${s}.lock"
  # A subshell, so a read that dies still lets the lock go.
  ( protected_update "$1" "${s}" "$2" "${4:+$3 $(date +%s) $4}" ) || rc=1
  state_unlock "${s}.lock" || die "board state: cannot remove ${s}.lock; remove it by hand"
  [[ ${rc} -eq 0 ]] || die "board state: cannot write ${s}"
}

# protected_update <item-file> <state-file> <pr-url> <head and what> — protected_record's read and
# write, under its lock.
protected_update() {
  local v e out="" had=""
  v="$(get_fm "$1" protected)"
  while IFS= read -r e; do
    [[ -n "${e}" ]] || continue
    if [[ "${e%% *}" == "$3" ]]; then had="${e}"; continue; fi
    out+="${out:+ | }${e}"
  done <<< "${v// | /$'\n'}"
  [[ -z "$4" ]] || out+="${out:+ | }$3 $4"
  # A hold is written each time, with its new time; a pass writes only to drop one.
  [[ -n "${had}" || -n "$4" ]] || return 0
  state_write "$1" "$2" "protected"$'\t'"${out}"$'\n'
}

# dropped_lines_what <what> — true when a protected: entry's <what> is the one swarm.sh merge records
# for a PR whose own merge of the base dropped base lines: `dropped base lines: <n>, first <file>:
# <text>`, or `dropped base lines unchecked: <why>` when the check could not run.
dropped_lines_what() { [[ "$1" == "dropped base lines: "* || "$1" == "dropped base lines unchecked: "* ]]; }

# merge_rows <item-file> <name> <holds> — waiting_on_user's awaiting-your-merge rows for an item in
# review, <name> its slug, or `epic <slug>`: the PRs it lists that <holds> (protected_holds) names on
# rows of their own, tagged " (protected path)" for a path or unreadable files and " (dropped base
# lines)" for an entry dropped_lines_what names, then the others on the untagged row as before.
# costs_tag's tag goes on each.
merge_rows() {
  local u c prs held="" dropped="" rest="" d="dropped base lines"
  c="$(costs_tag "$1")"; prs="$(fm "$1" prs)"
  if [[ -n "$3" ]]; then
    for u in ${prs}; do
      if [[ $'\n'"$3" == *$'\n'"${u} ${d}: "* || $'\n'"$3" == *$'\n'"${u} ${d} unchecked: "* ]]; then dropped+=" ${u}"   # loose-match: ok quoted, a whole "<url> <prefix>" line start
      elif [[ $'\n'"$3" == *$'\n'"${u} "* ]]; then held+=" ${u}"; else rest+=" ${u}"; fi   # loose-match: ok quoted, a whole "<url> " line start
    done
  fi
  [[ -n "${held}${dropped}" ]] || { echo "  awaiting your merge${c}: $2 ${prs}"; return 0; }
  [[ -z "${held}" ]] || echo "  awaiting your merge${c} (protected path): $2${held}"
  [[ -z "${dropped}" ]] || echo "  awaiting your merge${c} (${d}): $2${dropped}"
  [[ -z "${rest}" ]] || echo "  awaiting your merge${c}: $2${rest}"
}

# impossible_block <story-file> — true when the story's lead block (escalated_file) is impossible_story's.
impossible_block() { grep -q '^\*\*Impossible\.\*\*' "$(escalated_file "$(basename "$1" .md)")" 2>/dev/null; }

# waiting_on_user — one line per board item only the user can move: lead stories (not an escalated
# one, which is the lead's), blocked and later items, draft epics, and PRs awaiting the user's merge. Shared by
# next_step's gate and status. An HLD's open plan or finish PR (hld_pr_open) is one too, and so
# is an HLD due a plan that hld_blocked names (`hld cannot be planned: <hld>, <why>`). A
# staged draft (staged_draft) is listed as `staged epic: <slug>, stage v<T>, after v<P>`, never with
# /epic: it waits on a tag at or above v<P>, then on next's stage step. An unstaged draft the epic guard
# would let go active with no agreement (draft_lead_why) is `draft epic: <slug>, the lead sets it active
# (<why>)`, never with /epic either: the lead sets it active in a board PR. Each stage board PR's worktree
# (stage_worktrees) is a `stage PR awaiting merge: v<T>` line, until board-pr done removes it. [holds]
# is protected_holds' output when the caller has read it already, so its rows and its own lines agree.
waiting_on_user() {
  local f kind slug when start agreed stage prev why dues="" waiting="" holds="${1-}" hread="${1+1}"
  local st s i files=() sts=() drafts=() staged=""
  while IFS= read -r f; do
    kind=$(fm "${f}" kind); slug="${f##*/}"; slug="${slug%.md}"
    case "$(fm "${f}" status)" in
      ready) agent_kind "${kind}" || is_escalated "${f}" || waiting+="  ${kind}: ${slug}"$'\n' ;;
      blocked) waiting+="  blocked: ${slug} ($(blocked_why "${f}"))"$'\n' ;;
      later) waiting+="  later story: ${slug}"$'\n' ;;
      # A story a close kept (its PR not reviewed) is not one to merge yet.
      review) if [[ -n "$(get_fm "${f}" kept)" ]]; then waiting+="  kept: ${slug} $(fm "${f}" prs) (not reviewed)"$'\n'
              else [[ -n "${hread}" ]] || { holds="$(protected_holds)"; hread=1; }
                waiting+="$(merge_rows "${f}" "${slug}" "${holds}")"$'\n'; fi ;;
    esac
  done < <(board stories)
  # Each epic's status first, so every draft goes to one staged_draft: one start of the binary for
  # their HLDs' grants.
  while IFS= read -r f; do
    st="$(fm "${f}" status)"; files+=("${f}"); sts+=("${st}")
    [[ "${st}" != draft ]] || drafts+=("${f}")
  done < <(board epics)
  [[ ${#drafts[@]} -eq 0 ]] || staged="$(staged_draft "${drafts[@]}")"
  for ((i = 0; i < ${#files[@]}; i++)); do
    f="${files[i]}"
    case "${sts[i]}" in
      # A later epic going active needs a ticket (epic_unticketed): on the user's go the lead writes
      # agreed: <today> in the edit that sets it active, as /epic does. On a board in the repo, one agreed
      # and parked today has that date at the base already, which is no ticket, so its agreed: line goes
      # in a board PR first. A board outside the repo has no board PR and no guard.
      later) when="$(fm "${f}" unasked_plan)"; slug="${f##*/}"; slug="${slug%.md}"; start="set it active with agreed: <today> to start it"
        agreed="$(get_fm "${f}" agreed)"
        [[ ${BOARD_IN_REPO} != 1 || -z "${agreed}" || "$(slug_list "${agreed}")" != "$(date +%F)" ]] \
          || start="it was agreed today, so drop its agreed: line in one board PR, then set it active with agreed: <today> in the next"
        case "${when}" in
          "") when=" (${start})" ;;
          declined*) when=" (its unasked plan was ${when})" ;;
          ?*) if epic_has_stories "${slug}"; then when=" (planned unasked on ${when}; ${start})"
              else when=" (planned unasked on ${when}, no stories yet; run /plan-epic ${slug} again if that plan stopped)"; fi ;;
        esac
        waiting+="  later epic: ${slug}${when}"$'\n' ;;
      # A staged draft is the lead's to set active once the stage before it is tagged (next's stage).
      # A draft the epic guard would let go active unagreed (draft_lead_why) is the lead's too.
      draft) slug="${f##*/}"; slug="${slug%.md}"; stage=""
        while read -r s stage prev; do [[ "${s}" != "${slug}" ]] || break; stage=""; done <<< "${staged}"
        if [[ -n "${stage}" ]]; then waiting+="  staged epic: ${slug}, stage v${stage}, after v${prev}"$'\n'
        elif why="$(draft_lead_why "${f}")" && [[ -n "${why}" ]]; then waiting+="  draft epic: ${slug}, the lead sets it active (${why})"$'\n'
        else waiting+="  draft epic: ${slug}, run /epic ${slug}"$'\n'; fi ;;
      review) [[ -n "${hread}" ]] || { holds="$(protected_holds)"; hread=1; }
        slug="${f##*/}"; waiting+="$(merge_rows "${f}" "epic ${slug%.md}" "${holds}")"$'\n' ;;
    esac
  done
  # Every stage PR's worktree, its epics drafts or not: once the PR merges they are active, and the
  # row is what leads the lead to board-pr done.
  while IFS= read -r stage; do
    [[ -z "${stage}" ]] || waiting+="  stage PR awaiting merge: v${stage}"$'\n'
  done <<< "$(stage_worktrees)"
  while IFS= read -r f; do
    slug="${f##*/}"; slug="${slug%.md}"
    if [[ "$(fm "${f}" status)" == draft ]]; then waiting+="  draft hld: ${slug}, run /hld ${slug}"$'\n'; continue; fi
    # hld_due reads every epic, and each status and next runs this: hlds_due reads every HLD in one
    # start, once an HLD that is no draft needs it.
    [[ -n "${dues}" ]] || dues=$'\n'"$(hlds_due)"$'\n'
    if hld_pr_open "${slug}" plan && [[ "${dues}" == *$'\n'"plan ${f}"$'\n'* ]]; then waiting+="  plan PR awaiting merge: ${slug}"$'\n'   # loose-match: ok a whole line: the due word and the file between newlines
    elif hld_pr_open "${slug}" finish && [[ "${dues}" == *$'\n'"finish ${f}"$'\n'* ]]; then waiting+="  finish PR awaiting merge: ${slug}"$'\n'   # loose-match: ok a whole line: the due word and the file between newlines
    elif [[ "${dues}" == *$'\n'"plan ${f}"$'\n'* ]] && why="$(hld_blocked "${f}")" && [[ -n "${why}" ]]; then waiting+="  hld cannot be planned: ${slug}, ${why}"$'\n'   # loose-match: ok a whole line: the due word and the file between newlines
    fi
  done < <(board hld)
  printf '%s' "${waiting%$'\n'}"
}

# open_item <file> [seen] — true while a board item is still open: its file exists and is not status:
# done, for an epic /plan-epic split into child epics (status: split), one of them is still open
# (has_child_epics; [seen] is the split epics already walked, so a parent: cycle ends), and it is not
# an active epic whose only open stories are after: lead stories (epic_after_only).
open_item() {
  [[ -f "$1" ]] || return 1
  case "$(fm "$1" status)" in
    done) return 1 ;;
    split) has_child_epics "$(basename "$1" .md)" "${2:-}"; return ;;
  esac
  [[ "$1" != "${BOARD}/epics/"* ]] || ! epic_after_only "$1"
}

# has_child_epics <epic> [seen] — true while an open epic on the board (open_item) names <epic> as the
# parent: in its front matter (fm_list). An epic is never its own child, and one in [seen] (space-
# separated slugs) is skipped, so epics that name each other as parent: count as having none. The
# epics' parent: values come from the report's snapshot when it holds every one (board_snap_lists),
# and are otherwise read in one start of the binary (fm_list_each). When that read fails (list_lines)
# it is true as well: a split epic whose children cannot be read stays open.
has_child_epics() {
  local f i slug seen="${2:-} $1" epics=() parents=()
  while IFS= read -r f; do epics+=("${f}"); done < <(board epics)
  [[ ${#epics[@]} -gt 0 ]] || return 1
  for f in "${epics[@]}"; do
    board_snap_list e L_parent "${f}" || break
    parents+=("${BOARD_SNAP_LIST}")
  done
  if [[ ${#parents[@]} -ne ${#epics[@]} ]]; then
    # A read that fails counts as a child: a split epic whose children cannot be read stays open.
    list_lines fm_list_each parent "${epics[@]}" || return 0
    parents=("${LIST_LINES[@]}")
  fi
  for i in "${!epics[@]}"; do
    f="${epics[i]}"; slug="$(basename "${f}" .md)"
    [[ " ${seen} " != *" ${slug} "* && "${parents[i]-}" == "$1" ]] && open_item "${f}" "${seen}" && return 0
  done
  return 1
}

# LIST_LINES: list_lines' answer, one element a line.
LIST_LINES=()

# list_lines <reader> <argument>... — run a list reader over many files (story_deps, or fm_list_each
# with its key) and leave its lines in LIST_LINES, in the files' order: an element for each file, empty
# for one with no slugs. The last empty ones may be missing, so a caller reads "${rows[i]-}". It fails,
# with LIST_LINES empty, when the reader does: the binary is gone, has no such form or died, and has
# said so on stderr. A read that failed is not "no slugs": its caller then holds whatever the lists
# gate. Every loop over the board reads its lists through this, never from the reader's output alone.
list_lines() {
  local out line
  LIST_LINES=()
  out="$("$@")" || return 1
  while IFS= read -r line; do LIST_LINES+=("${line}"); done <<< "${out}"
}

# story_deps <story>... — for each story or epic file, in order, one line: the depends_on slugs in its
# front matter (fm_list), then the stacked_on: slug build_story wrote to its state file when
# stack_on_clash stacked it on a story it clashes with: the stories it waits on. The rule is the
# binary's (internal/graph's StoryDeps, through cmd/swarm/reader_lists.go), so each call starts it
# once: a loop over the board passes every story it reads in one call, not one call a story.
story_deps() { binary_run _reader story-deps "$@"; }

# item_deps <story> — story_deps of one story: the line the report's snapshot holds for it
# (board_snap_lists), starting no process, else one start (story_deps), whose exit status it returns. A
# reader called for one story at a time reads its deps with this and checks that status: a read that
# failed is not "no depends_on".
item_deps() {
  if [[ "${1%/*}" == "${BOARD}/stories" ]] && board_snap_list s D "$1"; then printf '%s\n' "${BOARD_SNAP_LIST}"
  else story_deps "$1"; fi
}

# epic_deps <story> — the depends_on slugs of the story's epic (fm_list), less the epic's parent:,
# which is open for as long as the child is (as epic_holding_deps reads it); none for a story with no
# epic or whose epic file is gone. A story waits on these as well as on its own story_deps. Both lists
# come from the report's snapshot when it holds them (epic_list). Otherwise the parent: is read only
# when the depends_on lists a slug, so an epic with none costs one start. It fails, printing nothing,
# when either list cannot be read: its caller then takes the epic as still waiting.
epic_deps() {
  local e f b deps parent out=""
  e="$(fm "$1" epic)"; f="${BOARD}/epics/${e}.md"
  [[ -n "${e}" && -f "${f}" ]] || return 0
  deps="$(epic_list "${f}" depends_on)" || return 1
  [[ -n "${deps// /}" ]] || return 0
  parent="$(epic_list "${f}" parent)" || return 1
  for b in ${deps}; do [[ " ${parent} " == *" ${b} "* ]] || out+=" ${b}"; done
  printf '%s' "${out# }"
}

# fm_list <file> <key> — <key>'s slugs in its front matter (slug_list of get_fm's value, its state
# file first), one line; <file> may be - for stdin. The rule is the binary's (internal/graph's FMList,
# through cmd/swarm/reader_lists.go), so each call starts it once.
fm_list() { binary_run _reader fm-list "$2" "$1"; }

# fm_list_each <key> <file>... — fm_list of <key> for each file, one line each in order, in one start:
# a loop over the board reads its files' lists with it, not with a call a file.
fm_list_each() { binary_run _reader fm-list "$@"; }

# epic_list <epic file> <depends_on|parent> — fm_list of that key for one epic: the line the report's
# snapshot holds for it (board_snap_lists), starting no process, else one start (fm_list), whose exit
# status it returns.
epic_list() {
  if [[ "${1%/*}" == "${BOARD}/epics" ]] && board_snap_list e "L_$2" "$1"; then printf '%s\n' "${BOARD_SNAP_LIST}"
  else fm_list "$1" "$2"; fi
}

# slug_list <value> — a front-matter value's slugs, space-separated, YAML brackets, quotes, a
# trailing # comment and trailing whitespace (a CR too) gone. The rule is the binary's (internal/graph's
# SlugList, through cmd/swarm/reader_lists.go), so each call starts it once.
slug_list() { binary_run _reader slug-list "$1"; }

# open_deps <slugs> — the slugs (story_deps') still open: a story or epic on the board and not done,
# or not a plain slug (a hand step such as "operator:planted-leak-proof" is cleared by hand, never by
# a merge).
open_deps() {
  local b open=""
  for b in $1; do
    if open_item "${BOARD}/stories/${b}.md" || open_item "${BOARD}/epics/${b}.md" || [[ ! "${b}" =~ ^[a-z0-9-]+$ ]]; then
      open+=" ${b}"
    fi
  done
  printf '%s' "${open# }"
}

# blocked_why <story> — why a blocked story waits: its open depends_on slugs, its epic's open ones
# (epic_deps, read only when its own are finished), or that none are left. When its deps or its
# epic's cannot be read, it says that.
blocked_why() {
  local deps edeps open eopen=""
  deps="$(item_deps "$1")" || { echo "its depends_on could not be read"; return 0; }
  open="$(open_deps "${deps}")"
  if [[ -z "${open}" && -n "${deps// /}" ]]; then
    edeps="$(epic_deps "$1")" || { echo "its depends_on is finished, but its epic's depends_on could not be read"; return 0; }
    eopen="$(open_deps "${edeps}")"
  fi
  if [[ -n "${open}" ]]; then
    if lead_blocked "$1" "${deps}"; then echo "by ${open}, which no agent builds"; else echo "by ${open}"; fi
  elif [[ -n "${eopen}" ]]; then echo "its depends_on is finished, but its epic $(fm "$1" epic) waits on ${eopen}"
  elif [[ -n "${deps// /}" ]]; then echo "its depends_on is finished: swarm.sh unblock readies it"
  else echo "by hand: no depends_on"
  fi
}

# build_exists <repo-dir> <slug> — true while a story's build is there: its worktree, or story/<slug>.
# A show-ref past UNBLOCK_WAIT counts as no branch, as one that fails does.
build_exists() {
  [[ -e "$(worktree_for "$1" "$2")" ]] \
    || within "${SWARM_UNBLOCK_WAIT:-${UNBLOCK_WAIT}}" git -C "$1" show-ref -q --verify "refs/heads/story/$2"
}

# story_base <story> — the base its repo's stories start from and merge into (base_for), or <base>
# when that cannot be told.
story_base() {
  local src b
  if src="$(repo_dir "$(fm "$1" repo)")" && b="$(base_for "${src}" 2>/dev/null)"; then echo "${b}"; else echo "<base>"; fi
}

# open_parents <story> — its depends_on slugs that are stories still on the board and not done: the
# parents a stacked story starts on, and waits for before review. It fails, printing nothing, when the
# story's deps cannot be read (item_deps): each caller then holds what the parents gate.
open_parents() {
  local p deps out=""
  deps="$(item_deps "$1")" || return 1
  for p in ${deps}; do
    if [[ "${p}" =~ ^[a-z0-9-]+$ ]] && open_item "${BOARD}/stories/${p}.md"; then out+=" ${p}"; fi
  done
  printf '%s' "${out# }"
}

# UNBLOCK_WAIT: how long, in seconds, each git and gh call of open_pr and build_exists may run
# (SWARM_UNBLOCK_WAIT sets another). One killed there fails as one that fails does.
UNBLOCK_WAIT=60

# open_pr <repo-dir> <slug> — the URL of the open PR on story/<slug> in the repo's origin; fails when
# there is none or gh cannot tell, a call past UNBLOCK_WAIT too. Inside status or next, gh is the report's
# own function, which report_read bounds by the report's deadline and names when it cuts it: within would
# run the program and skip that, so the function runs as it is.
open_pr() {
  local url pr wait="${SWARM_UNBLOCK_WAIT:-${UNBLOCK_WAIT}}" list
  url="$(within "${wait}" git -C "$1" remote get-url origin 2>/dev/null)" || return 1
  list=(gh pr list -R "${url}" --head "story/$2" --state open --json url --jq '.[0].url // empty')
  declare -F gh >/dev/null || list=(within "${wait}" "${list[@]}")
  pr="$("${list[@]}" </dev/null 2>/dev/null)" || return 1
  [[ -n "${pr}" ]] && echo "${pr}"
}

# clash_parent <story> — with stack_on_clash = on, the one story a ready <story> starts stacked on in
# place of waiting for it to merge, and succeed; fail with nothing printed otherwise. That is when
# <story> has no open depends_on, no held_by: and no build yet, and of the stories whose touches clash
# with its own (the binary's _clashes, any epic, its parents and children left out) exactly one is
# running: in review, held, or ready with its build started in its own repo. That one must be one stacked_on would
# start it on: in its repo, ready or in review, with an open PR. A clash with two running stories, or
# with one that has no open PR yet, waits as with off. A board _clashes cannot read waits too, and so
# does a story whose deps cannot be read (item_deps).
clash_parent() {
  local story="$1" slug rows other status src osrc deps running=""
  # shellcheck disable=SC2154 # CFG_stack_on_clash is set from bin/settings/ by load_settings
  [[ "${CFG_stack_on_clash}" == on ]] || return 1
  deps="$(item_deps "${story}")" || return 1
  [[ -z "$(open_deps "${deps}")" && -z "$(get_fm "${story}" held_by)" ]] || return 1
  slug="$(basename "${story}" .md)"
  src="$(repo_dir "$(fm "${story}" repo)")" || return 1
  rows="$(binary_run _clashes "${slug}" 2>/dev/null)" || return 1
  while IFS=$'\t' read -r other status; do
    case "${status}" in
      review|held) ;;
      # Its build is in its own repo; one whose repo cannot be resolved counts as running, so it waits.
      ready) if osrc="$(repo_dir "$(fm "${BOARD}/stories/${other}.md" repo)")"; then build_exists "${osrc}" "${other}" || continue; fi ;;
      *) continue ;;
    esac
    [[ -z "${running}" ]] || return 1
    running="${other}"
  done <<< "${rows}"
  [[ -n "${running}" ]] && stacked_on "${story}" "${running}"
}

# UNBLOCK_SECONDS: how long unblock, or unblock --startable, may run before it stops (SWARM_UNBLOCK_SECONDS,
# for tests). A board of hundreds of stories takes seconds; a read that hangs (a gh call) stops here.
UNBLOCK_SECONDS=180
# UNBLOCK_KILL_SECONDS: how long after its TERM, and after the lock wait (SWARM_LOCK_WAIT, else
# STATE_LOCK_WAIT), unblock_alarm KILLs whatever is left in the walk's group: a lock take ignores the TERM
# and may wait that long before it returns, and the walk's trap runs only after it does.
UNBLOCK_KILL_SECONDS=5
# UNBLOCK_SECS: the deadline's seconds, set only inside unblock_bounded's walk. UNBLOCK_AT: what the walk
# reads now, which unblock_stop names.
UNBLOCK_SECS=""
UNBLOCK_AT=""

# unblock_bounded <function> [args] — run <function> (unblock or unblock_startable) under a deadline of
# SWARM_UNBLOCK_SECONDS, else UNBLOCK_SECONDS: in the background, in a process group of its own (set -m)
# with stdin from /dev/null, while unblock_alarm waits. At the deadline the alarm TERMs that group, so a
# read that hangs ends too, and the walk's TERM trap, unblock_stop, lets go of its lock and dies naming
# where it was. The binary ignores the TERM while it takes or lets go of a lock, so neither is cut half
# way; a lock the KILL leaves names this swarm.sh, so the next writer breaks it once it exits
# (state_lock). Returns the function's status.
unblock_bounded() {
  local secs="${SWARM_UNBLOCK_SECONDS:-${UNBLOCK_SECONDS}}" level="${DIE_LEVEL}" walk alarm rc=0
  set -m
  ( set +m; unblock_walk "${secs}" "${level}" "$@" ) </dev/null &
  walk=$!
  set +m
  unblock_alarm "${secs}" "${walk}" "$(( ${SWARM_LOCK_WAIT:-${STATE_LOCK_WAIT}} + UNBLOCK_KILL_SECONDS ))" </dev/null >/dev/null 2>&1 &
  alarm=$!
  wait "${walk}" || rc=$?
  # Before the deadline this ends the alarm; past it, the alarm ignores it, and KILLs what is left.
  kill "${alarm}" 2>/dev/null || true
  return "${rc}"
}

# unblock_walk <seconds> <caller's DIE_LEVEL> <function> [args] — unblock_bounded's walk, in its subshell:
# a die in it is still the command's logged outcome when its caller's would be (as reconcile's
# subshell does), UNBLOCK_SECS says the deadline runs, and a TERM runs unblock_stop.
unblock_walk() {
  [[ $((BASH_SUBSHELL - 1)) != "$2" ]] || DIE_LEVEL="${BASH_SUBSHELL}"
  UNBLOCK_SECS="$1"
  trap unblock_stop TERM
  shift 2
  "$@"
}

# unblock_alarm <seconds> <pgid> <kill-seconds> — run in the background: TERM process group <pgid> once
# <seconds> have passed, read every 5 seconds at most so a machine that slept fires it on waking, then
# KILL what is left in it <kill-seconds> later. A TERM before the deadline ends it with exit 0, so killing it
# prints no "Terminated" line; from the deadline on it ignores one.
unblock_alarm() {
  exec perl -e '$SIG{TERM} = sub { exit 0 };
    my ($s, $g, $k) = @ARGV; my $at = time + $s;
    while ((my $t = $at - time) > 0) { sleep($t < 5 ? $t : 5) }
    $SIG{TERM} = "IGNORE";
    kill "TERM", -$g; sleep $k; kill "KILL", -$g; exit 0' -- "$1" "$2" "$3"
}

# unblock_stop — the walk's TERM trap (unblock_bounded): let go of the lock it holds (BOARD_LOCK_HELD;
# state_unlock leaves one this swarm.sh does not hold, such as one it had already let go of and another
# took since), and die `unblock: stopped after <N>s at <what it was reading>` (UNBLOCK_AT).
unblock_stop() {
  trap '' TERM
  [[ -z "${BOARD_LOCK_HELD}" ]] || state_unlock "${BOARD_LOCK_HELD}" 2>/dev/null || true
  die "unblock: stopped after ${UNBLOCK_SECS}s at ${UNBLOCK_AT}"
}

# unblock — a finished story is deleted or marked done, so a blocked story whose every depends_on
# slug is finished, and names no hand step, is ready. So is one stacked_on its open ones; one that
# only an old build keeps from it is printed as not stacked. Either waits, blocked and not stacked,
# while its epic's depends_on (epic_deps) has an open slug. A child review held keeps its worktree
# and held_by:, and its line says to merge the base in and review it again; with its worktree gone
# it is readied plainly, without held_by: or the prs: line the hold kept, to be built fresh. An old
# blocked_by line stays; nothing reads it. Prints each story it flips.
# The binary's _unblock-scan reads the board in one pass and names the stories left to visit, each
# with its open deps. The loop skips every other story, and reads only a named one's status again, as
# another agent may have moved it since. When the scan cannot run (it fails, or the binary has no
# _unblock-scan), the loop reads each story itself, as it did before the scan, but for the blocked
# stories' story_deps, read for all of them in one start (unblock_deps); each write still takes its
# lock through the binary (state_lock).
# It runs under unblock_bounded's deadline: called outside it, it starts it.
unblock() {
  [[ -n "${UNBLOCK_SECS}" ]] || { unblock_bounded unblock; return; }
  local story slug deps edeps open on why src rc drop rows="" scanned="" deprows=""
  UNBLOCK_AT="the board (_unblock-scan)"
  if rows="$(binary_run _unblock-scan 2>/dev/null)"; then scanned=1; rows=$'\n'"${rows}"$'\n'
  else UNBLOCK_AT="the board (unblock_deps)"; deprows="$(unblock_deps)"$'\n'; fi
  while IFS= read -r story; do
    UNBLOCK_AT="${story}"
    slug="${story##*/}"; slug="${slug%.md}"
    if [[ -n "${scanned}" ]]; then
      [[ "${rows}" == *$'\n'"${slug}"$'\t'* ]] || continue   # loose-match: ok the quoted slug sits between a row's newline and its tab, so it matches one row's whole slug
      # Read again: another agent may have moved it since the scan (review, reconcile).
      [[ "$(fm "${story}" status)" == blocked ]] || continue
      open="${rows#*$'\n'"${slug}"$'\t'}"; open="${open%%$'\n'*}"
    else
      [[ "$(fm "${story}" status)" == blocked ]] || continue
      # A story blocked only since unblock_deps read the board has no row, and waits for the next unblock.
      [[ "${deprows}" == *$'\n'"${slug}"$'\t'* ]] || continue   # loose-match: ok the quoted slug sits between a row's newline and its tab, so it matches one row's whole slug
      deps="${deprows#*$'\n'"${slug}"$'\t'}"; deps="${deps%%$'\n'*}"
      [[ -n "${deps// /}" ]] || continue   # blocked for a reason no merge clears
      edeps="$(epic_deps "${story}")" || continue   # its epic's deps cannot be read: it waits
      [[ -z "$(open_deps "${edeps}")" ]] || continue   # its epic still waits
      open="$(open_deps "${deps}")"
    fi
    drop=(); why=""
    if [[ -n "${open}" ]]; then
      rc=0; on="$(stacked_on "${story}" "${open}")" || rc=$?
      [[ ${rc} -ne 2 ]] || echo "not stacked: ${slug} (its worktree or story/${slug} is already there, so it cannot start on ${open}; remove them, or let it wait until they merge)"
      [[ ${rc} -eq 0 ]] || continue
      why="stacked on ${on}"
    elif [[ -n "$(get_fm "${story}" held_by)" ]]; then
      if src="$(repo_dir "$(fm "${story}" repo)")" && [[ -d "$(worktree_for "${src}" "${slug}")" ]]; then
        why="held: merge origin/$(story_base "${story}"), review again"
      else
        drop=(held_by "" prs "")
      fi
    fi
    state_set "${story}" ${drop[@]+"${drop[@]}"} status ready
    record_event unblock "${slug}"
    echo "ready: ${slug}${why:+ (${why})}"
  done < <(board stories)
}

# unblock_deps — unblock's rows when its scan cannot run: a newline, then "<slug> TAB <its story_deps>"
# and a newline for each blocked story in board order, their story_deps read in one start. When that
# read fails (list_lines) it prints the newline alone: no row, so unblock readies nothing.
unblock_deps() {
  local f i files=() deps=() out=$'\n'
  while IFS= read -r f; do
    [[ "$(fm "${f}" status)" != blocked ]] || files+=("${f}")
  done < <(board stories)
  if [[ ${#files[@]} -gt 0 ]]; then
    # A read that fails gives no row, so unblock readies no story on it.
    list_lines story_deps "${files[@]}" || { printf '\n'; return 0; }
    deps=("${LIST_LINES[@]}")
  fi
  for i in ${files[@]+"${!files[@]}"}; do
    f="${files[i]##*/}"; out+="${f%.md}"$'\t'"${deps[i]-}"$'\n'
  done
  printf '%s' "${out}"
}

# unblock_startable <epic>|--backlog — unblock, then a startable: line per story of that epic (--backlog:
# with no epic) that next would build (board_ready: ready, its build not started), whether or not this
# unblock readied it: unblock never prints a story a board PR added already ready. It reads the board as
# reconcile last left it and never pulls: pulling is reconcile's. An epic whose file is gone has
# finished, so after unblock (its last merge may ready another epic's stories) nothing is startable. A
# line ends (stacked on <parents>) while depends_on has open stories (open_parents: never an epic or a
# hand step, which no build starts on), as story stacks it, or, with
# none, (stacked on <p>) for the one story clash_parent names, which story stacks it on too, and (its PR
# <url> was closed unmerged) when the story's last event is reconcile's reopen, for the lead.
# A story under the lead's hold (hold --lead, the binary's _hold --slugs, read once before the loop) is
# never printed, whatever hold line a conductor logs after it; a read of those holds that fails stops it.
# After unblock's writes it reads the board from one snapshot (board_snapshot), so board_ready's read
# of every story starts no process; it writes nothing, so the snapshot holds to the end.
# It runs under unblock_bounded's deadline, unblock with it: called outside it, it starts it.
unblock_startable() {
  [[ -n "${UNBLOCK_SECS}" ]] || { unblock_bounded unblock_startable "$@"; return; }
  local want="$1" slug e f open why held
  unblock
  if [[ "${want}" == --backlog ]]; then want=-
  else [[ -f "${BOARD}/epics/${want}.md" ]] || return 0; fi
  UNBLOCK_AT="the lead's holds (_hold --slugs)"
  held="$(binary_run _hold --slugs)" || die "unblock: the lead's holds in ${EVENTS_LOG} could not be read, so no story is printed startable"
  held=$'\n'"${held}"$'\n'
  UNBLOCK_AT="the board (board_ready)"
  board_snapshot "${TMPDIR:-/tmp}/swarm-unblock-startable.$$.written" || true
  while read -r slug e; do
    [[ "${e}" == "${want}" && "${held}" != *$'\n'"${slug}"$'\n'* ]] || continue   # loose-match: ok the quoted slug sits between two newlines, so it matches one whole line
    f="${BOARD}/stories/${slug}.md"; why=""; UNBLOCK_AT="${f}"
    open="$(open_parents "${f}")" \
      || { echo "warning: ${slug}'s depends_on could not be read, so it is not printed startable" >&2; continue; }
    [[ -n "${open}" ]] || open="$(clash_parent "${f}")" || open=""
    [[ -z "${open}" ]] || why="stacked on ${open}"
    if [[ "$(last_event "${slug}")" == $'reconcile\tok (reopened)' ]]; then
      why="its PR$(fm "${f}" prs | sed 's/^./ &/') was closed unmerged"
    fi
    echo "startable: ${slug}${why:+ (${why})}"
  done < <(board_ready)
  [[ -z "${BOARD_SNAP_MARK}" ]] || rm -f "${BOARD_SNAP_MARK}"
  board_snap_drop
}

# last_event <slug> — the command and outcome of the last events.tsv line for <slug>, tab-separated, the
# outcome without its key=value tail (EVENT_OUTCOME_AWK), so `reconcile<tab>ok (reopened)` compares whole.
# A pane-closed line is skipped: it says a pane closed, not what became of the story, and a tidy
# after a reopen would otherwise hide the reopen. So is a line of the lead's hold (hold --lead's
# lead (<why>), hold --release's released), which a reopen's story may get while it is the lead's.
last_event() { awk -F'\t' -v s="$1" "${EVENT_OUTCOME_AWK}"'$3 == s && $2 != "pane-closed" && !($2 == "hold" && (outcome($5) == "released" || outcome($5) ~ /^lead \(.*\)$/)) { last = $2 "\t" outcome($5) } END { print last }' "${EVENTS_LOG}" 2>/dev/null || true; }

# delete_item <file> — take a story, epic or HLD file off the board where it is, and drop its state
# file (state_drop), so a later item with the slug starts with none: finish's, drop's and reconcile's,
# on a board outside the repo. There the binary's _finish-safe (cmd/swarm/finish_safe.go) moves the
# file to done/<slug>.md beside it, where no board reader looks, and prints `moved: <old> -> <new>`,
# saying when git had not committed its edits: the project's git does not keep that board's files. A
# file that does not move stops it before the state goes. finish-port (port-board-writers) carries the
# rest into Go. On a board in the repo (reconcile's file git does not track) it deletes the file and
# prints `deleted:`.
delete_item() {
  if [[ ${BOARD_IN_REPO} == 1 ]]; then state_drop "$1"; rm "$1"; echo "deleted: $1"; return; fi
  binary_run _finish-safe "$1" || exit 1
  state_drop "$1"
}

# finish <slug> — take a merged story or epic off the board, or a finished HLD (<board>/hld/<slug>.md,
# when no story or epic has the slug): delete its file (remove_item). An HLD hld_unfinished names a
# reason for is refused before any board PR starts, and an earlier run's finish worktree and branch go
# with it (unstart), closing a PR that would still delete it; remove_item checks it again on origin's base.
# An epic one of whose story PRs is still open is refused too (finish_open_prs): on a board outside the repo
# here, and on one in it by remove_item, before the board PR opens.
# finish-port (port-board-writers) carries the bash left here into Go.
finish_item() {
  local f="${BOARD}/hld/$1.md" why left=""
  [[ "$1" =~ ^[a-z0-9-]+$ ]] || die "bad slug '$1'"
  if [[ -f "${BOARD}/stories/$1.md" || -f "${BOARD}/epics/$1.md" || ! -f "${f}" ]]; then
    f="$(item_file "$1")" || exit 1
    # A board in the repo is checked in remove_item, against origin's base as the board PR has it.
    if [[ "${f}" == "${BOARD}/epics/"* && ${BOARD_IN_REPO} != 1 ]]; then why="$(finish_open_prs "$1" 2>&1)" || die "${why#swarm: }"; fi
  else
    left="$(hld_epics "$1")" || exit 1
    why="$(hld_unfinished "$1" "$(cat "${f}")" "${left:+ ${left}}")"
    if [[ -n "${why}" ]]; then
      ! hld_pr_open "$1" finish || { unstart "finish-$1"; why+="; board/finish-$1 and its worktree are removed (an open PR on it closes)"; }
      die "finish: ${why}"
    fi
  fi
  remove_item finish "$1" "${f}"
}

# finish_open_prs <epic> [<stories dir>] — fail, saying why, while a story that counts in <epic> has an open PR:
# each story epic_stories lists, and each story file in <stories dir> (the board PR's worktree, which holds
# origin's base as just fetched) whose epic: names <epic> and that does not wait on it (waits_on_epic). The
# binary's _finish-open (internal/finish) reads each one's story/<slug> PR in its repo (repo:, else the
# project's, resolved once a repo by repo_slug) and each PR its prs: names, which reconcile points at the PR a
# story's PR was combined into, and fails naming each open one. A repo it cannot resolve, or a read that fails,
# fails too, since whether a PR is open is then not known. It prints its why on stderr, and never dies, so the
# caller can undo what it started first.
finish_open_prs() {
  local s slug name nwo prs files args=() seen=""
  files="$(epic_stories "$1")"
  if [[ -n "${2:-}" ]]; then
    for s in "$2"/*.md; do
      [[ -f "${s}" && "${s##*/}" != README.md && "$(get_fm - epic < "${s}")" == "$1" ]] || continue
      ! waits_on_epic "$(get_fm - kind < "${s}")" "$(get_fm - after < "${s}")" "$1" || continue
      # The board's own file, when epic_stories has it, keeps its state's prs:.
      grep -qxF "${BOARD}/stories/${s##*/}" <<< "${files}" || files+=$'\n'"${s}"
    done
  fi
  while IFS= read -r s; do
    [[ -n "${s}" ]] || continue
    slug="${s##*/}"; slug="${slug%.md}"
    name="$(get_fm "${s}" repo)"; name="${name//[\"\']/}"
    nwo="$(awk -v n="${name:-.}" '$1 == n { print $2; exit }' <<< "${seen}")"
    if [[ -z "${nwo}" ]]; then
      nwo="$(repo_slug "${name}")" || { echo "swarm: finish: cannot tell the repo of story ${slug}, so whether its PR is open is not known: ${nwo}" >&2; return 1; }
      seen+="${name:-.} ${nwo}"$'\n'
    fi
    # _finish-open splits the prs: value as pr_words does; - is none.
    prs="$(get_fm "${s}" prs)"
    args+=("${slug}" "${nwo}" "${prs:--}")
  done <<< "${files}"
  (( ${#args[@]} > 0 )) || return 0
  binary_run _finish-open "$1" "${args[@]}"
}

# hld_unfinished <hld> <its text> <epics> — why finish refuses the HLD, or nothing: it is a draft (the
# user's), superseded (another HLD replaced it, and the user removes it), has no planned: (so it was
# never planned), or <epics> (the slugs whose hld: names it, each after a space) is not empty.
hld_unfinished() {
  case "$(get_fm - status <<< "$2")" in
    draft) echo "the HLD $1 is a draft, the user's; run /hld $1"; return ;;
    superseded) echo "the HLD $1 is superseded: another HLD replaced it, and the user removes it"; return ;;
  esac
  local v; v="$(slug_list "$(get_fm - planned <<< "$2")")"   # as hld_due reads it (internal/hld's Planned)
  [[ -n "${v//[[:space:]]/}" ]] || { echo "the HLD $1 has no planned:, so it was never planned; run /plan-hld $1"; return; }
  [[ -z "$3" ]] || echo "the HLD $1 still has epics on the board:$3"
}

# REMOVE_WAIT: how long, in seconds, each git call of remove_item and unstart may run
# (SWARM_REMOVE_WAIT sets another). One killed there fails as one that fails does.
REMOVE_WAIT=60

# remove_item <verb> <slug> <file> [<reason>] — finish's and drop's delete of <file>. A board outside
# the repo is edited in place; one in it through the board PR <verb>-<slug> (board_pr), never the main
# checkout, and a second run pushes to that PR. It prints the PR and the merge --board that lands it. A
# file that is not on origin's base (an unmerged board PR adds it) is refused, and so is an HLD
# hld_unfinished names a reason for as origin's base has it, which also clears away an earlier run's
# worktree and branch, closing its PR; any other run that fails clears away the worktree and branch it
# started (unstart), so the next run starts clean.
remove_item() {
  local verb="$1" slug="$2" f="$3" why="${4:-}" rel name wt new="" body url title left base ref p \
    w="${SWARM_REMOVE_WAIT:-${REMOVE_WAIT}}"
  [[ ${BOARD_IN_REPO} == 1 ]] || { delete_item "${f}"; return; }
  rel="${f#"${PROJECT_DIR}"/}"; name="${verb}-${slug}"
  wt="$(worktree_for "${PROJECT_DIR}" "_board-${name}")"
  if [[ ! -d "${wt}" ]]; then
    wt="$(board_pr start "${name}")" || die "${verb}: cannot start the board PR ${name}"
    new=1
    [[ -f "${wt}/${rel}" ]] || { unstart "${name}"; die "${verb}: ${rel} is not on origin/$(base_for "${PROJECT_DIR}") (is it in a board PR that has not merged?), so no board PR can delete it; merge that first"; }
  fi
  # An HLD is checked again as origin's base has it, the truth: an epic merged there, or the HLD changed
  # there, and not yet pulled, refuses it. Read from origin/<base> itself with git show, never the
  # worktree (an earlier run may have started it before such a merge) nor git archive (export-ignore
  # hides files). A refusal unstarts an earlier run's worktree too: its PR would still delete the HLD.
  if [[ "${f}" == "${BOARD}/hld/"* ]]; then
    base="$(base_for "${PROJECT_DIR}")"; ref="origin/${base}"; left=""
    within "${w}" git -C "${PROJECT_DIR}" cat-file -e "${ref}:${rel}" 2>/dev/null \
      || { unstart "${name}"; die "${verb}: ${rel} is already gone from ${ref}; board/${name} and its worktree are removed"; }
    while IFS= read -r p; do
      [[ "${p}" == *.md && "${p##*/}" != README.md ]] || continue
      [[ "$(slug_list "$(within "${w}" git -C "${PROJECT_DIR}" show "${ref}:${p}" | get_fm - hld)")" != "${slug}" ]] || left+=" $(basename "${p}" .md)"
    done < <(within "${w}" git -C "${PROJECT_DIR}" ls-tree --name-only "${ref}" -- "${rel%hld/*}epics/")
    left="$(hld_unfinished "${slug}" "$(within "${w}" git -C "${PROJECT_DIR}" show "${ref}:${rel}")" "${left}")"
    [[ -z "${left}" ]] || { unstart "${name}"; die "${verb}: on ${ref}, ${left}; board/${name} and its worktree are removed (an open PR on it closes), pull first"; }
  fi
  # An epic is checked as origin's base has it too (finish_open_prs over the worktree's stories): a story
  # planned there and not yet pulled, whose PR is open, refuses it. As for an HLD, a refusal unstarts an
  # earlier run's worktree too: its PR would still delete the epic.
  if [[ "${verb}" == finish && "${f}" == "${BOARD}/epics/"* ]]; then
    left="$(finish_open_prs "${slug}" "${wt}/${rel%epics/*}stories" 2>&1)" || {
      unstart "${name}"
      [[ -n "${new}" ]] || left+="; board/${name} and its worktree are removed (an open PR on it closes)"
      die "${left#swarm: }"
    }
  fi
  # An earlier run's worktree has the file deleted already; its PR is open, so a failure leaves it.
  [[ ! -e "${wt}/${rel}" ]] || within "${w}" git -C "${wt}" rm -q -- "${rel}" \
    || { [[ -z "${new}" ]] || unstart "${name}"; die "${verb}: git rm ${rel} failed in ${wt}"; }
  case "${verb}" in finish) title="Finish ${slug}" ;; *) title="Drop ${slug}: ${why}" ;; esac
  body="$(mktemp "${TMPDIR:-/tmp}/swarm-${verb}.XXXXXX")" || { [[ -z "${new}" ]] || unstart "${name}"; die "${verb}: mktemp failed"; }
  echo "Takes ${slug} off the board (\`swarm.sh ${verb} ${slug}${why:+ ${why}}\`)." > "${body}"
  url="$(board_pr open "${name}" "${title}" "${body}")" \
    || { rm -f "${body}"; [[ -z "${new}" ]] || unstart "${name}"; die "${verb}: cannot open the board PR ${name}"; }
  rm -f "${body}"
  echo "deleted: ${rel} in the board PR ${url}"
  echo "land it: swarm.sh merge --board ${url}"
}

# unstart <name> — undo a board_pr start whose PR never opened: its worktree, board/<name> here, and
# board/<name> on origin if open pushed it before gh failed. Best effort: it runs on the way to a die,
# and a call past REMOVE_WAIT is ignored, as one that fails is.
unstart() {
  local wt b="board/$1" w="${SWARM_REMOVE_WAIT:-${REMOVE_WAIT}}"; wt="$(worktree_for "${PROJECT_DIR}" "_board-$1")"
  within "${w}" git -C "${PROJECT_DIR}" worktree remove --force "${wt}" >/dev/null 2>&1 || true
  within "${w}" git -C "${PROJECT_DIR}" branch -q -D "${b}" >/dev/null 2>&1 || true
  if within "${w}" git -C "${PROJECT_DIR}" ls-remote --exit-code origin "refs/heads/${b}" >/dev/null 2>&1; then
    within "${w}" git -C "${PROJECT_DIR}" push -q origin --delete "${b}" >/dev/null 2>&1 || true
  fi
}

# reset_at <slug> — when the slug was reset (its first ok reset line in events.tsv), or nothing. A story
# is reset at most once.
reset_at() { awk -F'\t' -v s="$1" "${EVENT_OUTCOME_AWK}"'$2 == "reset" && $3 == s && index(outcome($5), "ok") == 1 { print $1; exit }' "${EVENTS_LOG}" 2>/dev/null || true; }

# reset <slug> <reason> — put a story the lead re-scoped back in the build queue: drop attempts:,
# put kind back from escalated_from: (no kind: line for NO_KIND_LINE) while the story still says
# kind: lead, so a kind the lead re-scoped stays, drop escalated_from:, and delete escalate_story's
# block (escalated_file). A held story (held_for:, held_story) keeps attempts: and loses held_for:, and its reset is not
# counted as the one. A story with
# neither attempts: nor escalated_from: is refused, and so is a second reset (an ok reset line for the
# slug in events.tsv): at most one per story. main logs the reason as the outcome.
reset_story() {
  local slug="$1" f from when put kind held
  [[ -n "${slug}" ]] || die "reset: <slug> is missing: swarm.sh reset <slug> <reason>"
  [[ -n "${2//[[:space:]]/}" ]] || die "reset: <reason> is missing: swarm.sh reset ${slug} <reason>"
  [[ "${slug}" =~ ^[a-z0-9-]+$ ]] || die "reset: bad slug '${slug}'"
  f="${BOARD}/stories/${slug}.md"
  [[ -f "${f}" ]] || die "reset: no story ${f}"
  from="$(get_fm "${f}" escalated_from)"
  [[ -n "${from}$(get_fm "${f}" attempts)" ]] || die "reset: ${slug} has neither attempts: nor escalated_from:, so there is nothing to reset"
  held="$(get_fm "${f}" held_for)"
  when="$(reset_at "${slug}")"
  [[ -n "${held}" || -z "${when}" ]] || die "reset: ${slug} was reset already, at ${when} (events.tsv); a story is reset at most once, so drop it: swarm.sh drop ${slug} <reason>"
  put="${from}"; [[ "${from}" != "${NO_KIND_LINE}" ]] || put=""
  [[ -z "${from}" || "$(get_fm "${f}" kind)" != lead ]] || set_fm "${f}" kind "${put}"
  set_fm "${f}" escalated_from
  set_fm "${f}" held_for
  [[ -n "${held}" ]] || set_fm "${f}" attempts
  rm -f "$(escalated_file "${slug}")"
  kind="$(get_fm "${f}" kind)"
  if [[ -n "${held}" ]]; then echo "reset: ${slug} (kind: ${kind:-none, so code}; the ${held} hold is lifted, attempts: as it was)"; return; fi
  echo "reset: ${slug} (kind: ${kind:-none, so code}; no attempts:)"
}

# drop <slug> <reason> — the lead drops an escalated story (is_escalated): take it off the board as
# finish does (in a board PR, on a board in the repo), so next stops naming it once that lands. Any
# other story is refused. main logs the reason as the outcome.
drop_story() {
  local f="${BOARD}/stories/$1.md"
  [[ -n "$1" ]] || die "drop: <slug> is missing: swarm.sh drop <slug> <reason>"
  [[ -n "${2//[[:space:]]/}" ]] || die "drop: <reason> is missing: swarm.sh drop $1 <reason>"
  [[ "$1" =~ ^[a-z0-9-]+$ ]] || die "drop: bad slug '$1'"
  [[ -f "${f}" ]] || die "drop: no story ${f}"
  is_escalated "${f}" || die "drop: $1 is not an escalated story (ready, kind: lead, with escalated_from:), so it is not dropped"
  remove_item drop "$1" "${f}" "$2"
  echo "dropped: $1"
}

# dialog <slug> <accepted|dismissed> — a conductor answered an escalate builder's Fable usage-credits
# consent (wait printed `waiting: dialog open`). It changes nothing: main logs `dialog <slug>` with
# `ok (<result>)` as the outcome, so each escalation step is in events.tsv with its time.
dialog_answered() {
  [[ "$1" =~ ^[a-z0-9-]+$ ]] || die "dialog: bad slug '$1': swarm.sh dialog <slug> <accepted|dismissed>"
  [[ -f "${BOARD}/stories/$1.md" ]] || die "dialog: no story ${BOARD}/stories/$1.md"
  [[ "$2" == accepted || "$2" == dismissed ]] || die "dialog: the result must be accepted or dismissed, not '$2'"
  echo "logged: dialog $1 $2"
}

# item_file <slug> — the story or epic file for <slug>.
item_file() {
  [[ "$1" =~ ^[a-z0-9-]+$ ]] || die "bad slug '$1'"
  if [[ -f "${BOARD}/stories/$1.md" ]]; then echo "${BOARD}/stories/$1.md"
  elif [[ -f "${BOARD}/epics/$1.md" ]]; then echo "${BOARD}/epics/$1.md"
  else die "no story or epic '$1' in ${BOARD}"; fi
}

# set_status <file> <status> [prs] — set the item's status, and its prs to [prs] or nothing, in one
# write (state_set).
set_status() { state_set "$1" status "$2" prs "${3:-}"; }

# SET_FM_KEYS: the front-matter keys swarm.sh writes (set_fm refuses any other): status and prs
# too, which review and unblock write, held_by, which review writes on a stacked story it holds, and
# an epic's unasked_plan, which plan-unasked writes, and protected, which merge writes on the item in
# review when it holds a PR for a protected path (protected_record), and stacked_on, which story writes
# on a story stack_on_clash stacks on one it clashes with (story_deps reads it).
# They live in BOARD_STATE_DIR, never in a tracked file.
SET_FM_KEYS="attempts kind escalated_from held_for held_by kept status prs protected unasked_plan stacked_on"

# set_fm <file> <key> [value] — set <key> of a story or epic on the board to <value> (state_set);
# an empty <value> clears it. <key> must be one of SET_FM_KEYS.
set_fm() {
  [[ " ${SET_FM_KEYS} " == *" $2 "* ]] || die "set_fm: $2 is not in SET_FM_KEYS"
  state_set "$1" "$2" "${3:-}"
}

# state_set <file> <key> <value> [<key> <value>]... — in one write to the item's state file
# (state_path), never <file>: each <key>: <value> line, and <key>@base: with <file>'s front-matter
# value now, which state_value compares. A value <file> already has needs no line, so its lines go and
# the file's reads again; so do the lines of any key whose base <file> no longer has. A state file
# left with no line goes. It holds the item's lock (state_lock) from its read to its write, so two
# writers to one item keep each other's keys. Dies naming the state file when any step fails. During a
# report it first ends the board's snapshot (board_snap_written), in every shell that holds it, so the
# next read of the item sees the write.
state_set() {
  local f="$1" s pairs="" rc=0
  state_path "${f}"; s="${STATE_PATH}"
  [[ -n "${s}" ]] || die "set_fm: ${f} is not a story or epic in ${BOARD}"
  board_snap_written
  shift
  while [[ $# -gt 0 ]]; do pairs+="$1"$'\t'"${2:-}"$'\n'; shift 2 || shift; done
  # Checked first, or the lock's mkdir would fail as if it were held.
  { mkdir -p "${s%/*}" && [[ -w "${s%/*}" ]]; } || die "board state: cannot write ${s}: ${s%/*} cannot be made or written"
  state_lock "${s}.lock"
  state_write "${f}" "${s}" "${pairs}" || rc=1
  state_unlock "${s}.lock" || die "board state: cannot remove ${s}.lock; remove it by hand"
  [[ ${rc} -eq 0 ]] || die "board state: cannot write ${s}"
}

# STATE_LOCK_WAIT: seconds state_lock waits for an item's lock (SWARM_LOCK_WAIT).
STATE_LOCK_WAIT=10
# BOARD_LOCK_HELD_EXIT: _board-lock take's exit code for a lock still held after the wait
# (boardLockHeld in cmd/swarm/board_lock.go).
BOARD_LOCK_HELD_EXIT=3
# BOARD_LOCK_HELD: the lock this shell takes, or took last with state_lock and has not let go of, for
# unblock_stop, set before the take so a TERM between the take and its return still finds it; a
# subshell's take or release changes only its own copy.
BOARD_LOCK_HELD=""

# state_lock <dir> — take the lock <dir> for this swarm.sh: the binary's _board-lock take makes it with
# mkdir(2), so one writer holds it (macOS has no flock), and writes the holder's pid and start time in
# it, with this swarm.sh's command (CALL_LINE, which main sets), so a lock its holder left names who.
# The holder is $$, which every subshell shares (bash 3.2 has no BASHPID), so the lock counts as held
# while this swarm.sh runs. It tries every 0.1s, and dies naming it after SWARM_LOCK_WAIT, else STATE_LOCK_WAIT, seconds. A
# lock whose holder no longer runs, or one with no holder file older than that wait, is broken and
# taken, with a line on stderr and a board-lock line in events.tsv; one whose holder runs is never
# taken. Let go of it with state_unlock. port-board-writers moves the rest of state_lock to Go.
state_lock() {
  local wait="${SWARM_LOCK_WAIT:-${STATE_LOCK_WAIT}}" rc=0
  BOARD_LOCK_HELD="$1"
  binary_run _board-lock take "$1" "${wait}" "$$" "${CALL_LINE:-}" || rc=$?
  [[ ${rc} -ne 0 ]] || return 0
  BOARD_LOCK_HELD=""
  [[ ${rc} -ne ${BOARD_LOCK_HELD_EXIT} ]] || die "board state: ${1%.lock} is locked (${1} is still there after ${wait}s); if no swarm.sh is writing it, remove ${1} and run this again"
  die "board state: cannot take ${1}"
}

# state_unlock <dir> — let go of the lock <dir> that state_lock took: the binary's _board-lock release
# removes its holder file and the folder, only while the holder file names this swarm.sh ($$). It
# fails, as rmdir did, when <dir> is not there, and when another holds it, which it leaves as it is.
state_unlock() {
  binary_run _board-lock release "$1" "$$" || return
  [[ "${BOARD_LOCK_HELD}" != "$1" ]] || BOARD_LOCK_HELD=""
}

# state_write <file> <state-file> <pairs> — state_set's read and write, under its lock: <pairs> (lines
# of <key><tab><value>) over the state file, through a temp file of its own. Either step failing fails
# the write, with no temp file left.
state_write() {
  local in="$2" t
  [[ -f "$2" ]] || in=/dev/null
  t="$(mktemp "$2.XXXXXX")" || return 1
  if ! { SWARM_SET="$3" awk 'function val(l, n) { l = substr(l, n + 1); sub(/^ +/, "", l); return l }
    function put(k, v) { print k ":" (v == "" ? "" : " " v) }
    BEGIN { n = split(ENVIRON["SWARM_SET"], L, "\n")
      for (i = 1; i <= n; i++) if ((p = index(L[i], "\t")) > 0) { k = substr(L[i], 1, p - 1); set[k] = substr(L[i], p + 1); order[++o] = k } }
    FILENAME == ARGV[1] { if ($0 == "---") { m++; next }
      if (m == 1 && (p = index($0, ":")) > 1 && !((k = substr($0, 1, p - 1)) in fv)) fv[k] = val($0, p)
      next }
    (p = index($0, ":")) > 1 { k = substr($0, 1, p - 1)
      if (k ~ /@base$/) { k = substr(k, 1, length(k) - 5); if (!(k in b)) b[k] = val($0, p) }
      else if (!(k in sv)) { sv[k] = val($0, p); keep[++c] = k } }
    END { for (i = 1; i <= c; i++) { k = keep[i]
        if (k in set || (k in b && b[k] != fv[k])) continue
        put(k, sv[k]); if (k in b) put(k "@base", b[k]) }
      for (i = 1; i <= o; i++) { k = order[i]; if (set[k] != fv[k]) { put(k, set[k]); put(k "@base", fv[k]) } } }' "$1" "${in}" > "${t}" && mv "${t}" "$2"; }; then
    rm -f "${t}"; return 1
  fi
  [[ -s "$2" ]] || rm -f "$2"
}

# get_fm <file> <key> — <key>'s value in the item's state file (state_value), else in <file>'s front
# matter alone (fm takes the first line for <key> anywhere, so a story's body could answer). <file>
# may be - for stdin, which is read as it is. A <file> that is gone has no value, and says nothing on
# stderr; one that is there but cannot be read fails, with awk's error.
get_fm() { get_fm_or_gone "$1" "$2" || gone_ok $?; }

# get_fm_or_gone <file> <key> — get_fm, but failing with ITEM_GONE for a <file> that is gone
# (item_read), which get_fm reads as no value. During a report it answers from the board's
# snapshot when it can (board_snap_read), starting no process.
get_fm_or_gone() {
  board_snap_read G "$1" "$2" && return 0
  # shellcheck disable=SC2016 # $0 is awk's
  state_value "$1" "$2" || item_read "$1" awk -v k="$2" '/^---$/ && ++n == 2 { exit }
    n == 1 && index($0, k ":") == 1 { v = substr($0, length(k) + 2); sub(/^ +/, "", v); print v; exit }' "$1"
}

# review <slug> [--head <sha>] <pr-url>... — the item's PRs are green and reviewed and wait on a human
# merge. With --head, each PR's head must still be <sha>, the head its review passed, or a head that
# adds to <sha> only git's own clean merges of the base and is green, and the item's prs: line may list no PR it does
# not name (review_heads), else it changes nothing. Each head taken that way, once the review is not
# held, writes base-accepted <slug> <head> from <sha>, which review_pass follows, and prints an
# accepted: line. A green head whose merges of the base leave the PR's own diff as it was is taken the
# same way, and prints `review carried: <sha> -> <head> (base merged only)` in place of accepted:. A story whose
# depends_on parents are still open is held instead: back to
# blocked with held_by: <parents> and its prs: line, its builder, worktree and branch kept, so no merge
# reaches a child before its parents.
# A story put in review under merge = human, or one that costs money, is then noted to its conductor
# (review_note). An epic's review sends no note.
# main's review line carries verdict= (event_fields), and for a story round=, review_round's: verdict=held
# when it is held, else pass. A --head pass of a findings round whose builder pushed nothing
# (decline_only_round, read once) is a decline-only end instead: it writes decline-only <slug> ok (round N)
# with round=N and verdict=decline-only, and its review line has the same. A --head that passes writes
# review-finished <slug> ok with the review line's fields; a review held writes none. A --head review held
# writes .swarm/review-held/<slug> (review_held_record), and a later pass removes it. A failed read of
# decline_only_round is a pass, never a failed review. A story put in review under merge = human with no
# HLD merge grant, from review-<slug>'s own pane, has that pane closed once this command has exited
# and the agent is idle (handed_review).
mark_review() {
  local f url held want="" slug round="" verdict=pass n="" head base merges
  REVIEW_ACCEPTED=""
  f="$(item_file "${1:?slug}")"; shift
  if [[ "${1:-}" == --head ]]; then
    want="${2:-}"; shift; [[ $# -eq 0 ]] || shift
    [[ "${want}" =~ ^[0-9a-f]{40}$ ]] || die "review: --head takes a full 40-character SHA, not '${want}'"
  fi
  [[ $# -gt 0 ]] || die "review: name the PR URLs"
  for url in "$@"; do
    [[ "${url}" =~ ^https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/pull/[0-9]+$ ]] || die "review: not a PR URL: ${url}"
  done
  if [[ -n "${want}" ]]; then
    review_heads "${f}" "${want}" "$@"
    # One URL for a PR named under both its repo's former and current owner (review_heads).
    # shellcheck disable=SC2086 # REVIEW_NAMED is a space-separated list of URLs
    set -- ${REVIEW_NAMED}
  fi
  review_state "${f}" "" "$@"; held="${REVIEW_HELD}"
  slug="$(basename "${f}" .md)"
  [[ "${f}" != "${BOARD}/stories/"* ]] || round="$(review_round "${slug}")"
  if [[ -n "${held}" ]]; then
    # The record of a --head review's PR, head and parents (review_held_record), before the suffix below.
    [[ -z "${want}" ]] || review_held_record "${slug}" "${want}" "${held}" "$@"
    # A parent that costs money waits on the user's merge (money_walk), maybe for days.
    [[ -z "$(money_walk "${held}")" ]] || held+=" (costs money)"
    event_fields ${round:+"round=${round}"} verdict=held
    die "held: ${slug} waits for ${held} to merge; once it has, act on the Stacked line swarm.sh status prints for it, then review it again"
  fi
  # A pass ends the hold: its record goes (review_held_record). No process starts while there is none.
  [[ ! -e "${PROJECT_DIR}/.swarm/review-held/${slug}" ]] || review_held_drop "${slug}"
  # A head past <sha> that adds only clean merges of the base, or only merges of it that leave the PR's
  # own diff as it was (carried), carries the pass on <sha> (review_pass).
  while read -r url head base merges; do
    [[ -n "${url}" ]] || continue
    record_event base-accepted "${slug}" "${head} from ${want}"
    if [[ "${merges}" == carried ]]; then echo "review carried: ${want:0:7} -> ${head:0:7} (base merged only)"; continue; fi
    echo "accepted: ${url}'s head ${head:0:7} adds only clean merges of ${base} (${merges}) to ${want:0:7}, the reviewed head; its pass counts for ${head:0:7}"
  done <<< "${REVIEW_ACCEPTED}"
  if [[ -n "${want}" ]] && n="$(decline_only_round "${slug}" "${want}")" && [[ -n "${n}" ]]; then
    round="${n}"; verdict=decline-only
    record_event decline-only "${slug}" "ok (round ${n})" "round=${n}" verdict=decline-only
  fi
  event_fields ${round:+"round=${round}"} "verdict=${verdict}"
  [[ -z "${want}" ]] || record_event review-finished "${slug}" ok ${round:+"round=${round}"} "verdict=${verdict}"
  echo "review: ${slug} $*"
  # shellcheck disable=SC2154 # load_config assigns it with printf -v
  if [[ "${f}" == "${BOARD}/stories/"* ]] && { [[ "${CFG_merge}" == human ]] || costs_money "${f}"; }; then
    review_note "$(basename "${f}" .md)" "$(fm "${f}" epic)" "$*"
  fi
  if [[ "${f}" == "${BOARD}/stories/"* && "${CFG_merge}" == human ]] && ! no_agent_granted "${slug}"; then
    handed_review "${slug}"
  fi
}

# review_held_record <slug> <head> <parents> <pr-url>... — mark_review's record of a --head review a
# parent's merge holds: the binary's _review-held (cmd/swarm/review_held.go) writes
# .swarm/review-held/<slug>, naming the PR, the full reviewed head and the parents, so a later step
# can record the pass on that head without guessing it. The record names one PR, so a review that
# names several writes none. It runs in a subshell and never fails: a record that cannot be written
# says why on stderr, and the hold's own refusal still follows. events.tsv's verdict=held lines carry
# no head, and nothing reads one as a record. review-switch (port-reconcile) moves mark_review to Go.
review_held_record() {
  [[ $# -eq 4 ]] || return 0
  ( binary_run _review-held "$1" "$2" "$3" "$4" ) || true
}

# review_held_drop <slug> — mark_review's pass removes the slug's held record through _review-held's
# --drop form. Like review_held_record it never fails the review: a record it cannot remove says why on
# stderr and stays.
review_held_drop() { ( binary_run _review-held --drop "$1" ) || true; }

# handed_review <slug> — mark_review's handover under merge = human with no HLD merge grant over the
# story (no_agent_granted): review-<slug> merges nothing after this, so when this command runs in its
# own pane (review_pane, the record merge and tell go by), it is retired (retire_agent) and its session
# archived, as merged_review does for a merge, and close_when_idle closes the pane once this command has
# exited and the agent's turn has ended. A grant the board shows makes the agent run swarm.sh merge
# next, whose reconcile closes it instead; swarm.sh grants, which the agent asks, grants merge only
# when the board does too, so no pane closes under a merge. From any other pane (the lead's, a
# conductor's), outside herdr, or with herdr unable to list its agents, it closes nothing. The story is
# already in review, so it asks herdr nothing unless the pane's tab record names review-<slug>
# (pane_review_name), and each herdr call it makes, retire_agent's too, is bounded (bound_herdr): a
# herdr that hangs leaves the pane open, and review still exits. It never fails the review: a retire or
# close that fails is said, with the command that closes the pane then.
handed_review() {
  [[ "${HERDR_ENV:-}" == 1 && -n "${HERDR_PANE_ID:-}" ]] || return 0
  [[ "$(pane_review_name)" == "review-$1" ]] || return 0
  (
    local agents name rc
    bound_herdr
    agents="$(note_agents)" || { echo "review-$1 was left open: herdr cannot list its agents; close it with swarm.sh close review-$1 once it is done"; exit 0; }
    [[ "$(review_pane "${agents}")" == "$1" ]] || exit 0
    name="$(agent_name "review-$1")"
    ( set -e; retire_agent "review-$1" ) </dev/null &
    wait $! || { rc=$?; echo "review-$1 was left open and not retired (exit ${rc}); close it with swarm.sh close review-$1 once it is done"; exit 0; }
    ( set -e; archive_session "review-$1"; close_when_idle "${name}" "${HERDR_PANE_ID}" ) </dev/null &
    wait $! || echo "review-$1 was retired but left open (exit $?); close it with swarm.sh tidy --yes once it is done"
  )
}

REVIEW_HEAD_SECONDS=60   # how long review --head's read of one PR's head may take

# repo_now <owner/repo> — sets REPO_IS to the repo's name now: gh repo view's nameWithOwner, which
# GitHub gives for a former owner it redirects (a repo that moved owner). gh is asked once per repo per
# run (REPO_NOW, one `<asked> <answer>` line each), within REVIEW_HEAD_SECONDS; a read that fails or
# gives no repo name sets <owner/repo> itself, so nothing counts as moved.
REPO_NOW=""
repo_now() {
  local k v
  while read -r k v; do [[ "${k}" != "$1" ]] || { REPO_IS="${v}"; return 0; }; done <<< "${REPO_NOW}"
  v="$(within "${REVIEW_HEAD_SECONDS}" gh repo view "$1" --json nameWithOwner --jq .nameWithOwner < /dev/null 2>/dev/null)" || v=""
  [[ "${v}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] || v="$1"
  REPO_NOW+="$1 ${v}"$'\n'; REPO_IS="${v}"
}

# moved_twin <pr-url> <pr-url>... — true when one of the later URLs is <pr-url> itself, or the same PR
# under another owner: the same repo name and PR number, where one URL's owner/repo is now the other's
# (repo_now: GitHub redirects the former owner to the current one). SAME_PR is the URL it matched.
# Only a pair with the same repo name and number and two owners asks gh, so two repos or two PR numbers
# stay two PRs with no gh call.
moved_twin() {
  local url="$1" o r n u uo
  shift
  SAME_PR=""
  [[ "${url}" =~ ^https://github\.com/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)/pull/([0-9]+)$ ]] || return 1
  o="${BASH_REMATCH[1]}"; r="${BASH_REMATCH[2]}"; n="${BASH_REMATCH[3]}"
  for u in "$@"; do
    [[ "${u}" != "${url}" ]] || { SAME_PR="${u}"; return 0; }
    [[ "${u}" =~ ^https://github\.com/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)/pull/([0-9]+)$ ]] || continue
    [[ "${BASH_REMATCH[2]}" == "${r}" && "${BASH_REMATCH[3]}" == "${n}" ]] || continue
    uo="${BASH_REMATCH[1]}"
    repo_now "${o}/${r}"; [[ "${REPO_IS}" != "${uo}/${r}" ]] || { SAME_PR="${u}"; return 0; }
    repo_now "${uo}/${r}"; [[ "${REPO_IS}" != "${o}/${r}" ]] || { SAME_PR="${u}"; return 0; }
  done
  return 1
}

# swap_current <list> <url> — sets SWAPPED to <list>, space-separated URLs, with SAME_PR (moved_twin's
# match) replaced by <url> when <url> is under its repo's current owner (repo_now); else to <list> as it is.
swap_current() {
  local l=" $1 " repo
  SWAPPED="$1"
  [[ "$2" != "${SAME_PR}" && "$2" =~ ^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/ ]] || return 0
  repo="${BASH_REMATCH[1]}"; repo_now "${repo}"
  [[ "${REPO_IS}" == "${repo}" ]] || return 0
  l="${l/ ${SAME_PR} / $2 }"; l="${l# }"; SWAPPED="${l% }"
}

# review_heads <item file> <sha> <pr-url>... — dies, changing nothing, unless every PR of the item is
# one named here: each its prs: line lists, and, for a story, each open PR from its branch story/<slug>
# in each named PR's repo (one review agent passes one PR, and prs: is often empty until review: a
# review naming one of two would let the story finish without the other). A URL under a repo's former
# owner is the same PR as the one under its current owner (moved_twin), and the refusal names the
# current owner's URL when it has both. REVIEW_NAMED is the named URLs for mark_review to put on prs:,
# as named but for a PR named under both owners, which is there once, under the current one. Then gh must read each named
# PR's head as <sha>: a head pushed since the review passed has had no review. One exception: a head
# that adds to <sha> only git's own clean merges of the PR's base (base_merges_only, as merge --head
# reads it), or only merges of it that leave the PR's own diff as it was (base_merges_only's carried),
# brings no code the review did not read, so it is taken, with a line `<pr-url> <head> <base>
# <merges, short, or carried>` added to REVIEW_ACCEPTED for mark_review, once ci_gate head finds it green (the review
# waited for green on <sha> only), each workflow a pull_request runs there included, as wait-pr reads them
# (ci_gate head with the PR's base, number and changed file count): one with no run on the head is not
# finished. Any other head, one whose merges cannot be read, and one whose CI is red,
# not finished or unread (within REVIEW_HEAD_SECONDS), dies as a moved head does, after a line on stderr
# saying why it was not taken. Only a moved head's PR has its base branch and changed file count read, a
# second gh read. Each gh read stops after REVIEW_HEAD_SECONDS; one that fails or runs out says to run
# review again.
REVIEW_ACCEPTED=""
REVIEW_NAMED=""
review_heads() {
  local f="$1" want="$2" slug url head info base changed why n merges what rc ci others="" repos="" repo open secs="${REVIEW_HEAD_SECONDS}"
  slug="$(basename "${f}" .md)"; shift 2
  pr_words "$(fm "${f}" prs)"; open="${PR_WORDS}"
  if [[ "${f}" == "${BOARD}/stories/"* ]]; then
    for url in "$@"; do
      [[ "${url}" =~ ^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/[0-9]+$ ]]
      [[ " ${repos} " == *" ${BASH_REMATCH[1]} "* ]] || repos+="${repos:+ }${BASH_REMATCH[1]}"
    done
    for repo in ${repos}; do
      url="$(within "${secs}" gh pr list --repo "${repo}" --head "story/${slug}" --state open --json url < /dev/null \
        | json "' '.join(p['url'] for p in d)" 2>/dev/null)" \
        || die "review: gh could not list the open PRs of story/${slug} in ${repo} within ${secs}s, so whether ${slug} has one this review did not cover is unknown; ${slug} is unchanged: run swarm.sh review again"
      open+="${open:+ }${url}"
    done
  fi
  # A URL under the repo's former owner is the same PR as under its current one (moved_twin). A review
  # that names both URLs of one PR names it once, under the current owner (swap_current).
  REVIEW_NAMED=""
  # shellcheck disable=SC2086 # REVIEW_NAMED and others are space-separated lists of URLs
  for url in "$@"; do
    if moved_twin "${url}" ${REVIEW_NAMED}; then swap_current "${REVIEW_NAMED}" "${url}"; REVIEW_NAMED="${SWAPPED}"; continue; fi
    REVIEW_NAMED+="${REVIEW_NAMED:+ }${url}"
  done
  # shellcheck disable=SC2086 # REVIEW_NAMED and others are space-separated lists of URLs
  for url in ${open}; do
    # A named URL stays as named, even under the former owner: the review agent's merge names it too.
    ! moved_twin "${url}" ${REVIEW_NAMED} || continue
    if moved_twin "${url}" ${others}; then swap_current "${others}" "${url}"; others="${SWAPPED}"; continue; fi
    others+="${others:+ }${url}"
  done
  [[ -z "${others}" ]] \
    || die "review: ${slug} also has ${others}, which this review did not cover; ${slug} is unchanged: once each has passed its own review, run swarm.sh review ${slug} with every PR URL"
  for url in "$@"; do
    [[ "${url}" =~ ^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$ ]]
    repo="${BASH_REMATCH[1]}"; n="${BASH_REMATCH[2]}"
    head="$(within "${secs}" gh pr view "${n}" --repo "${repo}" --json headRefOid < /dev/null \
      | json "d['headRefOid']" 2>/dev/null)" || head=""
    [[ "${head}" =~ ^[0-9a-f]{40}$ ]] \
      || die "review: gh could not read the head of ${url} within ${secs}s, so whether it is still ${want:0:7} is unknown; ${slug} is unchanged: run swarm.sh review again"
    [[ "${head}" != "${want}" ]] || continue
    # Only a moved head needs the PR's base, for base_merges_only's read of its merges and ci_gate head's of
    # the workflows a pull_request runs, and its changed file count, for ci_gate's read of its files.
    info="$(within "${secs}" gh pr view "${n}" --repo "${repo}" --json baseRefName,changedFiles < /dev/null \
      | json "'%s %d' % (d['baseRefName'], d['changedFiles'])" 2>/dev/null)" || info=""
    read -r base changed <<< "${info}"
    [[ "${base}" =~ ^[A-Za-z0-9._/-]+$ && "${changed}" =~ ^[0-9]+$ ]] \
      || die "review: gh could not read the base branch and changed file count of ${url} within ${secs}s, so whether its head ${head:0:7} adds only merges of the base to ${want:0:7} is unknown; ${slug} is unchanged: run swarm.sh review again"
    if why="$(base_merges_only "${repo}" "${n}" "${want}" "${head}" "${base}" 2>&1)"; then
      # carried: merges of the base that leave the PR's own diff as it was (base_merges_only).
      if [[ "${why##*$'\n'}" == carried ]]; then merges=carried; what="only merges ${base} in, its own diff the same as on"
      else merges="$(short_shas "${why##*$'\n'}")"; what="adds only clean merges of ${base} (${merges}) to"; fi
      # The review waited for green on <sha> only: a merge of the base can still break a check. With the
      # base, number and file count, as wait-pr passes them, a workflow that has not started yet is not
      # finished, so one green check alone does not take the head.
      rc=0; why="$(within "${secs}" "$(gate_bin)" _ci-gate head "${repo}" "${head}" "${base}" "${n}" "${changed}" < /dev/null 2>&1)" || rc=$?
      if [[ ${rc} -eq 0 ]]; then REVIEW_ACCEPTED+="${url} ${head} ${base} ${merges}"$'\n'; continue; fi
      case ${rc} in 1) ci="red" ;; 2) ci="not finished" ;; *) ci="unread" ;; esac
      why="$(tr -d '\000-\037\177' <<< "${why%%$'\n'*}")"
      echo "review: ${url}'s head ${head:0:7} ${what} ${want:0:7}, but CI on it is ${ci}: ${why:-no answer within ${secs}s}; once swarm.sh wait-pr --head ${head} ${url} exits 0, review --head ${want} takes it" >&2
    else
      why="$(tr -d '\000-\037\177' <<< "${why##*$'\n'}")"; why="${why#swarm: }"
      echo "review: ${url}'s head ${head:0:7} is not ${want:0:7} plus clean merges of ${base}: ${why:-the read of its merges said nothing}" >&2
    fi
    die "review: the head of ${url} is ${head:0:7}, not ${want:0:7}, the head that passed review; ${slug} is unchanged: the new head needs a review of its own (from review-${slug}'s pane, swarm.sh review-agent --next ${slug} ${url}, after a pass as after findings; with review-${slug} gone, a new swarm.sh review-agent ${slug} ${url})"
  done
}

# review_note <slug> <epic> <pr-urls> — note the running conductor of <epic> (the backlog's when it is
# empty; for a fix-main story, the conductor that started it, note_group) that story <slug> is in review and its PRs wait to be merged (conductor_note), unless that
# conductor ran the review itself (SWARM_AGENT is its name): it knows, and a note would cost it a turn.
# With none running it writes no inbox; a failed tell is a warning and never fails the review. The
# note ends with conductor_note's finish: line once the epic has no agent work left.
review_note() {
  local note prs="its PR $3 now waits"
  [[ "${SWARM_AGENT:-}" != "$(group_conductor "${2:--}")" ]] || return 0
  [[ "$3" != *" "* ]] || prs="its PRs $3 now wait"
  note="$(mktemp "${TMPDIR:-/tmp}/swarm-note.XXXXXX")" \
    || { echo "warning: could not write a note, so no conductor was told that $1 is in review"; return 0; }
  printf 'Story %s is in review: %s to be merged.\n' "$1" "${prs}" > "${note}"
  NOTE_FINISH=1 NOTE_WHAT="that $1 is in review" conductor_note "$(note_group "$1" "$2")" "${note}"
  rm -f "${note}"
}

# review_state <file> <kept> <pr-url>... — mark_review's state: the item in review with prs:
# <pr-url>..., or, for a story whose depends_on parents are still open, blocked with held_by: <parents>
# and that prs: line, with REVIEW_HELD set to <parents> (else empty); either way with kept: <kept>,
# which review passes empty (a reviewed item is not a kept one) and close's keep_build fills. A story
# whose depends_on cannot be read (open_parents) stops it, the item unchanged: it may have an open parent.
# Called directly, never in $(...), so a state_set that dies does it at the command's own level,
# where main logs why.
REVIEW_HELD=""
review_state() {
  local f="$1" kept="$2"; shift 2
  REVIEW_HELD=""
  [[ "${f}" != "${BOARD}/stories/"* ]] || REVIEW_HELD="$(open_parents "${f}")" \
    || die "review: the depends_on of $(basename "${f}" .md) could not be read, so whether it waits for a parent is not known; it is unchanged"
  if [[ -n "${REVIEW_HELD}" ]]; then
    state_set "${f}" status blocked prs "$*" held_by "${REVIEW_HELD}" kept "${kept}"
  else
    state_set "${f}" status review prs "$*" held_by "" kept "${kept}"
  fi
}

# builder_state <slug> — open when this project's builder for <slug> is open in herdr, none when it is
# not, unknown when herdr cannot list its agents. Outside herdr (HERDR_ENV unset) it is none, and herdr
# is never called.
builder_state() {
  local agents
  [[ "${HERDR_ENV:-}" == 1 ]] || { echo none; return; }
  # One list, read as agent_field reads it: a pane this project opened, under the builder's name.
  agents="$(herdr agent list 2>/dev/null)" \
    && SWARM_NAME="$(agent_name "$1")" SWARM_PANES="$(own_panes)" json "'open' if any(a.get('name') == e['SWARM_NAME'] and a.get('pane_id') in e['SWARM_PANES'].split() for a in d['result']['agents']) else 'none'" <<< "${agents}" 2>/dev/null \
    || echo unknown
}

# merged_build <slug> — clear a merged story's build (clear_build), after closing its builder if one
# is open (still in review, so close counts nothing), and saying so when herdr cannot tell whether one
# is, and its review agent (merged_review). A builder whose pane could not be closed (close_pane) may
# still be working in the worktree, so then the build is kept, with CLOSE_PANE_KEPT set; the caller
# says what happens to it.
merged_build() {
  local builder
  builder="$(builder_state "$1")"; CLOSE_PANE_KEPT=""
  [[ "${builder}" != open ]] || close_agent "$1"
  merged_review "$1"
  [[ -z "${CLOSE_PANE_KEPT}" ]] || return 0
  clear_build "$1" "the PR of $1 merged" "[]"
  [[ "${builder}" != unknown ]] \
    || echo "build cleared: $1's builder may still be open (herdr cannot list its agents); close its pane with swarm.sh close $1"
}

# merged_review <slug> — close review-<slug>, a merged story's review agent, when this project has it
# open in herdr and idle: its pane only (shut_agent), never a builder's close. Only when the newest
# agents.tsv line for that name has role review, and every tab record for its pane names review-<slug>
# in full, as review_pane checks: the builder of a story slugged review-<slug> holds the same name,
# and so does another story's review agent whose name herdr cuts to the same AGENT_NAME_MAX
# characters. A working or waiting one is left open, and said: it may be running its own swarm.sh
# merge, whose reconcile retires it, or reviewing still. A session Claude Code no longer lists (gone)
# reads herdr's status, as live_agents does. When its pane is the one running this command (a merge
# from the review pane, whose reconcile runs there), it is retired instead (retire_agent), whatever
# its state, so the pane running this command stays open under a -done name; close_when_idle then
# closes it once this command has exited and the agent's turn has ended, or leaves it open for tidy,
# with a line saying so, when that takes too long. Its session is archived when it is retired, while
# it still runs, so the copy stops at this merge; the later close archives nothing. Its ZDOTDIR
# stays: the agent is still running there. It never fails the caller: it runs in the background, so
# set -e holds inside it, and a pane that could not be closed, or herdr with no agent list, is said.
merged_review() {
  local name pane state
  [[ "${HERDR_ENV:-}" == 1 ]] || return 0
  name="$(agent_name "review-$1")"
  [[ "$(awk -F'\t' -v n="${name}" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" == review ]] || return 0
  herdr agent list >/dev/null 2>&1 \
    || { echo "review-$1 may still be open (herdr cannot list its agents); close its pane with swarm.sh close review-$1"; return 0; }
  pane="$(agent_field "${name}" pane_id)"
  [[ -n "${pane}" ]] || return 0
  [[ "$(awk -v p="${pane}" 'NF == 2 && $1 == p { print $2 }' "${STATE_DIR}"/* 2>/dev/null | sort -u)" == "review-$1" ]] || return 0
  if [[ "${pane}" != "${HERDR_PANE_ID:-}" ]]; then
    state="$(read_state "${name}")"
    [[ "${state}" != gone ]] || state="herdr:$(agent_status "${name}")"
    case "${state}" in
      idle|herdr:idle|herdr:done) ;;
      *) echo "review-$1 is ${state#herdr:}, so it was left open; close it once it is done with swarm.sh close review-$1" >&2; return 0 ;;
    esac
  fi
  ( set -e
    if [[ "${pane}" == "${HERDR_PANE_ID:-}" ]]; then retire_agent "review-$1"; archive_session "review-$1"; close_when_idle "${name}" "${pane}"
    else shut_agent "review-$1"; [[ -z "${CLOSE_PANE_KEPT}" ]]; fi ) </dev/null &
  wait $! || echo "review-$1 was left open (exit $?); close it with swarm.sh close review-$1"
}

# PR_BATCH_MAX: the most PRs and branches one gh api graphql call of pr_batch asks a repo for.
PR_BATCH_MAX=50
# PR_STATES: what pr_batch read, one line per PR, "<owner>/<repo>#<number> <state>", and one per
# branch, "<owner>/<repo>@story/<slug> <url> <head>" for its newest merged PR and that PR's head
# commit, or "- -" when it has none, or has an open PR.
PR_STATES=""
# BRANCH_ASKED: the branches pr_batch asked for, one "<owner>/<repo> <slug>" line each.
BRANCH_ASKED=""

# pr_key <url> — "<owner>/<repo> <number>" for a GitHub PR URL; fails for any other.
pr_key() {
  [[ "$1" =~ ^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$ ]] || return 1
  echo "${BASH_REMATCH[1]} ${BASH_REMATCH[2]}"
}

# repo_nwo <repo-dir> — the repo's <owner>/<repo> on GitHub: read from its origin URL when that is a
# github.com one, else asked of gh. Fails when neither gives one.
repo_nwo() {
  local url nwo
  url="$(git -C "$1" remote get-url origin 2>/dev/null)" || return 1
  if [[ "${url}" =~ ^(https://([^@/]+@)?github\.com/|git@github\.com:|ssh://git@github\.com/)([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)$ ]]; then
    nwo="${BASH_REMATCH[3]%.git}"
  else
    nwo="$(gh repo view "${url}" --json nameWithOwner -q .nameWithOwner </dev/null 2>/dev/null)" || return 1
  fi
  [[ "${nwo}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]] && echo "${nwo}"
}

# pr_batch <reads> — read what <reads> names ("<owner>/<repo> pr <number>" or "<owner>/<repo> branch
# <slug>" lines) into PR_STATES: one gh api graphql call for each repo, or each PR_BATCH_MAX of its
# reads. A repo with a single PR to read is left to pr_state, which reads it with gh pr view, as
# that costs the same one call. A call that fails, or leaves out a PR or branch, adds nothing for it:
# pr_state then reads that PR on its own, and branch_merged that branch.
pr_batch() {
  local repo kind val last="" q="" n=0 single
  PR_STATES=""
  BRANCH_ASKED="$(awk '$2 == "branch" { print $1, $3 }' <<< "$1")"
  single="$(awk 'NF == 3 { n[$1]++; k[$1] = $2 } END { for (r in n) if (n[r] == 1 && k[r] == "pr") print r }' <<< "$1")"
  while read -r repo kind val; do
    [[ -n "${repo}" ]] || continue
    ! grep -qxF -- "${repo}" <<< "${single}" || continue
    if [[ "${repo}" != "${last}" || ${n} -ge ${PR_BATCH_MAX} ]]; then
      [[ -z "${q}" ]] || pr_batch_read "${last}" "${q}"
      last="${repo}"; q=""; n=0
    fi
    if [[ "${kind}" == pr ]]; then
      q+=" p${val}: pullRequest(number: ${val}) { state }"
    else
      # Its newest merged PR, and a count of its open ones, which no window of merged ones can hide.
      q+=" h_${val//-/_}: pullRequests(headRefName: \"story/${val}\", states: MERGED, first: 1, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { url headRefOid } }"
      q+=" o_${val//-/_}: pullRequests(headRefName: \"story/${val}\", states: OPEN) { totalCount }"
    fi
    n=$((n + 1))
  done < <(sort -u <<< "$1")
  [[ -z "${q}" ]] || pr_batch_read "${last}" "${q}"
}

# PR_BATCH_PY: pr_batch_read's reading of a graphql answer (stdin). One alias per PR, p<number>, and two
# per branch, h_<slug> and o_<slug> (the slug with _ for -). A line that starts with # or @ is the
# queried repo's; a merged PR's own URL names its repo as it is now. An alias that came back null (an
# error) prints nothing.
PR_BATCH_PY='import json, sys
r = (json.load(sys.stdin).get("data") or {}).get("repository") or {}
for k, v in r.items():
    if v and k[0] == "p" and k[1:].isdigit():
        print("#%s %s" % (k[1:], v["state"]))
    elif v and k.startswith("h_") and r.get("o_" + k[2:]) is not None:
        slug, n = k[2:].replace("_", "-"), (v.get("nodes") or [None])[0]
        if r["o_" + k[2:]].get("totalCount") or not n:
            print("@story/%s - -" % slug)
        else:
            print("@story/%s %s %s" % (slug, n["url"], n["headRefOid"]))
            print("%s#%s MERGED" % ("/".join(n["url"].split("/")[3:5]), n["url"].split("/")[-1]))'

# pr_batch_read <owner/repo> <fields> — one gh api graphql read of <fields> in the repo, its answer
# added to PR_STATES as pr_batch says. GitHub answers a renamed or moved repo under its old name too.
# Fields gh could not resolve (a PR number not in the repo) come back null, beside the rest.
pr_batch_read() {
  local out
  out="$(gh api graphql -f query="query { repository(owner: \"${1%/*}\", name: \"${1#*/}\") {$2 } }" </dev/null 2>/dev/null)" || [[ -n "${out}" ]] || return 0
  out="$(python3 -c "${PR_BATCH_PY}" <<< "${out}" 2>/dev/null)" || return 0
  PR_STATES+="$(awk -v r="$1" '/^[#@]/ { $0 = r $0 } NF { print }' <<< "${out}")"$'\n'
}

# reconcile_reads — what reconcile_board reads, as pr_batch takes it: each PR on the prs: line of an
# item in review, or of a story ready or review held (blocked) with one, and the branch story/<slug>
# of each story with its build in place (its worktree is there) but in review with a prs: line: one
# with no prs: line, in review or ready (a PR merged before its review), and one ready or held with one. A story whose repo cannot be found, or is not on GitHub,
# asks nothing, and reconcile treats it as before.
reconcile_reads() {
  local f st prs url key src nwo seen=""
  while IFS= read -r f; do
    st="$(fm "${f}" status)"
    case "${st}" in review|blocked|ready) ;; *) continue ;; esac
    [[ "${st}" == review || "${f}" == "${BOARD}/stories/"* ]] || continue
    prs="$(fm "${f}" prs)"
    if [[ -n "${prs}" ]]; then
      for url in ${prs}; do key="$(pr_key "${url}")" && echo "${key% *} pr ${key#* }"; done
      # A held or readied story's branch too, with its build in place: kept_build checks that a merged
      # PR holds its worktree.
      [[ "${st}" != review ]] || continue
    fi
    [[ "${f}" == "${BOARD}/stories/"* && ( -n "${prs}" || "${st}" != blocked ) ]] || continue
    src="$(repo_dir "$(fm "${f}" repo)")" || continue
    [[ -e "$(worktree_for "${src}" "$(basename "${f}" .md)")" ]] || continue
    # One origin read per repo: a board of many stories in one repo asks gh once, at most.
    nwo="$(awk -F'\t' -v s="${src}" '$1 == s { print $2; exit }' <<< "${seen}")"
    if [[ -z "${nwo}" ]]; then nwo="$(repo_nwo "${src}")" || nwo=-; seen+="${src}"$'\t'"${nwo}"$'\n'; fi
    [[ "${nwo}" == - ]] || echo "${nwo} branch $(basename "${f}" .md)"
  done < <(board stories; board epics)
}

# branch_merged <story-file> — the URL of the newest merged PR on story/<slug>, when no PR on the branch
# is open and the story's worktree holds nothing that PR did not: its HEAD is the PR's head commit,
# or an ancestor of it. So an earlier story's PR under the same slug is never taken for the build in
# place, whose HEAD is past that merge. Nothing otherwise. It takes what pr_batch read; a branch
# pr_batch asked for and did not get is read on its own with gh pr list, and fails when gh cannot.
# A head the worktree's repo lacks (the PR updated on GitHub) is fetched from refs/pull/<n>/head
# first, and it fails when that fetch does.
branch_merged() {
  local slug url="" head nwo row open src wt
  slug="$(basename "$1" .md)"
  read -r url head <<< "$(awk -v k="@story/${slug}" 'substr($1, index($1, "@")) == k { print $2, $3; exit }' <<< "${PR_STATES}")"
  nwo="$(awk -v s="${slug}" '$2 == s { print $1; exit }' <<< "${BRANCH_ASKED}")"
  if [[ -z "${url}" && -n "${nwo}" ]]; then
    open="$(gh pr list -R "${nwo}" --head "story/${slug}" --state open --json url --jq length </dev/null 2>/dev/null)" || return 1
    row="$(gh pr list -R "${nwo}" --head "story/${slug}" --state merged --json url,headRefOid \
      --jq '.[0] // empty | "\(.url) \(.headRefOid)"' </dev/null 2>/dev/null)" || return 1
    url=-; [[ "${open}" != 0 ]] || read -r url head <<< "${row}"
  fi
  [[ -n "${url}" && "${url}" != - && "${head}" =~ ^[0-9a-f]{40}$ ]] || return 0
  src="$(repo_dir "$(fm "$1" repo)")" || return 0
  wt="$(worktree_for "${src}" "${slug}")"
  git -C "${wt}" rev-parse -q --verify HEAD >/dev/null 2>&1 || return 0
  git -C "${wt}" cat-file -e "${head}^{commit}" 2>/dev/null \
    || git -C "${wt}" fetch -q origin "refs/pull/${url##*/}/head" </dev/null 2>/dev/null || return 1
  ! git -C "${wt}" merge-base --is-ancestor HEAD "${head}" 2>/dev/null || echo "${url}"
}

# kept_build <story-file> — why a merged story's build in place must stay, as "<worktree> has ...": it
# has uncommitted changes, or a HEAD the newest merged PR on story/<slug> does not hold (branch_merged),
# such as commits made after the merge. Fails with nothing when there is no worktree or no such reason;
# exits 2 when gh cannot read the branch.
kept_build() {
  local src wt url
  src="$(repo_dir "$(fm "$1" repo)")" || return 1
  wt="$(worktree_for "${src}" "$(basename "$1" .md)")"
  [[ -d "${wt}" ]] || return 1
  if [[ -n "$(git -C "${wt}" status --porcelain 2>/dev/null)" ]]; then echo "${wt} has uncommitted changes"; return 0; fi
  url="$(branch_merged "$1")" || return 2
  [[ -z "${url}" ]] || return 1
  echo "${wt} has commits that no merged PR on story/$(basename "$1" .md) holds"
}

# pr_state <url> — the PR's state as gh gives it (OPEN, CLOSED or MERGED); fails when gh cannot read it.
# A state pr_batch read is taken from PR_STATES, with no call.
pr_state() {
  local key st=""
  key="$(pr_key "$1")" && st="$(awk -v k="${key% *}#${key#* }" '$1 == k { print $2; exit }' <<< "${PR_STATES}")"
  if [[ -n "${st}" ]]; then echo "${st}"; return 0; fi
  gh pr view "$1" --json state | json "d['state']"
}

# reconcile — for each item in review: finish it once every PR it lists has merged; send it back to
# ready, saying which, if any closed without merging; otherwise leave it waiting. Before that send-back,
# a closed PR whose closer commented `combined into #<n>` moves the item's prs: to #<n> and keeps it in
# review, and a failed read of that leaves the item as it is and holds the pull (_combined-into). A story review held
# (blocked), or ready, with a prs: line is finished the same way once every PR on it merged, and
# otherwise left as it is. A story with its build in place and no prs: line, in review or ready, is finished when the PR on
# story/<slug> that holds its worktree's HEAD merged (branch_merged); a branch gh cannot read holds the pull,
# as an unread PR does. Each such story goes in review with its merged PRs first, with a found: line
# naming them; one whose worktree holds work its merged PR does not (kept_build) holds the pull. The PRs are read first, in
# one gh call per repo (pr_batch over reconcile_reads), and afresh after the pull. A story's build is
# cleared (clear_build) before the pull, while its file still names its repo: always once it merged,
# after closing its builder if one is open (still in review, so close counts nothing), and saying so
# when herdr cannot tell whether one is; after a
# closed PR only when no builder is open (one may be fixing it; so may one herdr cannot list), so the
# story can be built again. With no item merged, it still pulls the main checkout when that is behind
# its upstream (a PR merged with no review item), and dies as a failed pull below does; a failed fetch
# is noted on stderr and is not a failure. No pull is made, merged items or not, while a PR in review
# cannot be read: said on stderr, naming it. A pull that fails (pull_board_repo) changes nothing and
# dies, naming why. A merged item whose tracked file is still on a board in the repo is never deleted
# there, so the main checkout keeps no edit: after a pull, or with no upstream to pull from, it is
# marked done; while an unread PR holds the pull, it stays in review for the reconcile that pulls. On a board in the repo, each item a commit took off the board
# loses its state, however that commit was pulled, and a merged story whose file went in a pull this
# loop never saw is finished then (drop_gone_state). A red main whose base is green
# now is cleared, and its unstarted fix retired (green_mains). Before the pull, each story stacked on a
# merged story's PR is restacked, once per merge (restack_children).
reconcile_board() {
  local f slug url state closed waiting urls st was why rc unread="" kept="" merged=() merged_files=() merged_prs=() i
  local combined closed_urls into out new pair nums
  pr_batch "$(reconcile_reads)"
  while IFS= read -r f; do
    st="$(fm "${f}" status)"
    case "${st}" in review|blocked|ready) ;; *) continue ;; esac
    [[ "${st}" == review || "${f}" == "${BOARD}/stories/"* ]] || continue
    slug="$(basename "${f}" .md)"
    # A ready story with a prs: line (a held one unblock readied) goes by it, as one in review does.
    read -r -a urls <<< "$(fm "${f}" prs)"
    if [[ ${#urls[@]} -eq 0 ]]; then
      # Not a review held for its parents (blocked with no prs: line): unblock's, never reconcile's.
      [[ "${st}" != blocked ]] || continue
      # An epic has no branch: one with no prs: line waits, as before.
      if [[ "${f}" != "${BOARD}/stories/"* ]]; then echo "in review with no prs: line: ${slug}"; continue; fi
      # A branch gh cannot read holds the pull, as an unread PR does: its PR may delete the story.
      if ! url="$(branch_merged "${f}")"; then
        echo "cannot read the PRs on story/${slug}; ${slug} stays ${st}"; unread+="${unread:+, }story/${slug} (${slug})"; continue
      fi
      if [[ -z "${url}" ]]; then [[ "${st}" != review ]] || echo "in review with no prs: line: ${slug}"; continue; fi
      urls=("${url}")
    fi
    closed=""; waiting=0
    for url in "${urls[@]}"; do
      if ! state="$(pr_state "${url}")"; then
        echo "cannot read ${url}; ${slug} stays in review"; waiting=1; unread+="${unread:+, }${url} (${slug})"; continue
      fi
      case "${state}" in
        MERGED) ;;
        CLOSED) closed+=" ${url}" ;;
        *) waiting=1 ;;
      esac
    done
    if [[ -n "${closed}" ]]; then
      # A held review's closed PR is the lead's: swarm.sh status lists the story as blocked.
      [[ "${st}" == review ]] || continue
      # Before a reopen, the binary's _combined-into (cmd/swarm/combined_into.go) reads each closed PR's
      # closer and comments. A read that failed for any of them leaves the story as it is and holds the
      # pull, for the next pass to read again. Otherwise one closed PR with no marker reopens the story as
      # before. Otherwise every closed PR was
      # combined into another: prs: names those PRs in their place and the story stays in review, so
      # their merge retires it as its own PR's would. The reconcile-switch story deletes this bash.
      combined=(); into=0
      read -r -a closed_urls <<< "${closed}"
      # A failed read outweighs a closed PR with no marker, which outweighs a combined one. A URL that is
      # no GitHub PR's has no marker gh can read, so it reopens the story as before.
      for url in "${closed_urls[@]}"; do
        if ! pr_key "${url}" >/dev/null; then
          [[ ${into} == 2 ]] || into=1; continue
        fi
        rc=0; out="$(binary_run _combined-into "${url}" </dev/null)" || rc=$?
        if [[ ${rc} == 0 && "${out}" =~ ^combined\ ([0-9]+)$ ]]; then
          combined+=("${url} ${url%/*}/${BASH_REMATCH[1]}")
        elif [[ ${rc} == 1 && "${out}" == none ]]; then
          [[ ${into} == 2 ]] || into=1
        else
          into=2
        fi
      done
      if [[ ${into} == 2 ]]; then
        # It holds the pull, as an unread PR does: a PR this one was combined into may have merged and
        # deleted the story, and the pull would then drop its state before the next pass reads again.
        record_event reconcile "${slug}" "skipped (combined read failed)"
        echo "cannot read whether${closed} was combined into another PR; ${slug} stays in review, and the next reconcile reads again"
        unread+="${unread:+, }whether${closed} was combined (${slug})"
        continue
      fi
      if [[ ${into} == 0 ]]; then
        new=""; nums=""
        for url in "${urls[@]}"; do
          for pair in ${combined[@]+"${combined[@]}"}; do
            [[ "${pair%% *}" != "${url}" ]] || { url="${pair#* }"; nums+="${nums:+ }#${url##*/}"; }
          done
          [[ " ${new} " == *" ${url} "* ]] || new+="${new:+ }${url}"
        done
        state_set "${f}" prs "${new}"
        record_event reconcile "${slug}" "ok (combined into ${nums})"
        echo "combined: ${slug}'s PR${closed} closed, combined into ${nums}; ${slug} stays in review with prs: ${new}"
        continue
      fi
      if [[ "${f}" == "${BOARD}/stories/"* ]]; then
        case "$(builder_state "${slug}")" in
          none) clear_build "${slug}" "the PR of ${slug} closed unmerged" "[]" </dev/null ;;
          open) echo "build kept: ${slug}'s builder is still open, so its worktree and story/${slug} stay" ;;
          *) echo "build kept: ${slug}'s builder may be open (herdr cannot list its agents), so its worktree and story/${slug} stay" ;;
        esac
      fi
      set_status "${f}" ready
      record_event reconcile "${slug}" "ok (reopened)"
      echo "back to ready: ${slug} (closed without merging:${closed})"
    elif [[ ${waiting} -eq 0 ]]; then
      # A merged story that was ready, held, or in review with no prs: line goes in review with its PRs
      # first: the close then counts nothing, and a reconcile that holds the pull still finds them.
      if [[ "${st}" != review || -z "$(fm "${f}" prs)" ]]; then
        # Its build is never cleared under work its merged PR does not hold. The pull is held too: the
        # PR may delete the story, and with it the way to finish it.
        rc=0; why="$(kept_build "${f}")" || rc=$?
        if [[ ${rc} == 2 ]]; then
          echo "cannot read the PRs on story/${slug}; ${slug} stays ${st}"; unread+="${unread:+, }story/${slug} (${slug})"; continue
        fi
        if [[ ${rc} == 0 ]]; then
          echo "kept: ${slug}'s PR ${urls[*]} merged, but ${why}, so ${slug} stays as it is; move that work to a new branch or drop it, then run reconcile again"
          kept+="${kept:+, }${slug}"; continue
        fi
        was="${st}"; [[ "${st}" != blocked ]] || was="blocked, its review held"
        [[ "${st}" != review ]] || was="in review with no prs: line"
        state_set "${f}" status review prs "${urls[*]}" held_by ""
        echo "found: ${slug}'s PR ${urls[*]} merged while ${slug} was ${was}; it is in review with that PR now, to finish"
      fi
      if [[ "${f}" == "${BOARD}/stories/"* ]]; then
        merged_build "${slug}" </dev/null   # stdin is this loop's list
        [[ -z "${CLOSE_PANE_KEPT}" ]] \
          || echo "build kept: ${slug}'s builder pane is still open, so its worktree and story/${slug} stay; clear them once it is closed"
      fi
      merged+=("${slug}"); merged_files+=("${f}"); merged_prs+=("${urls[*]}")
    fi
  done < <(board stories; board epics)
  # Each story stacked on a merged one is told to restack once per merge (restack_children), before the
  # pull, which a failure would stop: the merge has landed either way. In the background, as green_mains
  # below, so set -e holds inside it and a failed step stops it, said, and reconcile goes on.
  for ((i = 0; i < ${#merged[@]}; i++)); do
    [[ "${merged_files[i]}" == "${BOARD}/stories/"* ]] || continue
    read -r -a urls <<< "${merged_prs[i]}"
    ( set -e; restack_children "${merged[i]}" "${urls[@]}" ) </dev/null &
    wait $! || echo "restacking the stories stacked on ${merged[i]} failed (exit $?); their Stacked lines in swarm.sh status still say what to do"
  done
  # A pull is due after an item merged when there is an upstream, and otherwise when the checkout is
  # behind it (a PR merged with no review item: a board PR, a one-off). It is held after an unread PR:
  # if that merged, the pull would take its file before its build is cleared.
  local due=1
  if [[ ${#merged[@]} -gt 0 ]]; then has_upstream || due=0; else behind_upstream || due=0; fi
  if [[ ${due} == 1 && -n "${unread}" ]]; then
    echo "reconcile: not pulling ${PROJECT_DIR}: gh cannot read ${unread}; fix that, then run reconcile again" >&2
    due=0
  fi
  if [[ ${due} == 1 && -n "${kept}" ]]; then
    echo "reconcile: not pulling ${PROJECT_DIR}: the merged builds of ${kept} hold work their merged PR does not; move it to a new branch or drop it, then run reconcile again" >&2
    due=0
  fi
  if [[ ${due} == 1 ]]; then
    pull_board_repo || die "reconcile: cannot pull ${PROJECT_DIR}: ${PULL_WHY}, then run reconcile again"
  fi
  for ((i = 0; i < ${#merged[@]}; i++)); do
    slug="${merged[i]}"; f="${merged_files[i]}"
    if [[ -f "${f}" && "$(fm "${f}" status)" != "done" && ${BOARD_IN_REPO} == 1 ]] \
      && git -C "${PROJECT_DIR}" ls-files --error-unmatch -- "${f}" >/dev/null 2>&1; then
      # Its tracked file is still here: with a pull held, its PR may have deleted it on the base.
      if [[ ${due} == 0 ]] && has_upstream; then
        echo "merged: ${slug}, not pulled yet; it stays in review until reconcile pulls ${PROJECT_DIR}"
        continue
      fi
      # Its PR left it on the board: done in its state, so the main checkout stays clean.
      set_status "${f}" "done"; record_event reconcile "${slug}" "ok (finished)"
      echo "merged: ${slug}, marked done; its file stays on the board until swarm.sh finish ${slug} takes it off"; continue
    fi
    if [[ -f "${f}" && "$(fm "${f}" status)" != "done" ]]; then
      delete_item "${f}"; record_event reconcile "${slug}" "ok (finished)"; continue
    fi
    # Its PR took it off the board or marked it done: its state goes too, or a later item with the
    # slug would read it.
    state_drop "${f}"
    record_event reconcile "${slug}" "ok (finished by its PR)"; echo "merged: ${slug}"
  done
  # Clearing a red main never fails reconcile: in the background, as merge runs reconcile, so set -e
  # holds inside it, a failed step or a die there is said and reconcile goes on.
  ( set -e; green_mains ) &
  wait $! || echo "clearing a red main failed (exit $?); reconcile goes on"
  # A PR may have merged since the batch read it: the stories the pull took off are read afresh.
  PR_STATES=""; BRANCH_ASKED=""
  [[ ${BOARD_IN_REPO} == 0 ]] || drop_gone_state
}

# RECONCILE_LOCK_WAIT: seconds a reconcile waits for another to finish (SWARM_RECONCILE_WAIT).
RECONCILE_LOCK_WAIT=300

# reconcile — reconcile_board, one at a time per project: merges through a merge queue run side by
# side, and two pulls of one checkout at once would collide. The lock is held by a subshell whose
# EXIT trap removes it, so a die inside still frees it; the subshell is the logged level when its
# caller was, so that die is still the command's outcome.
reconcile() {
  local lock="${PROJECT_DIR}/.swarm/reconcile.lock" level="${DIE_LEVEL}"
  mkdir -p "${PROJECT_DIR}/.swarm" || die "reconcile: cannot create ${PROJECT_DIR}/.swarm"
  SWARM_LOCK_WAIT="${SWARM_RECONCILE_WAIT:-${RECONCILE_LOCK_WAIT}}" state_lock "${lock}"
  # shellcheck disable=SC2064 # the path is fixed now
  ( [[ $((BASH_SUBSHELL - 1)) != "${level}" ]] || DIE_LEVEL="${BASH_SUBSHELL}"
    trap "state_unlock '${lock}' 2>/dev/null || true" EXIT   # a failed release must not fail a finished reconcile
    reconcile_board )
}

# drop_gone_state — state_drop each story and epic, by its board-state or escalated file, whose file a
# commit deleted (its PR or a board PR, pulled by reconcile or by hand): it is in neither HEAD nor the
# main checkout, and was in a commit before. A later item with its slug then starts with no state. A
# file missing only from the main checkout, or never committed, keeps its state. A board directory
# that is not there (git removes it with its last file) counts as holding no item. A story still in
# review whose PRs all merged (gone_merged: a pull reconcile_board never saw, by hand or by a
# reconcile that died after it) is finished first, as reconcile_board finishes one: its build cleared
# (merged_build) and `reconcile <slug> ok (finished)` logged. One whose PR gh cannot read, or whose
# builder's pane could not be closed, keeps its state and escalated block, for the next reconcile.
drop_gone_state() {
  local s n d rel merged
  rel="$(board_rel)"
  for s in "${BOARD_STATE_DIR}"/stories/* "${BOARD_STATE_DIR}"/epics/* "${PROJECT_DIR}"/.swarm/escalated/*; do
    n="${s##*/}"; d="${s%/*}"; d="${d##*/}"; [[ "${d}" != escalated ]] || d=stories
    [[ -f "${s}" && "${n}" =~ ^[a-z0-9-]+$ && ! -e "${BOARD}/${d}/${n}.md" ]] || continue
    ! git -C "${PROJECT_DIR}" cat-file -e "HEAD:${rel}${d}/${n}.md" 2>/dev/null || continue
    [[ -n "$(git -C "${PROJECT_DIR}" log -1 --format=%h HEAD -- "${rel}${d}/${n}.md")" ]] || continue
    # A story's escalated block goes with its state file, which is still here only when the story kept it.
    [[ "${s}" != "${PROJECT_DIR}/.swarm/escalated/"* || ! -e "${BOARD_STATE_DIR}/stories/${n}" ]] || continue
    if [[ "${d}" == stories ]]; then
      # Stopped here, not in gone_merged's subshell, so reconcile ends and logs why.
      merged="$(gone_merged "${BOARD}/${d}/${n}.md")" \
        || die "reconcile: ${n}, pulled off the board, has a board state that cannot be read, so it is left as it was; make ${BOARD_STATE_DIR}/stories/${n} readable, or remove it, then run reconcile again"
      [[ "${merged}" != unread ]] || continue
      if [[ "${merged}" == merged ]]; then
        merged_build "${n}"
        if [[ -n "${CLOSE_PANE_KEPT}" ]]; then
          echo "build kept: ${n}'s builder pane is still open, so its worktree and story/${n} stay, and so does its state; the next reconcile clears them once that pane closes"
          continue
        fi
        record_event reconcile "${n}" "ok (finished)"; echo "merged: ${n}, its file already pulled off the board"
      fi
    fi
    state_drop "${BOARD}/${d}/${n}.md"
  done
}

# gone_merged <story-file> — for a story a pulled commit took off the board, read as reconcile_board
# reads one in review (fm_gone, pr_state): merged when it is in review and every PR on its prs: line
# merged, unread when gh cannot read one of them (said on stderr, naming it), else nothing. Fails when
# its board state cannot be read (fm_gone).
gone_merged() {
  local url st out=merged urls prs slug="${1##*/}"
  slug="${slug%.md}"
  st="$(fm_gone "$1" status)" || return 1
  [[ "${st}" == review ]] || return 0
  prs="$(fm_gone "$1" prs)" || return 1
  read -r -a urls <<< "${prs}"
  [[ ${#urls[@]} -gt 0 ]] || return 0
  for url in "${urls[@]}"; do
    if ! st="$(pr_state "${url}")"; then
      echo "cannot read ${url}; ${slug}, pulled off the board, keeps its state until reconcile can read it; if gh never can (its repo deleted or renamed, a bad URL), remove ${BOARD_STATE_DIR}/stories/${slug}, and ${PROJECT_DIR}/.swarm/escalated/${slug} if it is there, by hand" >&2
      echo unread; return 0
    fi
    [[ "${st}" == MERGED ]] || out=""
  done
  echo "${out}"
}

# fm_gone <item-file> <key> — fm, also for an item a pulled commit took off a board in the repo: then
# its board state's value for <key> (state_name), read as state_value reads it against the copy that
# commit deleted (gone_copy), so a later commit's value in that copy wins; else that copy's, or nothing.
# Dies, as state_value does, when the state file is there but cannot be read: the copy's value could
# be stale (a story in review read as ready).
fm_gone() {
  local copy
  [[ ! -f "$1" ]] || { fm "$1" "$2"; return; }
  copy="$(gone_copy "$1")"
  state_name "$1" "$2"
  [[ ! -f "${STATE_PATH}" || -r "${STATE_PATH}" ]] \
    || die "board state: cannot read ${STATE_PATH}; make it readable, or remove it to read $1 as its last commit had it"
  if [[ -f "${STATE_PATH}" ]] && state_read "${STATE_PATH}" - "$2" <<< "${copy}"; then return 0; fi
  get_fm - "$2" <<< "${copy}"
}

# gone_copy <item-file> — an item file missing from the main checkout as git last had it: HEAD's copy,
# else the copy in the parent of the newest commit in HEAD's history that touched it (the one that
# deleted it). Nothing when the board is not in the repo, or git never had it.
gone_copy() {
  local rel sha
  [[ ${BOARD_IN_REPO} == 1 ]] || return 0
  rel="$(board_rel)${1#"${BOARD}"/}"
  git -C "${PROJECT_DIR}" show "HEAD:${rel}" 2>/dev/null && return 0
  sha="$(git -C "${PROJECT_DIR}" log -1 --format=%H HEAD -- "${rel}" 2>/dev/null)" || return 0
  [[ -z "${sha}" ]] || git -C "${PROJECT_DIR}" show "${sha}^:${rel}" 2>/dev/null || true
}

# has_upstream — true when the board is in the project repo and its main checkout has an upstream.
has_upstream() { [[ ${BOARD_IN_REPO} == 1 ]] && git -C "${PROJECT_DIR}" rev-parse -q --verify '@{upstream}' >/dev/null; }

# behind_upstream — true when the main checkout has an upstream and, once fetched, is behind it. A
# failed fetch is false, said on stderr.
behind_upstream() {
  has_upstream || return 1
  git -C "${PROJECT_DIR}" fetch -q \
    || { echo "reconcile: cannot fetch ${PROJECT_DIR}, so it may be behind its upstream" >&2; return 1; }
  [[ -n "$(git -C "${PROJECT_DIR}" rev-list -1 'HEAD..@{upstream}')" ]]
}

# costs_diff — the path of the first file in a unified diff (stdin) whose added or removed lines include
# a costs: line, or a block-list line under one: the key above it in the hunk (blank and comment lines
# skipped), or, past the context, the one git names after the hunk's @@ (the last line above it that
# starts with a letter).
costs_diff() {
  awk '/^diff / { f = ""; key = ""; next }
    /^--- / { if ($2 != "/dev/null") { f = $2; sub(/^a\//, "", f) }; next }
    /^\+\+\+ / { if ($2 != "/dev/null") { f = $2; sub(/^b\//, "", f) }; next }
    /^@@/ { key = $0; if (!sub(/^@@[^@]*@@ ?/, "", key)) key = ""; key = tolower(key); next }
    /^[ +-]/ { l = substr($0, 2)
      if (l ~ /^[[:space:]]*(#.*)?$/) next
      if (l ~ /^([[:space:]]|-)/) { c = 1 } else { c = 0; key = tolower(l) }
      if ($0 ~ /^[+-]/ && (tolower(l) ~ /^costs:/ || (c && key ~ /^costs:/))) { print f; exit } }'
}
