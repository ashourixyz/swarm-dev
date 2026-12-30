# select_tests.py — scripts/select-tests.sh's logic: the tests/*_test.sh files to run for a branch.
#
# select_tests.py prints, one per line, the test files that cover the paths the branch changed
# against its merge base with origin/main (committed, uncommitted and untracked; a rename by both
# paths), from scripts/test-map.tsv. It fails toward more: a path no row matches, a `named` row that
# finds no test, a `self` test that is gone or a git command that fails selects every
# tests/*_test.sh, which scripts/test.sh logs as `all`, and says why on stderr; an empty selection
# says so on stderr too. An `all` row (bin/swarm.sh and bin/binary.sh have one) selects every test as well.
# stdout is the list alone.
# A test's text, for a `named` row, takes in each helper under tests/ it names (test_text), test_helpers.sh aside.
# A test split into parts (tests/x_test.sh with tests/x_part<k>_test.sh) is picked whole: the parts come
# with tests/x_test.sh, so a map row names that file alone.
# select_tests.py --known prints the tests the map selects for the paths it is sure of, and for each
# path that would select every test only its row's floor: it names that path on stderr, and why, as
# one CI's full run covers. A git command that fails leaves every path out. It prints nothing when no
# test is left; scripts/select-tests.sh --run runs this list.
# --known prints nothing, and says why on stderr, for a branch whose only commits since origin last had
# it are merges of origin/main that git made clean, with nothing uncommitted or untracked (merge_only):
# the merge holds no change of the builder's own, so it goes up at once and CI's full run tests it.
# select_tests.py --pulls prints `<count><TAB><path>` for each changed path, most first: how many tests that
# path alone selects, a path that would select every test counting only its row's floor. scripts/select-tests.sh
# --run names the top few of them when the selection is over its limit and it leaves the run to CI.
# select_tests.py --check-map reads paths from stdin (`git ls-files`) and names each one under bin/,
# scripts/, commands/, hooks/ or docs/, and each Go file, go.mod or go.sum wherever it sits, that no
# row matches; it exits 1 when there is one.
# Every mode reads the map and tests/ of the git checkout the current directory is in, and exits 2 on a
# map that does not parse. A test file the map lists that is not there is skipped.
import functools
import glob
import os
import re
import subprocess
import sys

MAP = "scripts/test-map.tsv"
TESTS = "tests/*_test.sh"
PART = re.compile(r"_part\d+_test\.sh\Z")   # a part's file name after its test's
BASE = "origin/main"
KEYWORDS = ("named", "self", "all", "none")
ALONE = ("all", "none")
KNOWN = ", ".join(KEYWORDS)
MAPPED_DIRS = ("bin/", "scripts/", "commands/", "hooks/", "docs/")
# Go code is a kind of file, not one directory: a .go file, go.mod or go.sum anywhere must have a row.
GO_FILE = re.compile(r"(?:\.go|(?:^|/)go\.(?:mod|sum))\Z")
# The selector's own test: its fixture names real paths it does not test, so it counts as naming none.
NOT_NAMERS = ("tests/select_tests_test.sh",)
# A basename is named when no word character, '-' or '.' runs on before it, nor a word character or
# '-' after it: swarm.md is not plan-swarm.md, test.sh is not select_test.sh.
BEFORE, AFTER = r"(?<![\w.-])", r"(?![\w-])"


class MapError(Exception):
    pass


# glob_re(pattern) — the pattern as a regex over a whole path: ** spans directories, * and ? do not.
def glob_re(pattern):
    out = ""
    for part in re.split(r"(\*\*|\*|\?)", pattern):
        out += {"**": ".*", "*": "[^/]*", "?": "[^/]"}.get(part, re.escape(part))
    return re.compile(out + r"\Z")


# load_map(root) — the map's rows in order: (line number, [glob regex], [targets]). Each row is
# <glob>[ <glob>...]<TAB><target>[ <target>...]; # starts a comment.
def load_map(root):
    rows = []
    with open(os.path.join(root, MAP), encoding="utf-8") as f:
        for n, line in enumerate(f, 1):
            line = line.split("#", 1)[0].rstrip()
            if not line:
                continue
            globs, sep, targets = line.partition("\t")
            globs, targets = globs.split(), targets.split()
            if not sep or not globs or not targets:
                raise MapError(f"{MAP}:{n}: not <glob><TAB><targets>")
            for t in targets:
                if t not in KEYWORDS and not glob_re(TESTS).match(t):
                    raise MapError(f"{MAP}:{n}: {t} is neither a test file nor one of {KNOWN}")
            if len(targets) > 1 and any(t in ALONE for t in targets):
                raise MapError(f"{MAP}:{n}: all and none stand alone")
            # A deleted test is skipped, so the PRs of no-more-bash that delete bash tests do not all edit
            # this map and conflict. A row left with no test selects none: Go tests cover its paths.
            targets = [t for t in targets if t in KEYWORDS or os.path.isfile(os.path.join(root, t))] or ["none"]
            rows.append((n, [glob_re(g) for g in globs], targets))
    return rows


