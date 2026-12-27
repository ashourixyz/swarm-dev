#!/usr/bin/env bash
# doctor_test.sh — swarm.sh doctor on a stand-in machine. PATH holds every program of the real one but
# those doctor checks (claude, herdr, gh, codex, python3, sha256sum, shasum, git, bash, brew, apt-get, go),
# and each case adds those back, as stubs or links to the real ones, leaving out the one it tests.
# With everything there, every line is ok and doctor exits 0. With one piece missing, doctor prints that
# check's missing: line, with its install or fix command, and exits 1. Each check has its case. With
# codex = off and no codex, doctor exits 0 and prints codex as not needed. The install lines follow the
# package manager on PATH: brew, else apt-get, else a link. The go cache line gives the size of the build
# cache GOCACHE names, and none with no go. doctor writes nothing in the home or the project.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" CLAUDE_CONFIG_DIR="${ROOT}/home/.claude"
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
BASH_BIN="$(command -v bash)"
fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi; }
# has <name> <line> — the last run printed <line> exactly.
has() {
  if grep -qxF -- "$2" "${ROOT}/out"; then echo "ok   $1"; else echo "FAIL $1: no line '$2' in:"; cat "${ROOT}/out"; fails=$((fails + 1)); fi
}

# want — W is stdin, less its last newline (bash 3.2 misparses a heredoc with a quote inside $(...)).
want() { IFS= read -r -d '' W || true; W="${W%$'\n'}"; }

CHECKED="claude herdr gh codex python3 sha256sum shasum git bash brew apt-get go"

# The stand-in system: a link to the first of each program on PATH, but those doctor checks and the
# gh shim's folders.
SYS="${ROOT}/sys"; mkdir -p "${SYS}"
IFS=: read -r -a dirs <<< "${PATH}"
for d in ${dirs[@]+"${dirs[@]}"}; do
  [[ -n "${d}" && -d "${d}" && "${d%/}" != */gh-shim ]] || continue
  for f in "${d}"/*; do
    n="${f##*/}"
    [[ -x "${f}" && ! -d "${f}" && ! -e "${SYS}/${n}" && " ${CHECKED} " != *" ${n} "* ]] || continue
    ln -s "${f}" "${SYS}/${n}"
  done
done

# The pieces a case adds back. Links to the real git, bash and sha tools; stubs for the rest. The
# python3 stub answers --version itself, so the line is the same on every machine, and runs the real
# python3 for anything else. herdr's version and gh's login come from files a case can change.
PIECES="${ROOT}/pieces"; mkdir -p "${PIECES}"
for n in git bash sha256sum shasum; do
  p="$(command -v "${n}" 2>/dev/null)" || continue
  ln -s "${p}" "${PIECES}/${n}"
done
[[ -e "${PIECES}/sha256sum" || -e "${PIECES}/shasum" ]] || { echo "FAIL this machine has neither sha256sum nor shasum"; exit 1; }
REAL_PY="$(command -v python3)"
printf '#!/bin/sh\n[ "$*" = --version ] && { cat "%s/python-version"; exit 0; }\nexec "%s" "$@"\n' "${ROOT}" "${REAL_PY}" > "${PIECES}/python3"
printf '#!/bin/sh\n[ "$*" = --version ] && { cat "%s/herdr-version"; exit 0; }\nexit 1\n' "${ROOT}" > "${PIECES}/herdr"
# shellcheck disable=SC2016 # the stub's own $(...), which runs when the stub does
printf '#!/bin/sh\n[ "$*" = "auth status" ] && exit "$(cat "%s/gh-auth")"\nexit 1\n' "${ROOT}" > "${PIECES}/gh"
for n in claude codex brew apt-get go; do printf '#!/bin/sh\nexit 0\n' > "${PIECES}/${n}"; done
# Only the stubs: a chmod through a link would reach the real program, which the test does not own.
for n in python3 herdr gh claude codex brew apt-get go; do chmod +x "${PIECES}/${n}"; done

# The home: Claude Code's config, which trusts the project, and its user settings, which hold the merge
# rule. The project: a git repo whose origin is on GitHub, with .swarm/ there so the gh shim's log is real.
H="${HOME}"; P="${ROOT}/proj"; CC="${CLAUDE_CONFIG_DIR}"
mkdir -p "${CC}" "${P}/.claude/swarm" "${P}/.swarm"
git -C "${P}" init -q
git -C "${P}" remote add origin https://github.com/o/r.git
trust() { printf '{"projects": {"%s": {"hasTrustDialogAccepted": %s}}}\n' "${P}" "$1" > "${CC}/.claude.json"; }
rule() { printf '{"permissions": {"allow": [%s]}}\n' "$1" > "${CC}/settings.json"; }

