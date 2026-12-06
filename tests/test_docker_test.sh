#!/usr/bin/env bash
# test_docker_test.sh — make test-docker and scripts/test-docker.sh, its runner, in a copy of the files they
# read (the Makefile, the script and ci.yml, and a go.mod of the test's own), with docker replaced by a
# stub that logs its calls and starts no container. With no docker on PATH, or a docker whose daemon does
# not answer, make test-docker prints one line naming it and fails, building and running nothing. The image
# follows ci.yml's test-shard job: its runs-on gives the Ubuntu, its setup-go go-version, or else the go
# line of its go-version-file, gives the Go, and a change to either reaches the build; another job's Go does
# not. The run hands make test the TESTS, JOBS and SHARD it was given (JOBS 4 when none), mounts every
# path read-only, copies only the tracked files still there and the untracked ones git does not ignore,
# gets 4 CPUs, removes its container by name and exits with the container's status.
# The container's test-runs.tsv and events.tsv lines are appended where make test's go (TEST_RUNS_LOG, or
# the main checkout's .swarm), and the directory they came through is removed. A TERM to the runner's PID
# stops and removes the container at once, not when the container's make test ends, and one during the
# image build ends the build. The directory the list and logs go through is readable by another uid. Under codex it
# refuses in one line, before it asks docker anything.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'stop_test_group; rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
export HOME="${tmp}/home"   # a run's ~/.swarm under the test's own root, never the real one
mkdir -p "${HOME}"
unset TESTS JOBS SHARD
export TEST_RUNS_LOG=""   # no runs log, as under make test, but where a case sets one
fails=0

check() { # <name> <got> <want>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else printf 'FAIL %s\n  got:  %s\n  want: %s\n' "$1" "$2" "$3"; fails=$((fails + 1)); fi
}

# The tree, a git checkout, so the run mounts its git common dir too.
T="${tmp}/tree"
mkdir -p "${T}/scripts" "${T}/.github/workflows"
cp "${REPO}/Makefile" "${T}/"
cp "${REPO}/scripts/test-docker.sh" "${T}/scripts/"
cp "${REPO}/.github/workflows/ci.yml" "${T}/.github/workflows/"
printf 'module example.com/x\n\ngo 1.31.4\n' > "${T}/go.mod"
printf 'secret.env\n' > "${T}/.gitignore"
echo gone > "${T}/gone.txt"
# Another job's Go, which must not reach the image: the shellcheck job comes before test-shard.
perl -0pi -e 's/(\n  shellcheck:\n.*?)go-version-file: go\.mod/${1}go-version: 1.0.0/s' "${T}/.github/workflows/ci.yml"
check "the fixture's shellcheck job names Go 1.0.0" "$(grep -c '^ *go-version: 1\.0\.0$' "${T}/.github/workflows/ci.yml")" 1
git -C "${T}" init -q
git -C "${T}" add -A
git -C "${T}" -c user.name=t -c user.email=t@example.com -c commit.gpgsign=false commit -qm fixture
rm "${T}/gone.txt"   # tracked, then deleted
echo ignored > "${T}/secret.env"
echo untracked > "${T}/notes.txt"
T_REAL="$(cd "${T}" && pwd -P)"
COMMON="$(git -C "${T_REAL}" rev-parse --path-format=absolute --git-common-dir)"

