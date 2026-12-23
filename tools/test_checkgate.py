"""Tests of tools/checkgate.py: python3 -m unittest tools/test_checkgate.py"""
import os
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import checkgate


class Slots(unittest.TestCase):
    def test_default_is_one_slot_up_to_twelve_cores_then_a_core_in_eight(self):
        self.assertEqual([checkgate.default_slots(n) for n in (1, 12, 16, 32)], [1, 1, 2, 4])
        self.assertEqual(checkgate.width(12), 6)
        self.assertEqual(checkgate.width(1), 1)
        self.assertEqual(checkgate.width(12, 0.5), 11)  # quiet: the idle cores
        self.assertEqual(checkgate.width(12, 0), 12)
        self.assertEqual(checkgate.width(12, 8), 6)  # busy: the half is the floor
        self.assertEqual(checkgate.width(12, 100), 6)  # overloaded
        self.assertEqual(checkgate.width(12, -3), 12)  # never above the cores
        self.assertEqual(checkgate.width(1, 0), 1)

    def test_a_waiter_says_so_once_and_takes_the_slot_when_the_holder_lets_go(self):
        with tempfile.TemporaryDirectory() as d:
            prefix = f"{d}/gate"
            first = checkgate.acquire(1, prefix)
            said, got = [], []
            t = threading.Thread(target=lambda: got.append(checkgate.acquire(1, prefix, 0.02, said.append)))
            t.start()
            time.sleep(0.2)
            self.assertEqual(said, ["waiting for 1 other check(s) on this machine"])
            self.assertEqual(got, [])
            first.close()
            t.join(5)
            self.assertEqual(len(got), 1)

    def test_a_holder_that_died_frees_its_slot(self):
        with tempfile.TemporaryDirectory() as d:
            prefix = f"{d}/gate"
            code = f"import sys; sys.path.insert(0, {str(Path(__file__).parent)!r}); import checkgate, time; f = checkgate.acquire(1, {prefix!r}); print('held', flush=True); time.sleep(60)"
            p = subprocess.Popen([sys.executable, "-c", code], stdout=subprocess.PIPE, text=True)
            self.assertEqual(p.stdout.readline().strip(), "held")
            self.assertIsNone(checkgate._try(Path(f"{prefix}.0")))
            p.kill()
            p.wait()
            self.assertIsNotNone(checkgate.acquire(1, prefix, 0.02))

    def test_more_slots_let_more_runs_hold_at_once(self):
        with tempfile.TemporaryDirectory() as d:
            prefix = f"{d}/gate"
            a, b = checkgate.acquire(2, prefix), checkgate.acquire(2, prefix)
            self.assertIsNone(checkgate._try(Path(f"{prefix}.0")))
            self.assertIsNone(checkgate._try(Path(f"{prefix}.1")))
            a.close()
            b.close()

    def test_a_marked_waiter_takes_the_slot_before_an_earlier_unmarked_one(self):
        with tempfile.TemporaryDirectory() as d:
            prefix = f"{d}/gate"
            holder = checkgate.acquire(1, prefix)
            order = []

            def wait(name, first):
                checkgate.acquire(1, prefix, 0.02, first=first).close()
                order.append(name)

            plain = threading.Thread(target=wait, args=("plain", False))
            plain.start()
            time.sleep(0.2)
            landing = threading.Thread(target=wait, args=("landing", True))
            landing.start()
            time.sleep(0.2)
            holder.close()
            plain.join(5)
            landing.join(5)
            self.assertEqual(order, ["landing", "plain"])

    def test_a_marked_waiter_that_died_blocks_no_one(self):
        with tempfile.TemporaryDirectory() as d:
            prefix = f"{d}/gate"
            Path(f"{prefix}.first.1.2").write_text("")
            self.assertIsNotNone(checkgate.acquire(1, prefix, 0.02))


class Run(unittest.TestCase):
    def test_the_command_runs_niced_and_capped_and_its_status_comes_back(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = subprocess.run(
                [sys.executable, checkgate.__file__, "run", sys.executable, "-c",
                 "import os,sys; print(os.nice(0), os.environ['CHECK_WIDTH'], os.environ['GOMAXPROCS']); sys.exit(3)"],
                capture_output=True, text=True,
                env=dict({k: v for k, v in os.environ.items() if k not in ("GITHUB_ACTIONS", "CHECK_GATE_HELD")}, CHECK_GATE_PREFIX=f"{tmp}/gate"),
            )
        self.assertEqual(out.returncode, 3)
        n, w, g = out.stdout.split()
        self.assertEqual(int(n), checkgate.NICE)
        self.assertEqual(w, g)

    def test_in_ci_the_command_runs_as_it_is(self):
        out = subprocess.run(
            [sys.executable, checkgate.__file__, "run", sys.executable, "-c", "import os; print(os.nice(0), 'CHECK_WIDTH' in os.environ)"],
            capture_output=True, text=True, env=dict(os.environ, GITHUB_ACTIONS="true"),
        )
        self.assertEqual(out.stdout.split(), [str(os.nice(0)), "False"])


if __name__ == "__main__":
    unittest.main()
