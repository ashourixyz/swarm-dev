#!/usr/bin/env bash
# lint_test.sh — scripts/lint's vacuous-test check on a fixture test file that feeds a hook JSON in
# each shape the tests use: a ${2:-default}, a heredoc, a printf format, a word quoted in pieces, an
# optional field, a list's items, a fragment a later command or the same printf completes, a list of
# numbers, a variable, a printf in a $(...), a printf repeated into sed, a JSON heredoc whose string
# holds what is not JSON, a printf '%s' of one word, a helper's argument, a list's items as one. It
# passes the file as written, and flags each feeding line, by file and line, once that line's JSON is
# broken: a value cut off and piped straight in, kept in a variable or given to a helper too, a
# list's items piped with no brackets, and lines after a $(...) whose heredoc or comment holds a '.
# #515's stray \} is flagged too, and in a printf format. A line that says "# vacuous-test: ok" is
# let through. make check runs it over LINT_FILES (every tests/*.sh) and fails on a finding.
# The fixture holds only JSON that parses, so this file passes the lint too; sed breaks the copies.
# grep-q-pipe: a fixture that pipes into grep -q in each shape (a -q in a cluster, --quiet, |&, grep on
# the line after the pipe or a \ continuation, a bash -c string, a stub heredoc's body, a "$(...)", a -q
# after an option's argument or a redirect) is flagged at each of those lines and no other: not ||, a
# here-string, a grep with no -q, a -q that is -e's argument, a comment (in a "$(...)" too), or a line
# or heredoc marked "# grep-q-pipe: ok" (in a "$(...)" too). Its heredoc's << says so, so this file
# passes the lint too.
# Its python-clock check fails a .py file that reads now or today from datetime, in each form and
# under each import's name (one a function's own import shares too), by file and line. It passes
# time.time(), a timestamp's day and another module's now() or date. make check runs it over every
# bin/lib/*.py but bin/lib/clock.py.
# quote-in-comment: a comment with a ' fails, by file and line, in each of its forms (inside a
# single-quoted program, on its first line and at its start too, a multi-line "$( )" and a < <( ));
# the same file passes with the ' gone, or with the line marked "# quote-in-comment: ok". In a mixed
# file it flags a comment in a quoted heredoc (a stub) and in a program in it, after a case in a $( ),
# in a >( ), a trailing one, one past a ) in quotes, one past a here-string, one in a ${v:-$( )} past
# an awk program's } (and a ${v:-'}'} after it), one past a heredoc whose delimiter is END-DOC, one
# past an echo esac in a case, one past << shifts in arithmetic, one in a $( ) in an unquoted heredoc,
# one in an argument after a <<, one in a program in a partly quoted (E"OF") heredoc, one in a $( ) in
# backticks, one in a <( ) in a default, and one after code (and a \") in a program, and nothing else:
# not a comment at the top, a body whose << is marked, a program in an unquoted body, a ' in a word, a
# # in a program's "..." or a '"'"' that writes a ' on purpose. make check reads bin/'s shell files
# with this check alone.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LINT="${REPO}/scripts/lint"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# lint <file> — the lint on one file: its output in out, its exit code in rc.
lint() { rc=0; out="$(python3 "${LINT}" "$1")" || rc=$?; }

# flags <file> <line> — the lint failed, naming <file>:<line> as invalid JSON.
flags() { [ "${rc}" = 1 ] && grep -q "^$1:$2: vacuous-test: invalid JSON" <<< "${out}"; }

good="${tmp}/good_test.sh"
cat > "${good}" <<'FIXTURE'
#!/usr/bin/env bash
run() { # <cwd> [<input>]
  local input="${2:-{\"hook_event_name\":\"Stop\",\"cwd\":\"$1\"}}"
  printf '%s' "${input}" | "${HOOK}"
}
cat > "${tmp}/in.json" <<JSON
{"hook_event_name": "Stop", "cwd": "${project}"}
JSON
printf '{"cwd":"%s","stop_hook_active":%s}' "${dir}" false | "${HOOK}"
echo '{"result":{"agents":[{"name":"'"${name}"'"}]}}' | "${HOOK}"
echo "[{\"sessionId\":\"s1\",\"status\":\"$1\"${2:+,\"waitingFor\":\"$2\"}}]" > "${tmp}/claude.json"
printf '[%s]' '{"a":1},{"b":2}' | "${HOOK}"
{ printf '{"total_count":1,"check_runs":['; printf '%s' "${runs}"; printf ']}'; } | "${HOOK}"
echo '[1,2]' | "${HOOK}"
printf '%s%s' '{"a":' '1}' | "${HOOK}"
input='[ {"a":1} ]'
echo '[{"a":1},{"b":2}]' | "${HOOK}"
input="$(printf '{"hook_event_name":"Stop","cwd":"%s"}' "${dir}")"
printf '[%s]' "$(printf '{"n":%s},' 1 2 | sed 's/,$//')" | "${HOOK}"
cat <<'JSON' | "${HOOK}"
{"message": "{\"a\":}"}
JSON
echo '[ 1, 2 ]' | "${HOOK}"
printf '%s\n' '{"cwd":"x"}' | "${HOOK}"
run "${dir}" '{"hook_event_name":"Stop","cwd":"x"}'
dlog a 1 '{"a":1},{"b":2}'
out="$(cat <<'EOF'
it's a body
EOF
)"
echo '{"b":1}' | "${HOOK}"
out="$(
  # it's a comment  # quote-in-comment: ok, the vacuous-test case reads it
  date)"