# The stub docker. Each call appends a line to DOCKER_LOG; a run also writes its arguments one a line to
# DOCKER_LOG.run, the script after -c as <script>, copies the file list in the directory mounted at /xfer
# to DOCKER_LOG.files, writes a line to its logs/test-runs.tsv and logs/events.tsv, sleeps DOCKER_RUN_SLEEP seconds and exits DOCKER_RUN_RC.
# DOCKER_INFO_RC is info's status.
mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/docker" <<'STUB'
#!/usr/bin/env bash
case "$1" in
  info) echo info >> "${DOCKER_LOG}"; exit "${DOCKER_INFO_RC:-0}" ;;
  build)
    echo "build ${*:2}" >> "${DOCKER_LOG}"; cat > /dev/null
    echo "$$" > "${DOCKER_LOG}.buildpid"
    [[ -z "${DOCKER_BUILD_SLEEP:-}" ]] || exec sleep "${DOCKER_BUILD_SLEEP}" ;;
  run)
    echo run >> "${DOCKER_LOG}"
    : > "${DOCKER_LOG}.run"
    prev=""
    for a in "${@:2}"; do
      if [[ "${prev}" == -c ]]; then echo "<script>"; else printf '%s\n' "${a}"; fi
      prev="${a}"
    done >> "${DOCKER_LOG}.run"
    for a in "${@:2}"; do
      [[ "${a}" == *:/xfer ]] || continue
      x="${a%:/xfer}"
      [[ ! -f "${x}/files" ]] || cp "${x}/files" "${DOCKER_LOG}.files"
      perl -e 'printf "%o %o %o\n", map { (stat)[2] & 0777 } @ARGV' "${x}" "${x}/files" "${x}/logs" > "${DOCKER_LOG}.modes"
      echo container-run >> "${x}/logs/test-runs.tsv"
      echo container-event >> "${x}/logs/events.tsv"
    done
    [[ -z "${DOCKER_RUN_SLEEP:-}" ]] || exec sleep "${DOCKER_RUN_SLEEP}"
    exit "${DOCKER_RUN_RC:-0}" ;;
  *) echo "$*" >> "${DOCKER_LOG}" ;;
esac
STUB
chmod +x "${tmp}/bin/docker"
export DOCKER_LOG="${tmp}/docker.log"
unset DOCKER_INFO_RC DOCKER_RUN_RC DOCKER_RUN_SLEEP DOCKER_BUILD_SLEEP

# td [VAR=value...] — make test-docker in the tree with the stub first on PATH, its stdout and stderr in
# ${tmp}/out; prints the exit status. A fresh log each time.
td() {
  local rc=0
  rm -f "${DOCKER_LOG}" "${DOCKER_LOG}.run"
  (cd "${T}" && PATH="${tmp}/bin:${PATH}" make test-docker "$@") > "${tmp}/out" 2>&1 || rc=$?
  echo "${rc}"
}
# own_lines — ${tmp}/out without make's own "make: ***" error line.
own_lines() { grep -v '^make: \*\*\*' "${tmp}/out" || true; }
# build_args — the build call's --build-arg values, one a line.
build_args() { grep '^build ' "${DOCKER_LOG}" | tr ' ' '\n' | grep -E '^(UBUNTU|GO_VERSION)=' || true; }
# make_args — what the run hands the container's make: the arguments after the script and its $0.
make_args() { awk 'f == 2 { print } f == 1 { f = 2 } $0 == "<script>" { f = 1 }' "${DOCKER_LOG}.run"; }
# opt <flag> — each value the run gave <flag>, one a line.
opt() { awk -v f="$1" 'p == f { print } { p = $0 }' "${DOCKER_LOG}.run"; }

# No docker on PATH: only make and bash, which the Makefile's recipe needs.
mkdir -p "${tmp}/nodocker"
for c in make bash; do ln -s "$(command -v "${c}")" "${tmp}/nodocker/${c}"; done
rc=0
(cd "${T}" && PATH="${tmp}/nodocker" make test-docker) > "${tmp}/out" 2>&1 || rc=$?
check "with no docker on PATH, make test-docker fails" "$([[ ${rc} -ne 0 ]] && echo failed)" failed
check "with no docker on PATH, make test-docker prints one line naming it" "$(own_lines)" \
  "test-docker: docker is not on PATH, so nothing ran: install Docker (Docker Desktop on a Mac), or run make test on this machine"

# Under codex: refused before docker is asked anything.
rc="$(CODEX_THREAD_ID=x td)"
check "under codex, make test-docker refuses in one line and asks docker nothing" \
  "$([[ ${rc} -ne 0 ]] && echo failed)|$(own_lines)|$(cat "${DOCKER_LOG}" 2> /dev/null)" \
  "failed|test-docker: refused under codex (CODEX_THREAD_ID is set): the suite does not run in a codex session; run make test-docker outside codex|"

