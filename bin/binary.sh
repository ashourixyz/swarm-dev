# shellcheck shell=bash
# binary.sh — finds the swarm binary a command runs, and fetches or builds one. bin/swarm.sh, bin/gh-shim/gh and
# two hooks source it, which starts nothing and sets no shell option. It runs on macOS's bash 3.2. None of it can
# be Go: it runs before there is a binary, or is what finds one.
#   binary_find     which file runs: SWARMDEV_BIN, else <root>/swarm. It never fetches or builds.
#   binary_path     binary_find, but a source tree first builds the root's swarm when its source is newer.
#   binary_present  whether an installed copy has its binary, with no quarantine mark. Every call asks.
#   binary_ensure   gives an installed copy its version's binary, once, and names it in SWARMDEV_BIN.
# Each also handles <root>/ghshim, the lean binary bin/gh-shim/gh runs. gh calls run swarm where there is none, so
# a ghshim that fails a check is left out and stops nothing.
# A download goes in only once its SHA-256 is the release's, it has no quarantine mark, and gh verifies its build
# attestation: built in BINARY_REPO by BINARY_SIGNER, from BINARY_SOURCE_REF, at the commit of the release's tag.
# The commit binds it to this release: without it, whoever can upload to a release could roll a copy back to an
# older signed binary. A failed check stops the call. Only where a download cannot work (no binary for the
# platform, no fit gh, a failed gh release download) is the source beside this file built in its place.
# A stop is one `binary: ` line on stderr that says what to do, then Go's error when a build failed.

BINARY_REPO=ashourixyz/swarm-dev
# The release's files that a copy takes, <program>-<os>-<arch> and the checksum file, and their signer.
# scripts/build.sh --list names them too, and internal/starter's tests hold the two equal.
BINARY_BUILD_PATH=swarm
BINARY_SHIM_NAME=ghshim
BINARY_SUMS=SHA256SUMS
BINARY_SIGNER=.github/workflows/release.yml
BINARY_SOURCE_REF=refs/heads/main   # without it, a release.yml edited on any branch could sign a binary
BINARY_COMMIT_RE='^[0-9a-f]{40}$'
# A version. It goes into gh's arguments and an API path, so it holds no / and no glob.
BINARY_NAME_RE='^[A-Za-z0-9][A-Za-z0-9._-]*$'
BINARY_SUM_RE='^([^ ]+) [ *](.*)$'   # a line of sha256sum's, in text or binary mode
# The first gh with --source-digest and --source-ref. Before 2.102.0 it matches the signer as a prefix and the ref
# in any case (GHSA-wjmr-j3rp-mh2g, GHSA-4mq3-hpgx-9cx8), and the repo and the commit still hold.
BINARY_GH_MIN=2.68.0
BINARY_ATTEST_SECONDS=60   # for each gh call of binary_attest, as gh has no timeout of its own
BINARY_WITHIN_GRACE=3   # seconds from binary_within's TERM to its KILL
# By its path, as another xattr first on PATH could find every file clean.
BINARY_XATTR=/usr/bin/xattr
BINARY_REPORT="run it again, and if it fails the same way report it at https://github.com/${BINARY_REPO}/issues"

binary_stop() { echo "binary: $1" >&2; return 1; }