# row_for(rows, path) — the first row with a glob that matches the path, or None.
def row_for(rows, path):
    for row in rows:
        if any(g.match(path) for g in row[1]):
            return row
    return None


def all_tests(root):
    return sorted(os.path.relpath(p, root) for p in glob.glob(os.path.join(root, TESTS)))


# with_parts(tests, picked) — the picked tests, sorted, with each part of one that is split: a part,
# tests/x_part<k>_test.sh, runs a share of tests/x_test.sh's cases.
def with_parts(tests, picked):
    return sorted(picked | {t for t in tests if PART.sub("_test.sh", t) in picked})


# HELPERS: the files under tests/ a test can source or copy, the *_test.sh files and test_helpers.sh
# aside. Every test sources test_helpers.sh, so its text would make each path it names select every test.
HELPERS = "tests/*.sh"
SHARED_HELPER = "tests/test_helpers.sh"


# helpers(root) — each helper's path (HELPERS), its name and the regex that finds that name in a test. Listed
# once a run: listed again for each test and each changed path, they took most of a run's time.
@functools.lru_cache(maxsize=None)
def helpers(root):
    found = sorted(os.path.relpath(p, root) for p in glob.glob(os.path.join(root, HELPERS)))
    return [(h, os.path.basename(h), re.compile(BEFORE + re.escape(os.path.basename(h)) + AFTER)) for h in found
            if not h.endswith("_test.sh") and h != SHARED_HELPER]


# test_text(root, t) — a test's text, then the text of each helper under tests/ it names (HELPERS):
# a fixture file the test sources holds its stubs, the
# files it copies and the swarm.sh commands it runs. One level: a helper's own helpers are not read.
# Read once a run, as each changed path asks for every test's.
@functools.lru_cache(maxsize=None)
def test_text(root, t):
    text = read(root, t) or ""
    for h, name, word in helpers(root):
        if name in text and word.search(text):   # `in` first: a search for each of the 300 is slow
            text += "\n" + (read(root, h) or "")
    return text


# naming(root, tests, path) — the tests whose text, a helper's they name included (test_text), names
# the path's basename, read now, so a test added since the map was written is found; NOT_NAMERS never
# count.
def naming(root, tests, path):
    word = re.compile(BEFORE + re.escape(os.path.basename(path)) + AFTER)
    return [t for t in tests if t not in NOT_NAMERS and word.search(test_text(root, t))]


# by_row(root, rows, tests, path) — (the tests the path's row selects, why), why None or the reason it
# selects every test. With a why, the tests are the row's floor alone.
def by_row(root, rows, tests, path):
    row = row_for(rows, path)
    if row is None:
        return set(), f"{path}: no row in {MAP} matches it"
    n, _, targets = row
    if targets == ["all"]:
        return set(), f"{path}: {MAP}:{n} maps it to all"
    picked, why = set(), None
    for t in targets:
        if t == "named":
            found = naming(root, tests, path)
            if not found:
                why = f"{path}: no test names {os.path.basename(path)}"
            picked.update(found)
        elif t == "self":
            if path not in tests:
                why = f"{path}: the test is gone"
            else:
                picked.add(path)
        elif t != "none":
            picked.add(t)
    return picked, why


# select(root, rows, paths, known=False) — (the tests to run, gaps). gaps is [] or, for every test,
# [(path, why)]: the first path the map cannot select for. With known, gaps holds every such path, and
# the tests are those the map selects for the other paths plus each gap's row floor.
def select(root, rows, paths, known=False):
    tests, picked, gaps = all_tests(root), set(), []
    for path in paths:
        found, why = by_row(root, rows, tests, path)
        if why:
            gaps.append((path, why))
            if not known:
                return None, gaps
        picked |= found
    return with_parts(tests, picked), gaps


def git(root, *args):
    return subprocess.run(("git", "-C", root) + args, check=True, capture_output=True, text=True).stdout


def merge_base(root):
    return git(root, "merge-base", "HEAD", BASE).strip()


# changed(root, base) — every path that differs from the merge base in the working tree, both sides
# of a rename, and every untracked path git does not ignore.
def changed(root, base):
    paths = git(root, "diff", "-z", "--name-only", "--no-renames", base).split("\0")
    paths += git(root, "ls-files", "-z", "--others", "--exclude-standard").split("\0")
    return sorted({p for p in paths if p})