# A docker whose daemon does not answer.
rc="$(DOCKER_INFO_RC=1 td)"
check "with docker's daemon down, make test-docker fails" "$([[ ${rc} -ne 0 ]] && echo failed)" failed
check "with docker's daemon down, make test-docker prints one line saying so" "$(own_lines)" \
  "test-docker: docker is on PATH but its daemon does not answer (docker info failed), so nothing ran: start Docker Desktop, or run make test on this machine"
check "with docker's daemon down, nothing is built or run" "$(cat "${DOCKER_LOG}")" info

# The default run: the Go of go.mod, as test-shard's go-version-file names it, the Ubuntu of ubuntu-latest.
check "make test-docker exits 0 when the container's make test does" "$(td)" 0
check "the image is Ubuntu 26.04 for ubuntu-latest, and Go from go.mod, not the shellcheck job's" "$(build_args)" \
  "$(printf '%s\n' UBUNTU=26.04 GO_VERSION=1.31.4)"
check "the run uses the image it built" "$(grep -c '^swarm-dev-test:ubuntu26.04-go1.31.4$' "${DOCKER_LOG}.run")" 1
check "with no TESTS, JOBS or SHARD, make test gets JOBS=4 and nothing else" "$(make_args)" "$(printf '%s\n' test JOBS=4)"
check "the run mounts the checkout and its git common dir, both read-only, and no other path but /xfer" \
  "$(opt --volume | grep '^/' | grep -v ':/xfer$')" \
  "$(printf '%s\n' "${T_REAL}:/src:ro" "${COMMON}:/git:ro")"
check "the container gets 4 CPUs" "$(opt --cpus)" 4
check "the container is told to copy from the list" "$(opt --env | grep '^TEST_DOCKER_LIST=')" TEST_DOCKER_LIST=/xfer/files
check "another uid may read the transfer directory and the list, and write logs" "$(cat "${DOCKER_LOG}.modes")" "755 644 777"
check "the container copies the tracked files still there and the untracked ones git does not ignore" \
  "$(tr '\0' '\n' < "${DOCKER_LOG}.files" | LC_ALL=C sort)" \
  "$(printf '%s\n' .github/workflows/ci.yml .gitignore Makefile go.mod notes.txt scripts/test-docker.sh)"
name="$(opt --name)"
check "the container is removed by its name when the run ends" "$(grep -c "^rm -f ${name}\$" "${DOCKER_LOG}")" 1

# TESTS, JOBS and SHARD pass through, and the container's status comes back.
td TESTS="tests/a_test.sh tests/b_test.sh" JOBS=2 SHARD=1/3 > /dev/null
check "TESTS, JOBS and SHARD reach the container's make test" "$(make_args)" \
  "$(printf '%s\n' test JOBS=2 "TESTS=tests/a_test.sh tests/b_test.sh" SHARD=1/3)"
rc=0
(cd "${T}" && PATH="${tmp}/bin:${PATH}" DOCKER_RUN_RC=3 bash scripts/test-docker.sh) > /dev/null 2>&1 || rc=$?
check "the runner exits with the container's status" "${rc}" 3

# The container's runs log and events lines land in the host's, beside the lines already there.
mkdir -p "${tmp}/host/.swarm"
echo host-run > "${tmp}/host/.swarm/test-runs.tsv"
TEST_RUNS_LOG="${tmp}/host/.swarm/test-runs.tsv" td > /dev/null
xfer="$(opt --volume | sed -n 's|:/xfer$||p')"
check "with TEST_RUNS_LOG set, the container's runs log comes back into it" \
  "$(cat "${tmp}/host/.swarm/test-runs.tsv")|$(cat "${tmp}/host/.swarm/events.tsv")|$(opt --env | grep '^TEST_RUNS_LOG=')" \
  "$(printf '%s\n' host-run container-run)|container-event|TEST_RUNS_LOG=/xfer/logs/test-runs.tsv"
check "the directory the logs come through is outside the checkout, and gone after the run" \
  "$([[ -n "${xfer}" && "${xfer}" != "${T_REAL}"* && ! -e "${xfer}" ]] && echo gone)" gone