# A git checkout, or a copy of the source with no .git, but not an installed copy, which holds the same source.
binary_source_tree() {
  [[ ! -e "${1%/}/.git" ]] || return 0
  [[ -f "${1%/}/go.mod" && -d "${1%/}/cmd/swarm" ]] || return 1
  case "${1%/}/" in */plugins/cache/*|*/plugins/marketplaces/*) return 1 ;; esac
}

binary_find() {   # <root>. A SWARMDEV_BIN it cannot run, even an empty one, never falls through to the root's.
  local root="${1%/}" built why
  built="${SWARMDEV_BIN-${root}/${BINARY_BUILD_PATH}}"
  if [[ -f "${built}" && -x "${built}" ]]; then printf '%s\n' "${built}"; return; fi
  why="no swarm binary: SWARMDEV_BIN is unset and ${root} is not a git checkout"
  [[ ! -e "${root}/.git" ]] || why="no swarm binary: SWARMDEV_BIN is unset and ${built} is not an executable file"
  [[ -z "${SWARMDEV_BIN+set}" ]] || why="SWARMDEV_BIN names '${built}', which is not a file"
  [[ -z "${SWARMDEV_BIN+set}" || ! -f "${built}" ]] || why="SWARMDEV_BIN names '${built}', which is not executable"
  binary_stop "${why}"
}

binary_stale() {   # <root> <binary>: a file it is built from is newer. The root's .swarm/ is too big to search.
  local dirs=() d
  [[ ! "$1/go.mod" -nt "$2" && ! "$1/go.sum" -nt "$2" ]] || return 0
  for d in cmd internal bin/settings; do [[ ! -d "$1/${d}" ]] || dirs+=("$1/${d}"); done
  [[ ${#dirs[@]} -gt 0 ]] || return 1
  [[ -n "$(find "${dirs[@]}" -type f \( -name '*.go' -o -name '*.txt' -o -path '*/bin/settings/*' \) -newer "$2" -print -quit 2>/dev/null)" ]]
}

# binary_build <root>: each program builds into a file of its own, renamed once all have built, so no call runs half
# a file. ghshim goes in first: a call cut short between the two leaves swarm stale, and the next builds both.
binary_build() {
  local root="${1%/}" names=("${BINARY_BUILD_PATH}") name k v want="" out nl=$'\n'
  if [[ ! -f "${root}/go.mod" || ! -d "${root}/cmd/swarm" ]]; then
    binary_stop "${root} has no go.mod or no cmd/swarm, so it holds no source to build the swarm binary from"; return
  fi
  while read -r k v _ || [[ -n "${k}" ]]; do [[ "${k}" != go ]] || want=" Go ${v} or later, which its go.mod names"; done < "${root}/go.mod"
  if ! command -v go >/dev/null 2>&1; then
    binary_stop "go is not on PATH, and the swarm binary builds from the source in ${root}: install${want:- Go}, or set SWARMDEV_BIN to a swarm binary"; return
  fi
  [[ ! -d "${root}/cmd/${BINARY_SHIM_NAME}" ]] || names=("${BINARY_SHIM_NAME}" "${names[@]}")
  for name in "${names[@]}"; do
    out="$(cd "${root}" && go build -o "${root}/${name}.build-$$" "./cmd/${name}" 2>&1)" && continue
    rm -f "${root}/${BINARY_SHIM_NAME}.build-$$" "${root}/${BINARY_BUILD_PATH}.build-$$"
    binary_stop "go build ./cmd/${name} failed in ${root}${want:+ (it needs${want})}${out:+:${nl}${out}}"; return
  done
  for name in "${names[@]}"; do
    mv -f "${root}/${name}.build-$$" "${root}/${name}" || { binary_stop "could not move the build to ${root}/${name}"; return; }
  done
}

binary_path() {   # <root>. A build that fails never runs the old binary.
  local root="${1%/}" built shim older
  if [[ -n "${SWARMDEV_BIN+set}" ]] || ! binary_source_tree "${root}"; then binary_find "${root}"; return; fi
  built="${root}/${BINARY_BUILD_PATH}"; shim="${root}/${BINARY_SHIM_NAME}"; older="${built}"
  # The older of the two is held against the source, so either one stale, or no ghshim, rebuilds both.
  if [[ -d "${root}/cmd/${BINARY_SHIM_NAME}" ]] && [[ ! -x "${shim}" || "${shim}" -ot "${built}" ]]; then older="${shim}"; fi
  if [[ ! -f "${built}" || ! -x "${built}" || ! -f "${older}" || ! -x "${older}" ]] || binary_stale "${root}" "${older}"; then
    binary_build "${root}" || return
  fi
  printf '%s\n' "${built}"
}

binary_exe() {   # binary_path of SWARM_HOME. A bare SWARMDEV_BIN is the cwd's file, never a PATH lookup.
  local bin; bin="$(binary_path "${SWARM_HOME}")" || return
  [[ "${bin}" == */* ]] || bin="./${bin}"
  printf '%s\n' "${bin}"
}

