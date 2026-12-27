# shellcheck shell=bash
# binary.sh — find the swarm binary a command runs, run it, and fetch an installed copy's binary. A hook
# sources it on its own, and bin/swarm.sh before its version case, not with its other libs: it needs no
# other bin/lib file, sets no shell option and starts no process when sourced, and binary_find,
# binary_gh_path and is_ported start none either, nor does binary_present on Linux (on macOS it starts
# one xattr). binary_path, binary_run, binary_fetch
# and binary_ensure are swarm.sh's alone: binary_ensure reads the version with swarm.sh's plugin_version.
# Only binary_build builds: binary_path calls it in a source tree (binary_source_tree: a git checkout, or a
# copy of the source outside the plugin cache), and binary_ensure in an installed copy whose download
# cannot work. Only binary_download downloads: with gh, into a folder its caller gives, and
# it checks the file against the release's checksum file. It never writes <root>/swarm. In an installed
# copy only binary_fetch and binary_build write it: binary_fetch calls binary_download into a folder of
# its own, checks the build attestation with binary_attest, at the commit of the release's tag, then
# renames the file over <root>/swarm. The same download brings the gh shim's lean binary, which
# binary_shim_install puts at <root>/ghshim (BINARY_SHIM_NAME) through the same checks. Without it gh
# calls run the swarm binary in its place, so a release with none, or one that fails a check, stops nothing.
# binary_ensure, which swarm.sh runs on every call (version and update exit 0 when it fails), calls binary_fetch when that
# file is missing, so the checks run once, at download. The one exception is macOS's quarantine mark
# (binary_quarantined): binary_download checks the download for it, and binary_present checks the
# installed binaries (BINARY_BUILD_PATH, BINARY_SHIM_NAME) for it on every call, as a mark can be added
# after the download.
# When the download cannot work here (a gh too
# old to check the attestation, or binary_fetch's BINARY_CANNOT), it builds from the source beside it
# instead, and says so; a download that fails its checks stops the call.

# BINARY_BUILD_PATH: where a source tree of the plugin keeps the binary built from its tree, relative to
# the plugin root. It is the file `go build ./cmd/swarm` writes at the root, which .gitignore already
# ignores, and it is outside bin/, which several tests scan file by file.
BINARY_BUILD_PATH=swarm
# BINARY_SHIM_NAME: the lean gh shim binary (cmd/ghshim), which bin/gh-shim/gh runs from beside the swarm
# binary binary_find gives: <root>/ghshim, which binary_build builds with the swarm binary from a tree that
# has cmd/ghshim, and binary_fetch installs in an installed copy. .gitignore ignores it as it does
# BINARY_BUILD_PATH. It is also the program part, up to the first -, of the release's asset names for it.
BINARY_SHIM_NAME=ghshim
# BINARY_BUILD_TMP: the suffix of the file binary_build builds into beside BINARY_BUILD_PATH, before its
# rename; the caller's PID follows it. .gitignore ignores it too, so a build cut short leaves no
# untracked file.
BINARY_BUILD_TMP=.build-