echo '{"a":1}' | "${HOOK}"
FIXTURE

lint "${good}"
check "a test file whose hook inputs all parse passes, in every shape" [ "${rc}|${out}" = "0|" ]

# break_line <line> <sed expression> <name> — a copy of the fixture with <line> broken by the
# expression (a trailing comma, which no JSON parser takes, or a cut), linted; it must be flagged at
# <line>.
break_line() {
  local f="${tmp}/bad${1}_test.sh"
  sed "$1$2" "${good}" > "${f}"
  lint "${f}"
  check "a broken $3 is flagged at its line" flags "${f}" "$1"
}
break_line 3 's/\\"}}"/\\",}}"/' "\${2:-default} hook input"
break_line 7 's/"}$/",}/' "heredoc body"
break_line 9 "s/%s}'/%s,}'/" "printf format"
break_line 10 "s/\"}]}}'/\",}]}}'/" "word quoted in pieces"
break_line 11 's/}}]"/},}]"/' "word with an optional field"
break_line 12 "s/2}'/2,}'/" "list's items"
break_line 14 's/2]/2,]/' "list that starts with a number"
break_line 14 "s/,2]'/,'/" "value cut off and piped straight to the hook"
break_line 16 's/1} ]/1,} ]/' "list with a space after its ["
break_line 16 "s/} ]'/'/" "value cut off in a variable"
break_line 17 "s/'\\[{/'{/; s/}]'/}'/" "list piped with no brackets"
break_line 18 's/"%s"}/"%s",}/' "printf in a \$(...)"
break_line 9 "s/%s}'/%s\\\\}'/" "printf format with a stray \\}"
break_line 18 "s/\"%s\"}'/'/" "printf in a \$(...) cut off in a variable"
break_line 23 's/ 2 ]/ 2, ]/' "list of numbers spaced in its [ ]"
break_line 24 's/"x"}/"x",/' "printf '%s' word cut off"
break_line 25 "s/\"x\"}'/\"x\"'/" "hook input cut off in a helper's argument"
break_line 31 "s/1}'/1,}'/" "line after a \$(...) heredoc with a ' in its body"
break_line 35 "s/1}'/1,}'/" "line after a \$(...) comment with a '"

bad515="${tmp}/bad515_test.sh"
sed '3s/\\"}}"/\\"\\}}"/' "${good}" > "${bad515}"
lint "${bad515}"
check "#515's stray \\} in a hook input's default is flagged" flags "${bad515}" 3

sed '3s/$/ # vacuous-test: ok, bad JSON on purpose/' "${bad515}" > "${tmp}/marked_test.sh"
lint "${tmp}/marked_test.sh"
check "a line that says vacuous-test: ok is let through" [ "${rc}|${out}" = "0|" ]

# make_flags — make check failed, and printed the finding.
make_flags() { [ "${rc}" != 0 ] && grep -q "^${bad515}:3: vacuous-test" <<< "${out}"; }
rc=0; out="$(make -s -C "${REPO}" check LINT_FILES="${bad515}" 2>&1)" || rc=$?
check "make check runs the lint over LINT_FILES, and fails on a finding" make_flags
rc=0; make -s -C "${REPO}" check LINT_FILES="${good}" > /dev/null 2>&1 || rc=$?
check "and passes when there is none" [ "${rc}" = 0 ]

pipes="${tmp}/pipes_test.sh"
cat > "${pipes}" <<'FIXTURE'  # grep-q-pipe: ok, the fixture's text
out="$(swarm.sh next | grep -q ready && echo yes)"
if git log | grep -Eq '^fix'; then :; fi
ps -p "${pid}" -o command= | grep --quiet marker
swarm.sh status |
  grep -qx done
