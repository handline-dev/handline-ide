// A Mac without git, and its install: running or failed.
import type { FakeDaemon } from '#src/daemon.ts';
import { endInstall, installTool } from '#src/core.ts';

const missing = (d: FakeDaemon) => void (d.admin.missingTools = [{ tool: 'git', fix: 'xcode-select --install' }]);

export const GIT_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** A Mac without the command line tools: git is missing, so adding a project asks to install it. */
  'no-git': missing,
  /** git missing and its install running: daemon.status carries the run until a test ends it with `endInstall`. */
  'installing-git': (d) => {
    missing(d);
    installTool(d, { tool: 'git' });
  },
  /** git missing after an install that failed: its window is kept, ended. */
  'git-install-failed': (d) => {
    missing(d);
    installTool(d, { tool: 'git' });
    endInstall(d, 'git', { ok: false });
  },
};