# binary_source_tree <plugin root> — true when the root builds its binary from its own tree, as a git
# checkout does, and false when it is an installed copy, which fetches the release's checked binary.
#   A git checkout (its .git a directory, or a worktree's file): true.
#   A root with go.mod and cmd/swarm/ and no .git, such as a worktree copied with no .git to prove a
#     mutation: true, unless it sits in Claude Code's plugin cache or marketplace clones (a path segment
#     pair plugins/cache or plugins/marketplaces above it, whole segments only). An installed copy holds
#     the same source, and Claude Code puts it at <dir>/plugins/cache/<marketplace>/<plugin>/<version>.
#   Any other root (no go.mod, or no cmd/swarm/): false.
# Builtins only, as binary_ensure asks it on every call.
binary_source_tree() {
  local root="${1%/}"
  [[ -e "${root}/.git" ]] && return 0
  [[ -f "${root}/go.mod" && -d "${root}/cmd/swarm" ]] || return 1
  case "${root}/" in */plugins/cache/*|*/plugins/marketplaces/*) return 1 ;; esac
  return 0
}

# binary_find <plugin root> — print the path of the binary to run and return 0, or print one line on
# stderr saying why there is none and return 1. The caller passes the root: a hook its own, swarm.sh
# the plugin root it runs from. It reads no setting of swarm.sh's.
#   SWARMDEV_BIN set, even empty: that file and nothing else. A missing or non-executable file is an
#     error, never a fall-through to the build path.
#   SWARMDEV_BIN unset, the root a git checkout (its .git a directory, or a worktree's file): the
#     executable at <root>/BINARY_BUILD_PATH. It does not check whether that file is older than the tree.
#   Otherwise (an installed copy has no .git): the executable at <root>/BINARY_BUILD_PATH, where an
#     installed copy keeps its binary. With no executable file there, one line saying the root is not a
#     git checkout.
binary_find() {
  local root="${1:-}" built
  if [[ -n "${SWARMDEV_BIN+set}" ]]; then
    if [[ ! -f "${SWARMDEV_BIN}" ]]; then
      echo "binary: SWARMDEV_BIN names '${SWARMDEV_BIN}', which is not a file" >&2; return 1
    elif [[ ! -x "${SWARMDEV_BIN}" ]]; then
      echo "binary: SWARMDEV_BIN names '${SWARMDEV_BIN}', which is not executable" >&2; return 1
    fi
    printf '%s\n' "${SWARMDEV_BIN}"; return 0
  fi
  if [[ -z "${root}" ]]; then
    echo "binary: no swarm binary: binary_find was given no plugin root" >&2; return 1
  fi
  root="${root%/}"
  if [[ ! -e "${root}/.git" ]]; then
    built="${root}/${BINARY_BUILD_PATH}"
    if [[ -f "${built}" && -x "${built}" ]]; then printf '%s\n' "${built}"; return 0; fi
    echo "binary: no swarm binary: SWARMDEV_BIN is unset and ${root} is not a git checkout" >&2; return 1
  fi
  built="${root}/${BINARY_BUILD_PATH}"
  if [[ ! -f "${built}" || ! -x "${built}" ]]; then
    echo "binary: no swarm binary: SWARMDEV_BIN is unset and ${built} is not an executable file" >&2; return 1
  fi
  printf '%s\n' "${built}"
}

# BINARY_GH_MIN: the oldest gh whose `gh attestation verify` takes every flag binary_attest passes, as
# X.Y.Z to compare with the `gh version X.Y.Z` line of `gh --version`. Two releases set it:
#   v2.51.0 added the signer flag. Its release note (https://github.com/cli/cli/releases/tag/v2.51.0):
#     "Add `signer-repo` and `signer-workflow` flags to `gh attestation verify`"
#     (https://github.com/cli/cli/pull/9137).
#   v2.57.0 added --hostname to the command. Its release note
#     (https://github.com/cli/cli/releases/tag/v2.57.0): "Added tenancy aware attestation commands"
#     (https://github.com/cli/cli/pull/9542), whose diff adds the flag to `gh attestation verify`. gh
#     2.51.0 to 2.56.0 have no --hostname on it, so they refuse the call.
#   v2.68.0 added --source-digest and --source-ref. Its release note
#     (https://github.com/cli/cli/releases/tag/v2.68.0): "Add signer-digest, source-ref, and
#     source-digest options for `gh attestation verify`" (https://github.com/cli/cli/pull/10308). gh
#     2.67.0 has neither, so it refuses the call. 2.68.0's command also takes --format json and --jq.
# Before gh 2.102.0, --signer-workflow matched only the start of the signing certificate's identity
# (https://github.com/cli/cli/security/advisories/GHSA-wjmr-j3rp-mh2g), and before 2.97.0 a . in it
# matched any character (https://github.com/cli/cli/security/advisories/GHSA-mm27-mwq9-fr5g). Both
# advisories say --repo is not affected, so on such a gh the attestation still comes from <repo>, and
# only which of its workflows signed is checked less strictly. Before 2.102.0, --source-ref was also
# compared without regard to case (https://github.com/cli/cli/security/advisories/GHSA-4mq3-hpgx-9cx8),
# so a branch named MAIN passes as main there; --source-digest still pins the commit.
BINARY_GH_MIN=2.68.0

# BINARY_ATTEST_SECONDS: how long binary_attest lets each of its gh calls run (the tag read and each
# `gh attestation verify`) before binary_within stops it. Nothing in gh bounds a call. Its HTTP client
# comes from go-gh, whose ClientOptions.Timeout says "Default is no timeout" (cli/go-gh v2.16.1, the one
# gh 2.101.0 pins), and gh sets none. So on a network that drops packets, a call can wait for ever, and
# the swarm.sh call behind it with it.
BINARY_ATTEST_SECONDS=60

# BINARY_SOURCE_REF: the git ref a release binary's build must have run from. release.yml runs on a push
# to main, so its signing certificate's source ref is refs/heads/main, never the release's tag, which the
# publish step makes later. --signer-workflow checks only the workflow's path, so without this ref a
# release.yml edited on any branch could attest a binary at that branch's commit.
BINARY_SOURCE_REF=refs/heads/main
# BINARY_COMMIT_RE: a commit as GitHub's API and a signing certificate give it: 40 lowercase hex digits.
BINARY_COMMIT_RE='^[0-9a-f]{40}$'
# BINARY_TAG_JQ: what binary_tag_commit asks gh api for: the tag ref's object type, a space, its SHA.
BINARY_TAG_JQ='.object.type + " " + .object.sha'
# BINARY_ATTESTED_JQ: what binary_attested_at asks gh attestation verify --format json for: the source
# commit of each attestation it verified, once each, one a line.
BINARY_ATTESTED_JQ='[.[].verificationResult.signature.certificate.sourceRepositoryDigest] | unique | .[]'

BINARY_WITHIN_GRACE=3   # seconds binary_within gives a TERMed group to end before it KILLs what is left

# binary_within <seconds> <command>... — the command in its own process group, the group stopped after
# <seconds> (at least 1) with exit 142; else the command's own status (128+N for a signal). gh, a Go
# program, ignores SIGALRM, so the alarm goes to perl, which stops the group. A HUP, INT or TERM to perl
# stops the command too and exits 128+N: in a group of its own, the command would run on with no alarm.
# To stop the group, perl TERMs it, waits up to BINARY_WITHIN_GRACE seconds for every process in it to
# end, then KILLs what is left. The TERM comes first for a binary_within inside the command, such as
# a new copy's swarm.sh version, whose fetch bounds gh with one: that inner perl, TERMed, stops its own
# group, where a KILL would leave it running with no alarm. The update entry (cmd/swarm/update.go) stops
# the swarm.sh version it runs the same way, TERM first, then KILL after the same grace. The wait is for the
# whole group, not only the command: the bash that ran the inner perl dies on the TERM at once, and a KILL
# then would reach the inner perl before it had stopped its group. The command is reaped, by the wait or
# by a waitpid after the KILL, so it is gone when binary_within returns, not a zombie left for init. It is
# merge.sh's within in whole seconds, plus that reap and the TERM first, copied as hooks/lead-stop.sh
# copies it: this file needs no other bin/lib file.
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

# binary_tag_commit <version> — print the commit that release v<version>'s tag in binary_repo is at,
# and return 0. It reads the tag with one call of the gh binary_download runs, pinned to github.com as
# the download is, so GH_HOST cannot send it to another host:
# `gh api --hostname github.com repos/<repo>/git/ref/tags/v<version> --jq BINARY_TAG_JQ`. That endpoint
# answers only for the exact tag. binary_within stops gh after BINARY_ATTEST_SECONDS. The tag must point
# at a commit, as release.yml's publish step makes it, not at an annotated tag object. Any failure prints
# one `binary: ` line on stderr and returns 1. The line quotes none of gh's output: on an HTTP error, gh
# api writes the response body to stdout and its own line to stderr, so a failed read says the exit code
# and the gh api command that shows why.
binary_tag_commit() {
  local version="$1" repo got rc=0 line="" what endpoint
  repo="$(binary_repo)"
  what="v${version}'s tag at github.com/${repo}"
  endpoint="repos/${repo}/git/ref/tags/v${version}"
  got="$(binary_within "${BINARY_ATTEST_SECONDS}" gh api --hostname github.com "${endpoint}" \
    --jq "${BINARY_TAG_JQ}" </dev/null 2>/dev/null)" || rc=$?
  if [[ "${rc}" -eq 0 && "${got}" == "commit "* && "${got#commit }" =~ ${BINARY_COMMIT_RE} ]]; then   # loose-match: ok BINARY_COMMIT_RE is a fixed regex
    printf '%s\n' "${got#commit }"; return 0
  fi
  while IFS= read -r line; do [[ "${line}" =~ [^[:space:]] ]] && break; line=""; done <<< "${got}"
  line="${line%$'\r'}"
  if [[ "${rc}" -eq 142 ]]; then
    echo "binary: gh api gave no answer within ${BINARY_ATTEST_SECONDS} s for ${what}, so the commit the binary must be built at is not known and it was not run: check that gh is logged in (gh auth status) and online, then run the command again" >&2
  elif [[ "${rc}" -ne 0 ]]; then
    echo "binary: gh api could not read ${what} (exit ${rc}), so the commit the binary must be built at is not known and it was not run: run gh api --hostname github.com ${endpoint} to see why, fix it and run the command again" >&2
  else
    echo "binary: ${what} reads '${line}', not 'commit <sha>', so the commit the binary must be built at is not known and it was not run: report it at https://github.com/${repo}/issues" >&2
  fi
  return 1
}

# binary_attested_at <file> <signer> <commit> — print the commits <file>'s build attestations are at,
# comma-separated, and return 0, when gh verifies them as binary_attest does but with no commit asked
# for, and every one is at a commit other than <commit>. Else print nothing and return 1: gh failed or
# was stopped, or listed none, <commit>, or a line that is not a commit. binary_attest calls it only
# after its own check failed, to name the commit in its line, so nothing it prints makes a binary pass.
binary_attested_at() {
  local file="$1" signer="$2" commit="$3" repo got line at=""
  repo="$(binary_repo)"
  got="$(binary_within "${BINARY_ATTEST_SECONDS}" gh attestation verify "${file}" --hostname github.com \
    --repo "${repo}" --signer-workflow "github.com/${repo}/${signer}" --source-ref "${BINARY_SOURCE_REF}" \
    --format json --jq "${BINARY_ATTESTED_JQ}" </dev/null 2>/dev/null)" || return 1
  while IFS= read -r line; do
    [[ "${line}" =~ ${BINARY_COMMIT_RE} && "${line}" != "${commit}" ]] || return 1   # loose-match: ok BINARY_COMMIT_RE is a fixed regex
    at+="${at:+, }${line}"
  done <<< "${got}"
  printf '%s\n' "${at}"
}

# binary_attest <file> <signer> <version> — return 0 when gh verifies <file>'s build attestation as
# release v<version>'s: built in binary_repo on github.com, signed by its workflow at <signer> (a path
# in the repo such as .github/workflows/release.yml), run from BINARY_SOURCE_REF, and at the commit
# v<version>'s tag is at (binary_tag_commit). The commit binds the file to this release: without it, any
# release's signed binary passes as any other's, so whoever can upload to a release can roll an install
# back to an older binary. gh comes from PATH and needs BINARY_GH_MIN or newer. It prints none of gh's
# output. Any failure prints one line on stderr saying what to do and returns 1, and the caller never
# runs <file>:
#   an empty argument, or a <version> that BINARY_NAME_RE does not match, before any gh call. An empty
#     <signer> matters most: an older gh would read github.com/<repo>/ as a prefix that every workflow in
#     the repo matches;
#   binary_tag_commit's failure, with its own line, before any gh attestation verify;
#   gh attestation verify failing, or giving no answer within BINARY_ATTEST_SECONDS, when binary_within
#     stops gh. After a failure that was not that stop, binary_attested_at asks gh once more, with no
#     commit, which commits <file> is attested at. When it names only other commits, the line names them
#     and the tag's commit: <file> is another release's binary. Otherwise the line says
#     gh attestation verify failed.
# Two runs at once are safe. gh reads <file> and never writes it. It writes only its sigstore cache
# under its cache dir, through go-tuf v2.4.2 (the one gh 2.101.0 pins): metadata through a temp file and
# a rename, and a target in place, but a cached target is used only once its length and hashes match,
# so a half-written one is fetched again, never trusted.
binary_attest() {
  local file="${1:-}" signer="${2:-}" version="${3:-}" repo commit at rc=0 why=""
  if [[ -z "${file}" || -z "${signer}" ]] || ! [[ "${version}" =~ ${BINARY_NAME_RE} ]]; then   # loose-match: ok BINARY_NAME_RE is a fixed regex
    echo "binary: binary_attest needs a file, a signer workflow and a version that is a plain name, and was given '${file}' '${signer}' '${version}', so nothing was verified or run" >&2
    return 1
  fi
  repo="$(binary_repo)"
  commit="$(binary_tag_commit "${version}")" || return 1
  binary_within "${BINARY_ATTEST_SECONDS}" gh attestation verify "${file}" --hostname github.com \
    --repo "${repo}" --signer-workflow "github.com/${repo}/${signer}" --source-digest "${commit}" \
    --source-ref "${BINARY_SOURCE_REF}" </dev/null >/dev/null 2>&1 || rc=$?
  [[ "${rc}" -ne 0 ]] || return 0
  if [[ "${rc}" -eq 142 ]]; then
    why=" (no answer within ${BINARY_ATTEST_SECONDS} s)"
  elif at="$(binary_attested_at "${file}" "${signer}" "${commit}")"; then
    echo "binary: ${file} is attested at commit ${at}, but v${version}'s tag is at commit ${commit}, so it is not v${version}'s binary and it was not run: report it at https://github.com/${repo}/issues" >&2
    return 1
  fi
  echo "binary: gh attestation verify failed for ${file}${why}, so its build attestation from ${repo}'s ${signer} at commit ${commit}, v${version}'s tag, is not proven and it was not run: check that gh is ${BINARY_GH_MIN} or newer, logged in (gh auth status) and online, then run the command again" >&2
  return 1
}

# binary_stale <root> <binary> — true when a file the binary is built from is newer than <binary>: a .go
# file, or a .txt one it embeds (cmd/swarm/usage.txt, internal/agentenv/lists.txt), under <root>/cmd or
# <root>/internal (each when it exists), or <root>/go.mod or go.sum. It looks
# nowhere else under the root, whose .swarm/ can hold hundreds of MB. find's -newer and -print -quit
# are BSD's and GNU's both.
binary_stale() {
  local root="$1" bin="$2" dirs=() d
  [[ "${root}/go.mod" -nt "${bin}" || "${root}/go.sum" -nt "${bin}" ]] && return 0
  for d in cmd internal; do [[ -d "${root}/${d}" ]] && dirs+=("${root}/${d}"); done
  [[ ${#dirs[@]} -gt 0 ]] || return 1
  [[ -n "$(find "${dirs[@]}" -type f \( -name '*.go' -o -name '*.txt' \) -newer "${bin}" -print -quit 2>/dev/null)" ]]
}

# binary_go_want <root> — print the Go version <root>/go.mod's `go` line names (1.27.1), read with
# builtins, and return 0; print nothing and return 1 when it has no such line.
binary_go_want() {
  local k v rest
  while read -r k v rest || [[ -n "${k}" ]]; do
    if [[ "${k}" == go && -n "${v}" ]]; then printf '%s\n' "${v}"; return 0; fi
  done < "$1/go.mod"
  return 1
}

# binary_go_older <have> <want> — true when Go version <have> (`go env GOVERSION`: go1.25.3, and any
# word after the first ignored) is older than <want> (go.mod's: 1.27.1), by a numeric compare of the
# dotted fields, a missing field counting as 0. Returns 1 when it is not older, or when either is not
# all dotted numbers once a leading go is dropped (a devel build, an rc): the caller then says nothing
# about versions, as it cannot tell.
binary_go_older() {
  local have="${1%% *}" want="${2%% *}" re='^[0-9]+(\.[0-9]+)*$' h=() w=() i a b
  have="${have#go}"; want="${want#go}"
  [[ "${have}" =~ ${re} && "${want}" =~ ${re} ]] || return 1   # loose-match: ok re is a fixed regex
  IFS=. read -r -a h <<< "${have}"; IFS=. read -r -a w <<< "${want}"
  for ((i = 0; i < ${#h[@]} || i < ${#w[@]}; i++)); do
    a="${h[i]:-0}"; b="${w[i]:-0}"
    if ((10#${a} != 10#${b})); then ((10#${a} < 10#${b})); return; fi
  done
  return 1
}

# binary_build <root> — build ./cmd/swarm from the source at <root> into <root>/BINARY_BUILD_PATH, and
# ./cmd/ghshim into <root>/BINARY_SHIM_NAME when the root has cmd/ghshim, and return 0, printing
# nothing. <root> may be a source tree or an installed copy with no .git. go builds into a file of its
# own beside the binary, <root>/swarm.build-<pid> (BINARY_BUILD_PATH, BINARY_BUILD_TMP and the caller's
# PID), which is then renamed over it, so a call started at the same time never runs half a file. The
# shim builds the same way once the swarm binary has built, and is renamed first, so a build of either
# that fails leaves both as they were. A KILL mid-build leaves that file, which no call runs.
# Each stop prints one `binary: ` line on stderr (a failed build's then has Go's error after it), returns
# 1 and leaves any old binary as it was:
#   <root> has no go.mod or no cmd/swarm (an installed 0.31.x has no source);
#   no go on PATH: the line names go.mod's Go version;
#   a failed build: when the installed Go (GOTOOLCHAIN=local go env GOVERSION, run from /, so the probe
#     never tries to fetch a newer Go) is older than go.mod's by binary_go_older, the line names both and
#     says to install go.mod's or reconnect so Go can fetch it. Otherwise, or with a GOVERSION it cannot
#     read, the line says only that the build failed.
# binary_path calls it in a source tree, and binary_ensure in an installed copy whose download cannot
# work.
binary_build() {
  local root="${1%/}" built tmp out want have shim stmp
  built="${root}/${BINARY_BUILD_PATH}"
  if [[ ! -f "${root}/go.mod" ]]; then
    echo "binary: ${root} has no go.mod, so it holds no source to build the swarm binary from" >&2; return 1
  fi
  if [[ ! -d "${root}/cmd/swarm" ]]; then
    echo "binary: ${root} has no cmd/swarm, so it holds no source to build the swarm binary from" >&2; return 1
  fi
  want="$(binary_go_want "${root}")" || want=""
  if ! command -v go >/dev/null 2>&1; then
    echo "binary: go is not on PATH, and the swarm binary builds from the source in ${root}: install Go${want:+ ${want} or later, the version ${root}/go.mod names}" >&2
    return 1
  fi
  tmp="${built}${BINARY_BUILD_TMP}$$"
  if ! out="$(cd "${root}" && go build -o "${tmp}" ./cmd/swarm 2>&1)"; then
    rm -f "${tmp}"
    have="$(cd / && GOTOOLCHAIN=local go env GOVERSION 2>/dev/null)" || have=""
    if binary_go_older "${have}" "${want}"; then
      printf 'binary: go build ./cmd/swarm failed in %s, and the installed Go is %s, older than the %s go.mod names: install Go %s or later, or reconnect so Go can fetch it:\n%s\n' \
        "${root}" "${have}" "${want}" "${want}" "${out}" >&2
    else
      printf 'binary: go build ./cmd/swarm failed in %s, so the ported command did not run:\n%s\n' "${root}" "${out}" >&2
    fi
    return 1
  fi
  if [[ -d "${root}/cmd/ghshim" ]]; then
    shim="${root}/${BINARY_SHIM_NAME}"; stmp="${shim}${BINARY_BUILD_TMP}$$"
    if ! out="$(cd "${root}" && go build -o "${stmp}" ./cmd/ghshim 2>&1)"; then
      rm -f "${tmp}" "${stmp}"
      printf 'binary: go build ./cmd/ghshim failed in %s, so the ported command did not run:\n%s\n' "${root}" "${out}" >&2
      return 1
    fi
    # The shim first: a call cut short between the two leaves the swarm binary stale, so the next call
    # builds both again, and a fresh swarm binary never sits beside an older shim.
    mv -f "${stmp}" "${shim}" || { rm -f "${tmp}" "${stmp}"; echo "binary: could not move the build to ${shim}" >&2; return 1; }
  fi
  mv -f "${tmp}" "${built}" || { rm -f "${tmp}"; echo "binary: could not move the build to ${built}" >&2; return 1; }
}

# binary_path <plugin root> — binary_find, and in a source tree (binary_source_tree) with SWARMDEV_BIN
# unset, the binary built from the tree. It prints the path to run and returns 0, or prints why there is
# none on stderr, its first line one line of its own, and returns 1.
#   SWARMDEV_BIN set, or the root no source tree (an installed copy): binary_find's answer, unchanged.
#     It builds nothing.
#   A source tree, a git checkout or a copy of one with no .git: binary_build builds ./cmd/swarm into
#     <root>/BINARY_BUILD_PATH, and ./cmd/ghshim beside it, when there is no executable file there, when
#     the tree has cmd/ghshim and no executable <root>/BINARY_SHIM_NAME, or when binary_stale says the tree
#     is newer than the older of the two (a swarm binary built by hand beside an old ghshim rebuilds both). With no go on PATH it stops in one line of its own, naming which of the two the root is
#     and SWARMDEV_BIN, before binary_build runs. A failed build stops with
#     binary_build's line and Go's error, and leaves the old binary as it was; the caller never runs
#     the old one.
# Only binary_exe calls it, for binary_run and binary_exec (a marked command, or a helper entry a command's bash runs:
# require_trusted runs _require-trusted), so no other command starts a find. A
# hook that needs the binary uses binary_find, which never builds.
binary_path() {
  local root="${1:-}" built kind shim older
  if [[ -n "${SWARMDEV_BIN+set}" || -z "${root}" ]] || ! binary_source_tree "${root}"; then
    binary_find "${root}"; return
  fi
  root="${root%/}"; built="${root}/${BINARY_BUILD_PATH}"; shim="${root}/${BINARY_SHIM_NAME}"; older="${built}"
  [[ ! -d "${root}/cmd/ghshim" || ! "${shim}" -ot "${built}" ]] || older="${shim}"   # the older of the two, so either stale rebuilds both
  if [[ -f "${built}" && -x "${built}" ]] && { [[ ! -d "${root}/cmd/ghshim" ]] || [[ -f "${shim}" && -x "${shim}" ]]; } \
    && ! binary_stale "${root}" "${older}"; then
    printf '%s\n' "${built}"; return 0
  fi
  if ! command -v go >/dev/null 2>&1; then
    kind="a git checkout"; [[ -e "${root}/.git" ]] || kind="a copy of the source with no .git"
    echo "binary: ${root} is ${kind}, which builds the ported command's binary from its tree, and go is not on PATH: install Go, or set SWARMDEV_BIN to a swarm binary" >&2
    return 1
  fi
  binary_build "${root}" || return 1
  printf '%s\n' "${built}"
}

# PORTED_NAME_RE: the dispatch names a marker can send to the binary. It holds no / and no leading .,
# so no name reaches a file outside bin/ported/ or a dotfile in it.
PORTED_NAME_RE='^[a-z_][a-z0-9_-]*$'

# is_ported <name> — true when <name> is a ported command: it matches PORTED_NAME_RE and its marker, an
# empty file bin/ported/<name> under SWARM_HOME, exists. Builtins only, no fork: dispatch asks it of
# every command, and a command with no marker must start no more processes than before.
is_ported() { [[ "$1" =~ ${PORTED_NAME_RE} && -f "${SWARM_HOME}/bin/ported/$1" ]]; }   # loose-match: ok PORTED_NAME_RE is a fixed regex

# BINARY_EXE_PATH: the file binary_exe gave load_settings (bin/lib/config.sh), which every call runs first, so
# the call checks the binary (and in a source tree builds it) once, not again at each binary_run. It is
# kept only when absolute, as a cd would break a path relative to the cwd. Never exported: a nested
# swarm.sh checks for itself. Empty in a hook that sources this file.
BINARY_EXE_PATH=""

# binary_exe — the file the binary runs from, for SWARM_HOME: binary_path's answer on stdout, with ./
# before a bare name (SWARMDEV_BIN=swarm is the file binary_find checked in the cwd, never a PATH
# lookup), and 0. Or binary_path's why on stderr and 1. binary_run runs it, and so does a caller that
# needs the file itself. Such a run gets no frame. Once BINARY_EXE_PATH is set, it
# prints that while the file is still executable (a builtin test) and checks nothing else; a binary gone
# since is looked for again, so the call stops with binary_find's line.
binary_exe() {
  local bin
  if [[ -n "${BINARY_EXE_PATH}" && -x "${BINARY_EXE_PATH}" ]]; then printf '%s\n' "${BINARY_EXE_PATH}"; return 0; fi
  bin="$(binary_path "${SWARM_HOME}")" || return 1
  [[ "${bin}" == */* ]] || bin="./${bin}"
  printf '%s\n' "${bin}"
}

