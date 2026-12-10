#!/usr/bin/env bash
# record.sh <merge.sh> <fixtures> — run pr_contents from <merge.sh> over each case that
# TestContentsMatchesTheBash wrote to <fixtures> with -contents-fixtures, and print one line per case:
# the case, pr_contents's exit code, its stdout and its stderr in base64, then each argument it ran gh
# with (none when it ran no gh). It is how recorded.tsv was recorded.
# A stub gh on PATH answers each case. It logs its arguments one to a line, writes <case>.out on
# stdout and <case>.err on stderr, and exits with the case's code. With <case>.hang it sleeps past the
# case's wait instead, so pr_contents's within cuts it short.
# A Python traceback on stderr is kept as its last line, the exception: the lines above it name this
# machine's paths.
set -uo pipefail
lib="$1" dir="$2"
mkdir -p "${dir}/bin"
cat > "${dir}/bin/gh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@" > "${CASE}.args"
[ ! -e "${CASE}.hang" ] || exec sleep 30
cat "${CASE}.out"
cat "${CASE}.err" >&2
exit "${CODE}"
STUB
chmod +x "${dir}/bin/gh"
# b64 <file> — <file>'s bytes in base64 on one line, on macOS's base64 and GNU's.
b64() { base64 < "$1" | tr -d '\n'; }
while IFS=$'\t' read -r name path ref code wait; do
  [[ "${wait}" != - ]] || wait=
  export CASE="${dir}/${name}" CODE="${code}"
  rm -f "${CASE}.args"
  rc=0
  PATH="${dir}/bin:${PATH}" PROJECT_DIR="${dir}" bash -c '. "$1"; pr_contents o/r "$2" "$3" "$4"' _ "${lib}" "${ref}" "${path}" "${wait}" \
    < /dev/null > "${CASE}.stdout" 2> "${CASE}.stderr" || rc=$?
  if [[ "$(head -1 "${CASE}.stderr")" == "Traceback (most recent call last):" ]]; then
    tail -1 "${CASE}.stderr" > "${CASE}.last" && mv "${CASE}.last" "${CASE}.stderr"
  fi
  printf '%s\t%s\t%s\t%s' "${name}" "${rc}" "$(b64 "${CASE}.stdout")" "$(b64 "${CASE}.stderr")"
  if [[ -f "${CASE}.args" ]]; then
    while IFS= read -r a; do printf '\t%s' "${a}"; done < "${CASE}.args"
  fi
  printf '\n'
done < "${dir}/cases.tsv"
