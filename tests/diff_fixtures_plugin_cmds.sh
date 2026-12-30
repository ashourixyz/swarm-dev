# shellcheck shell=bash
# diff_fixtures_plugin_cmds.sh — tests/speed_run.sh's fixtures for swarm.sh version and swarm.sh update
# (the version arm, cmd/swarm/version.go, the update arm and cmd/swarm/update.go), each in a folder that is no project (${ROOT}/work),
# with SWARM_PROJECT unset (speed_run.sh passes none on).
# The version fixtures run a copy of the tree's bin/ beside a plugin.json of version PLUGIN_CMDS_VERSION,
# on the tree's own binary (reader_plugin_bin, diff_fixtures_plugin.sh), so a tag run against an older
# release prints the same version line. They read the newest version from a file:// URL
# (SWARM_LATEST_URL), never the network: a served plugin.json, or a missing file for the failed lookup.
# The update fixtures run the tree under test, a checkout, with a claude stub first on PATH that logs
# each call to ${ROOT}/claude.log. The checkout reads its install from CLAUDE_CONFIG_DIR's
# installed_plugins.json (plugin.Installed in the update entry), at ${ROOT}/claude-config, as speed_run.sh and speed_run.sh
# set it for the command; the fixture names that path itself, as speed_run.sh's build exports none.
# The stub's plugin update writes the record ${ROOT}/next.json holds there, naming a stub new copy whose
# swarm.sh logs its arguments to ${ROOT}/new-copy.log. Each update fixture's command first checks that `command -v claude` names that
# stub, and exits 1 before swarm.sh runs when it does not, so a stub left off PATH never runs a real
# claude plugin update. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# plugin_cmds_setup — the folder the command runs in, and the tree's binary built here, where a git
# checkout builds it, so an update does not spend its time on the build. Run in the fixture's build.
plugin_cmds_setup() {
  mkdir -p "${ROOT}/work" "${ROOT}/bin"
  FX_CWD="${ROOT}/work"
  bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" > /dev/null 2>&1 || true
}

PLUGIN_CMDS_VERSION=1.0.0   # the version fixtures' installed version, the same in every tree

# version_served <version, or - for a missing file> — swarm.sh version from a copy of the tree's bin/ at
# ${ROOT}/plugin, beside a plugin.json of PLUGIN_CMDS_VERSION, on the tree's binary, with
# SWARM_LATEST_URL a file:// URL of a plugin.json serving <version>, or of a file that does not exist.
version_served() {
  local home="${ROOT}/plugin"
  plugin_cmds_setup
  mkdir -p "${home}/.claude-plugin"; cp -R "${TREE}/bin" "${home}/"
  printf '{"name": "swarm-dev", "version": "%s"}\n' "${PLUGIN_CMDS_VERSION}" > "${home}/.claude-plugin/plugin.json"
  [[ "$1" == - ]] || printf '{"name": "swarm-dev", "version": "%s"}\n' "$1" > "${ROOT}/served.json"
  FX_ENV=("SWARM_LATEST_URL=file://${ROOT}/served.json" "SWARMDEV_BIN=$(reader_plugin_bin)")
  FX_CMD=(bash "${home}/bin/swarm.sh" version)
}

# A newer version served: the WARNING and the `  swarm.sh update` line.
fx_version_newer() { version_served 99.0.0; }

# plugin_cmds_record <file> <plugin ID> <scope>:<installPath>... — an installed_plugins.json at <file>
# with one entry under <plugin ID> per <scope>:<installPath>, with the fields Claude Code writes.
plugin_cmds_record() {
  local file="$1" id="$2" e sep=""
  shift 2
  {
    printf '{"version": 2, "plugins": {"%s": [' "${id}"
    for e in "$@"; do
      printf '%s{"scope": "%s", "installPath": "%s", "version": "%s", "installedAt": "2026-11-22T00:00:00.000Z", "lastUpdated": "2026-11-22T00:00:00.000Z", "gitCommitSha": "%s"}' \
        "${sep}" "${e%%:*}" "${e#*:}" "${e##*/}" "0000000000000000000000000000000000000000"
      sep=", "
    done
    printf ']}}\n'
  } > "${file}"
}

# plugin_cmds_new_copy <dir> <exit code> — a new version's folder whose bin/swarm.sh logs its arguments
# to ${ROOT}/new-copy.log, prints a line and exits <exit code>.
plugin_cmds_new_copy() {
  mkdir -p "$1/bin"
  # shellcheck disable=SC2016 # $* is the stub's own, expanded when it runs
  printf '#!/bin/sh\necho "$*" >> "%s/new-copy.log"\necho "new copy ran: $*"\nexit %s\n' "${ROOT}" "$2" > "$1/bin/swarm.sh"
}

# update_installed [<plugin ID>...] — the tree's swarm.sh update, with the claude stub first on PATH and
# installed_plugins.json recording one user install of each <plugin ID> (none: no file). The stub's
# plugin marketplace update exits with ${ROOT}/marketplace-rc's code when there is one; its plugin update
# copies ${ROOT}/next.json, when there is one, over installed_plugins.json.
update_installed() {
  local id plugins="${ROOT}/claude-config/plugins"
  plugin_cmds_setup
  if [[ $# -gt 0 ]]; then
    mkdir -p "${plugins}"
    {
      printf '{"version": 2, "plugins": {'
      local sep=""
      for id in "$@"; do printf '%s"%s": [{"scope": "user", "installPath": "x", "version": "1.0.0"}]' "${sep}" "${id}"; sep=", "; done
      printf '}}\n'
    } > "${plugins}/installed_plugins.json"
  fi
  cat > "${ROOT}/bin/claude" <<STUB
#!/bin/sh
echo "\$*" >> "${ROOT}/claude.log"
if [ "\$1 \$2 \$3" = "plugin marketplace update" ] && [ -f "${ROOT}/marketplace-rc" ]; then exit "\$(cat "${ROOT}/marketplace-rc")"; fi
if [ "\$1 \$2" = "plugin update" ] && [ -f "${ROOT}/next.json" ]; then
  mkdir -p "${plugins}" && cp "${ROOT}/next.json" "${plugins}/installed_plugins.json"
fi
exit 0
STUB
  chmod +x "${ROOT}/bin/claude"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_CONFIG_DIR=${ROOT}/claude-config")
  # The fail-closed check runs in the command's own environment, as the PATH it checks is that one.
  # shellcheck disable=SC2016 # the inner bash expands its arguments and got
  FX_CMD=(bash -c 'got="$(command -v claude)" || got=""
    [ "${got}" = "$1" ] || { echo "claude is ${got:-not on PATH}, not the stub $1: no swarm.sh update runs" >&2; exit 1; }
    exec "${@:2}"' _ "${ROOT}/bin/claude" bash "${TREE}/bin/swarm.sh" update)
}

# One user install of swarm-dev@swarm-dev-pre: that marketplace, then that ID, then the new copy's
# swarm.sh version, its line, and the restart line.
fx_update_checkout() {
  update_installed swarm-dev@swarm-dev-pre
  plugin_cmds_new_copy "${ROOT}/new/swarm-dev/2.0.0" 0
  plugin_cmds_record "${ROOT}/next.json" swarm-dev@swarm-dev-pre "user:${ROOT}/new/swarm-dev/2.0.0"
}