# BINARY_BACKLOG_ENTRIES: the entries binary_run hands the backlog conductor's name, as
# SWARMDEV_BACKLOG_CONDUCTOR. conductor_name backlog starts the binary's _conductor once,
# so binary_run works it out only for these, on each of their runs; every other entry runs with the name
# unset, and cmd/swarm/frame.go's accessor for it fails there. A cache would save nothing: binary_run's
# callers run it in $(...), which drops any variable it sets.
BINARY_BACKLOG_ENTRIES="outcomes dataset flow next _step _next-form _lead-queue status tidy reconcile _close-when-idle close _close-agent _shut-agent _close-pane _pane-closed _agent-fields _story-conductor _review-brief review-agent step-up _step-up"

# BINARY_RELAY_ENTRIES: the entries binary_run starts in the background and waits for, sending each TERM,
# HUP and INT swarm.sh gets on to the binary (binary_relay). status catches them itself: its
# report catch (cmd/swarm/signals.go) kills its reads, removes its files and exits 128+N. Run in the
# foreground, a signal to swarm.sh alone ends bash and leaves the binary running, its files in place.
# _close-when-idle catches none, and ends on one: its pid file holds swarm.sh's pid, so a kill of that pid
# must end the waiter, as it ended the bash one, not leave it to close a pane up to 40 minutes later.
BINARY_RELAY_ENTRIES="status _close-when-idle"

