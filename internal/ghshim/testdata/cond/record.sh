# shellcheck shell=bash
# record.sh — rewrites this folder from bin/gh-shim/gh, the bash that cond.go and kept.go replace. Run it
# from anywhere, with no argument: `/bin/bash internal/ghshim/testdata/cond/record.sh`.
#
# It cuts cond_args, checksum and keep_answer out of the shim, with CLOCK_RE, ETAG_RE and
# ETAG_KEEP_MINUTES beside them, the read of a kept file (the if block that sets kept) and the prune
# (the find line), and runs them as they are. It writes:
#   cond.tsv      <case> TAB <cond_args exit code> TAB <paged> TAB <arg>... : CondArgs
#   key.tsv       <case> TAB <key> TAB <GH_HOST> TAB <arg>...                : Key
#   checksum.tsv  <case> TAB <checksum>                                      : Checksum, of the input
#                 the case names (empty: no bytes; mb: 0123456789abcdef 65536 times, 1 MB)
#   kept/<case>.etag, and kept.tsv <case> TAB <trusted> TAB <etag> TAB <output> TAB <key> TAB <name>:
#                 the file, whether the shim trusts it for <key>, what it then takes, and for a file
#                 keep_answer wrote, the name it gave it (else -)
#   prune.tsv     <case> TAB <age in minutes> TAB <kept> : the prune over files of those ages
# Each field past the case is Go-quoted without its quotes (\\ \" \t \n \r), as strconv.Unquote reads
# it, so cond_test.go and kept_test.go need no bash.
#
# The recorded files came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a
# case, and read the diff.
# The globals below are read by the functions cut from the shim.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
shim="${root}/bin/gh-shim/gh"
scratch="$(mktemp -d)"
trap 'rm -rf "${scratch}"' EXIT

# cut_fn <function> — the function's definition from the shim, its first line to the first `}` alone on
# a line.
cut_fn() { sed -n "/^$1() {/,/^}\$/p" "${shim}"; }

for f in cond_args checksum keep_answer; do
  eval "$(cut_fn "${f}")"
done
eval "$(grep -E '^(CLOCK_RE|ETAG_RE|ETAG_KEEP_MINUTES)=' "${shim}")"
# The shim's read of a kept file, as a function over file and key.
eval "read_kept() { $(sed -n '/^    if { IFS= read -r k /,/^    fi$/p' "${shim}"); }"
# The shim's prune, the find line keep_answer runs once in every.
prune="$(grep -E '^ +\|\| find "\$\{SWARM_GH_ETAG\}"' "${shim}" | sed 's/^ *|| //')"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# row <field>... — the fields as one row, each but the first Go-quoted.
row() {
  local f out="$1"
  shift
  for f in "$@"; do out+=$'\t'"$(q "${f}")"; done
  printf '%s\n' "${out}"
}

# cond_case <case> <arg>... — cond_args over the args, as one row.
cond_case() {
  local name="$1" rc=0
  shift
  cond_args "$@" || rc=$?
  row "${name}" "${rc}" "${paged}" "$@"
}

{
  cond_case plain api repos/o/r/pulls
  cond_case query api 'repos/o/r/pulls?state=open&per_page=100'
  cond_case paginate api --paginate repos/o/r/pulls
  cond_case paginate-alone api --paginate
  cond_case header api -H 'Accept: application/vnd.github+json' repos/o/r
  cond_case header-long api --header 'X-GitHub-Api-Version: 2022-11-28' repos/o/r
  cond_case header-if api -H 'If-None-Match: "x"' repos/o/r
  cond_case header-if-lower api repos/o/r --header 'if-modified-since: x'
  cond_case header-missing api repos/o/r -H
  cond_case jq api repos/o/r -q '.[].number'
  cond_case jq-long api repos/o/r --jq '.title'
  cond_case jq-now api repos/o/r --jq 'now - (.updated_at | fromdate)'
  cond_case jq-nowhere api repos/o/r --jq '.nowhere'
  cond_case jq-env api repos/o/r --jq 'env.HOME'
  cond_case jq-dollar-env api repos/o/r -q '$ENV.HOME'
  cond_case jq-envs api repos/o/r -q '.envs'
  cond_case jq-missing api repos/o/r --jq
  cond_case method-get api -X GET repos/o/r
  cond_case method-get-lower api --method get repos/o/r
  cond_case method-post api -X POST repos/o/r
  cond_case hostname api --hostname ghe.example.com repos/o/r
  cond_case preview api -p corsair repos/o/r
  cond_case preview-long api --preview corsair repos/o/r
  cond_case second-path api repos/o/r repos/o/s
  cond_case owner api 'repos/{owner}/{repo}/pulls'
  cond_case graphql api graphql
  cond_case graphql-url api https://api.github.com/graphql
  cond_case graphql-query api 'graphql?x=1'
  cond_case field api repos/o/r -f x=1
  cond_case flag-equals api --jq=.title repos/o/r
  cond_case include api -i repos/o/r
  cond_case slurp api --paginate --slurp repos/o/r
  cond_case not-api pr view 1
  cond_case bare
  cond_case api-alone api
  cond_case empty-then-path api '' repos/o/r
} > "${here}/cond.tsv"

