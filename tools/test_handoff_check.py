"""Tests of the Git environment inherited from the handoff check."""
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


class HandoffGitEnvironment(unittest.TestCase):
    def test_git_keeps_automatic_cleanup_disabled(self):
        git = shutil.which("git")
        with tempfile.TemporaryDirectory(dir=ROOT) as directory:
            wrapper = Path(directory) / "git"
            wrapper.write_text(f'''#!/bin/sh
case " $* " in
  *" fetch "*)
    "{git}" config --get gc.auto
    "{git}" config --get maintenance.auto
    exit 0 ;;
  *" merge-base --is-ancestor "*) exit 0 ;;
esac
exec "{git}" "$@"
''')
            wrapper.chmod(0o755)
            for session_settings in (False, True):
                with self.subTest(session_settings=session_settings):
                    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
                    env.update(PATH=f"{directory}:{env['PATH']}", GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
                    if session_settings:
                        env.update(GIT_CONFIG_COUNT="2", GIT_CONFIG_KEY_0="gc.auto", GIT_CONFIG_VALUE_0="0",
                                   GIT_CONFIG_KEY_1="maintenance.auto", GIT_CONFIG_VALUE_1="false")
                    result = subprocess.run([str(ROOT / "tools/handoff-check.sh")], cwd=ROOT, env=env,
                                            capture_output=True, text=True, timeout=30)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertEqual(result.stdout.splitlines(), ["0", "false"])


if __name__ == "__main__":
    unittest.main()