# binary_run <name> [args] — bin/swarm.sh's dispatch of a ported command: run the file binary_exe
# names (or die with its line, and any Go error after it) as `<binary> <name> [args]`, in a subshell,
# and return its exit code. stdin passes through. It hands over the frame (cmd/swarm/frame.go): SWARMDEV_HOME,
# SWARMDEV_PROJECT, SWARMDEV_BOARD, SWARMDEV_BOARD_REL (board_rel's output: the board's path from the
# project root with a trailing /, empty for a board at the root, its full path for one outside) and
# SWARMDEV_BOARD_IN_REPO (BOARD_IN_REPO: 1 or 0), and each CONFIG_KEYS key as SWARMDEV_CFG_<key> and SWARMDEV_SRC_<key>,
# valued as `swarm.sh config` shows them (board_dir and repos_dir resolved). The die file and the fields
# file pass only at the command's own level, as die() and event_fields keep them. It hands over the
# report constants and log paths too, each as SWARMDEV_<its name>: CLAUDE_PROJECTS, AGENTS_LOG,
# EVENTS_LOG, SESSIONS_DIR, FINDINGS_LOG (<project>/.swarm/<FINDINGS_LOG_NAME>), FINDING_REVIEWERS,
# BUILDER_ROLES, AGENT_KINDS, NO_AGENT_STARTS, AGENT_NAME_MAX and GH_CACHE. So too the paths and limits an
# agent start reads: STATE_DIR, PANE_DIR, LEAD_DIR, RESUME_DIR, VERSIONS_DIR, RETIRED_LOG, PANES_PER_TAB,
# HERDR_START_MS, ENV_READY_MS, PROMPT_TIMEOUT_MS, SLOW_PROMPT_TIMEOUT_MS, SETTLE_READS (its default,
# DEFAULT_SETTLE_READS, whatever SETTLE_READS a caller holds), PROMPT_TIMEOUT_SET and AGENT_SHELL, and as
# SWARMDEV_CLAUDE_JSON the .claude.json require_trusted reads, worked out at each run as it does. So too
# the finding kind rule log-finding reads, FINDING_KIND_RE and FINDING_KIND_MAX, and what a story's start
# and review brief read: PROJECT_BRIEF (its path, whether or not the file exists), STARTS_PER_REVIEW and
# CAP_ROUND. So too the constants close and step-up keep in bash: CLOSE_IDLE_SECONDS, CLOSE_CMD_SECONDS,
# CLOSE_IDLE_POLL, CLOSING_DIR, STEP_UP_PARTWAY and STEP_UP_BUSY. So too what restart reads, which bash
# keeps for manual_mark and the release's list read: LEAD_MANUAL and HERDR_LIST_WAIT. Each is empty where bash
# has not set it, which only a test that sources this file alone leaves so. Every name is set on
# each run, empty values included, and any other SWARMDEV_CFG_ or SWARMDEV_SRC_ name is unset, so a
# swarm.sh the binary runs never takes its parent's die file or settings. SWARMDEV_BOARD_PATHS is
# board_paths' lines (bin/lib/merge.sh), which handover reads, empty for a board outside the repo; it is
# unset where board_paths is not defined (a run before merge.sh is sourced, or a test that sources this
# file alone), never a parent's. SWARMDEV_BACKLOG_CONDUCTOR
# (conductor_name backlog) is set only for an entry BINARY_BACKLOG_ENTRIES names, and unset for every
# other, so it never passes on from a parent either. Only swarm.sh calls it: its
# dispatch for a marked command, and a command's bash for a helper entry (require_trusted in
# bin/lib/agents.sh runs _require-trusted). It needs die, board_rel, BOARD_IN_REPO, CONFIG_KEYS and the
# settings, and conductor_name for an entry BINARY_BACKLOG_ENTRIES names. An entry BINARY_RELAY_ENTRIES
# names runs in a background job instead (binary_relay). binary_exec is its form with no subshell.
# It sets its own IFS, as it splits its lists on spaces: under bash 3.2 a caller's
# `IFS=$'\t' read ... <<< "$(binary_run ...)"` keeps the tab for the $( ) too.
binary_run() {
  local bin die_file="" fields_file="" key v n rel backlog="" backlog_set="" IFS=$' \t\n'
  binary_frame "${1-}"
  if [[ " ${BINARY_RELAY_ENTRIES} " == *" ${1-} "* ]]; then binary_relay "${bin}" "$@"; return; fi
  ( binary_frame_exec "${bin}" "$@" )
}

# binary_exec <name> [args] — binary_run with no subshell: the binary replaces the process that runs it,
# swarm.sh's own for dispatch's EXEC_PORTED names (bin/swarm.sh), so a signal to swarm.sh's pid, or to
# its group, reaches the binary alone, and its exit code is swarm.sh's: no bash trap runs after the exec.
# A die before the exec (no binary) still runs the frame's EXIT trap. It never returns. The binary runs
# with argv[0] swarm.sh (BINARY_EXEC_NAME), so ps shows `swarm.sh <name> [args]` as it showed the bash
# run, and the readers that find a running swarm.sh command by its ps line find this one too: _resend-busy
# and _prompt-lines' wait check (internal/noagent's procsIsSwarm), no_agent_busy's wait-pr check, the
# lead's `swarm.sh wait --lead` checks (internal/pidlock's LeadHolder, internal/next's NoWaitCommand) and upgrade's
# (internal/pidlock's UpgradeHolder).
binary_exec() {
  local bin die_file="" fields_file="" key v n rel backlog="" backlog_set="" IFS=$' \t\n'
  binary_frame "${1-}"
  binary_frame_exec -a "${BINARY_EXEC_NAME}" "${bin}" "$@"
}

# BINARY_EXEC_NAME: the argv[0] binary_exec gives the binary: the name every ps reader matches.
BINARY_EXEC_NAME=swarm.sh

# binary_frame <name> — binary_run's and binary_exec's checks, before the binary starts: it sets their
# locals bin (binary_exe's file, or a die with its line), rel, die_file, fields_file, backlog and
# backlog_set, and dies when the backlog conductor's name cannot be worked out.
binary_frame() {
  bin="$(binary_exe 2>&1)" || die "${bin}"
  rel="$(board_rel)"
  for v in ${BINARY_BACKLOG_ENTRIES}; do
    [[ "${1}" == "${v}" ]] || continue
    backlog="$(conductor_name backlog)" || die "binary: could not work out the backlog conductor's name for $1"
    backlog_set=1
  done
  if [[ -n "${DIE_FILE}" && "${BASH_SUBSHELL}" == "${DIE_LEVEL}" ]]; then
    die_file="${DIE_FILE}"
    [[ -z "${EV_FIELDS_FILE}" || "${DIE_FILE}" != "${EV_ERR}" ]] || fields_file="${EV_FIELDS_FILE}"
  fi
}