swarm.sh status \
  | grep -Fq done
swarm.sh status | \
  grep -q done
check "done" bash -c "tail -1 '${f}' | grep -qF done"
swarm.sh status |& grep -q done
grep -q ready "${f}" || grep -q done "${f}"
grep -q ready <<< "$(swarm.sh next)"
swarm.sh next | grep -x ready > /dev/null
# never write swarm.sh next | grep -q ready
echo x # nor | grep -q y
cat > "${stub}" <<'EOF'
ps -o command= -p "$PPID" | grep -q queued
EOF
cat > "${doc}" <<'EOF'  # grep-q-pipe: ok, a doc's text
run `ls | grep -q x`
EOF
has "ls | grep -q x" "${doc}"  # grep-q-pipe: ok, a doc's text
swarm.sh next | grep -c ready
swarm.sh next | grep -e ready -q
swarm.sh next | grep -e -q > /dev/null
out="$(date  # nor swarm.sh next | grep -q ready
)"
want="$(cat <<'EOF'  # grep-q-pipe: ok, a doc's text; quote-in-comment: ok, a fixture the lint reads
run `ls | grep -q x`
EOF
)"
out="$(swarm.sh next | grep -q ready)"
swarm.sh next | grep 2>/dev/null -q ready
swarm.sh next | grep ready 2>&1 > /dev/null
FIXTURE
lint "${pipes}"
pipe_lines="$(sed -n 's/^[^:]*:\([0-9]*\): grep-q-pipe: .*/\1/p' <<< "${out}" | paste -sd' ' -)"
check "each pipe into grep -q is flagged at grep's line, and nothing else is" \
  [ "${rc}|${pipe_lines}" = "1|1 2 3 5 7 9 10 11 18 25 33 34" ]

# make_flags_pipe — make check failed, and printed a grep-q-pipe finding.
make_flags_pipe() { [ "${rc}" != 0 ] && grep -q "^${pipes}:1: grep-q-pipe: a pipe into grep -q returns 141" <<< "${out}"; }
rc=0; out="$(make -s -C "${REPO}" check LINT_FILES="${pipes}" 2>&1)" || rc=$?
check "make check fails on a test file that pipes into grep -q" make_flags_pipe
# By default make check lints every tests/*.sh, so a helper the tests source is linted too: a copy of
# the Makefile and the lint, with a helper (not a *_test.sh) that pipes into grep -q.
mkdir -p "${tmp}/repo/scripts" "${tmp}/repo/tests"
cp "${REPO}/Makefile" "${tmp}/repo/"
cp "${LINT}" "${tmp}/repo/scripts/lint"
# shellcheck disable=SC2016 # the helper's text, written as it is
printf '%s\n' 'logged() { events | grep -q -- "$1"; }' > "${tmp}/repo/tests/a_helper.sh"  # grep-q-pipe: ok, the fixture's text
rc=0; out="$(make -s -C "${tmp}/repo" check 2>&1)" || rc=$?
check "make check's default lints a helper the tests source, not only *_test.sh" \
  [ "${rc}|$(grep -c '^tests/a_helper.sh:1: grep-q-pipe' <<< "${out}")" = "2|1" ]

# python-clock: each line of clocks.py from 7 on reads the real clock, and none before it does.
clocks="${tmp}/clocks.py"
cat > "${clocks}" <<'FIXTURE'
import datetime, time
import datetime as dt
from datetime import date, datetime as moment
import other
fine = (time.time(), datetime.date.fromtimestamp(0), other.now(), other.date.today(), datetime.timedelta(1))
def parse(v): from datetime import datetime as dt; return dt.fromisoformat(v)   # a scope's own dt
a = date.today()
b = datetime.date.today()
c = datetime.datetime.now(datetime.timezone.utc)
d = dt.datetime.utcnow()
e = moment.today()
f = moment.now
FIXTURE
lint "${clocks}"
got="$(sed -nE 's/^[^:]*:([0-9]+): python-clock: ([^ ]*) reads the real clock; use clock.now\(\), clock.today\(\) or clock.utc_now\(\) \(bin\/lib\/clock.py\), which SWARM_DASH_NOW fixes$/\1 \2/p' <<< "${out}" | tr '\n' ' ')"
check "python-clock flags each real-clock read by file and line, and nothing else" \
  [ "${rc}|${got}|$(grep -c "^${clocks}:" <<< "${out}")" = "1|7 date.today 8 datetime.date.today 9 datetime.datetime.now 10 dt.datetime.utcnow 11 moment.today 12 moment.now |6" ]