# binary_quarantined <file> <os> <fix>: on darwin, fails on macOS's mark, and when it cannot tell. It lists the names,
# as xattr -p fails alike for a file with no mark and one it cannot read.
binary_quarantined() {
  local names nl=$'\n' unknown="macOS's quarantine mark cannot be checked, and swarm.sh did not run it"
  [[ "$2" == darwin ]] || return 0
  if [[ ! -f "${BINARY_XATTR}" || ! -x "${BINARY_XATTR}" ]]; then
    binary_stop "${BINARY_XATTR} is not an executable file, so whether $1 carries ${unknown}: put macOS's xattr there, or set SWARMDEV_BIN to a swarm binary"
  elif ! names="$("${BINARY_XATTR}" "$1" </dev/null 2>/dev/null)"; then
    binary_stop "${BINARY_XATTR} could not list the extended attributes of $1, so whether it carries ${unknown}: $3"
  elif [[ "${nl}${names}${nl}" == *"${nl}com.apple.quarantine${nl}"* ]]; then   # loose-match: ok a whole line
    binary_stop "$1 carries macOS's quarantine mark (com.apple.quarantine), so swarm.sh did not run it: $3"
  fi
}

binary_present() {   # <root>: 1 when it has no binary, 2 when one is refused. Copying the folder can add the mark later.
  local f="${1%/}/${BINARY_BUILD_PATH}" shim="${1%/}/${BINARY_SHIM_NAME}" os=""
  [[ -f "${f}" && -x "${f}" ]] || return 1
  [[ "${OSTYPE}" != darwin* ]] || os=darwin
  binary_quarantined "${f}" "${os}" "delete it and run the command again, which downloads and checks a new copy" || return 2
  [[ ! -f "${shim}" || ! -x "${shim}" ]] || binary_quarantined "${shim}" "${os}" "delete it and run the command again: gh calls then run ${f} in its place" || return 2
}

# binary_within <seconds> <command>...: the command in a process group of its own, stopped after <seconds> with exit
# 142, else its own status (128+N for a signal). A HUP, INT or TERM to perl stops it too. The TERM comes first, so a
# binary_within inside the command stops its own group. It is perl, as macOS has no timeout(1).
binary_within() {
  perl -MPOSIX=WNOHANG -e 'my ($g, $t) = (shift, shift); $t = 1 if $t < 1;
    defined(my $p = fork) or exit 127;
    if (!$p) { setpgrp; exec @ARGV or exit 127 }
    # The parent sets the group too, before the alarm: one that fires first would stop no group.
    setpgrp $p, $p;
    sub stop {
      $SIG{$_} = "IGNORE" for qw(HUP INT TERM ALRM);
      kill "TERM", -$p;
      my $reaped = 0;
      for (1 .. $g * 10) {
        $reaped ||= waitpid($p, WNOHANG) != 0;
        exit $_[0] if $reaped && !kill 0, -$p;
        select undef, undef, undef, 0.1 }
      kill "KILL", -$p;
      unless ($reaped) { kill "KILL", $p; waitpid $p, 0 }
      exit $_[0] }
    my %n = (HUP => 1, INT => 2, TERM => 15);
    for my $s (keys %n) { $SIG{$s} = sub { stop(128 + $n{$s}) } }
    $SIG{ALRM} = sub { stop(142) };
    alarm $t; waitpid $p, 0;
    exit($? & 127 ? 128 + ($? & 127) : $? >> 8)' -- "${BINARY_WITHIN_GRACE}" "$@"
}

binary_line() {   # <text>: its first line that is not blank
  local line; while IFS= read -r line && [[ ! "${line}" =~ [^[:space:]] ]]; do :; done <<< "$1"
  printf '%s\n' "${line%$'\r'}"
}

# binary_tag_commit <version>: the commit the release's tag is at, never an annotated tag's object. A failed read
# quotes nothing, as gh writes an HTTP error's body to stdout.
binary_tag_commit() {
  local endpoint="repos/${BINARY_REPO}/git/ref/tags/v$1" what="v$1's tag at github.com/${BINARY_REPO}" got rc=0
  local unknown="so the commit the binary must be built at is not known and it was not run"
  got="$(binary_within "${BINARY_ATTEST_SECONDS}" gh api --hostname github.com "${endpoint}" \
    --jq '.object.type + " " + .object.sha' </dev/null 2>/dev/null)" || rc=$?
  if [[ "${rc}" -eq 142 ]]; then
    binary_stop "gh api gave no answer within ${BINARY_ATTEST_SECONDS} s for ${what}, ${unknown}: check that gh is logged in (gh auth status) and online, then run the command again"
  elif [[ "${rc}" -ne 0 ]]; then
    binary_stop "gh api could not read ${what} (exit ${rc}), ${unknown}: run gh api --hostname github.com ${endpoint} to see why, fix it and run the command again"
  elif [[ "${got}" != "commit "* || ! "${got#commit }" =~ ${BINARY_COMMIT_RE} ]]; then   # loose-match: ok a fixed regex
    binary_stop "${what} reads '$(binary_line "${got}")', not 'commit <sha>', ${unknown}: report it at https://github.com/${BINARY_REPO}/issues"
  else printf '%s\n' "${got#commit }"; fi
}