# binary_frame_exec [-a <argv0>] <binary> <name> [args] — binary_run's frame, exported, then exec <binary>
# <name> [args], with argv[0] <argv0> when -a gives one (binary_exec's swarm.sh), else <binary>.
# It replaces the process it runs in, binary_run's subshell, binary_relay's background job or binary_exec's
# caller, and reads binary_frame's locals (rel, die_file, fields_file, backlog, backlog_set).
binary_frame_exec() {
  local argv0=""
  if [[ "${1-}" == -a ]]; then argv0="$2"; shift 2; fi
  for n in $(compgen -e); do
    case "${n}" in SWARMDEV_CFG_*|SWARMDEV_SRC_*) unset "${n}" ;; esac
  done
  export SWARMDEV_HOME="${SWARM_HOME}" SWARMDEV_PROJECT="${PROJECT_DIR}" SWARMDEV_BOARD="${BOARD}" \
    SWARMDEV_BOARD_REL="${rel}" SWARMDEV_BOARD_IN_REPO="${BOARD_IN_REPO}" \
    SWARMDEV_DIE_FILE="${die_file}" SWARMDEV_FIELDS_FILE="${fields_file}"
  export SWARMDEV_CLAUDE_PROJECTS="${CLAUDE_PROJECTS-}" SWARMDEV_AGENTS_LOG="${AGENTS_LOG-}" \
    SWARMDEV_EVENTS_LOG="${EVENTS_LOG-}" SWARMDEV_SESSIONS_DIR="${SESSIONS_DIR-}" \
    SWARMDEV_FINDINGS_LOG="${FINDINGS_LOG_NAME:+${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}}" \
    SWARMDEV_FINDING_REVIEWERS="${FINDING_REVIEWERS-}" SWARMDEV_BUILDER_ROLES="${BUILDER_ROLES-}" \
    SWARMDEV_AGENT_KINDS="${AGENT_KINDS-}" SWARMDEV_NO_AGENT_STARTS="${NO_AGENT_STARTS-}" \
    SWARMDEV_AGENT_NAME_MAX="${AGENT_NAME_MAX-}" SWARMDEV_GH_CACHE="${GH_CACHE-}"
  export SWARMDEV_STATE_DIR="${STATE_DIR-}" SWARMDEV_PANE_DIR="${PANE_DIR-}" SWARMDEV_LEAD_DIR="${LEAD_DIR-}" \
    SWARMDEV_RESUME_DIR="${RESUME_DIR-}" SWARMDEV_VERSIONS_DIR="${VERSIONS_DIR-}" \
    SWARMDEV_RETIRED_LOG="${RETIRED_LOG-}" SWARMDEV_PANES_PER_TAB="${PANES_PER_TAB-}" \
    SWARMDEV_HERDR_START_MS="${HERDR_START_MS-}" SWARMDEV_ENV_READY_MS="${ENV_READY_MS-}" \
    SWARMDEV_PROMPT_TIMEOUT_MS="${PROMPT_TIMEOUT_MS-}" SWARMDEV_SLOW_PROMPT_TIMEOUT_MS="${SLOW_PROMPT_TIMEOUT_MS-}" \
    SWARMDEV_SETTLE_READS="${DEFAULT_SETTLE_READS-}" SWARMDEV_PROMPT_TIMEOUT_SET="${PROMPT_TIMEOUT_SET-}" \
    SWARMDEV_AGENT_SHELL="${AGENT_SHELL-}" SWARMDEV_CLAUDE_JSON="${CLAUDE_CONFIG_DIR:-${HOME-}}/.claude.json"
  export SWARMDEV_FINDING_KIND_RE="${FINDING_KIND_RE-}" SWARMDEV_FINDING_KIND_MAX="${FINDING_KIND_MAX-}"
  export SWARMDEV_PROJECT_BRIEF="${PROJECT_BRIEF-}" SWARMDEV_STARTS_PER_REVIEW="${STARTS_PER_REVIEW-}" \
    SWARMDEV_CAP_ROUND="${CAP_ROUND-}"
  export SWARMDEV_MERGE_CI_SECONDS="${MERGE_CI_SECONDS-}" SWARMDEV_MERGE_BASE_ROUNDS="${MERGE_BASE_ROUNDS-}"
  export SWARMDEV_CLOSE_IDLE_SECONDS="${CLOSE_IDLE_SECONDS-}" SWARMDEV_CLOSE_CMD_SECONDS="${CLOSE_CMD_SECONDS-}" \
    SWARMDEV_CLOSE_IDLE_POLL="${CLOSE_IDLE_POLL-}" SWARMDEV_CLOSING_DIR="${CLOSING_DIR-}" \
    SWARMDEV_STEP_UP_PARTWAY="${STEP_UP_PARTWAY-}" SWARMDEV_STEP_UP_BUSY="${STEP_UP_BUSY-}"
  export SWARMDEV_LEAD_MANUAL="${LEAD_MANUAL-}" SWARMDEV_HERDR_LIST_WAIT="${HERDR_LIST_WAIT-}"
  unset SWARMDEV_BOARD_PATHS
  if declare -F board_paths > /dev/null; then SWARMDEV_BOARD_PATHS="$(board_paths)"; export SWARMDEV_BOARD_PATHS; fi
  unset SWARMDEV_BACKLOG_CONDUCTOR
  [[ -z "${backlog_set}" ]] || export SWARMDEV_BACKLOG_CONDUCTOR="${backlog}"
  for key in ${CONFIG_KEYS}; do
    # As `swarm.sh config` shows them.
    case "${key}" in board_dir) v=BOARD ;; repos_dir) v=REPOS_DIR ;; *) v="CFG_${key}" ;; esac
    export "SWARMDEV_CFG_${key}=${!v}"
    v="SRC_${key}"; export "SWARMDEV_SRC_${key}=${!v}"
  done
  if [[ -n "${argv0}" ]]; then exec -a "${argv0}" "$@"; fi
  exec "$@"
}

# binary_relay <binary> <name> [args] — binary_frame_exec in the background, stdin kept, while this shell
# waits, each TERM, HUP or INT it gets sent on to the binary; the exit code is the binary's. A trapped
# signal ends bash's wait at once, so it waits again while the binary runs: the exit code is then the
# binary's own, 128+N from its catch. The three traps go back to their defaults after, as dispatch,
# its one caller, sets none.
binary_relay() {
  local pid rc=0
  binary_frame_exec "$@" <&0 &
  pid=$!
  # shellcheck disable=SC2064 # the pid is fixed when each trap is set
  trap "kill -TERM ${pid} 2>/dev/null || true" TERM
  # shellcheck disable=SC2064
  trap "kill -HUP ${pid} 2>/dev/null || true" HUP
  # shellcheck disable=SC2064
  trap "kill -INT ${pid} 2>/dev/null || true" INT
  wait "${pid}" || rc=$?
  while (( rc > 128 )) && kill -0 "${pid}" 2>/dev/null; do rc=0; wait "${pid}" || rc=$?; done
  trap - TERM HUP INT
  return "${rc}"
}

# BINARY_FETCH_TMP: the prefix of the folder binary_fetch downloads into, in the plugin root; the PID of
# the swarm.sh that runs it follows it, so two calls never share one. The folder is on the root's own
# filesystem, so the last step is a rename over <root>/BINARY_BUILD_PATH, and a call started meanwhile
# never runs half a file.
BINARY_FETCH_TMP=.fetch-
# BINARY_REINSTALL: what a stop line of binary_fetch, binary_download or binary_ensure says to do about a
# broken copy. It names PLUGIN, the ID the copy is installed as (plugin_id in bin/swarm.sh), so a copy
# from swarm-dev-pre says swarm-dev@swarm-dev-pre; with PLUGIN unset (binary.sh sourced alone) it names
# swarm-dev@swarm-dev.
BINARY_REINSTALL="reinstall swarm-dev (claude plugin uninstall ${PLUGIN:-swarm-dev@swarm-dev}, then claude plugin install ${PLUGIN:-swarm-dev@swarm-dev})"

# binary_gh_path — PATH with every empty entry and every folder whose name ends /gh-shim taken out, as
# bin/gh-shim/gh skips them when it looks for the real gh, so the download runs no version's shim and
# gh-calls.tsv does not log it. The other folders keep their order. Builtins only, no fork.
binary_gh_path() {
  local rest="${PATH}:" d out=""
  while [[ -n "${rest}" ]]; do
    d="${rest%%:*}"; rest="${rest#*:}"
    [[ -n "${d}" && "${d%/}" != */gh-shim ]] || continue
    out="${out:+${out}:}${d}"
  done
  printf '%s\n' "${out}"
}

# binary_present <root> — whether <root>/BINARY_BUILD_PATH, the binary an earlier call fetched, is there
# to run. swarm.sh asks it on every call in an installed copy.
#   0: it is an executable file, with no quarantine mark on macOS, nor one on the BINARY_SHIM_NAME
#     beside it, when there is one.
#   1: there is no executable file there, and it prints nothing.
#   2: on macOS, binary_quarantined refused either (the mark, or xattr missing or failing), with its one
#     line on stderr. The caller stops: a fetch would download over a marked file the user should look at,
#     and bin/gh-shim/gh, which starts no process before the shim, would run a marked ghshim.
# It tells macOS by $OSTYPE, a builtin, so on Linux it starts no process. On macOS it starts BINARY_XATTR
# once for each of the two that is there, on every call: a mark added after the download, by a plugin
# folder copied through a browser or AirDrop, is caught only there.
binary_present() {
  local f="${1%/}/${BINARY_BUILD_PATH}" shim="${1%/}/${BINARY_SHIM_NAME}" os=""
  [[ -f "${f}" && -x "${f}" ]] || return 1
  [[ "${OSTYPE}" != darwin* ]] || os=darwin
  binary_quarantined "${f}" "${os}" "delete it and run the command again, which downloads and checks a new copy" || return 2
  [[ -f "${shim}" && -x "${shim}" ]] || return 0
  binary_quarantined "${shim}" "${os}" "delete it and run the command again: gh calls then run ${f} in its place" || return 2
}

# binary_is_shim <asset name> — true when a release's asset is the gh shim's binary: the program its name
# gives, up to the first - (scripts/build.sh's <program>-<os>-<arch>), is exactly BINARY_SHIM_NAME.
binary_is_shim() { [[ "${1%%-*}" == "${BINARY_SHIM_NAME}" ]]; }

