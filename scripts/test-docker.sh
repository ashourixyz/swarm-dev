#!/usr/bin/env bash
# test-docker.sh — make test-docker's runner: make test inside a Linux container, built like CI's
# test-shard job, for a machine where make test runs many times slower than CI does.
# It takes TESTS, JOBS and SHARD from its environment (make puts a command-line variable there) and hands
# each one that is set to the container's make test; JOBS defaults to CPUS, below, not to this machine's
# CPUs. The image is Ubuntu and Go as .github/workflows/ci.yml's test-shard job names them (ci_tools,
# below), plus the tools the tests call, and it runs as a user who is not root, as CI's runner does.
# The checkout this script belongs to is mounted read-only, and so is its git common dir when it has one;
# the one volume it writes is docker's own, for Go's build cache.
# Inside, the container copies the checkout and the git refs it needs into a directory of its own, and
# runs make test there. Of a git checkout it copies only the files this script lists (xfer, below): the
# tracked ones still there and the untracked ones git does not ignore, so an ignored file (a .env, the
# .swarm logs) never reaches the container. So the run
# writes nothing into the checkout: its output, the per-file logs of the files that fail and the
# summary, comes to this terminal as make test's does. Its test-runs.tsv and events.tsv lines land where
# make test's do (scripts/test.sh: TEST_RUNS_LOG, else the main checkout's .swarm/test-runs.tsv, with
# events.tsv beside it): the container writes them into a temporary directory outside the checkout,
# and this script appends them there once the container has stopped. It takes no slot under the
# machine-wide cap in ~/.swarm/test-cap, which only scripts/test.sh reads: a container's PIDs mean
# nothing to the host's slots. Its load is held to CPUS instead.
# Under codex it refuses before anything else, as scripts/test.sh does, which the container could not see.
# With no docker on PATH, or a docker whose daemon does not answer, it prints one line saying so and exits
# 1 before anything runs; it never falls back to a run on this machine. It exits with the container's
# make test status otherwise. When it ends, an interrupt or a TERM to its PID included, it stops the
# container (TERM, so its make test writes its end line, then KILL after STOP_SECONDS) and removes it by
# name, since a killed docker run client leaves its container running.
# scripts/test.sh runs this too, in place of its own run, when the slow-machine check says docker; the
# container's scripts/test.sh sees SWARM_IN_DOCKER and skips that check.
# The container runs on this machine's own CPU type (arm64 on an Apple Silicon Mac), where CI's runner
# is amd64: an emulated amd64 run would lose the speed this is for.
set -euo pipefail

for v in CODEX_SANDBOX CODEX_THREAD_ID; do
  [[ -z "${!v+x}" ]] || { echo "test-docker: refused under codex (${v} is set): the suite does not run in a codex session; run make test-docker outside codex" >&2; exit 1; }
done
if ! command -v docker > /dev/null 2>&1; then
  echo "test-docker: docker is not on PATH, so nothing ran: install Docker (Docker Desktop on a Mac), or run make test on this machine" >&2
  exit 1
fi
if ! docker info > /dev/null 2>&1; then
  echo "test-docker: docker is on PATH but its daemon does not answer (docker info failed), so nothing ran: start Docker Desktop, or run make test on this machine" >&2
  exit 1
fi

tree="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
CI_FILE=.github/workflows/ci.yml
CI_JOB=test-shard
# The Ubuntu that runs-on: ubuntu-latest gives: the "Image: ubuntu-26.04" line a test-shard job's log
# printed on 2026-12-06. GitHub moves ubuntu-latest now and then; a job log's "Set up job" step names it.
UBUNTU_LATEST=26.04
# The CPUs a GitHub-hosted Linux runner has for a public repository, and the cap on load a builder may
# put on its machine: the container gets that many, and make test's JOBS defaults to it.
CPUS=4
IMAGE_REPO=swarm-dev-test
STOP_SECONDS=10   # how long a stopped container's make test has to end before docker KILLs it

