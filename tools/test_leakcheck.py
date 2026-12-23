"""Tests of tools/leakcheck.py: python3 -m unittest tools/test_leakcheck.py"""
import os
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).parent))
import leakcheck


class TheRunsOwnSurroundingsAreNotLeftovers(unittest.TestCase):
    def test_the_shell_above_the_checker_is_not_a_leftover_but_a_stray_process_is(self):
        with tempfile.TemporaryDirectory() as base:
            run = leakcheck.new_run(Path(base) / "hlc", owner=os.getpid())
            # a shell whose own command line names the run and which runs the checker below it, as a terminal tool whose command text
            # names the directory does; and a stray process beside it
            probe = f"import sys; sys.path.insert(0, {str(Path(__file__).parent)!r}); import leakcheck, pathlib; print(*[l.split()[0] for l in leakcheck.processes(pathlib.Path({str(run)!r}))])"
            stray = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)", str(run)])
            try:
                shell = subprocess.run(["sh", "-c", f'{sys.executable} -c "$1"; : {run}', "sh", probe], capture_output=True, text=True)
                found = shell.stdout.split()
                self.assertIn(str(stray.pid), found, shell.stderr)
                self.assertEqual(len(found), 1, found)  # the shell and the checker are left out
            finally:
                stray.kill()
                stray.wait()
                leakcheck.remove(run)

    def test_a_process_above_this_one_is_left_out(self):
        self.assertEqual(leakcheck.ancestry(10, {10: 5, 5: 1, 7: 1}), {10, 5, 1})
        self.assertEqual(leakcheck.ancestry(7, {7: 7}), {7})


class EndRemovesItsDirectory(unittest.TestCase):
    def test_a_leaking_run_with_nothing_running_is_removed(self):
        with tempfile.TemporaryDirectory() as base:
            run = leakcheck.new_run(Path(base) / "hlc")
            (run / "tmp" / "leftover").write_text("x")
            self.assertEqual(leakcheck.end(run), 1)
            self.assertFalse(run.exists())

    def test_a_read_only_tree_is_removed(self):
        with tempfile.TemporaryDirectory() as base:
            run = leakcheck.new_run(Path(base) / "hlc")
            mod = run / "tmp" / "mod" / "pkg"
            mod.mkdir(parents=True)
            (mod / "f.go").write_text("x")
            (mod / "f.go").chmod(0o444)
            mod.chmod(0o555)
            leakcheck.end(run)
            self.assertFalse(run.exists())

    def test_a_fixed_directory_is_reused_only_when_free(self):
        with tempfile.TemporaryDirectory() as base:
            at = Path(base) / "hlc"
            first = leakcheck.new_run(at, owner=os.getpid())
            self.assertEqual(first, at)
            other = leakcheck.new_run(at, owner=os.getpid())  # its owner lives
            self.assertNotEqual(other, first)
            leakcheck.remove(other)
            (first / "owner").write_text("999999999")
            ro = first / "tmp" / "ro"
            ro.mkdir()
            ro.chmod(0o555)
            self.assertEqual(leakcheck.new_run(at, owner=os.getpid()), first)
            (first / "owner").write_text("999999999")
            p = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)", str(first)])  # a past run's leftover
            try:
                kept = leakcheck.new_run(at, owner=os.getpid())
                self.assertNotEqual(kept, first)
                self.assertTrue(first.exists())
                leakcheck.remove(kept)
            finally:
                p.kill()
                p.wait()

    def test_a_run_with_a_live_process_is_kept(self):
        with tempfile.TemporaryDirectory() as base:
            run = leakcheck.new_run(Path(base) / "hlc")
            p = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)", str(run)])
            try:
                self.assertEqual(leakcheck.end(run), 1)
                self.assertTrue(run.exists())
            finally:
                p.kill()
                p.wait()


class Slots(unittest.TestCase):
    """A run with no directory of its own takes the first free of the fixed slots, so its TMPDIR, and go test's cache, repeat."""

    def setUp(self):
        base = tempfile.TemporaryDirectory()
        self.addCleanup(base.cleanup)
        self.base = Path(base.name)
        self.slots = [self.base / f"hlc.{i}" for i in range(2)]
        self.lock = self.base / "hlc.lock"
        self.made: list[Path] = []
        self.addCleanup(lambda: [leakcheck.remove(p) for p in self.made if p.exists()])

    def new(self, owner: int | None = None) -> Path:
        run = leakcheck.new_run(owner=os.getpid() if owner is None else owner, slots=self.slots, lock=self.lock)
        self.made.append(run)
        return run

    def test_two_begins_at_once_get_different_slots(self):
        gate = threading.Barrier(2)
        got: list[Path] = []

        def begin():
            gate.wait()
            got.append(self.new())

        threads = [threading.Thread(target=begin) for _ in range(2)]
        for t in threads:
            t.start()
        for t in threads:
            t.join()
        self.assertEqual(sorted(got), self.slots)

    def test_a_slot_whose_owner_has_exited_is_reused(self):
        first = self.new(owner=999999999)
        self.assertEqual(first, self.slots[0])
        self.assertEqual(self.new(), self.slots[0])

    def test_a_slot_with_a_live_owner_is_skipped(self):
        self.assertEqual(self.new(), self.slots[0])
        self.assertEqual(self.new(), self.slots[1])

    def test_all_slots_busy_gives_a_new_directory(self):
        self.new()
        self.new()
        extra = self.new()
        self.assertNotIn(extra, self.slots)
        self.assertTrue(extra.name.startswith("hlc."))


