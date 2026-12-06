# retro's sections: every retro_<name>.py beside this file and every Go section, in name order, each
# under a `## <name>` line and after a blank line. A Go section is one with a marker, an empty file
# bin/sections/retro/<name>; a name that is both a .py file and a marker fails the run before any
# section runs. A .py section is a script run with the context as its globals: tag (the window's tag),
# day (its commit's day, YYYY-MM-DD), project and board (the project and board dirs), events and
# findings (the events.tsv and findings.tsv paths), memory (the lead's memory folder) and findings_open
# (a file holding out_of_scope_findings' lines for the window's day). A Go section runs as
# `$SWARM_SECTION_BIN _section retro <name> <the context arguments>` with this run's environment
# (internal/sections/retro.go). SWARM_SECTION_BIN is bin/lib/reports.sh's section_bin: the binary, or
# ! and why there is none, which each Go section then prints as its error. A section makes no gh call:
# retro is read-only and asks gh nothing. So a new section is a new file, and this one never changes.
# A section that raises prints `error: <name>: <message>` under its heading, the others still run, and
# retro exits 1; so does one that calls sys.exit with a failing code (sys.exit() or sys.exit(0) only
# ends that section), and a Go section that exits non-zero. bin/lib comes first on sys.path
# (SWARM_LIB, under python3 -I), so a section imports bin/lib's report.py, never a file of that name in
# the project. The environment holds SWARM_FINDING_REVIEWERS, so report.py's finding readers can read
# findings.tsv.
import glob, os, runpy, subprocess, sys, traceback
sys.path.insert(0, os.environ["SWARM_LIB"])
KEYS = "tag day project board events findings memory findings_open".split()
ctx = dict(zip(KEYS, sys.argv[1:len(KEYS) + 1]))
here = os.path.dirname(os.path.abspath(__file__))
pys = {os.path.basename(p)[len("retro_"):-len(".py")] for p in glob.glob(os.path.join(glob.escape(here), "retro_*.py"))}
markers = os.path.join(os.path.dirname(here), "sections", "retro")
gos = {os.path.basename(p) for p in glob.glob(os.path.join(glob.escape(markers), "*"))}
both = sorted(pys & gos)
if both:
    sys.exit(f"retro: {', '.join(both)}: both bin/lib/retro_<name>.py and a Go section's marker bin/sections/retro/<name>; a section is one or the other")
names = sorted(pys | gos)
section_bin = os.environ.get("SWARM_SECTION_BIN", "")


def run_go(name):
    """Run Go section <name> through the binary; return its error line, or None."""
    if not section_bin:
        return "SWARM_SECTION_BIN names no swarm binary to run it"
    if section_bin.startswith("!"):
        return section_bin[1:]
    rc = subprocess.run([section_bin, "_section", "retro", name, *sys.argv[1:len(KEYS) + 1]], stdin=subprocess.DEVNULL).returncode
    return f"exit {rc}" if rc else None


failed = False
for i, name in enumerate(n for n in names if n != "report"):
    print(("\n" if i else "") + f"## {name}", flush=True)
    if name in gos:
        try:
            why = run_go(name)
        except OSError as e:
            why = str(e)
        if why:
            print(f"error: {name}: {why}")
            failed = True
        sys.stdout.flush()
        continue
    try:
        runpy.run_path(os.path.join(here, f"retro_{name}.py"), init_globals=dict(ctx), run_name="__main__")
    except SystemExit as e:
        if e.code not in (None, 0):
            print(f"error: {name}: exit {e.code}")
            failed = True
    except Exception as e:
        print(f"error: {name}: {e}")
        traceback.print_exc()
        failed = True
    sys.stdout.flush()
sys.exit(1 if failed else 0)