# binary_fetch_stop <pid> — send TERM to <pid> and to every process under it, the deepest first, as one
# ps listing shows them. binary_fetch's traps call it: gh runs inside a $( ) of binary_download, and the
# subshell's own trap would wait for gh to end before it ran. It runs only on a signal.
binary_fetch_stop() {
  local tree=" $1 " order=("$1") list p pp grew=1 i
  list="$(ps -A -o pid= -o ppid= 2>/dev/null)" || list=""
  while [[ ${grew} == 1 ]]; do
    grew=0
    while read -r p pp; do
      [[ "${tree}" == *" ${pp} "* && "${tree}" != *" ${p} "* ]] || continue   # loose-match: ok whole-number pids, each between spaces
      tree+="${p} "; order+=("${p}"); grew=1
    done <<< "${list}"
  done
  for ((i = ${#order[@]} - 1; i >= 0; i--)); do kill -TERM "${order[i]}" 2>/dev/null || true; done
}

# binary_fetch_steps <root> <version> <dir> — binary_fetch's steps, in its subshell, with the PATH it
# gives: mkdir <dir>; binary_download into it; binary_attest on the asset, with the signer line of
# `scripts/build.sh --list` and <version>; chmod +x; binary_shim_install; mv -f over
# <root>/BINARY_BUILD_PATH. The asset is the one asset name of --list, the gh shim's aside, that is a file
# in <dir>. The swarm binary goes in last: a call cut short before it fetches both again, where one cut
# after it would leave the copy with no ghshim for good. Returns 0, with binary_shim_install's line on
# stderr when it refused the shim, or prints one `binary: ` line on stderr and returns binary_download's
# code for its failures, else 1 (binary_shim_install's line can come before the last mv's). It never
# removes <dir>: the subshell's EXIT trap does.
binary_fetch_steps() {
  local root="$1" version="$2" dir="$3" build="$1/scripts/build.sh" target="$1/${BINARY_BUILD_PATH}"
  local list kind f2 f3 asset="" n_asset=0 signer="" n_signer=0 repo shim="" shim_os="" sums=""
  # -p: the folder is this call's alone, by its PID, and is no lock. One a KILLed call left under the
  # same PID goes first.
  rm -rf "${dir}" 2>/dev/null
  if ! mkdir -p "${dir}" 2>/dev/null; then
    echo "binary: could not make ${dir} to download swarm-dev's binary into: check that ${root} is writable, or set SWARMDEV_BIN to a swarm binary" >&2
    return 1
  fi
  binary_download "${root}" "${version}" "${dir}" || return
  if ! list="$("${BASH}" "${build}" --list 2>/dev/null)"; then
    echo "binary: ${build} --list failed after the download, so the binary's signer is not known and it was not installed: ${BINARY_REINSTALL}" >&2
    return 1
  fi
  while IFS=$'\t' read -r kind f2 f3 _; do
    case "${kind}" in
      asset) [[ "${f3}" =~ ${BINARY_NAME_RE} && -f "${dir}/${f3}" ]] || continue   # loose-match: ok BINARY_NAME_RE is a fixed regex
        if binary_is_shim "${f3}"; then shim="${f3}"; shim_os="${f2%/*}"; continue; fi
        asset="${dir}/${f3}"; n_asset=$((n_asset + 1)) ;;
      checksums) [[ "${f3}" != sha256 ]] || sums="${f2}" ;;   # binary_download refused a --list with other than one
      signer) signer="${f2}"; n_signer=$((n_signer + 1)) ;;
    esac
  done <<< "${list}"
  if [[ "${n_signer}" -ne 1 || -z "${signer}" ]]; then
    echo "binary: ${build} --list has no one signer line, so the binary's build attestation cannot be checked and it was not installed: ${BINARY_REINSTALL}" >&2
    return 1
  fi
  repo="$(binary_repo)"
  if [[ "${n_asset}" -ne 1 ]]; then
    echo "binary: ${dir} holds ${n_asset} of the asset files ${build} --list names, where the download leaves one, so none was installed: run it again, and if it fails the same way report it at https://github.com/${repo}/issues" >&2
    return 1
  fi
  binary_attest "${asset}" "${signer}" "${version}" || return 1
  if ! chmod +x "${asset}" 2>/dev/null; then
    echo "binary: could not make ${asset} executable: check that ${root} is writable, or set SWARMDEV_BIN to a swarm binary" >&2
    return 1
  fi
  if [[ -d "${target}" ]]; then
    echo "binary: ${target} is a folder, so the checked binary cannot be installed there: remove it and run the command again" >&2
    return 1
  fi
  binary_shim_install "${root}" "${version}" "${dir}" "${shim}" "${shim_os}" "${sums}" "${signer}"
  if ! mv -f "${asset}" "${target}" 2>/dev/null; then
    echo "binary: could not move the checked binary to ${target}: check that ${root} is writable, or set SWARMDEV_BIN to a swarm binary" >&2
    return 1
  fi
}

# binary_shim_install <root> <version> <dir> <asset> <os> <sums> <signer> — install the gh shim's binary,
# <dir>/<asset>, as <root>/BINARY_SHIM_NAME, once it passes the swarm binary's checks: its line in
# <dir>/<sums> (binary_sum_check), no quarantine mark (binary_quarantined, for <os>) and its build
# attestation (binary_attest). It always returns 0, as bin/gh-shim/gh runs the swarm binary where there is
# no ghshim. An empty <asset>, a release that holds none, says nothing. A failed check, or a move that
# fails, prints one `binary: ` line on stderr with why. Either way it removes a ghshim that an earlier
# fetch cut short left at <root>, so none stays beside a swarm binary it was not checked with.
binary_shim_install() {
  local root="$1" file="$3/$4" to="$1/${BINARY_SHIM_NAME}" why=""
  if [[ -n "$4" ]]; then
    if why="$({ binary_sum_check "$2" "$3" "$4" "$6" && binary_quarantined "${file}" "$5" "it was not installed" &&
        binary_attest "${file}" "$7" "$2"; } 2>&1)"; then
      if [[ ! -d "${to}" ]] && chmod +x "${file}" 2>/dev/null && mv -f "${file}" "${to}" 2>/dev/null; then return 0; fi
      why="could not move the checked binary to ${to}"
    fi
    echo "binary: the gh shim's binary, $4, was not installed, so gh calls run ${root}/${BINARY_BUILD_PATH} in its place, a few milliseconds slower each (delete ${root}/${BINARY_BUILD_PATH} to fetch both again): ${why#binary: }" >&2
  fi
  rm -f "${to}" 2>/dev/null || true
}

# binary_fetch <root> <version> — download release v<version>'s binaries for this platform, check them,
# and install them as <root>/BINARY_BUILD_PATH and <root>/BINARY_SHIM_NAME. It returns 0, with one
# `binary: ` line on stderr when the second was refused, or prints one `binary: ` line on stderr and
# returns binary_fetch_steps' code.
#   The steps (binary_fetch_steps) run in a background subshell, with PATH from binary_gh_path and the
#     subshell's own EXIT, INT, TERM and HUP trap, which removes their folder, <dir>:
#     <root>/BINARY_FETCH_TMP<pid>.
#   While they run, binary_fetch traps INT, TERM and HUP in the caller's shell: the trap sends TERM to
#     the subshell and every process under it (binary_fetch_stop), so gh ends at once. Then the caller's
#     own traps go back as they were, and the signal is sent again, to the caller's shell, which ends as
#     it would have without the fetch.
#   A KILL leaves <dir>, holding a file that is not executable yet: no call runs it, and the next call
#   fetches again. Two calls at once each use a folder of their own, then rename, so both end with one
#   whole binary and need no lock.
binary_fetch() {
  local root="${1%/}" version="${2:-}" dir saved pid="" sig="" cut=0 rc=0 code
  dir="${root}/${BINARY_FETCH_TMP}$$"
  saved="$(trap -p INT TERM HUP)"
  trap 'sig=INT; cut=1; [[ -z "${pid}" ]] || binary_fetch_stop "${pid}"' INT
  trap 'sig=TERM; cut=1; [[ -z "${pid}" ]] || binary_fetch_stop "${pid}"' TERM
  trap 'sig=HUP; cut=1; [[ -z "${pid}" ]] || binary_fetch_stop "${pid}"' HUP
  (
    trap 'rm -rf "${dir}" 2>/dev/null' EXIT
    trap 'exit 130' INT; trap 'exit 143' TERM; trap 'exit 129' HUP
    PATH="$(binary_gh_path)" binary_fetch_steps "${root}" "${version}" "${dir}"
  ) &
  pid=$!
  [[ -z "${sig}" ]] || binary_fetch_stop "${pid}"   # a signal before $! was known
  wait "${pid}" || rc=$?
  # A trapped signal cuts the wait short (over 128): wait again, for the subshell's own code.
  while [[ ${cut} == 1 && ${rc} -gt 128 ]]; do cut=0; rc=0; wait "${pid}" || rc=$?; done
  trap - INT TERM HUP
  eval "${saved}"
  [[ -n "${sig}" ]] || return "${rc}"
  case "${sig}" in INT) code=130 ;; TERM) code=143 ;; *) code=129 ;; esac
  kill -s "${sig}" "$$"
  return "${code}"   # the caller's own trap took the signal and went on
}

# binary_gh_unfit — print why the gh that binary_fetch would run cannot check a binary's build
# attestation, with what to do, and return 0. It prints nothing and returns 1 when that gh can, or when
# there is none (binary_download then says so). That gh is the first executable file named gh in the
# folders of binary_gh_path, found with builtins and run by its path: bash 3.2's `PATH=x command -v`
# ignores x. It reads the first line of `gh --version`, which must be exactly `gh version X.Y.Z`, with any
# words after it ignored, and compares X.Y.Z with BINARY_GH_MIN by binary_go_older's numeric compare of
# the dotted fields. A line it cannot read counts as too old, and the line says so: the caller then
# builds from source, which runs nothing downloaded.
binary_gh_unfit() {
  local rest d gh="" out="" line have re='^gh version ([0-9]+\.[0-9]+\.[0-9]+)( |$)'
  local fix="so swarm-dev did not download its binary: upgrade gh (https://cli.github.com), or set SWARMDEV_BIN to a swarm binary"
  rest="$(binary_gh_path):"
  while [[ -n "${rest}" && -z "${gh}" ]]; do
    d="${rest%%:*}"; rest="${rest#*:}"
    [[ ! -f "${d}/gh" || ! -x "${d}/gh" ]] || gh="${d}/gh"
  done
  [[ -n "${gh}" ]] || return 1
  out="$("${gh}" --version < /dev/null 2> /dev/null)" || true
  line="${out%%$'\n'*}"; line="${line%$'\r'}"
  if [[ "${line}" =~ ${re} ]]; then   # loose-match: ok re is a fixed regex
    have="${BASH_REMATCH[1]}"
    binary_go_older "${have}" "${BINARY_GH_MIN}" || return 1
    echo "gh ${have} is older than ${BINARY_GH_MIN}, the oldest gh that can check the binary's build attestation, ${fix}"
  else
    echo "gh --version's first line, '${line}', is not 'gh version X.Y.Z', so this gh counts as older than ${BINARY_GH_MIN}, the oldest that can check the binary's build attestation, ${fix}"
  fi
}