# ci_tools — print "<ubuntu> <go>", the Ubuntu and Go versions the test-shard job in ci.yml names: its
# runs-on, and its setup-go step's go-version, or else the go line of the file its go-version-file names,
# as setup-go reads them. It reads the job's lines only, from "  test-shard:" to the next job, and fails
# with one line on stderr on a value it cannot turn into an image.
ci_tools() {
  local line key val in_job="" runs_on="" go_version="" go_file="" ubuntu go
  [[ -f "${tree}/${CI_FILE}" ]] || { echo "test-docker: no ${CI_FILE} in ${tree}, so the image has no Ubuntu or Go to follow" >&2; return 1; }
  while IFS= read -r line || [[ -n "${line}" ]]; do
    if [[ "${line%%#*}" =~ ^\ \ ([^\ ]+):\ *$ && "${BASH_REMATCH[1]}" == "${CI_JOB}" ]]; then in_job=1; continue; fi
    [[ -n "${in_job}" ]] || continue
    [[ ! "${line}" =~ ^\ \ [^\ #] ]] || break   # the next job
    [[ "${line}" =~ ^[\ -]*([a-z-]+):\ *(.*)$ ]] || continue
    key="${BASH_REMATCH[1]}" val="${BASH_REMATCH[2]%%#*}"
    val="${val%"${val##*[! ]}"}"   # trailing spaces
    val="${val#[\"\']}" && val="${val%[\"\']}"
    case "${key}" in
      runs-on) [[ -n "${runs_on}" ]] || runs_on="${val}" ;;
      go-version) [[ -n "${go_version}" ]] || go_version="${val}" ;;
      go-version-file) [[ -n "${go_file}" ]] || go_file="${val}" ;;
    esac
  done < "${tree}/${CI_FILE}"
  case "${runs_on}" in
    ubuntu-latest) ubuntu="${UBUNTU_LATEST}" ;;
    ubuntu-[0-9][0-9].[0-9][0-9]) ubuntu="${runs_on#ubuntu-}" ;;
    *) echo "test-docker: ${CI_FILE}'s ${CI_JOB} job runs on '${runs_on}', which names no Ubuntu image" >&2; return 1 ;;
  esac
  # setup-go takes go-version over go-version-file when a step has both.
  go="${go_version}"
  if [[ -z "${go}" && -n "${go_file}" ]]; then
    [[ -f "${tree}/${go_file}" ]] || { echo "test-docker: ${CI_FILE}'s ${CI_JOB} job reads Go from ${go_file}, which is not in ${tree}" >&2; return 1; }
    while IFS= read -r line || [[ -n "${line}" ]]; do
      if [[ "${line}" =~ ^go\ +([^\ ]+) ]]; then go="${BASH_REMATCH[1]}"; break; fi
    done < "${tree}/${go_file}"
  fi
  if ! [[ "${go}" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; then
    echo "test-docker: ${CI_FILE}'s ${CI_JOB} job names Go '${go}' (go-version '${go_version}', go-version-file '${go_file}'), which is no Go release this can fetch" >&2
    return 1
  fi
  echo "${ubuntu} ${go}"
}

tools="$(ci_tools)" || exit 1
ubuntu="${tools% *}" go="${tools#* }"
image="${IMAGE_REPO}:ubuntu${ubuntu}-go${go}"

name="${IMAGE_REPO}-$$"
# merge_logs — append the container's runs log and events.tsv lines, in logs, to the host's.
# shellcheck disable=SC2329 # invoked by remove
merge_logs() {
  [[ -n "${logs}" ]] || return 0
  if [[ -s "${logs}/test-runs.tsv" || -s "${logs}/events.tsv" ]] && mkdir -p "$(dirname "${runs_log}")"; then
    [[ ! -s "${logs}/test-runs.tsv" ]] || cat "${logs}/test-runs.tsv" >> "${runs_log}" || true
    [[ ! -s "${logs}/events.tsv" ]] || cat "${logs}/events.tsv" >> "$(dirname "${runs_log}")/events.tsv" || true
  fi
}
# remove — stop and remove the container, end the docker client (the build's or the run's), merge the
# logs, then remove xfer. The traps are set before the build, so a TERM during it ends the build too.
# shellcheck disable=SC2329 # invoked by the traps
remove() {
  docker stop --time "${STOP_SECONDS}" "${name}" > /dev/null 2>&1 || true
  docker rm -f "${name}" > /dev/null 2>&1 || true
  [[ -z "${client:-}" ]] || { kill "${client}" 2> /dev/null; wait "${client}" 2> /dev/null; } || true
  merge_logs
  [[ -z "${xfer}" ]] || rm -rf "${xfer}"
}
client="" xfer="" logs=""
trap remove EXIT
trap 'exit 130' INT
trap 'exit 129' HUP
trap 'exit 143' TERM

# The image: Go from the official golang image, the tools the tests call from Ubuntu's own packages,
# and a user named runner, as CI's is. GOTOOLCHAIN=local keeps go from fetching another toolchain, as
# setup-go does. The std build warms the build cache, so each run's go build of ./cmd/swarm is quicker.
echo "test-docker: building ${image}, Ubuntu ${ubuntu} and Go ${go} as ${CI_FILE}'s ${CI_JOB} job names them"
# The client runs in the background and this waits for it, as for the run below.
docker build --quiet --tag "${image}" --build-arg "UBUNTU=${ubuntu}" --build-arg "GO_VERSION=${go}" - > /dev/null <<'DOCKERFILE' &
ARG UBUNTU
ARG GO_VERSION
FROM golang:${GO_VERSION} AS go
FROM ubuntu:${UBUNTU}
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
    bash bc bsdextrautils ca-certificates curl file git gnupg jq lsof make netcat-openbsd \
    openssh-client patch perl procps psmisc python3 rsync shellcheck \
 && rm -rf /var/lib/apt/lists/*
COPY --from=go /usr/local/go /usr/local/go
ENV PATH=/usr/local/go/bin:${PATH} GOTOOLCHAIN=local LANG=C.UTF-8
RUN useradd --create-home --shell /bin/bash runner
USER runner
WORKDIR /home/runner
RUN go build std
DOCKERFILE
client=$!
rc=0
wait "${client}" || rc=$?
client=""
if [[ ${rc} -ne 0 ]]; then
  echo "test-docker: docker build of ${image} failed (exit ${rc}), so nothing ran" >&2
  exit 1
fi

make_args=(test "JOBS=${JOBS:-${CPUS}}")
[[ -z "${TESTS+x}" ]] || make_args+=("TESTS=${TESTS}")
[[ -z "${SHARD+x}" ]] || make_args+=("SHARD=${SHARD}")


# Go's build cache lives in a docker volume of its own, kept between runs, so a run's go build of
# ./cmd/swarm compiles only what changed; the volume is docker's, not the checkout's.
# SWARM_IN_DOCKER tells the container's scripts/test.sh it runs inside: it skips the slow-machine check, so
# a run sent here is never sent to docker again.
run_args=(run --rm --init --name "${name}" --label "${IMAGE_REPO}=1" --cpus "${CPUS}" --volume "${tree}:/src:ro"
  --volume "${IMAGE_REPO}-gocache:/home/runner/.cache/go-build" --env SWARM_IN_DOCKER=1)
# The git the copy needs, from the checkout's common dir: the commit and branch checked out here, every
# origin branch and tag, and origin's URL, so a test that reads git (origin/main, the branch) sees what it
# would see here. The copy borrows the objects through git's alternates, reading them in place.
common=""
if common="$(git -C "${tree}" rev-parse --path-format=absolute --git-common-dir 2> /dev/null)" \
  && head="$(git -C "${tree}" rev-parse --verify -q HEAD)"; then
  origin="$(git -C "${tree}" remote get-url origin 2> /dev/null || true)"
  origin="${origin/:\/\/*@/://}"   # never a user or token in a URL, which docker run's arguments show
  run_args+=(--volume "${common}:/git:ro" --env "TEST_DOCKER_HEAD=${head}"
    --env "TEST_DOCKER_BRANCH=$(git -C "${tree}" symbolic-ref --short -q HEAD || true)"
    --env "TEST_DOCKER_ORIGIN=${origin}")
else
  common=""
fi

# xfer: a directory outside the checkout, mounted at /xfer, removed when the run ends. It holds files,
# the NUL-separated list of what the container copies from a git checkout (TEST_DOCKER_LIST names it), and logs, where the
# container's runs log and events.tsv go, which merge_logs appends to the host's.
# The container's runner need not have this machine's uid (docker on Linux keeps a mount's owner), so
# it may read xfer and the list, and write logs.
xfer="$(mktemp -d)"
mkdir "${xfer}/logs"
chmod 0755 "${xfer}"
chmod 0777 "${xfer}/logs"
run_args+=(--volume "${xfer}:/xfer")
if [[ -n "${common}" ]]; then
  git -C "${tree}" ls-files -z --cached --others --exclude-standard | while IFS= read -r -d '' f; do
    [[ ! -e "${tree}/${f}" && ! -L "${tree}/${f}" ]] || printf '%s\0' "${f}"
  done > "${xfer}/files"
  chmod 0644 "${xfer}/files"
  run_args+=(--env TEST_DOCKER_LIST=/xfer/files)
fi
# The runs log, as scripts/test.sh finds it: TEST_RUNS_LOG when it is set (empty: none), else the main
# checkout's .swarm/test-runs.tsv.
runs_log="${TEST_RUNS_LOG-}"
if [[ -z "${TEST_RUNS_LOG+x}" && -n "${common}" ]]; then runs_log="$(dirname "${common}")/.swarm/test-runs.tsv"; fi
if [[ -n "${runs_log}" ]]; then
  logs="${xfer}/logs"
  run_args+=(--env TEST_RUNS_LOG=/xfer/logs/test-runs.tsv)
fi

# What runs inside: the copy, then make test in it. CI checks out into the same path.
# shellcheck disable=SC2016 # expanded by the container's bash
inner='set -euo pipefail
dst=/home/runner/work/swarm-dev/swarm-dev
mkdir -p "${dst}"
if [[ -d /git ]]; then
  git init -q "${dst}"
  echo /git/objects > "${dst}/.git/objects/info/alternates"
  git -c safe.directory=/git -C /git for-each-ref --format="create %(refname) %(objectname)" refs/remotes/origin refs/tags \
    | git -C "${dst}" update-ref --stdin
  [[ -z "${TEST_DOCKER_ORIGIN}" ]] || git -C "${dst}" remote add origin "${TEST_DOCKER_ORIGIN}"
  if [[ -n "${TEST_DOCKER_BRANCH}" ]]; then
    git -C "${dst}" update-ref "refs/heads/${TEST_DOCKER_BRANCH}" "${TEST_DOCKER_HEAD}"
    git -C "${dst}" symbolic-ref HEAD "refs/heads/${TEST_DOCKER_BRANCH}"
  else
    git -C "${dst}" update-ref --no-deref HEAD "${TEST_DOCKER_HEAD}"
  fi
  git -C "${dst}" read-tree HEAD
fi
# With a list it copies the list or fails; it never falls back to the whole tree, ignored files and all.
if [[ -n "${TEST_DOCKER_LIST:-}" ]]; then
  tar -c -f - -C /src --null --no-recursion --files-from="${TEST_DOCKER_LIST}" | tar -C "${dst}" -xf -
else
  tar -C /src --exclude=./.git -cf - . | tar -C "${dst}" -xf -
fi
cd "${dst}"
exec make "$@"'

echo "test-docker: make ${make_args[*]}, in ${name} (${CPUS} CPUs)"
# The client runs in the background and this waits for it: bash holds a trap until a foreground
# command ends, so a TERM to this script's PID would otherwise leave the container running to its end.
rc=0
docker "${run_args[@]}" "${image}" bash -c "${inner}" test-docker "${make_args[@]}" &
client=$!
wait "${client}" || rc=$?
client=""
exit "${rc}"