# binary_attest <version> <file>: after a failure it asks gh once more, with no commit. A file attested only at other
# commits is another release's, and the line then names both.
binary_attest() {
  local commit got line at="" rc=0 why="" ask
  commit="$(binary_tag_commit "$1")" || return
  ask=(binary_within "${BINARY_ATTEST_SECONDS}" gh attestation verify "$2" --hostname github.com --repo "${BINARY_REPO}"
    --signer-workflow "github.com/${BINARY_REPO}/${BINARY_SIGNER}" --source-ref "${BINARY_SOURCE_REF}")
  "${ask[@]}" --source-digest "${commit}" </dev/null >/dev/null 2>&1 || rc=$?
  [[ "${rc}" -ne 0 ]] || return 0
  if [[ "${rc}" -eq 142 ]]; then why=" (no answer within ${BINARY_ATTEST_SECONDS} s)"
  elif got="$("${ask[@]}" --format json --jq '[.[].verificationResult.signature.certificate.sourceRepositoryDigest] | unique | .[]' </dev/null 2>/dev/null)"; then
    while IFS= read -r line; do
      [[ "${line}" =~ ${BINARY_COMMIT_RE} && "${line}" != "${commit}" ]] || { at=""; break; }   # loose-match: ok a fixed regex
      at+="${at:+, }${line}"
    done <<< "${got}"
  fi
  if [[ -n "${at}" ]]; then
    binary_stop "$2 is attested at commit ${at}, but v$1's tag is at commit ${commit}, so it is not v$1's binary and it was not run: report it at https://github.com/${BINARY_REPO}/issues"
  else
    binary_stop "gh attestation verify failed for $2${why}, so its build attestation from ${BINARY_REPO}'s ${BINARY_SIGNER} at commit ${commit}, v$1's tag, is not proven and it was not run: check that gh is ${BINARY_GH_MIN} or newer, logged in (gh auth status) and online, then run the command again"
  fi
}

binary_sum_check() {   # <version> <file>: held against the one line that has its exact name
  local asset="${2##*/}" line got want="" n=0
  got="$({ sha256sum "$2" || shasum -a 256 "$2"; } 2>/dev/null)" || got=""
  got="${got%% *}"
  while IFS= read -r line || [[ -n "${line}" ]]; do
    [[ "${line}" =~ ${BINARY_SUM_RE} && "${BASH_REMATCH[2]}" == "${asset}" ]] || continue   # loose-match: ok a fixed regex
    n=$((n + 1)); want="${BASH_REMATCH[1]}"
  done < "${2%/*}/${BINARY_SUMS}"
  if ! [[ "${got}" =~ ^[0-9a-f]{64}$ ]]; then
    binary_stop "could not take the SHA-256 of $2 (no sha256sum or shasum on PATH, or it failed), so the download cannot be checked: install coreutils, or set SWARMDEV_BIN to a swarm binary"
  elif [[ "${n}" -ne 1 ]]; then
    binary_stop "v$1's ${BINARY_SUMS} names ${asset} on ${n} lines, not one, so the download cannot be checked: ${BINARY_REPORT}"
  elif [[ "${got}" != "${want}" ]]; then
    binary_stop "the SHA-256 of v$1's ${asset} does not match its line in ${BINARY_SUMS}: ${BINARY_REPORT}"
  fi
}

binary_check() {   # <version> <os> <file>: every check a downloaded file must pass
  binary_sum_check "$1" "$3" && binary_quarantined "$3" "$2" "it was not installed: ${BINARY_REPORT}" && binary_attest "$1" "$3"
}

binary_install() {   # <checked file> <to>
  if [[ -d "$2" ]] || ! chmod +x "$1" 2>/dev/null || ! mv -f "$1" "$2" 2>/dev/null; then
    binary_stop "could not move the checked binary to $2: check that ${2%/*} is writable, or set SWARMDEV_BIN to a swarm binary"
  fi
}

