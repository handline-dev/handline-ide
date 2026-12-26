// A Mac without git, and its install: running or failed.
import type { FakeDaemon } from '#src/daemon.ts';
import { githubOf } from '#src/modules.ts';
import { SELF_NODE } from '#src/usage.ts';
import { endInstall, installTool } from '#src/core.ts';

const missing = (d: FakeDaemon) => void (d.admin.missingTools = [{ tool: 'git', fix: 'xcode-select --install' }]);

const noGh = (d: FakeDaemon) => {
  d.script.githubRemote = true;
  d.admin.missingTools = [{ tool: 'gh', fix: 'brew install gh' }];
  githubOf(d).connections = githubOf(d).connections.filter((c) => c.machine !== SELF_NODE);
};

/** The seeds `all` leaves out: a Mac without git or gh. */
export const GIT_BY_NAME = ['no-git', 'installing-git', 'git-install-failed', 'no-gh', 'installing-gh'];

export const GIT_SEEDS: Record<string, (d: FakeDaemon) => void> = {
  /** No gh on this Mac: Account > Where agents push code offers Install gh in place of Sign in. */
  'no-gh': noGh,
  /** gh missing and its install running. */
  'installing-gh': (d) => {
    noGh(d);
    installTool(d, { tool: 'gh' });
  },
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
