import calendar, collections, os, re, time
from events_outcome import outcome

# pairs(lines, out, stop) — each key's first value, as board.sh's awk reads it: leading spaces dropped.
def pairs(lines, out, stop=None):
    for line in lines:
        if line == stop:
            break
        k, sep, v = line.partition(":")
        if sep and k not in out:
            out[k] = v.lstrip(" ")

# front_text(text) — a story's own front matter, each key's first value as pairs leaves it; CRLF
# tolerated. dataset imports it for a story's text from git.
def front_text(text):
    lines, out = [l.rstrip("\r") for l in text.split("\n")], {}
    if lines[0] == "---":
        pairs(lines[1:], out, "---")
    return out

# front(path) — the story's front matter, under what swarm.sh wrote to its state file (state_set),
# but for a key whose <key>@base: the file no longer has: a later edit to the file wins. The values
# are compared as state_value compares them, then trimmed. An epic's state is under st_dir.
def front(path, st_dir=None):
    out, st = front_text(open(path, encoding="utf-8", errors="replace").read()), {}
    try:
        pairs(open(os.path.join(st_dir or state, os.path.basename(path)[:-3]), encoding="utf-8", errors="replace").read().split("\n"), st)
    except FileNotFoundError:
        pass
    for k, v in st.items():
        if not k.endswith("@base") and st.get(k + "@base", out.get(k, "")) == out.get(k, ""):
            out[k] = v
    return {k: v.strip() for k, v in out.items()}

# quote_end(raw, i) — the index of the " that closes a quoted entry opened at raw[i]: the next "
# outside parentheses, which take a " inside them as they take everything else, and not after a \,
# which escapes the character after it; -1 when there is none.
def quote_end(raw, i):
    depth, j = 0, i + 1
    while j < len(raw):
        if raw[j] == "\\":
            j += 1
        elif raw[j] == "(":
            depth += 1
        elif raw[j] == ")":
            depth = max(depth - 1, 0)
        elif raw[j] == '"' and depth == 0:
            return j
        j += 1
    return -1

# split_touches(raw) — raw cut at each comma outside parentheses and quotes, the parentheses and what
# they hold dropped. An entry that starts (past its spaces) with a " runs to the " quote_end finds:
# its commas cut nothing and both quotes go, while an escaped \" stays as written. With no such ",
# the opening one is text. A " inside
# parentheses goes with them; any other " and every ' is text. internal/touchesrows' splitTouches is
# the Go copy.
def split_touches(raw):
    parts, cur, depth, start, end = [], "", 0, True, -1
    for i, c in enumerate(raw):
        if i == end:
            end = -1
        elif end < 0 and start and c == '"' and quote_end(raw, i) >= 0:
            end, start = quote_end(raw, i), False
        elif c == "(":
            depth, start = depth + 1, False
        elif c == ")":
            depth, start = max(depth - 1, 0), False
        elif depth == 0 and c == "," and end < 0:
            parts.append(cur); cur, start = "", True
        elif depth == 0:
            cur += c; start = start and c.isspace()
    parts.append(cur)
    return parts

def entries(fm, project_dir, repos_dir):
    # A (repo, file, function) per entry of fm's touches.
    repo, project = fm.get("repo", ""), os.path.basename(project_dir)
    parts = split_touches(fm.get("touches", "").strip().strip("[]"))
    out = []
    for p in (p.strip() for p in parts):
        m = re.match(r"([A-Za-z0-9._-]+): (.*)", p)
        r, p = (m.group(1), m.group(2).strip()) if m else (None, p)
        if not p:
            continue
        head, fr = p.split(":", 1)[0].strip(), repo if r is None else r   # a file's repo: its prefix, else the story's
        if out and "/" not in head and "." not in head \
                and not os.path.isfile(os.path.join(project_dir if fr in ("", project) else os.path.join(repos_dir, fr), head)):
            r = out[-1][0] if r is None else r
            out.append(("" if r == project else r, out[-1][1], p))
            continue
        r = fr
        f, _, fn = p.partition(":")
        out.append(("" if r == project else r, f.strip(), fn.strip()))
    return out

# A part's leading words that name no function or section: a section marker and the articles,
# compared in lower case (doc headings start with "The ...").
SKIP_WORDS = {"§", "#", "the", "a", "an"}

# part_words(part) — a part's words past its leading SKIP_WORDS (a function or section name, and the
# words after it); an empty list for a bare file, and the last word when the part has nothing past
# them (a section named A).
def part_words(part):
    words = part.split()
    for i, w in enumerate(words):
        if w.lower() not in SKIP_WORDS:
            return words[i:]
    return words[-1:]

# parts_clash(x, y) — two parts' words clash: both a bare file's, or both named and the shorter the
# start of the longer (merge and merge queue clash, merge queue and merge base do not).
def parts_clash(x, y):
    n = min(len(x), len(y))
    return x == y if n == 0 else x[:n] == y[:n]

# The append-only list files, the Python copy of internal/listfile's Set (swarm.sh merge's union
# rule): each path in LIST_NAMES, and each file right under a LIST_DIRS folder ending in its suffix.
# internal/touchesrows' comparison test fails when the two copies differ.
LIST_NAMES = ("tests/nopy_list.txt", "tests/speed_list.txt", "scripts/test-map.tsv")
LIST_DIRS = (("docs/port/", ".tsv"),)

# list_file(path) — path, as written, is one of the list files.
def list_file(path):
    return path in LIST_NAMES or any(path.startswith(d) and path.endswith(e) and "/" not in path[len(d):] for d, e in LIST_DIRS)

# overlap(a, b) — two (repo, file, part) entries clash: the same repo and file, and parts that clash
# as parts_clash says. A bare file never clashes with a part of it. Two entries that name a list file
# never clash, whatever their parts: swarm.sh merge keeps both sides there.
def overlap(a, b):
    return a[:2] == b[:2] and not list_file(a[1]) and parts_clash(part_words(a[2]), part_words(b[2]))

def deps(fm):
    return set(re.split(r"[\s,\[\]\"']+", fm.get("depends_on", "").split("#")[0]))

# links(fm) — the slugs a story waits on: its depends_on, and the stacked_on: slug story writes to its
# state file when stack_on_clash stacks it on a story it clashes with (board.sh's story_deps).
def links(fm):
    return deps(fm) | deps({"depends_on": fm.get("stacked_on", "")})

# ok_events(path) — {(command, target): [secs, ...]} of events.tsv's ok lines; empty with no file.
# A line's place in the file adds under a second, so two lines in one second keep their order (a
# conductor's restart logs the old run's report, then its conduct).
def ok_events(path):
    out = collections.defaultdict(list)
    try:
        lines = open(path, encoding="utf-8", errors="replace").read().split("\n")
    except FileNotFoundError:
        return out
    for i, e in enumerate(l.split("\t") for l in lines):
        o = outcome(e)
        if len(e) == 5 and (o == "ok" or o.startswith("ok (")):
            try:
                out[e[1], e[2]].append(calendar.timegm(time.strptime(e[0], "%Y-%m-%dT%H:%M:%SZ")) + i / len(lines))
            except ValueError:
                pass
    return out