binary_gh_path() {   # PATH with no empty entry and no gh-shim folder: the fetch runs the real gh, and logs no call
  local rest="${PATH}:" d out=""
  while [[ -n "${rest}" ]]; do
    d="${rest%%:*}"; rest="${rest#*:}"
    [[ -z "${d}" || "${d%/}" == */gh-shim ]] || out="${out:+${out}:}${d}"
  done
  printf '%s\n' "${out}"
}

binary_gh_unfit() {   # why the gh on PATH cannot fetch and check a release, or nothing when it can
  local line a b c x y z re='^gh version (([0-9]+)\.([0-9]+)\.([0-9]+))( |$)' fix="or set SWARMDEV_BIN to a swarm binary"
  local old="${BINARY_GH_MIN}, the oldest gh that can check the binary's build attestation, so swarm-dev did not download its binary: upgrade gh (https://cli.github.com), ${fix}"
  if ! command -v gh >/dev/null 2>&1; then
    echo "gh is not on PATH, so swarm-dev cannot download its binary: install the GitHub CLI (https://cli.github.com) and run gh auth login, ${fix}"; return
  fi
  line="$(gh --version </dev/null 2>/dev/null)" || true
  line="${line%%$'\n'*}"; line="${line%$'\r'}"
  if ! [[ "${line}" =~ ${re} ]]; then   # loose-match: ok a fixed regex
    echo "gh --version's first line, '${line}', is not 'gh version X.Y.Z', so this gh counts as older than ${old}"; return
  fi
  IFS=. read -r a b c <<< "${BASH_REMATCH[1]}"; IFS=. read -r x y z <<< "${BINARY_GH_MIN}"
  if ((10#${a} != x ? 10#${a} < x : 10#${b} != y ? 10#${b} < y : 10#${c} < z)); then echo "gh ${BASH_REMATCH[1]} is older than ${old}"; fi
}

# binary_fetch_steps <root> <version> <dir>: ghshim goes in before swarm, so a call cut short between the two fetches
# both again, and an older one never stays beside a swarm it was not released with.
binary_fetch_steps() {
  local root="$1" dir="$3" target="$1/${BINARY_BUILD_PATH}" lean="$1/${BINARY_SHIM_NAME}" os arch asset shim why err no=""
  os="$(uname -s)"; arch="$(uname -m)"
  case "${os}" in Darwin) os=darwin ;; Linux) os=linux ;; esac
  case "${arch}" in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac
  asset="${BINARY_BUILD_PATH}-${os}-${arch}"; shim="${BINARY_SHIM_NAME}-${os}-${arch}"
  case "${os}/${arch}" in
    darwin/arm64|darwin/amd64|linux/arm64|linux/amd64) why="$(binary_gh_unfit)" ;;
    *) why="swarm-dev publishes no binary for ${os}/${arch}: set SWARMDEV_BIN to a swarm binary built for it (go build ./cmd/swarm)" ;;
  esac
  if [[ -z "${why}" ]]; then
    rm -rf "${dir}"   # a KILLed call's, under the same PID
    mkdir "${dir}" 2>/dev/null || { binary_stop "could not make ${dir} to download the binary into: check that ${root} is writable, or set SWARMDEV_BIN to a swarm binary"; return; }
    if ! err="$(gh release download "v$2" --repo "github.com/${BINARY_REPO}" --pattern "${asset}" --pattern "${shim}" \
      --pattern "${BINARY_SUMS}" --dir "${dir}" 2>&1 >/dev/null </dev/null)"; then
      why="gh release download v$2 --repo github.com/${BINARY_REPO} failed: '$(binary_line "${err}")': fix what gh says and run again, or set SWARMDEV_BIN to a swarm binary"
      rm -rf "${dir}"
    fi
  fi
  if [[ -d "${target}" ]]; then
    binary_stop "${why:+${why}; and }${target} is a folder, so no binary can be installed there: remove it and run the command again"; return
  elif [[ -n "${why}" ]]; then
    err="$(binary_build "${root}" 2>&1)" || { binary_stop "${why}; and it could not build from source either: ${err#binary: }"; return; }
    echo "binary: built from source, as ${why}" >&2; return
  elif [[ ! -f "${dir}/${asset}" || ! -f "${dir}/${BINARY_SUMS}" ]]; then
    binary_stop "gh release download v$2 left no ${asset} and ${BINARY_SUMS} in ${dir}: ${BINARY_REPORT}"; return
  fi
  binary_check "$2" "${os}" "${dir}/${asset}" || return
  if [[ ! -f "${dir}/${shim}" ]] || ! no="$({ binary_check "$2" "${os}" "${dir}/${shim}" && binary_install "${dir}/${shim}" "${lean}"; } 2>&1)"; then
    rm -f "${lean}" 2>/dev/null || true
    [[ -z "${no}" ]] || echo "binary: the gh shim's binary, ${shim}, was not installed, so gh calls run ${target} in its place, a few milliseconds slower each (delete ${target} to fetch both again): ${no#binary: }" >&2
  fi
  binary_install "${dir}/${asset}" "${target}"
}

