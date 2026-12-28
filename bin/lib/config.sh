# shellcheck shell=bash
# bin/swarm.sh sources this file after binary.sh, once CONFIG_FILE is set: it reads the settings and then the
# project's config as it is sourced, so a bad file or line stops the command there.

# Settings: one file per key in bin/settings/, named <NNN>-<key>, so two PRs that each add a setting
# touch only their own files. Each holds `default: <value>`, `check: <kind>` and `row: <its line in the
# settings table>`. The binary's _settings-load (cmd/swarm/settings_load.go, its rules in internal/config)
# reads them from disk in name order, which is CONFIG_KEYS' order, refuses a bad file with one line naming
# it, and prints four lines a setting: its key, default, check and row. load_settings sets CFG_<key> (the
# value), SRC_<key> (where it came from), CHECK_<key> (how load_config checks a value) and ROW_<key>
# (its table row; the binary's config entry, cmd/swarm/config.go, prints the table from the files) from them.
# A check is `positive`, `non-negative`, `one of <word>...`,
# or `code` for a key load_config's case has an arm for. A new setting needs no change here.
# It runs before the frame exists, so the call passes no mark of a dispatched command (binary_exec) from the environment. It keeps
# the binary's path in BINARY_EXE_PATH (bin/lib/binary.sh), so the call checks the binary only here.
SETTINGS_DIR="${SWARM_HOME}/bin/settings"
load_settings() {
  local bin out key def chk row
  bin="$(binary_exe 2>&1)" || die "${bin}"
  # shellcheck disable=SC2034 # binary_run (bin/lib/binary.sh) reads it
  [[ "${bin}" != /* ]] || BINARY_EXE_PATH="${bin}"
  out="$(SWARMDEV_DISPATCHED="" "${bin}" _settings-load "${SETTINGS_DIR}")" || exit 1
  CONFIG_KEYS=""
  # From a process substitution, not read <<<: bash 3.2 writes a here-string to a temp file, which a
  # read-only TMPDIR refuses, and splitting with expansions took 90 ms.
  while IFS= read -r key && IFS= read -r def && IFS= read -r chk && IFS= read -r row; do
    printf -v "CFG_${key}" '%s' "${def}"
    printf -v "SRC_${key}" default
    printf -v "CHECK_${key}" '%s' "${chk}"
    printf -v "ROW_${key}" '%s' "${row}"
    CONFIG_KEYS+="${CONFIG_KEYS:+ }${key}"
  done < <(printf '%s\n' "${out}")
  [[ -n "${CONFIG_KEYS}" ]] || die "${bin} _settings-load printed no settings: it is not this copy's swarm binary"
}
load_settings
# Keys an older swarm-dev read: a config that sets one still loads, with a warning, whatever its value.
REMOVED_KEYS="pr_per finished review_bot keep_panes"

# A finding kind, as log-finding takes it (internal/logfinding, through the frame) and demote_kinds lists them: short kebab-case.
FINDING_KIND_RE='^[a-z0-9]+(-[a-z0-9]+)*$'
FINDING_KIND_MAX=32

# load_config — read CONFIG_FILE as `key = value` lines. It is parsed, never sourced, so it cannot run
# code; a `$` or backtick is refused so nobody expects it to expand. Any bad line stops the script.
load_config() {
  local n=0 i line key value where words w check trailer='[A-Za-z][A-Za-z0-9-]*: [^;]*[^;[:space:]]'
  [[ -f "${CONFIG_FILE}" ]] || return 0
  while IFS= read -r line || [[ -n "${line}" ]]; do
    n=$((n + 1)); where="${CONFIG_FILE}:${n}"
    line="${line%%#*}"
    [[ "${line}" =~ ^[[:space:]]*$ ]] && continue
    [[ "${line}" =~ ^[[:space:]]*([a-z_]+)[[:space:]]*=[[:space:]]*(.*[^[:space:]])?[[:space:]]*$ ]] \
      || die "${where}: expected 'key = value'"
    key="${BASH_REMATCH[1]}"; value="${BASH_REMATCH[2]}"
    [[ "${key}" != lessons_file ]] || continue   # removed with lessons; an old config still loads, whatever its value
    if [[ " ${REMOVED_KEYS} " == *" ${key} "* ]]; then
      echo "swarm: warning: ${where}: ${key} was removed and is ignored; delete the line" >&2; continue
    fi
    [[ "${value}" != *'$'* && "${value}" != *'`'* ]] || die "${where}: ${key}: \$ and backticks are not expanded; write the value out"
    [[ " ${CONFIG_KEYS} " == *" ${key} "* ]] || die "${where}: unknown key '${key}' (known: ${CONFIG_KEYS})"
    check="CHECK_${key}"; check="${!check}"
    case "${check}" in
      positive)
        [[ "${value}" =~ ^[1-9][0-9]*$ ]] || die "${where}: ${key} must be a positive whole number, not '${value}'" ;;
      non-negative)
        [[ "${value}" =~ ^(0|[1-9][0-9]*)$ ]] || die "${where}: ${key} must be a non-negative whole number, not '${value}'" ;;
      "one of "*)
        read -r -a words <<< "${check#one of }"
        if [[ -z "${value}" || "${value}" == *" "* || " ${words[*]} " != *" ${value} "* ]]; then
          # The words as the message says them: "a or b", "a, b or c".
          w=""; for ((i = 0; i < ${#words[@]} - 1; i++)); do w+="${w:+, }${words[i]}"; done
          die "${where}: ${key} must be ${w:+${w} or }${words[${#words[@]} - 1]}, not '${value}'"
        fi ;;
    esac
    [[ "${check}" != code ]] || case "${key}" in
      board_dir|repos_dir)
        [[ -n "${value}" ]] || die "${where}: ${key} is empty"
        # init writes board_dir into quoted strings in CI's gate and the pre-commit hook.
        [[ "${key}" != board_dir || "${value}" != *[\"\\]* ]] || die "${where}: board_dir: \" and \\ are refused; name a plain path"
        # shellcheck disable=SC2088 # a literal ~ in the file, expanded here
        [[ "${value}" == "~" || "${value}" == "~/"* ]] && value="${HOME}${value:1}" ;;
      base_branches)
        [[ "${value}" =~ ^[A-Za-z0-9._/[:space:]-]*$ ]] || die "${where}: base_branches must be branch names separated by spaces, such as dev main, not '${value}'" ;;
      top_rung_rounds)
        # 1 would hold the first findings round after the lead's reset too, so no findings ever reach the builder.
        [[ "${value}" =~ ^[1-9][0-9]*$ && "${value}" -ge 2 ]] \
          || die "${where}: top_rung_rounds must be a whole number of 2 or more, not '${value}': at 1, every findings round after the lead lifts a top-rung hold would hold it again" ;;
      escalate_ladder)
        # Its models are checked once LADDER_MODELS is defined (model_rank).
        [[ "${value}" =~ ^([a-z0-9.-]+(,[a-z0-9.-]+)*)?$ ]] || die "${where}: escalate_ladder must be models separated by commas, such as sonnet,opus,fable, not '${value}'" ;;
      builder_subagent_model|fallback_reviewer)
        [[ "${value}" =~ ^[A-Za-z0-9._-]*(\[1m\])?$ ]] || die "${where}: ${key} must be a model name such as haiku, not '${value}'" ;;
      goal)
        [[ "${value}" == off || "${value}" =~ ^[1-9][0-9]*$ ]] || die "${where}: goal must be off or a positive whole number of turns, not '${value}'" ;;
      demote_kinds)
        # Each kind as log-finding takes it, so a kind the review agent logs can match the list.
        # read drops a trailing empty field, so a value ending in a comma gets one back to refuse.
        IFS=, read -r -a words <<< "${value}"
        [[ "${value}" != *, ]] || words+=("")
        for w in ${words[@]+"${words[@]}"}; do
          [[ "${w}" =~ ${FINDING_KIND_RE} && ${#w} -le ${FINDING_KIND_MAX} ]] \
            || die "${where}: demote_kinds: '${w}' is not a finding kind; name kinds separated by commas, each short kebab-case (${FINDING_KIND_MAX} characters at most), such as duplicate-code,efficiency, not '${value}'"   # loose-match: ok FINDING_KIND_RE is a fixed regex
        done ;;
      commit_trailers)
        [[ -z "${value}" || "${value}" =~ ^${trailer}([[:space:]]*\;[[:space:]]*${trailer})*$ ]] \
          || die "${where}: commit_trailers must be trailers such as Co-Authored-By: Name <email>, ; between several, not '${value}' (a # starts a comment, so no trailer can hold one)" ;;   # loose-match: ok trailer is a fixed regex
      usage_warn_percent)
        [[ -z "${value}" || ( "${value}" =~ ^[1-9][0-9]*$ && ${#value} -le 3 && "${value}" -le 100 ) ]] \
          || die "${where}: usage_warn_percent must be a whole number from 1 to 100, or empty for off, not '${value}'" ;;
      wake_action_floor)
        [[ "${value}" == off || ( "${value}" =~ ^[1-9][0-9]*$ && ${#value} -le 3 && "${value}" -le 100 ) ]] \
          || die "${where}: wake_action_floor must be off or a whole number from 1 to 100, not '${value}'" ;;
      max_load)
        # A load average per core: digits with an optional fraction, not zero. The binary's _load-hold compares it (load_hold).
        [[ "${value}" == off || ( "${value}" =~ ^[0-9]+(\.[0-9]+)?$ && "${value}" == *[1-9]* ) ]] \
          || die "${where}: max_load must be off or a positive number such as 1.5, a load average per core, not '${value}'" ;;
      bot_logins)
        # GitHub logins, a bot's with its [bot], separated by commas or blanks (review.ParseBots splits them).
        [[ "${value}" =~ ^[,[:space:]]*([A-Za-z0-9-]+(\[bot\])?([,[:space:]]+[A-Za-z0-9-]+(\[bot\])?)*)?[,[:space:]]*$ ]] \
          || die "${where}: bot_logins must be logins separated by commas, such as qa-reviewer,ci-bot, not '${value}'" ;;
      agent_env)
        # Reserved names are refused below, once binary_run's frame is set (the binary's _reserved-env).
        read -r -a words <<< "${value}"   # read, not a bare word list, so a * is never globbed
        for w in ${words[@]+"${words[@]}"}; do
          [[ "${w}" =~ ^[A-Z_][A-Z0-9_]*$ ]] || die "${where}: agent_env: '${w}' is not a variable name ([A-Z_][A-Z0-9_]*)"
        done ;;
    esac
    printf -v "CFG_${key}" '%s' "${value}"
    printf -v "SRC_${key}" '%s' "${where}"
  done < "${CONFIG_FILE}"
}
load_config