class OwnSlot(unittest.TestCase):
    def test_a_checkout_gets_the_same_tmpdir_every_run_and_another_checkout_another(self):
        a, b = Path("/x/tree-a"), Path("/x/tree-b")
        self.assertEqual(leakcheck.own_slot(a), leakcheck.own_slot(a))
        self.assertNotEqual(leakcheck.own_slot(a), leakcheck.own_slot(b))

    def test_a_run_with_no_directory_given_takes_the_own_slot_first(self):
        mine = leakcheck.own_slot()
        if leakcheck.in_use(mine):
            self.skipTest("a run of this checkout is using its slot")
        with tempfile.TemporaryDirectory() as lock:
            first = leakcheck.new_run(owner=999999999, lock=Path(lock) / "l")
            try:
                self.assertEqual(first, mine)
                self.assertEqual(leakcheck.new_run(owner=999999999, lock=Path(lock) / "l"), mine)
            finally:
                leakcheck.remove(mine)


class Mentions(unittest.TestCase):
    def test_a_slot_is_named_only_as_a_whole_path(self):
        slot = Path("/tmp/hlc.0")
        self.assertTrue(leakcheck.mentions("go test -o /tmp/hlc.0/tmp/x", slot))
        self.assertTrue(leakcheck.mentions("tmux -S /tmp/hlc.0", slot))
        self.assertFalse(leakcheck.mentions("tmux -S /tmp/hlc.0k3x/s", slot))
        self.assertFalse(leakcheck.mentions("tmux -S /tmp/hlc.01/s", slot))


    def test_a_protected_store_is_the_runs_only_under_its_whole_path(self):
        with tempfile.TemporaryDirectory() as base:
            protected = Path(base) / "protected"
            run = Path(base) / "hlc.0"
            run.mkdir()
            mark = leakcheck.slug(run.resolve())
            for name in (mark + "-tmp-home", mark + "i9-goyo-tmp-home", mark + "1-tmp-home", "-other" + mark + "-tmp-home"):
                (protected / name).mkdir(parents=True)
            self.assertEqual([p.name for p in leakcheck.stores(run, protected)], [mark + "-tmp-home"])


class SweepKept(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp()).resolve()
        self.addCleanup(subprocess.run, ["rm", "-rf", str(self.root)])

    def run_dir(self, name: str, old: bool = True, owner: int | None = None) -> Path:
        p = self.root / f"hlc.{name}"
        (p / "tmp").mkdir(parents=True)
        if owner is not None:
            (p / "owner").write_text(str(owner))
        if old:
            t = time.time() - leakcheck.KEEP_S - 60
            os.utime(p, (t, t))
        return p

    def holding(self, run: Path) -> None:
        """A process that names run on its command line, alive until the test ends."""
        proc = subprocess.Popen(["sh", "-c", "sleep 30; :", "sh", str(run / "tmp" / "home")])
        self.addCleanup(proc.wait)
        self.addCleanup(proc.kill)
        for _ in range(100):  # until ps shows the child as it runs, not as the fork
            if str(run) in subprocess.run(["ps", "-ww", "-o", "command=", "-p", str(proc.pid)], capture_output=True, text=True).stdout:
                return
            time.sleep(0.02)
        self.fail("the holding process never showed")

    def test_an_old_run_no_process_names_goes(self):
        p = self.run_dir("old")
        leakcheck.sweep_kept(self.root)
        self.assertFalse(p.exists())

    def test_a_run_under_a_day_old_stays(self):
        p = self.run_dir("fresh", old=False)
        leakcheck.sweep_kept(self.root)
        self.assertTrue(p.exists())

    def test_a_run_a_process_names_on_its_command_line_stays(self):
        p = self.run_dir("argv")
        self.holding(p)
        leakcheck.sweep_kept(self.root)
        self.assertTrue(p.exists())

    def test_a_run_whose_owner_still_runs_stays(self):
        p = self.run_dir("owned", owner=os.getpid())
        leakcheck.sweep_kept(self.root)
        self.assertTrue(p.exists())

    def test_a_run_whose_owner_has_exited_goes(self):
        gone = subprocess.Popen(["true"])
        gone.wait()
        p = self.run_dir("orphaned", owner=gone.pid)
        leakcheck.sweep_kept(self.root)
        self.assertFalse(p.exists())

    def test_nothing_goes_when_the_processes_cannot_be_listed(self):
        p = self.run_dir("blind")
        for failed in (subprocess.CompletedProcess([], 1, "", "ps: error"), OSError("no ps")):
            with mock.patch.object(leakcheck.subprocess, "run", side_effect=[failed]):
                leakcheck.sweep_kept(self.root)
            self.assertTrue(p.exists())


if __name__ == "__main__":
    unittest.main()
