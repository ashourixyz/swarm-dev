#!/usr/bin/env bash
# tag-run.sh — the tag run: the fixtures a change added or edited, picked by file, run against a tag.
#
#   bash scripts/tag-run.sh [--list] --stage <n> <tag-tree> <head-tree> <since-tree>
#
#   --stage <n>   apply the head's allow lists scripts/allow/stage-1/ through stage-<n>/
#   --list        print the picked fixtures' names, one a line, and run nothing
#
# <since-tree> is what the change starts from, such as a PR's base, and <head-tree> is the change.
# The picked fixtures run as
#   bash <head-tree>/tests/diff_run.sh --stage <n> --moved <tag-tree> <head-tree> <name>...
# so the head's fixtures and allow entries apply, each entry the tag tree holds too is skipped
# (tests/diff_run.sh's --stage), and a read call moved onto the foreground since the tag passes, as
# in the stage run (--moved). A difference from the tag that a merged story's change made is
# covered by hunks in that story's entry. The change's own entry cannot hold it: its --base run
# applies that entry to a base that already has the change, and the hunk fails there.
#
# The pick reads each tree's files under tests/, at any depth:
#   - A file changed when its bytes differ between the two trees, or one tree alone has it.
#   - A file is touched when it changed, or when its code names a touched file by path: a path word
#     that is, or ends in / and, the touched file's path under tests/ or the path under tests/ of a
#     folder that holds it. So . "${DIR}/merge_fixture.sh", "${TREE}/tests/fixtures/panes/x.txt"
#     and "$(dirname "$0")/fixtures/panes" each name files under tests/, the last every file in
#     tests/fixtures/panes/. A word with no / in it names a file, never a folder.
#   - A file is touched too when its code holds, as a whole word, the name of a function or top-level
#     variable that a touched file defines in either tree, as sourcing the fixture files
#     (tests/diff_fixtures_*.sh) shows: most fixtures are thin calls into helpers that another fixture
#     file defines, and a helper under tests/ that calls one is touched with it.
#   - A link under tests/ is touched when the path it points to in the head is touched, holds a
#     touched file or lies under a touched link; and a path word that runs through a touched link to a
#     folder names it. So a fixture file that is a link to an edited file is picked, as is one that
#     names a file under a link whose target folder changed.
#   - That repeats until no file is added. Every fx_ that a touched file defines in the head is picked.
# A file's code is its lines but those whose first non-blank character is #. A comment names nothing:
# every fixture file's header names tests/diff_run.sh, many name tests/nopy_list.txt, and none reads
# either. A path built from variables alone names nothing either, so it cannot pick.
# What a file defines comes from sourcing each tree's fixture files in one subshell, in order, under
# set -euo pipefail, as diff_run.sh sources them: each function from declare -F under extdebug, which
# gives the file its last definition came from, and each top-level variable from every file that set it
# or changed its value.
#
# Exit 0 with nothing picked, after the line `tag run: no fixture added or edited since <since-tree>`
# (on stderr with --list), and 0 after --list; 2 on a bad argument, or when a tree's fixture files fail
# to source, or stop the sourcing before the last one (an exit at a file's top level), or its files
# under tests/ cannot be listed, naming that tree; else diff_run.sh's exit.
set -euo pipefail

usage() { sed -n '4,7p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; }
bad() { echo "tag-run: $*" >&2; usage >&2; exit 2; }

LIST="" STAGE=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --list) LIST=1; shift ;;
    --stage) [[ "${2-}" =~ ^[1-9][0-9]*$ ]] || bad "--stage takes a stage number above 0, not '${2-}'"; STAGE="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    --) shift; break ;;
    -*) bad "unknown option $1" ;;
    *) break ;;
  esac