# merge_only(root) — why the branch needs no local test, or None. HEAD is on a branch origin has and
# holds origin's copy of it, the working tree holds no change (tracked or untracked), and every commit HEAD has that neither origin's
# copy of the branch nor BASE has is a two-parent merge whose second parent BASE has and whose tree is
# the one git's own merge of its two parents gives (git merge-tree --write-tree): a merge of the base
# with no change of the builder's own, no conflict it resolved. A git command that fails, a conflict
# merge-tree reports or a git too old for --write-tree gives None, so the tests run as before.
def merge_only(root):
    try:
        branch = git(root, "symbolic-ref", "-q", "--short", "HEAD").strip()
        pushed = f"refs/remotes/origin/{branch}"
        if git(root, "status", "--porcelain", "--untracked-files=all").strip():
            return None
        # A branch rewound past what origin has would push away commits rev-list below cannot see.
        if subprocess.run(("git", "-C", root, "merge-base", "--is-ancestor", pushed, "HEAD"), capture_output=True).returncode != 0:
            return None
        new = [line.split() for line in git(root, "rev-list", "--parents", "HEAD", "^" + pushed, "^" + BASE).splitlines()]
        if not new:
            return None
        for commit, *parents in new:
            if len(parents) != 2:
                return None
            if subprocess.run(("git", "-C", root, "merge-base", "--is-ancestor", parents[1], BASE), capture_output=True).returncode != 0:
                return None
            clean = git(root, "merge-tree", "--write-tree", parents[0], parents[1]).split("\n")[0].strip()
            if clean != git(root, "rev-parse", f"{commit}^{{tree}}").strip():
                return None
    except subprocess.CalledProcessError:
        return None
    return (f"no test to run: every commit since origin/{branch} is a merge of {BASE} that git made clean, "
            "with no change of your own: push it now and let CI's full run test it")


def read(root, path):
    try:
        with open(os.path.join(root, path), encoding="utf-8", errors="replace") as f:
            return f.read()
    except FileNotFoundError:
        return None


# pulls(root, rows, paths) — (count, path) for each changed path: how many tests that path alone
# selects, as --known would count it (a path that would select every test counts only its row's floor),
# most first, then by path. scripts/select-tests.sh --run names the top few when it leaves a big selection to CI.
def pulls(root, rows, paths):
    tests, got = all_tests(root), []
    for path in paths:
        found, _ = by_row(root, rows, tests, path)
        got.append((len(with_parts(tests, found)), path))
    return sorted(got, key=lambda c: (-c[0], c[1]))


def check_map(rows, paths):
    return [p for p in paths if (p.startswith(MAPPED_DIRS) or GO_FILE.search(p)) and row_for(rows, p) is None]


def main(argv):
    if argv[1:] not in ([], ["--known"], ["--check-map"], ["--pulls"]):
        print("usage: select_tests.py [--known | --check-map | --pulls]", file=sys.stderr)
        return 2
    try:
        root = subprocess.run(("git", "rev-parse", "--show-toplevel"), check=True, capture_output=True, text=True).stdout.strip()
        rows = load_map(root)
    except (subprocess.CalledProcessError, OSError, MapError) as e:
        why = e.stderr.strip() if isinstance(e, subprocess.CalledProcessError) else e
        print(f"select-tests: {why}", file=sys.stderr)
        return 2
    if argv[1:] == ["--check-map"]:
        missing = check_map(rows, [line.rstrip("\n") for line in sys.stdin if line.strip()])
        for p in missing:
            print(f"select-tests: {p}: no row in {MAP} matches it")
        return 1 if missing else 0
    if argv[1:] == ["--pulls"]:
        try:
            for count, path in pulls(root, rows, changed(root, merge_base(root))):
                print(f"{count}\t{path}")
        except subprocess.CalledProcessError:
            pass   # a caller that gets no line names no file
        return 0
    known = argv[1:] == ["--known"]
    why = merge_only(root) if known else None
    if why:
        print(f"select-tests: {why}", file=sys.stderr)
        return 0
    try:
        picked, gaps = select(root, rows, changed(root, merge_base(root)), known)
    except subprocess.CalledProcessError as e:
        picked, gaps = None, [(None, f"git {e.cmd[3]} failed: {e.stderr.strip()}")]
    if known:
        for path, why in gaps:
            name = path or "every path"
            why = why.removeprefix(name + ": ")
            print(f"select-tests: {name}: not run here, as CI's full run covers it: {why}", file=sys.stderr)
        picked = picked or []
    elif picked is None:
        print(f"select-tests: every test: {gaps[0][1]}", file=sys.stderr)
        picked = all_tests(root)
    if not picked and not gaps:
        print("select-tests: no test file covers this branch's changes", file=sys.stderr)
    for t in picked:
        print(t)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
