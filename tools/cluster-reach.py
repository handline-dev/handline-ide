#!/usr/bin/env python3
"""Whether a change reaches what runs between machines: tools/cluster-reach.py <changed path>... prints one line saying which way it
went and exits 0 (run go/internal/clustertest) or 1 (skip it).

What runs between machines is the packages the cluster tests drive: the runner, the nodes, the relay and link, the cluster and
the project folders, the test harness itself, and hl, which the scenarios run. The set is the import closure of those (go list), so a
package a new import pulls in joins it with no list to edit. A change to a file in one of those packages, to a built binary's main
(cmd/), or to anything that changes how every package is built or tested (go.mod, a migration, a file outside go/ that is not a
doc or an app file) runs them; a change that stays in the other packages, such as the reads or the watchers, does not.
Local runs only: CI and the nightly run keep running the cluster tests on every push to main."""
import importlib.util
import os
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOTS = ["./internal/runner", "./internal/nodes", "./internal/relay", "./internal/cluster", "./internal/projectdir",
         "./internal/clustertest", "./cmd/hl"]
# The daemon wires them together, so its own files count; what it imports for its views (reads, watcher) does not join with it.
OWN_ONLY = ["./internal/daemon"]

_spec = importlib.util.spec_from_file_location("go_affected", os.path.join(HERE, "go-affected.py"))
go_affected = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(go_affected)


def closure_dirs(root: str = os.path.dirname(HERE)) -> set[str]:
    """The directories of the packages of this repo that ROOTS import, ROOTS included."""
    out = subprocess.run(["go", "list", "-deps", "-f", "{{if not .Standard}}{{.Dir}}{{end}}", *ROOTS], cwd=os.path.join(root, "go"),
                         capture_output=True, text=True, check=True).stdout
    own = {os.path.join(root, "go", p[2:]) for p in OWN_ONLY}
    return {d for d in out.split() if d.startswith(root + "/go/")} | own


def reaches(paths: list[str], dirs: set[str], root: str = os.path.dirname(HERE)) -> str:
    """The first changed path that reaches cluster code, "" when none does."""
    for path in paths:
        if go_affected.full(path) or os.path.basename(path) in ("go.mod", "go.sum", "go.work") or path.startswith("go/cmd/"):
            return path
        d = os.path.dirname(os.path.join(root, path))
        while d.startswith(root + "/go"):
            if d in dirs:
                return path
            d = os.path.dirname(d)
    return ""


def main(paths: list[str]) -> int:
    hit = reaches(paths, closure_dirs())
    if hit:
        print(f"cluster tests: run, {hit} reaches cluster code")
        return 0
    print("cluster tests: skipped, the change reaches no cluster code")
    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