# binary_fallback <root> <why> <tmp> — build the binary from the source at <root> with binary_build,
# as the download cannot work here, for <why> (a line with no `binary: `). On success it prints one
# stderr line, `binary: built from source, as <why>`, and returns 0. On binary_build's stop it prints one
# line naming <why>, go.mod's Go version and binary_build's first line, then whatever binary_build
# printed after that line (Go's error), and returns 1. A folder at <root>/BINARY_BUILD_PATH stops it
# before the build, in one line naming <why> and the folder, as binary_fetch_steps refuses one: mv would
# move the build into it. binary_build's stderr goes to <tmp>, a file the caller owns and removes.
binary_fallback() {
  local root="$1" why="$2" tmp="$3" line="" rest="" want target="$1/${BINARY_BUILD_PATH}"
  if [[ -d "${target}" ]]; then
    echo "binary: ${why}; and it could not build from source either: ${target} is a folder, so the build cannot be installed there: remove it and run the command again" >&2
    return 1
  fi
  if binary_build "${root}" 2> "${tmp}"; then
    echo "binary: built from source, as ${why}" >&2
    return 0
  fi
  { IFS= read -r line || true; rest="$(cat)"; } < "${tmp}"
  want="$(binary_go_want "${root}" 2> /dev/null)" || want=""
  line="${line#binary: }"
  echo "binary: ${why}; and it could not build from source either${want:+ (it needs Go ${want} or later, as go.mod names)}: ${line%:}" >&2
  [[ ! "${rest}" =~ [^[:space:]] ]] || printf '%s\n' "${rest}" >&2
  return 1
}

# binary_copy_lists <root> — true when <root>/scripts/build.sh is there and its --list runs. Else it
# prints binary_download's broken-copy line, with the same first two reasons, and returns 1.
# binary_ensure asks it when gh is too old to download, so a broken copy stops whatever the gh.
binary_copy_lists() {
  local build="$1/scripts/build.sh" why=""
  if [[ ! -f "${build}" ]]; then why="${build} is missing"
  elif ! "${BASH}" "${build}" --list > /dev/null 2>&1; then why="${build} --list failed"; fi
  [[ -n "${why}" ]] || return 0
  echo "binary: cannot tell which release files are this copy's binary: ${why}: ${BINARY_REINSTALL}" >&2
  return 1
}

# binary_ensure <root> — make sure the plugin copy at <root> has its binary, and export SWARMDEV_BIN
# naming it, so a ported command, and a helper entry that a command's bash calls, finds it. swarm.sh
# runs it on every call, before it looks for a project; when it fails, version and update exit 0 after it.
#   SWARMDEV_BIN set, even empty: nothing; binary_find runs that file.
#   A source tree (binary_source_tree: a git checkout, or a copy of the source with no .git outside the
#     plugin cache): nothing, and no download; binary_path builds from the tree for a ported command, and
#     rebuilds a binary older than the tree.
#   Otherwise (an installed copy, or a root with no source): binary_present, else, for the version in
#     <root>/.claude-plugin/plugin.json, binary_gh_unfit, then binary_fetch when gh is fit or missing.
#     When binary_gh_unfit answers, binary_copy_lists first: a broken copy stops as binary_fetch's would.
#     The download cannot work here when binary_gh_unfit answers (nothing is downloaded) or
#     binary_fetch returns BINARY_CANNOT, and on nothing else: binary_fallback then builds from source.
#     Any other code of binary_fetch's (a wrong checksum, a failed attestation, a broken copy) stops
#     with binary_fetch's line, whether or not Go is installed.
#     A fetch that worked but refused the gh shim's binary prints binary_shim_install's line and goes on.
#   Then SWARMDEV_BIN=<root>/BINARY_BUILD_PATH, exported. When binary_present refuses the file (its 2: a
#     quarantine mark on macOS) it returns 1 and neither fetches nor builds, so the marked file is neither
#     run nor written over.
# binary_fetch's and binary_build's stderr go through a file of mktemp's in TMPDIR, which it removes; a
# call killed meanwhile leaves it, and a build killed mid-way leaves binary_build's file too.
# With the binary present it starts no process on Linux, and an xattr for each binary on macOS (binary_present). On failure it exports nothing, leaves one `binary: `
# line on stderr (a failed build's with Go's error after it) and returns binary_fetch's code, else 1.
# It never dies, so its caller can go on.
binary_ensure() {
  local root="${1%/}" version why="" rc=0 tmp present=0
  [[ -z "${SWARMDEV_BIN+set}" ]] || return 0
  if [[ -z "${root}" ]]; then echo "binary: binary_ensure was given no plugin root" >&2; return 1; fi
  ! binary_source_tree "${root}" || return 0
  binary_present "${root}" || present=$?
  [[ "${present}" -ne 2 ]] || return 1
  if [[ "${present}" -ne 0 ]]; then
    version="$(plugin_version 2>/dev/null < "${root}/.claude-plugin/plugin.json")" || version=""
    if [[ -z "${version}" ]]; then
      echo "binary: cannot read this copy's version from ${root}/.claude-plugin/plugin.json, so it cannot tell which release's binary to download: ${BINARY_REINSTALL}" >&2
      return 1
    fi
    why="$(binary_gh_unfit)" || why=""
    [[ -z "${why}" ]] || binary_copy_lists "${root}" || return 1
    if ! tmp="$(mktemp "${TMPDIR:-/tmp}/swarm-binary.XXXXXX" 2> /dev/null)" || [[ ! -f "${tmp}" ]]; then
      echo "binary: could not make a file in ${TMPDIR:-/tmp} to hold the download's messages: check that it is writable, or set SWARMDEV_BIN to a swarm binary" >&2
      return 1
    fi
    if [[ -n "${why}" ]]; then
      rc="${BINARY_CANNOT}"
    else
      binary_fetch "${root}" "${version}" 2> "${tmp}" || rc=$?
      if [[ "${rc}" -eq "${BINARY_CANNOT}" ]]; then IFS= read -r why < "${tmp}" || true; why="${why#binary: }"; fi
    fi
    if [[ "${rc}" -eq "${BINARY_CANNOT}" ]]; then
      rc=0; binary_fallback "${root}" "${why}" "${tmp}" || rc=1
    elif [[ -s "${tmp}" ]]; then
      cat "${tmp}" >&2   # why it failed, or why it went on with no ghshim
    fi
    rm -f "${tmp}"
    [[ "${rc}" -eq 0 ]] || return "${rc}"
  fi
  export SWARMDEV_BIN="${root}/${BINARY_BUILD_PATH}"
}

# binary_repo — the GitHub repository whose releases hold the swarm binaries, as <owner>/<repo>.
binary_repo() { printf '%s\n' ashourixyz/swarm-dev; }

# BINARY_CANNOT: binary_download's return code when the download cannot work here: this platform has no
# release binary, gh is not on PATH, or gh release download failed (no network, no login, no such
# release). Its caller builds from source on it and on nothing else. Every other failure returns 1: a
# broken install, or a download that failed its check, which a build from source must not hide.
BINARY_CANNOT=3
# BINARY_NAME_RE: an asset or checksum file name binary_download takes from scripts/build.sh --list.
# gh's --pattern is a glob, so a name with *, ? or [ could fetch more than one file, and a / could name
# a file outside the folder.
BINARY_NAME_RE='^[A-Za-z0-9][A-Za-z0-9._-]*$'
# BINARY_SUM_RE: a checksum file's line in sha256sum's format: the hex sum, a space, then a space (text
# mode) or a * (binary mode), then the file's name.
BINARY_SUM_RE='^([^ ]+) [ *](.*)$'