# reset — every piece present and passing: herdr 0.9.5, gh logged in, Python 3.12.1, the project
# trusted, the merge rule in the user's settings, and codex = on with merge = agent.
reset() {
  echo "herdr 0.9.5" > "${ROOT}/herdr-version"; echo 0 > "${ROOT}/gh-auth"; echo "Python 3.12.1" > "${ROOT}/python-version"
  trust true; rule '"Bash(swarm.sh merge *)"'
  printf 'codex = on\nmerge = agent\n' > "${P}/.claude/swarm/config"
  git -C "${P}" remote set-url origin https://github.com/o/r.git
}

# doc [<piece>...] — swarm.sh doctor from the project, inside herdr, with every piece on PATH but the
# ones named (brew-less: brew left out). Sets rc; stdout in out, stderr in err.
doc() {
  local bin="${ROOT}/bin" n
  rm -rf "${bin}"; mkdir -p "${bin}"
  for n in ${CHECKED}; do
    [[ -e "${PIECES}/${n}" && " $* " != *" ${n} "* ]] || continue
    ln -s "${PIECES}/${n}" "${bin}/${n}"
  done
  rc=0
  (cd "${P}" && env -u SWARM_PROJECT -u CODEX_HOME HERDR_ENV="${IN_HERDR-1}" HOME="${H}" CLAUDE_CONFIG_DIR="${CC}" GOCACHE="${ROOT}/gocache" PATH="${bin}:${SYS}" \
    "${BASH_BIN}" "${SWARM}" doctor > "${ROOT}/out" 2> "${ROOT}/err") || rc=$?
}

# tree — every file of the home and the project but .git/index (git's reads may refresh it), with its
# checksum. Not .swarm/gh-calls.tsv, where the gh shim logs each gh call of any swarm.sh command.
tree() {
  (cd "${ROOT}" && find home proj -path proj/.git/index -prune -o -path proj/.swarm/gh-calls.tsv -prune -o -type f -print \
    | LC_ALL=C sort | xargs cksum)
}

# With every piece there: each line ok, exit 0, nothing on stderr, and nothing written.
reset; apt_less=apt-get
before="$(tree)"
doc "${apt_less}"
after="$(tree)"
want <<WANT
ok: claude: on PATH
ok: trust: Claude Code trusts ${P}
ok: herdr: herdr 0.9.5
ok: herdr session: this shell is inside herdr
ok: gh: on PATH
ok: gh login: gh auth status passes
ok: git: on PATH
ok: origin: github.com/o/r
ok: python3: Python 3.12.1
ok: sha256: sha256sum or shasum is on PATH
ok: bash: on PATH
ok: codex: provider not set in config.toml (codex's default), codex_web live: live (a pane codex's search; codex exec review never searches)
ok: swarm binary: fetched or built; doctor runs in it
ok: merge rule: permissions.allow lets swarm.sh merge run
ok: go cache: no build cached yet in ${ROOT}/gocache
WANT
is "with every piece there, every line is ok" "${W}" "$(cat "${ROOT}/out")"
is "and doctor exits 0, with nothing on stderr" "0|" "${rc}|$(cat "${ROOT}/err")"
is "doctor writes nothing in the home or the project" "${before}" "${after}"

# case <name> <missing line> [<piece>...] — doctor with those pieces left out (apt-get always, so the
# install lines are brew's) prints the line and exits 1.
case_missing() {
  local name="$1" line="$2"; shift 2
  doc apt-get "$@"
  has "${name}: the missing: line" "${line}"
  is "${name}: doctor exits 1" 1 "${rc}"
  reset
}