# key_case <case> <GH_HOST> <arg>... — the shim's key for the call, as one row.
key_case() {
  local name="$1" host="$2" k
  shift 2
  printf -v k '%q ' "${host}" "$@"
  row "${name}" "${k}" "${host}" "$@"
}

{
  key_case plain '' api repos/o/r/pulls
  key_case host ghe.example.com api repos/o/r/pulls
  key_case space '' api repos/o/r --jq '.[] | .a b'
  key_case quote '' api repos/o/r --jq ".[] | select(.title == \"it's\")"
  key_case tab '' api repos/o/r --jq "$(printf '.a\t.b')"
  key_case query '' api 'repos/o/r/pulls?state=open&per_page=100'
} > "${here}/key.tsv"

mb="$(printf '0123456789abcdef%.0s' $(seq 65536))"
{
  checksum ""; row empty "${ck}"
  checksum "${mb}"; row mb "${ck}"
} > "${here}/checksum.tsv"

# The kept files: two keep_answer writes, then files made from the good one.
rm -rf "${here}/kept"
mkdir "${here}/kept"
SWARM_GH_ETAG="${scratch}/etag" every=1000000
mkdir "${SWARM_GH_ETAG}"
# write <case> <key> <etag> <output> — keep_answer's file for the call, copied to kept/<case>.etag; sets
# name to the file name it gave it.
write() {
  key="$2" tmp="${SWARM_GH_ETAG}/.$$"
  checksum "${key}"; file="${SWARM_GH_ETAG}/${ck}.etag"
  keep_answer "$3" "$4"
  cp "${file}" "${here}/kept/$1.etag"
  name="${file##*/}"
}
good_key="$(printf '%q ' '' api repos/o/r/pulls/1)"
write good "${good_key}" 'W/"0f1e2d3c"' $'{"number":1,\n"title":"a\tb"}\n'
good_name="${name}"
marked_key="$(printf '%q ' '' api --paginate repos/o/r/pulls)"
write marked "${marked_key}" "" ""
marked_name="${name}"
good_sum="$(sed -n 3p "${here}/kept/good.etag")"
printf '%s\n%s\n%s\n%s' "${good_key}" 'abc' "${good_sum}" $'{"number":1,\n"title":"a\tb"}\n' > "${here}/kept/bad-etag.etag"
size="$(wc -c < "${here}/kept/good.etag")"
head -c "$((size - 3))" "${here}/kept/good.etag" > "${here}/kept/short.etag"
printf '%s\n%s\n' "${good_key}" 'W/"0f1e2d3c"' > "${here}/kept/no-sum.etag"
cp "${here}/kept/good.etag" "${here}/kept/wrong-key.etag"

# read_case <case> <key> <name> — the shim's read of kept/<case>.etag for <key>, as one row.
read_case() {
  local k e c rest
  kept="" etag="" body="" file="${here}/kept/$1.etag" key="$2"
  read_kept
  row "$1" "${kept:-0}" "${etag}" "${body}" "${key}" "$3"
}
{
  read_case good "${good_key}" "${good_name}"
  read_case marked "${marked_key}" "${marked_name}"
  read_case wrong-key "$(printf '%q ' '' api repos/o/r/pulls/2)" -
  read_case bad-etag "${good_key}" -
  read_case short "${good_key}" -
  read_case no-sum "${good_key}" -
} > "${here}/kept.tsv"

# The prune, over files whose ages are each case's minutes.
SWARM_GH_ETAG="${scratch}/prune"
mkdir -p "${SWARM_GH_ETAG}/sub"
now="$(date +%s)"
cases="young.etag:1439 old.etag:1441 .123.new.tmp:1441 .124.out.tmp:1439 old.txt:1441 sub/old.etag:1441"
for c in ${cases}; do
  touch -t "$(date -r "$((now - ${c##*:} * 60))" +%Y%m%d%H%M.%S)" "${SWARM_GH_ETAG}/${c%:*}"
done
eval "${prune}"
for c in ${cases}; do
  if [[ -e "${SWARM_GH_ETAG}/${c%:*}" ]]; then k=1; else k=0; fi
  row "${c%:*}" "${c##*:}" "${k}"
done > "${here}/prune.tsv"