head -6 "${clocks}" > "${tmp}/fine.py"
lint "${tmp}/fine.py"
check "and passes a file whose clock reads are not datetime's now or today" [ "${rc}|${out}" = "0|" ]
printf 'from other import date\nprint(date.today())\n' > "${tmp}/other_date.py"
lint "${tmp}/other_date.py"
check "or whose date is another module's" [ "${rc}|${out}" = "0|" ]
printf 'from datetime import date\nprint(date.today())\n' > "${tmp}/today.py"
rc=0; out="$(make -s -C "${REPO}" check LINT_FILES="${tmp}/today.py" 2>&1)" || rc=$?
check "make check fails on a .py file that calls date.today(), naming its line" \
  [ "${rc}|$(grep -c "^${tmp}/today.py:2: python-clock: date.today reads the real clock" <<< "${out}")" = "2|1" ]
# make check with no LINT_FILES, in a copy of the repo's lint: a bin/lib/*.py that reads today fails
# it, while the copy's own bin/lib/clock.py, the one file that may, passes.
C="${tmp}/clock_repo"; mkdir -p "${C}/bin/lib" "${C}/scripts" "${C}/tests"
cp "${REPO}/Makefile" "${C}/"; cp "${LINT}" "${C}/scripts/"; cp "${good}" "${C}/tests/"
cp "${REPO}/bin/lib/clock.py" "${C}/bin/lib/"; echo 'late = datetime.date.today()' >> "${C}/bin/lib/clock.py"
cp "${tmp}/today.py" "${C}/bin/lib/planted.py"
rc=0; out="$(make -s -C "${C}" check 2>&1)" || rc=$?
check "make check reads every bin/lib/*.py but clock.py by default" [ "${rc}|$(grep -c ': python-clock: ' <<< "${out}")|$(grep -c '^bin/lib/planted.py:2: python-clock: ' <<< "${out}")" = "2|1|1" ]

# quote_lines — the lines out names as quote-in-comment findings, space-separated.
quote_lines() { sed -n 's/^[^:]*:\([0-9]*\): quote-in-comment: .*/\1/p' <<< "${out}" | paste -sd' ' -; }

# quote_form <name> <line> — the fixture in ${tmp}/form.sh, whose comment at <line> holds an it's:
# flagged there alone; passed with the ' gone; passed with the line marked.
quote_form() {
  local f="${tmp}/form_$1_test.sh"
  cp "${tmp}/form.sh" "${f}"
  lint "${f}"
  check "a ' in a comment inside $1 is flagged at its line" [ "${rc}|$(quote_lines)" = "1|$2" ]
  sed "s/it's/it is/" "${tmp}/form.sh" > "${f}"
  lint "${f}"
  check "and passes with no ' in the comment inside $1" [ "${rc}|${out}" = "0|" ]
  sed "$2s/\$/  # quote-in-comment: ok, a fixture/" "${tmp}/form.sh" > "${f}"
  lint "${f}"
  check "and passes when the line inside $1 says quote-in-comment: ok" [ "${rc}|${out}" = "0|" ]
}
cat > "${tmp}/form.sh" <<'FIXTURE'  # quote-in-comment: ok, a fixture the lint reads
perl -e '
  my $n = 1;
  # it's the count
  print $n;
' "${f}"
FIXTURE
quote_form "a single-quoted program" 3
cat > "${tmp}/form.sh" <<'FIXTURE'  # quote-in-comment: ok, a fixture the lint reads
out="$(
  # it's the date
  date)"
FIXTURE
quote_form "a multi-line \"\$( )\"" 2
cat > "${tmp}/form.sh" <<'FIXTURE'  # quote-in-comment: ok, a fixture the lint reads
while read -r l; do echo "${l}"; done < <(
  # it's the list
  ls
)
FIXTURE
quote_form "a < <( )" 2
cat > "${tmp}/form.sh" <<'FIXTURE'  # quote-in-comment: ok, a fixture the lint reads
awk '{ # it's the count
  n++ }' f
FIXTURE
quote_form "the first line of a quoted program" 1
cat > "${tmp}/form.sh" <<'FIXTURE'  # quote-in-comment: ok, a fixture the lint reads
bash -c '# it's a program
echo ok'
FIXTURE
quote_form "a quoted program that opens with its comment" 1