# binary_fetch_stop: TERMs binary_fetch's pid, then every process under it by one ps listing, each before those it
# started. A shell whose gh ended first would take that for a failed gh, and start a build the listing does not have.
binary_fetch_stop() {
  local tree=" ${pid} " list p pp grew=1
  [[ -n "${pid}" ]] || return 0
  kill -TERM "${pid}" 2>/dev/null || true   # before the listing, so it starts no step after it
  list="$(ps -A -o pid= -o ppid= 2>/dev/null)" || list=""
  while [[ -n "${grew}" ]]; do
    grew=""
    while read -r p pp; do
      [[ "${tree}" == *" ${pp} "* && "${tree}" != *" ${p} "* ]] || continue   # loose-match: ok whole pids, each between spaces
      tree+="${p} "; grew=1
    done <<< "${list}"
  done
  for p in ${tree#" ${pid} "}; do kill -TERM "${p}" 2>/dev/null || true; done
}

# binary_fetch <root> <version>: binary_fetch_steps in a subshell with a folder of its own, so two calls at once share
# nothing. A TERM, INT or HUP stops all of it, then this shell as it would have. A KILL leaves the folder, and no program.
# The subshell's end removes the folder and a cut build's files, and no signal cuts that short.
binary_fetch() {
  local root="$1" dir="$1/.fetch-$$" pid="" sig="" cut="" rc=0
  trap 'sig=INT cut=1; binary_fetch_stop' INT; trap 'sig=TERM cut=1; binary_fetch_stop' TERM; trap 'sig=HUP cut=1; binary_fetch_stop' HUP
  (
    trap 'trap "" INT TERM HUP; rm -rf "${dir}" "${root}/${BINARY_SHIM_NAME}.build-$$" "${root}/${BINARY_BUILD_PATH}.build-$$"' EXIT
    trap 'exit 130' INT; trap 'exit 143' TERM; trap 'exit 129' HUP
    PATH="$(binary_gh_path)" binary_fetch_steps "$1" "$2" "${dir}"
  ) &
  pid=$!
  [[ -z "${sig}" ]] || binary_fetch_stop   # a signal before $! was known
  wait "${pid}" || rc=$?
  while [[ -n "${cut}" && "${rc}" -gt 128 ]]; do cut=""; rc=0; wait "${pid}" || rc=$?; done   # a trap cut the wait short
  trap - INT TERM HUP
  [[ -z "${sig}" ]] || { kill -s "${sig}" "$$"; return 1; }
  return "${rc}"
}

binary_ensure() {   # <root>. It reads the version with bin/swarm.sh's plugin_version.
  local root="${1%/}" version rc=0 id="${PLUGIN:-swarm-dev@swarm-dev}"
  if [[ -n "${SWARMDEV_BIN+set}" ]] || binary_source_tree "${root}"; then return 0; fi
  binary_present "${root}" || rc=$?
  [[ "${rc}" -ne 2 ]] || return 1   # a marked file is neither run nor written over
  if [[ "${rc}" -ne 0 ]]; then
    version="$(plugin_version 2>/dev/null < "${root}/.claude-plugin/plugin.json")" || version=""
    if ! [[ "${version}" =~ ${BINARY_NAME_RE} ]]; then   # loose-match: ok a fixed regex
      binary_stop "cannot read this copy's version from ${root}/.claude-plugin/plugin.json (it gives '${version}'), so it cannot tell which release's binary to download: reinstall swarm-dev (claude plugin uninstall ${id}, then claude plugin install ${id})"; return
    fi
    binary_fetch "${root}" "${version}" || return
  fi
  export SWARMDEV_BIN="${root}/${BINARY_BUILD_PATH}"
}