case_missing "no claude" "missing: claude: Claude Code is not on PATH; it runs every agent. Fix: brew install --cask claude-code" claude
trust false
case_missing "an untrusted folder" "missing: trust: Claude Code does not trust ${P} yet, so each agent would stall on its trust prompt. Fix: run claude in ${P} once and accept the prompt"
case_missing "no herdr" "missing: herdr: herdr is not on PATH; each agent runs in a herdr pane. Fix: brew install herdr" herdr
echo "herdr 0.9.1" > "${ROOT}/herdr-version"
case_missing "an old herdr" "missing: herdr: herdr --version says 'herdr 0.9.1', and swarm-dev needs 0.9.2 or later, which keeps an agent's resume command. Fix: herdr update"
IN_HERDR=""
case_missing "a shell outside herdr" "missing: herdr session: this shell is not inside herdr (HERDR_ENV is not 1), and /swarm-dev:swarm opens each agent in a herdr pane. Fix: start herdr, then run claude in its pane"
unset IN_HERDR
case_missing "no gh" "missing: gh: the GitHub CLI is not on PATH; it opens PRs, reads CI checks, merges and fetches the swarm binary. Fix: brew install gh" gh
echo 1 > "${ROOT}/gh-auth"
case_missing "gh not logged in" "missing: gh login: gh auth status says gh is not logged in. Fix: gh auth login"
case_missing "no git" "missing: git: git is not on PATH; every story builds in a git worktree. Fix: brew install git" git
git -C "${P}" remote set-url origin https://gitlab.com/o/r.git
case_missing "an origin off GitHub" "missing: origin: origin is not a GitHub repo, and swarm.sh takes the owner and repo from it. Fix: git remote set-url origin https://github.com/<owner>/<repo>.git"
case_missing "no python3" "missing: python3: python3 is not on PATH; swarm.sh's helpers in bin/lib need Python 3.9 or later. Fix: brew install python" python3
echo "Python 3.8.10" > "${ROOT}/python-version"
case_missing "an old python3" "missing: python3: python3 --version says 'Python 3.8.10', and swarm.sh's helpers in bin/lib need 3.9 or later. Fix: brew install python"
case_missing "no sha256sum or shasum" "missing: sha256: neither sha256sum nor shasum is on PATH; swarm.sh checks the swarm binary's download with one. Fix: brew install coreutils" sha256sum shasum
case_missing "no bash" "missing: bash: bash is not on PATH; swarm.sh and the hooks run in it. Fix: brew install bash" bash
case_missing "no codex, with codex = on" "missing: codex: the codex CLI is not on PATH; with codex = on it reviews each story, a second model family. Fix: brew install --cask codex, then codex login" codex
rule '"Bash(swarm.sh merge --head *)"'
case_missing "no merge rule, with merge = agent" "missing: merge rule: Claude Code's settings have no permissions.allow rule that lets swarm.sh merge run, and under merge = agent each review agent merges with it. Fix: add \"Bash(swarm.sh merge *)\" to permissions.allow in ${CC}/settings.json"

# The install lines follow the package manager: apt-get with no brew, and a link with neither.
doc brew herdr
has "with apt-get and no brew, herdr's line is herdr's own install script" \
  "missing: herdr: herdr is not on PATH; each agent runs in a herdr pane. Fix: curl -fsSL https://herdr.dev/install.sh | sh"
doc brew apt-get herdr
has "with neither, herdr's line names its install page" \
  "missing: herdr: herdr is not on PATH; each agent runs in a herdr pane. Fix: curl -fsSL https://herdr.dev/install.sh | sh (https://herdr.dev/tui/docs/install/)"

# codex = off with no codex, and merge = human with no rule: neither is needed, and doctor passes.
printf 'codex = off\n' > "${P}/.claude/swarm/config"; rule ''
doc apt-get codex
has "with codex = off, codex is not needed" "ok: codex: not needed (codex = off)"
has "with merge = human, the merge rule is not needed" "ok: merge rule: not needed (merge = human; an HLD that grants merge needs it)"
is "and doctor exits 0" 0 "${rc}"
reset

# The go cache line: a 1 MB entry against the go_cache_gb default, then the setting at 0, then no go.
mkdir -p "${ROOT}/gocache/0a"
dd if=/dev/zero of="${ROOT}/gocache/0a/x-d" bs=1024 count=1024 2>/dev/null
doc apt-get
has "the go cache line gives the cache's size and folder beside go_cache_gb" "ok: go cache: 1 MB in ${ROOT}/gocache, within go_cache_gb = 30"
printf 'codex = on\nmerge = agent\ngo_cache_gb = 0\n' > "${P}/.claude/swarm/config"
doc apt-get
has "with go_cache_gb = 0 it says nothing trims the cache" "ok: go cache: 1 MB in ${ROOT}/gocache, never trimmed (go_cache_gb = 0)"
doc apt-get go
has "with no go, the go cache is not needed" "ok: go cache: not needed (go is not on PATH)"
is "and doctor exits 0" 0 "${rc}"
reset

# An argument is refused, with the usage line.
doc apt-get
(cd "${P}" && env -u SWARM_PROJECT PATH="${ROOT}/bin:${SYS}" "${BASH_BIN}" "${SWARM}" doctor --fix > "${ROOT}/out" 2> "${ROOT}/err") && rc=0 || rc=$?
is "doctor --fix is refused with the usage line" "2|swarm: usage: swarm.sh doctor (it takes no arguments)" "${rc}|$(cat "${ROOT}/err")"

[ "${fails}" -eq 0 ] || { echo "${fails} failed"; exit 1; }
echo "all passed"