done
[[ -n "${STAGE}" ]] || bad "--stage <n> is needed"
[[ $# -eq 3 ]] || bad "three trees are needed, <tag-tree> <head-tree> <since-tree>, not $#"
for t in "$@"; do [[ -d "${t}" ]] || bad "${t} is not a directory"; done
TAG_TREE="$1" HEAD_TREE="$2" SINCE_TREE="$3"
HEAD_P="$(cd "${HEAD_TREE}" && pwd -P)"; SINCE_P="$(cd "${SINCE_TREE}" && pwd -P)"
[[ -f "${HEAD_P}/tests/diff_run.sh" ]] || bad "the head tree ${HEAD_TREE} has no tests/diff_run.sh"

WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

# DEFS — the subshell that sources a tree's fixture files ($1 the tree, as pwd -P prints it) and writes
# to $2, in blocks that each start with a "<TAB>@@<TAB><what>" line. After each file (<what> its path as
# sourced) come the variables it set or changed: each one whose value, all its elements joined, differs
# from the value it had after the last file that set it. Variables set before the first file, and bash's
# own, are left out. Then (<what> fn) comes one line per function as declare -F prints it under
# extdebug, "<name> <line> <file>", and last a block <what> end, with no lines, so a file whose top
# level exits, which ends the subshell with its own status, is caught. Only builtins run between two
# files, so the listing starts no process
# per file. Its own names start __tag_run_, and only names and never values are written: the value a
# variable had is kept in __tag_run_v_<name> as + and the value, or as - for one set before any file.
# shellcheck disable=SC2016 # expanded by that subshell
DEFS='
set -euo pipefail
HERE="$1/tests" __tag_run_out="$2" __tag_run_f="" __tag_run_fn="" __tag_run_n="" __tag_run_now="" __tag_run_was=""
compgen -v -X "__tag_run_*" > "${__tag_run_out}.v"
while IFS= read -r __tag_run_n; do eval "__tag_run_v_${__tag_run_n}=-"; done < "${__tag_run_out}.v"
: > "${__tag_run_out}"
for __tag_run_f in "${HERE}"/diff_fixtures_*.sh; do
  [[ -e "${__tag_run_f}" ]] || continue
  source "${__tag_run_f}"
  printf "\t@@\t%s\n" "${__tag_run_f}" >> "${__tag_run_out}"
  compgen -v -X "__tag_run_*" > "${__tag_run_out}.v"
  while IFS= read -r __tag_run_n; do
    case "${__tag_run_n}" in BASH*|_|COLUMNS|FUNCNAME|LINENO|LINES|OPTARG|OPTIND|PIPESTATUS|RANDOM|REPLY|SECONDS) continue ;; esac
    eval "__tag_run_was=\"\${__tag_run_v_${__tag_run_n}-}\""
    [[ "${__tag_run_was}" == - ]] && continue
    eval "__tag_run_now=\"+\${${__tag_run_n}[*]-}\""
    [[ "${__tag_run_now}" == "${__tag_run_was}" ]] && continue
    printf "%s\n" "${__tag_run_n}" >> "${__tag_run_out}"
    eval "__tag_run_v_${__tag_run_n}=\"\${__tag_run_now}\""
  done < "${__tag_run_out}.v"
done
rm -f "${__tag_run_out}.v"
shopt -s extdebug
printf "\t@@\tfn\n" >> "${__tag_run_out}"
declare -F | while read -r _ _ __tag_run_fn; do declare -F "${__tag_run_fn}"; done >> "${__tag_run_out}"
printf "\t@@\tend\n" >> "${__tag_run_out}"
'

# list_tree <role> <tree> <path> — <tree>'s files under tests/ in ${WORK}/<role>.files, one path from
# the tree's root a line, and what its fixture files define in ${WORK}/<role>.defs, read at <path>, the
# tree as pwd -P prints it; on a failure of either, or a sourcing that stops before its end block,
# exit 2 naming the tree as given, with what it printed.
list_tree() {
  local role="$1" tree="$2" path="$3"
  if ! (cd "${path}" && { [[ ! -d tests ]] || find tests \( -type f -o -type l \) -print; }) > "${WORK}/${role}.files" 2> "${WORK}/${role}.err"; then
    echo "tag-run: the ${role} tree ${tree}: its files under tests/ cannot be listed" >&2
    sed 's/^/  /' "${WORK}/${role}.err" >&2; exit 2
  fi
  if ! bash -c "${DEFS}" _ "${path}" "${WORK}/${role}.defs" > "${WORK}/${role}.err" 2>&1; then
    echo "tag-run: the ${role} tree ${tree}: its fixture files do not source" >&2
    sed 's/^/  /' "${WORK}/${role}.err" >&2; exit 2
  fi
  if [[ "$(tail -n 1 "${WORK}/${role}.defs")" != $'\t@@\tend' ]]; then
    echo "tag-run: the ${role} tree ${tree}: its fixture files stop before the last one is sourced" >&2
    sed 's/^/  /' "${WORK}/${role}.err" >&2; exit 2
  fi
}
list_tree head "${HEAD_TREE}" "${HEAD_P}"
list_tree since "${SINCE_TREE}" "${SINCE_P}"

# The pick, as the header says: the names of the picked fx_ functions, without fx_, one a line.
# shellcheck disable=SC2016 # perl's own variables
perl -e '
  use strict; use warnings; use Cwd qw(realpath);
  my ($w, %tree) = ($ARGV[0], head => $ARGV[1], since => $ARGV[2]);
  sub lines { my ($f) = @_; open(my $h, "<", $f) or die "tag-run: $f: $!\n"; chomp(my @l = <$h>); return @l }
  # under <path> <set> — whether <path>, or a folder above it, is in <set>.
  sub under { my ($s, $set) = @_; while (1) { return 1 if $set->{$s}; $s =~ s{/[^/]*$}{} or return 0 } }
  # bytes <path> — what a file holds, or for a link its target, so two trees can be compared.
  sub bytes {
    my ($p) = @_;
    return "link\0" . readlink($p) if -l $p;
    open(my $h, "<:raw", $p) or die "tag-run: $p: $!\n"; local $/; my $d = <$h>; return defined $d ? "file\0$d" : "file\0";
  }
  my %has = map { my $r = $_; ($r => { map { $_ => 1 } lines("$w/$r.files") }) } qw(head since);
  my %touched;
  for my $p (keys %{$has{head}}, keys %{$has{since}}) {
    next if exists $touched{$p};
    my @b = map { $has{$_}{$p} ? bytes("$tree{$_}/$p") : undef } qw(head since);
    $touched{$p} = 1 if !defined $b[0] || !defined $b[1] || $b[0] ne $b[1];
  }
  # What each file defines, in either tree, by its path from the tree root; and the head fx_ file of
  # each. A variable belongs to each file whose block lists it.
  my (%defs, %fx);
  for my $r (qw(head since)) {
    my ($t, $block) = ($tree{$r}, "");
    for (lines("$w/$r.defs")) {
      if (/^\t@@\t(.*)$/) { $block = $1; next }
      my ($kind, $name, $file);
      if ($block eq "fn") { ($kind, $name, $file) = ("fn", split(/ /, $_, 3))[0, 1, 3] }
      else { ($kind, $name, $file) = ("var", $_, $block) }
      next unless defined $file && length $file;
      my $real = (index($file, "$t/") == 0) ? $file : realpath($file);
      next unless defined $real && index($real, "$t/") == 0;
      my $rel = substr($real, length($t) + 1);
      $defs{$rel}{$name} = 1;
      $fx{$name} = $rel if $r eq "head" && $kind eq "fn" && $name =~ /^fx_/;
    }
  }
  # Each head link: the path it points to, from the tree root. A relative target is read without
  # following it, a .. going up one folder; one that leaves the tree is left out, as only paths under
  # tests/ are compared.
  my %link;
  for my $p (keys %{$has{head}}) {
    next unless -l "$tree{head}/$p";
    my $to = readlink("$tree{head}/$p");
    next unless defined $to;
    if ($to =~ m{^/}) {
      my $r = realpath($to);
      $link{$p} = substr($r, length($tree{head}) + 1) if defined $r && index($r, "$tree{head}/") == 0;
      next;
    }
    my @at = split m{/}, $p;
    my $out = 0;
    pop @at;
    for my $s (split m{/}, $to) {
      next if $s eq "" || $s eq ".";
      if ($s ne "..") { push @at, $s } elsif (@at) { pop @at } else { $out = 1; last }
    }
    $link{$p} = join "/", @at if !$out && @at;
  }
  # Each head file of code: the paths its path words can name (any) and its bare words (file), and its words.
  my %code;
  for my $p (keys %{$has{head}}) {
    next if -l "$tree{head}/$p";
    open(my $h, "<:raw", "$tree{head}/$p") or die "tag-run: $tree{head}/$p: $!\n";
    my (%any, %bare, %word);
    while (my $l = <$h>) {
      next if $l =~ /^\s*#/;
      for my $pw ($l =~ m{[A-Za-z0-9_./+@-]+}g) {
        $pw =~ s{[./]+$}{};
        next if $pw eq "";
        if (index($pw, "/") < 0) { $bare{$pw} = 1; next }
        my @parts = split m{/}, $pw, -1;
        for my $i (($parts[0] eq "" ? 1 : 0) .. $#parts) { $any{join "/", @parts[$i .. $#parts]} = 1 }
      }
      $word{$_} = 1 for $l =~ /[A-Za-z_][A-Za-z0-9_]*/g;
      $code{$p}{text} .= $l;
    }
    @{$code{$p}}{qw(any bare word)} = (\%any, \%bare, \%word);
  }
  my $added = 1;
  while ($added) {
    $added = 0;
    my (%file, %folder, %name);
    for my $p (keys %touched) {
      $name{$_} = 1 for keys %{$defs{$p} || {}};
      next unless $p =~ m{^tests/(.+)$};
      my @parts = split m{/}, $1;
      $file{$1} = 1;
      $folder{join "/", @parts[0 .. $_]} = 1 for 0 .. $#parts - 1;
    }
    for my $p (sort keys %code) {
      next if $touched{$p};
      my $c = $code{$p};
      my $hit = grep({ $folder{$_} || under($_, \%file) } keys %{$c->{any}}) || grep({ $file{$_} } keys %{$c->{bare}});
      if (!$hit) {
        for my $n (keys %name) {
          my $in = ($n =~ /^[A-Za-z_][A-Za-z0-9_]*$/) ? $c->{word}{$n} : (defined $c->{text} && $c->{text} =~ /(?<![A-Za-z0-9_])\Q$n\E(?![A-Za-z0-9_])/);
          if ($in) { $hit = 1; last }
        }
      }
      if ($hit) { $touched{$p} = 1; $added = 1 }
    }
    for my $p (sort keys %link) {
      next if $touched{$p};
      my $t = $link{$p};
      next unless under($t, \%touched) || grep { index($_, "$t/") == 0 } keys %touched;
      $touched{$p} = 1; $added = 1;
    }
  }
  print "$_\n" for sort map { substr($_, 3) } grep { $touched{$fx{$_}} } keys %fx;
' "${WORK}" "${HEAD_P}" "${SINCE_P}" > "${WORK}/picked" || { echo "tag-run: the pick could not read the trees ${HEAD_TREE} and ${SINCE_TREE}" >&2; exit 2; }

names=()
while IFS= read -r n; do names+=("${n}"); done < "${WORK}/picked"
if [[ -n "${LIST}" ]]; then
  [[ ${#names[@]} -gt 0 ]] || echo "tag run: no fixture added or edited since ${SINCE_TREE}" >&2
  cat "${WORK}/picked"; exit 0
fi
# An empty name list would run every fixture (tests/diff_run.sh runs them all when none is named).
if [[ ${#names[@]} -eq 0 ]]; then echo "tag run: no fixture added or edited since ${SINCE_TREE}"; exit 0; fi
echo "tag run: ${#names[@]} fixtures, picked by what changed under tests/ since ${SINCE_TREE}, against ${TAG_TREE}: ${names[*]}"
rm -rf "${WORK}"; trap - EXIT
exec bash "${HEAD_P}/tests/diff_run.sh" --stage "${STAGE}" --moved "${TAG_TREE}" "${HEAD_TREE}" "${names[@]}"