# binary_sum_check <version> <dir> <asset> <sums> — return 0 when the SHA-256 of <dir>/<asset> is the one
# that <dir>/<sums>, release v<version>'s checksum file, gives it: the one line whose name field is exactly
# <asset>. No such line, two of them, another sum, or no program to take the sum with prints one
# `binary: ` line on stderr and returns 1.
binary_sum_check() {
  local version="$1" file="$2/$3" asset="$3" sums="$4" line got="" want="" n=0 sum_cmd=() report
  report="run it again, and if it fails the same way report it at https://github.com/$(binary_repo)/issues"
  if command -v sha256sum >/dev/null 2>&1; then sum_cmd=(sha256sum)
  elif command -v shasum >/dev/null 2>&1; then sum_cmd=(shasum -a 256); fi
  [[ ${#sum_cmd[@]} -eq 0 ]] || got="$("${sum_cmd[@]}" "${file}" 2>/dev/null)" || got=""
  got="${got%% *}"
  if ! [[ "${got}" =~ ^[0-9a-f]{64}$ ]]; then
    echo "binary: could not take the SHA-256 of ${file} (no sha256sum or shasum on PATH, or it failed), so the download cannot be checked: install coreutils, or set SWARMDEV_BIN to a swarm binary" >&2
    return 1
  fi
  while IFS= read -r line || [[ -n "${line}" ]]; do
    [[ "${line}" =~ ${BINARY_SUM_RE} ]] || continue   # loose-match: ok BINARY_SUM_RE is a fixed regex
    [[ "${BASH_REMATCH[2]}" == "${asset}" ]] || continue
    n=$((n + 1)); want="${BASH_REMATCH[1]}"
  done < "$2/${sums}"
  if [[ "${n}" -eq 0 ]]; then
    echo "binary: v${version}'s ${sums} has no line naming ${asset}, so the download cannot be checked: ${report}" >&2; return 1
  elif [[ "${n}" -gt 1 ]]; then
    echo "binary: v${version}'s ${sums} names ${asset} on ${n} lines, so the download cannot be checked: ${report}" >&2; return 1
  elif [[ "${got}" != "${want}" ]]; then
    echo "binary: the SHA-256 of v${version}'s ${asset} does not match its line in ${sums}: ${report}" >&2; return 1
  fi
}

# binary_download <root> <version> <dir> — download release v<version>'s swarm binary for this platform,
# and its checksum file, from github.com/<binary_repo> into <dir>, an existing folder, and check the
# binary's SHA-256. The same call asks for the gh shim's binary for this platform, when --list names one:
# it is left in <dir> unchecked, for binary_shim_install, and a release that lacks it is no failure, as gh
# fails only when no pattern matches. On success it prints nothing and returns 0, with the files in <dir>;
# it does not make the binary executable or move it. On failure it prints one `binary: ` line on stderr that says
# what failed and what to do, and returns BINARY_CANNOT or 1 (BINARY_CANNOT's comment says which). A
# failed check can leave the files in <dir>, and the caller removes <dir>.
#   The names: the asset lines for this platform, one for swarm and one for the shim (binary_is_shim), and
#     the checksums line of `scripts/build.sh --list` under <root>, the release contract. No copy of them
#     is kept here.
#   The platform: uname -s and uname -m, as --list's <os>/<arch>: Darwin darwin, Linux linux, x86_64
#     amd64, arm64 and aarch64 arm64. Any other value is looked up as it is.
#   gh: from PATH, with the host named in --repo, so GH_HOST never sends the call to another host. Of
#     gh's output, only its first non-empty stderr line is ever shown.
#   The check: binary_sum_check.
#   The mark: then binary_quarantined, with the os it mapped from uname -s, so on darwin a quarantine
#     mark on the asset, or an xattr that is missing or fails, gives its line and returns 1, never
#     BINARY_CANNOT.
# It writes only inside <dir>, and runs no python3 or curl.
binary_download() {
  local root="${1:-}" version="${2:-}" dir="${3:-}" build list s m os arch kind f2 f3 why=""
  local asset="" n_asset=0 n_all=0 shim="" n_shim=0 sums="" n_sums=0 repo report err line file want=()
  local fix="${BINARY_REINSTALL}"
  if [[ -z "${root}" || -z "${version}" || ! -d "${dir}" ]]; then
    echo "binary: binary_download needs a plugin root, a version and an existing folder; it got '${root}' '${version}' '${dir}'" >&2
    return 1
  fi
  root="${root%/}"; build="${root}/scripts/build.sh"
  if [[ ! -f "${build}" ]]; then
    why="${build} is missing"
  elif ! list="$("${BASH}" "${build}" --list 2>/dev/null)"; then
    why="${build} --list failed"
  fi
  if [[ -n "${why}" ]]; then
    echo "binary: cannot tell which release files are this copy's binary: ${why}: ${fix}" >&2; return 1
  fi
  s="$(uname -s)"; m="$(uname -m)"
  case "${s}" in Darwin) os=darwin ;; Linux) os=linux ;; *) os="${s}" ;; esac
  case "${m}" in x86_64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;; *) arch="${m}" ;; esac
  while IFS=$'\t' read -r kind f2 f3 _; do
    case "${kind}" in
      asset) n_all=$((n_all + 1))
        [[ "${f2}" == "${os}/${arch}" ]] || continue
        if binary_is_shim "${f3}"; then shim="${f3}"; n_shim=$((n_shim + 1)); continue; fi
        asset="${f3}"; n_asset=$((n_asset + 1)) ;;
      checksums) [[ "${f3}" == sha256 ]] || continue
        sums="${f2}"; n_sums=$((n_sums + 1)) ;;
    esac
  done <<< "${list}"
  if [[ "${n_sums}" -ne 1 ]]; then why="${build} --list has no one sha256 checksums line"
  elif [[ "${n_all}" -eq 0 ]]; then why="${build} --list has no asset line"
  elif [[ "${n_asset}" -gt 1 ]]; then why="${build} --list has ${n_asset} asset lines for ${os}/${arch}"
  elif [[ "${n_shim}" -gt 1 ]]; then why="${build} --list has ${n_shim} ${BINARY_SHIM_NAME} asset lines for ${os}/${arch}"
  elif ! [[ "${sums}" =~ ${BINARY_NAME_RE} ]]; then why="${build} --list names '${sums}', which is not a plain file name"   # loose-match: ok BINARY_NAME_RE is a fixed regex
  elif [[ "${n_asset}" -eq 1 ]] && ! [[ "${asset}" =~ ${BINARY_NAME_RE} ]]; then   # loose-match: ok BINARY_NAME_RE is a fixed regex
    why="${build} --list names '${asset}', which is not a plain file name"
  elif [[ "${n_shim}" -eq 1 ]] && ! [[ "${shim}" =~ ${BINARY_NAME_RE} ]]; then   # loose-match: ok BINARY_NAME_RE is a fixed regex
    why="${build} --list names '${shim}', which is not a plain file name"
  fi
  if [[ -n "${why}" ]]; then
    echo "binary: cannot tell which release files are this copy's binary: ${why}: ${fix}" >&2; return 1
  fi
  if [[ "${n_asset}" -eq 0 ]]; then
    echo "binary: swarm-dev publishes no binary for ${os}/${arch} (uname: ${s} ${m}): set SWARMDEV_BIN to a swarm binary built for it (go build ./cmd/swarm)" >&2
    return "${BINARY_CANNOT}"
  fi
  if ! command -v gh >/dev/null 2>&1; then
    echo "binary: gh is not on PATH, so swarm-dev cannot download its binary: install the GitHub CLI (https://cli.github.com) and run gh auth login, or set SWARMDEV_BIN to a swarm binary" >&2
    return "${BINARY_CANNOT}"
  fi
  repo="$(binary_repo)"
  report="run it again, and if it fails the same way report it at https://github.com/${repo}/issues"
  want=(--pattern "${asset}" --pattern "${sums}")
  [[ -z "${shim}" ]] || want+=(--pattern "${shim}")
  if ! err="$(gh release download "v${version}" --repo "github.com/${repo}" "${want[@]}" \
      --dir "${dir}" 2>&1 > /dev/null < /dev/null)"; then
    while IFS= read -r line; do [[ "${line}" =~ [^[:space:]] ]] && break; line=""; done <<< "${err}"
    echo "binary: gh release download v${version} --repo github.com/${repo} failed: '${line%$'\r'}': fix what gh says and run again, or set SWARMDEV_BIN to a swarm binary" >&2
    return "${BINARY_CANNOT}"
  fi
  file="${dir}/${asset}"
  if [[ ! -f "${file}" || ! -f "${dir}/${sums}" ]]; then
    echo "binary: gh release download v${version} left no ${asset} and ${sums} in ${dir}: ${report}" >&2; return 1
  fi
  binary_sum_check "${version}" "${dir}" "${asset}" "${sums}" || return 1
  binary_quarantined "${file}" "${os}" "it was not installed: ${report}" || return 1
}

# BINARY_XATTR: the xattr binary_quarantined runs on macOS, named by its absolute path and never looked
# up on PATH, where any folder ahead of /usr/bin could answer for it. A test sets it after sourcing.
BINARY_XATTR=/usr/bin/xattr
# BINARY_QUARANTINE: the extended attribute macOS sets on a file that a browser, AirDrop or a mail app
# wrote, which Gatekeeper checks before the file first runs.
BINARY_QUARANTINE=com.apple.quarantine

# binary_quarantined <file> <os> <fix> — return 0 when <file> carries no macOS quarantine mark. <os> is
# the platform as binary_download maps uname -s: only on darwin does it look, by running
# `BINARY_XATTR <file>`, which lists <file>'s extended attributes one name a line, the one process it
# starts. On any other <os> it starts nothing and returns 0. On darwin it prints one `binary: ` line on
# stderr and returns 1, with no fallback, so the caller neither installs nor runs <file>:
#   a listed name is exactly BINARY_QUARANTINE: the line says <file> carries the mark, then <fix>, what
#     the caller says to do;
#   BINARY_XATTR is not an executable file, or it exits non-zero (it could not read <file>): the mark
#     cannot be checked, so it fails closed.
# It lists the names rather than asking for the one attribute (xattr -p), because -p exits 1 both when
# the attribute is absent and when it cannot read the file, so a failed read would pass as no mark.
binary_quarantined() {
  local file="$1" os="$2" fix="$3" names name
  [[ "${os}" == darwin ]] || return 0
  if [[ ! -f "${BINARY_XATTR}" || ! -x "${BINARY_XATTR}" ]]; then
    echo "binary: ${BINARY_XATTR} is not an executable file, so whether ${file} carries macOS's quarantine mark cannot be checked, and swarm.sh did not run it: check that macOS's xattr is at ${BINARY_XATTR}, or set SWARMDEV_BIN to a swarm binary" >&2
    return 1
  fi
  if ! names="$("${BINARY_XATTR}" "${file}" </dev/null 2>/dev/null)"; then
    echo "binary: ${BINARY_XATTR} could not list the extended attributes of ${file}, so whether it carries macOS's quarantine mark cannot be checked, and swarm.sh did not run it: ${fix}" >&2
    return 1
  fi
  while IFS= read -r name; do
    [[ "${name}" != "${BINARY_QUARANTINE}" ]] && continue
    echo "binary: ${file} carries macOS's quarantine mark (${BINARY_QUARANTINE}), so swarm.sh did not run it: ${fix}" >&2
    return 1
  done <<< "${names}"
  return 0
}