(unset TEST_RUNS_LOG; td > /dev/null)
check "with no TEST_RUNS_LOG, the lines land in the main checkout's .swarm" \
  "$(cat "${T_REAL}/.swarm/test-runs.tsv" 2> /dev/null)|$(cat "${T_REAL}/.swarm/events.tsv" 2> /dev/null)" "container-run|container-event"
rm -rf "${T_REAL}/.swarm"

# A TERM to the runner's PID while the container runs: the container is stopped and removed at once.
rm -f "${DOCKER_LOG}" "${DOCKER_LOG}.run"
(cd "${T}" && PATH="${tmp}/bin:${PATH}" DOCKER_RUN_SLEEP=60 exec bash scripts/test-docker.sh) > /dev/null 2>&1 &
runner=$!
for _ in $(seq 100); do grep -qx run "${DOCKER_LOG}" 2> /dev/null && break; sleep 0.1; done
t0=${SECONDS}
kill -TERM "${runner}"
rc=0; wait "${runner}" || rc=$?
name="$(opt --name)"
check "a TERM to the runner ends it at once with 143" "${rc}|$((SECONDS - t0 < 10))" "143|1"
check "a TERM to the runner stops the container, then removes it by name" \
  "$(grep -E '^(stop|rm) ' "${DOCKER_LOG}")" "$(printf '%s\n' "stop --time 10 ${name}" "rm -f ${name}")"

# A TERM to the runner during the image build ends the build's client.
rm -f "${DOCKER_LOG}" "${DOCKER_LOG}.buildpid"
(cd "${T}" && PATH="${tmp}/bin:${PATH}" DOCKER_BUILD_SLEEP=60 exec bash scripts/test-docker.sh) > /dev/null 2>&1 &
runner=$!
for _ in $(seq 100); do [[ -s "${DOCKER_LOG}.buildpid" ]] && break; sleep 0.1; done
build="$(cat "${DOCKER_LOG}.buildpid" 2> /dev/null || true)"
t0=${SECONDS}
kill -TERM "${runner}"
rc=0; wait "${runner}" || rc=$?
check "a TERM during the build ends the runner at once with 143, and the build with it" \
  "${rc}|$((SECONDS - t0 < 10))|$([[ -n "${build}" ]] && ! kill -0 "${build}" 2> /dev/null && echo ended)" "143|1|ended"

# A change to the Go or Ubuntu in ci.yml (or the file it names) reaches the image.
printf 'module example.com/x\n\ngo 1.31.5\n' > "${T}/go.mod"
td > /dev/null
check "a new go line in go.mod reaches the image" "$(build_args | grep GO_VERSION)" GO_VERSION=1.31.5
perl -0pi -e 's/(\n  test-shard:\n.*?)go-version-file: go\.mod/${1}go-version: 1.32.0/s' "${T}/.github/workflows/ci.yml"
check "the fixture's test-shard job names Go 1.32.0" "$(grep -c '^ *go-version: 1\.32\.0$' "${T}/.github/workflows/ci.yml")" 1
td > /dev/null
check "a go-version in ci.yml's test-shard job reaches the image" "$(build_args | grep GO_VERSION)" GO_VERSION=1.32.0
perl -0pi -e 's/(\n  test-shard:\n *runs-on: )ubuntu-latest/${1}ubuntu-24.04/s' "${T}/.github/workflows/ci.yml"
td > /dev/null
check "a runs-on in ci.yml's test-shard job reaches the image" "$(build_args | grep UBUNTU)" UBUNTU=24.04
perl -0pi -e 's/go-version: 1\.32\.0/go-version: stable/' "${T}/.github/workflows/ci.yml"
rc="$(td)"
check "a Go that names no release is refused in one line, building nothing" "${rc}|$(own_lines)|$(cat "${DOCKER_LOG}")" \
  "2|test-docker: .github/workflows/ci.yml's test-shard job names Go 'stable' (go-version 'stable', go-version-file ''), which is no Go release this can fetch|info"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