mixed="${tmp}/mixed_test.sh"
cat > "${mixed}" <<'FIXTURE'  # quote-in-comment: ok, a fixture the lint reads
# it's a comment at the top
cat <<'EOF'
out="$(
  # it's in a quoted body, a stub
  date)"
perl -e '
  # it's in a program in a stub
'
EOF
echo 'a # b' "it's"
x="$(case "$1" in a) echo a ;; b) echo b ;; (c) echo c ;; esac
  # it's after the case
  )"
diff <(sort a) >(
  # it's in a >( )
  cat)
y="$(echo "$(date)" # it's a trailing comment
)"
z=$(printf '%s' "a)b" # it's past a ) in quotes
)
read -r v <<< ok
w="$(
  # it's past a here-string
  date)"
u="${v:-$(
  # it's in a default
  date)}"
python3 -c 'import sys
print("Fix #1")'
bash -c '
  f() { :; }   # the shell'"'"'s own
'
t=${v:-$(awk '{ print $1 }' f
  # it's past an awk program in a default
  )}
s=${v:-'}'}
cat <<END-DOC
x
END-DOC
q="$(
  # it's past an END-DOC heredoc
  date)"
cat <<'END-DOC'  # quote-in-comment: ok, data
r="$(
  # it's in a body whose << is marked
  date)"
it's data, a lone quote that ends with its body
END-DOC
h="$((1 << 2))"
w=$(( (1 << 20) + 1 ))
(( n <<= 1 ))
e="$(case x in a) echo esac ;; b) echo b ;; esac
  # it's past an esac word
  )"
p="$(
  # it's past three shifts
  date)"
sed 's/ #.*//' f
cat <<EOF
text with an it's
$(
  # it's in an unquoted body
  date)
perl -e '
  # it's text in an unquoted body
'
EOF
cat <<'EOF' "$(
  # it's in an argument after the <<
  date)"
body
EOF
cat <<E"OF"
perl -e '
  # it's in a program in a partly quoted body
'
EOF
g=`echo $(
  # it's in a $( ) in backticks
  date)`
cat ${v:-<(
  # it's in a <( ) in a default
  date)}
perl -e '
  my $n = "a\"b"; # it's after code
  print $n;
'
FIXTURE
lint "${mixed}"
check "a mixed file is flagged in a quoted heredoc and a program in it, after a case, in a >( ), at a trailing comment, past a quoted ), past a here-string, in a \${:-\$( )}, past an END-DOC heredoc, past an echo esac, past << shifts, in a \$( ) in an unquoted heredoc, in an argument after a <<, in a partly quoted heredoc, in backticks, in a <( ) in a default and after code in a program, and nowhere else" \
  [ "${rc}|$(quote_lines)|$(grep -c ': quote-in-comment: the .* ends the single-quoted program' <<< "${out}")" = "1|4 7 12 15 17 19 23 26 34 41 53 56 62 69 75 79 82 85|3" ]

rc=0; out="$(make -s -C "${REPO}" check LINT_FILES="${mixed}" 2>&1)" || rc=$?
check "make check fails on it, naming the marker" \
  [ "${rc}|$(grep -c "^${mixed}:4: quote-in-comment: " <<< "${out}")|$(grep -c '# quote-in-comment: ok, <why>' <<< "${out}")" = "2|1|1" ]
# make check with no LINT_FILES, in a copy of the repo's lint: a bin/lib/*.sh is read for a ' in a
# comment, and for nothing a test file is: its pipe into grep -q is code, not a finding.
Q="${tmp}/quote_repo"; mkdir -p "${Q}/bin/lib" "${Q}/scripts" "${Q}/tests"
cp "${REPO}/Makefile" "${Q}/"; cp "${LINT}" "${Q}/scripts/"; cp "${good}" "${Q}/tests/"
# shellcheck disable=SC2016 # the planted file's text, written as it is
printf '%s\n' 'ready() { swarm.sh next | grep -q ready; }' 'x="$(' "  # it's planted" '  date)"' > "${Q}/bin/lib/planted.sh"  # grep-q-pipe: ok, the fixture's text
rc=0; out="$(make -s -C "${Q}" check 2>&1)" || rc=$?
check "make check reads bin/lib/*.sh by default, for quote-in-comment alone" \
  [ "${rc}|$(grep -c '^bin/lib/planted.sh:3: quote-in-comment: ' <<< "${out}")|$(grep -c ': grep-q-pipe: ' <<< "${out}")" = "2|1|0" ]

[ "${fails}" -eq 0 ] || { echo "${fails} check(s) failed"; exit 1; }
