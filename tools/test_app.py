"""tools/app.mjs refuses `stop --all` without an agent name, which would match every instance that has no owner."""
import json
import os
import pathlib
import platform
import subprocess
import tempfile
import time
import unittest

APP = pathlib.Path(__file__).with_name("app.mjs")


@unittest.skipUnless(platform.system() == "Darwin", "app.mjs runs on a Mac")
class StopAll(unittest.TestCase):
    def run_stop(self, home, agent):
        env = {k: v for k, v in os.environ.items() if k != "HANDLINE_AGENT"}
        env["HANDLINE_HOME"] = home
        if agent:
            env["HANDLINE_AGENT"] = agent
        return subprocess.run(["node", str(APP), "stop", "--all"], env=env, capture_output=True, text=True)

    def test_without_an_agent_nothing_is_stopped(self):
        with tempfile.TemporaryDirectory() as home:
            d = pathlib.Path(home, "app-instances")
            d.mkdir()
            f = d / "other.json"
            f.write_text(json.dumps({"owner": "", "pids": []}))
            r = self.run_stop(home, "")
            self.assertEqual(r.returncode, 1)
            self.assertIn("HANDLINE_AGENT", r.stderr)
            self.assertTrue(f.exists())

    def test_with_an_agent_only_its_own_are_stopped(self):
        with tempfile.TemporaryDirectory() as home:
            d = pathlib.Path(home, "app-instances")
            d.mkdir()
            (d / "mine.json").write_text(json.dumps({"owner": "ann", "pids": [], "root": home + "/gone", "home": home + "/gone/home", "debugPort": 1}))
            (d / "other.json").write_text(json.dumps({"owner": "", "pids": []}))
            r = self.run_stop(home, "ann")
            self.assertEqual(r.returncode, 0, r.stderr)
            self.assertFalse((d / "mine.json").exists())
            self.assertTrue((d / "other.json").exists())


@unittest.skipUnless(platform.system() == "Darwin", "app-instance.mjs runs on a Mac")
class StoppedBySignal(unittest.TestCase):
    """A signal skips every finally, and the detached app and daemon would outlive the run."""

    def test_a_daemon_of_the_scratch_root_is_ended_when_the_run_is_terminated(self):
        script = """
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { disposeOnSignal, scratch } from %r;
const s = await scratch('hl-smoke-test-');
fs.copyFileSync('/bin/sleep', path.join(s.root, 'handlined'));
const d = spawn(path.join(s.root, 'handlined'), ['300'], { detached: true, stdio: 'ignore' });
d.unref();
disposeOnSignal(() => ({ ...s, pids: [] }));
console.log(s.root, d.pid);
setInterval(() => {}, 1000);
""" % str(APP.with_name("app-instance.mjs"))
        run = subprocess.Popen(["node", "--input-type=module", "-e", script], stdout=subprocess.PIPE, text=True)
        started = run.stdout.readline().split()
        self.assertEqual(len(started), 2, "the script did not start")
        root, pid = started
        try:
            run.terminate()
            self.assertEqual(run.wait(timeout=20), 143)
            for _ in range(50):
                if subprocess.run(["ps", "-p", pid], capture_output=True).returncode:
                    break
                time.sleep(0.1)
            else:
                self.fail("the daemon outlived the terminated run")
        finally:
            subprocess.run(["kill", "-9", pid], capture_output=True)
            subprocess.run(["rm", "-rf", root])


class Shot(unittest.TestCase):
    """app.mjs shot saves one pixel per CSS pixel unless --full: a 2x window is captured at half scale."""

    def capture(self, device_pixels):
        script = """
import { captureShot } from %r;
const calls = [];
const call = async (method, params) => {
  calls.push([method, params]);
  if (method === 'Page.getLayoutMetrics') return { cssVisualViewport: { pageX: 0, pageY: 30, clientWidth: 400, clientHeight: 300 } };
  if (method === 'Runtime.evaluate') return { result: { value: 2 } };
  return { data: '' };
};
await captureShot(call, %s);
console.log(JSON.stringify(calls.find(([m]) => m === 'Page.captureScreenshot')[1]));
""" % (str(APP.with_name("app-shot.mjs")), "true" if device_pixels else "false")
        r = subprocess.run(["node", "--input-type=module", "-e", script], capture_output=True, text=True)
        self.assertEqual(r.returncode, 0, r.stderr)
        return json.loads(r.stdout)

    def test_the_default_is_one_pixel_per_css_pixel(self):
        self.assertEqual(self.capture(False)["clip"], {"x": 0, "y": 30, "width": 400, "height": 300, "scale": 0.5})

    def test_full_keeps_device_pixels(self):
        self.assertEqual(self.capture(True)["clip"]["scale"], 1)


if __name__ == "__main__":
    unittest.main()


@unittest.skipUnless(platform.system() == "Darwin", "app.mjs runs on a Mac")
class BenchNames(unittest.TestCase):
    """A named instance keeps a state file of its own, so two people of one worktree never meet."""

    def run_js(self, js):
        r = subprocess.run(
            ["node", "--input-type=module", "-e", f"import * as b from '{pathlib.Path(__file__).with_name('app-bench.mjs')}'; {js}"],
            capture_output=True,
            text=True,
        )
        return r

    def test_each_name_has_its_own_file_and_unnamed_keeps_the_old_one(self):
        r = self.run_js("console.log(b.stateFileName('wt'), b.stateFileName('wt','Ana'), b.stateFileName('wt','Ben'))")
        self.assertEqual(r.stdout.split(), ["wt.json", "wt--Ana.json", "wt--Ben.json"])

    def test_a_name_that_could_climb_out_of_the_folder_is_refused(self):
        r = self.run_js("b.stateFileName('wt','../x')")
        self.assertNotEqual(r.returncode, 0)

    def test_the_name_is_read_back_from_the_file(self):
        r = self.run_js("console.log(b.nameOfStateFile('wt','wt--Ana.json'), b.nameOfStateFile('wt','wt.json'), b.nameOfStateFile('wt','wt.record.json'))")
        self.assertEqual(r.stdout.split(), ["Ana", "undefined", "undefined"])

    def test_the_bench_daemon_is_named(self):
        import tempfile

        with tempfile.TemporaryDirectory() as d:
            (pathlib.Path(d) / "handlined").write_text("")
            (pathlib.Path(d) / "hl").write_text("")
            r = self.run_js(f"console.log(JSON.stringify(b.benchDaemonEnv('{d}', '{d}/user', '{d}/home')))")
            self.assertIn(f'"HANDLINE_HANDLINED":"{d}/handlined"', r.stdout)
            self.assertIn(f'"HANDLINE_HL":"{d}/hl"', r.stdout)
            self.assertEqual(json.loads(r.stdout)["HANDLINE_BENCH_NET"], str(pathlib.Path(d) / "home" / "bench-net.json"))
            self.assertIn(f'"CODEX_HOME":"{d}/user/.codex"', r.stdout)
            self.assertIn(f'"CLAUDE_CONFIG_DIR":"{d}/user/.claude"', r.stdout)
            self.assertIn('"HANDLINE_LIVE_ACCOUNTS":""', r.stdout)

    def test_two_named_instances_are_two_machines(self):
        r = self.run_js("console.log(b.benchMachineId('wt', 'Ana'), b.benchMachineId('wt', 'Ben'))")
        self.assertEqual(r.stdout.split(), ["bench-wt-Ana", "bench-wt-Ben"])

    def test_a_folder_without_a_daemon_is_refused(self):
        self.assertNotEqual(self.run_js("b.benchDaemonEnv('/nonexistent', '/scratch', '/scratch/home')").returncode, 0)
