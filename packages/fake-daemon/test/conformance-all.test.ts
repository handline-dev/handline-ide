// Every contract fixture against the fake. Only the Go daemon owes their behaviour: a fixture for a rule no screen or app test needs
// goes in conformance-go-only.txt, which may grow. conformance-skip.txt and conformance-needvar.txt only shrink: what the fake should
// pass and does not, or has no var for. The harness fails a listed fixture that now passes.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { seedConformance } from '#src/conformance.ts';
import { MORE_VARS } from '#src/conformance-vars.ts';
import { FakeDaemon } from '#src/daemon.ts';
import { serveSocket } from '#src/serve.ts';

const ROOT = join(import.meta.dirname, '..', '..', '..');
const LISTS = join(ROOT, 'packages/fake-daemon');
// What contract/README.md says the seed plays, one var each.
const VARS = {
  founder_key: 'x',
  working_agent: 'conf.working',
  crashed_agent: 'conf.crashed',
  runs_agent: 'conf.runs',
  reply_agent: 'conf.reply',
  other_reply_agent: 'conf.reply2',
  output_agent: 'conf.output',
  view_ready_agent: 'view.ready',
  view_blocked_agent: 'view.blocked',
  view_busy_agent: 'view.busy',
  doing_agent: 'view.busy',
  view_walled_agent: 'view.walled',
  view_plain_agent: 'view.plain',
  view_fire_agent: 'view.fire',
  view_broken_agent: 'view.broken',
  tasks_blocked_owner: 't.blocked',
  tasks_timed_owner: 't.timed',
  tasks_paused_owner: 't.paused',
  tasks_overdue_owner: 't.overdue',
  tasks_done_owner: 't.done',
  login_account: 'conf.login',
  login_code: 'good-code',
  login_wrong_code: 'wrong-code',
  add_account: 'conf.added',
  add_used_account: 'conf.used',
  add_retry_account: 'conf.retried',
  ...MORE_VARS,
};

test('every fixture passes on the fake or is named in a list that only shrinks', { timeout: 280_000 }, async (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'fk-'));
  t.after(() => rmSync(dir, { recursive: true, force: true })); // also when the run is cut off by a time limit
  const sock = join(dir, 's');
  const network = join(dir, 'n');
  const daemon = new FakeDaemon();
  await seedConformance(daemon);
  daemon.autoplay(50);
  let run: ReturnType<typeof spawn> | undefined;
  const servers = [serveSocket(daemon, sock), serveSocket(daemon, network, { network: true })];
  try {
    await Promise.all(servers.map((s) => once(s, 'listening')));
    const child = spawn(
      'python3',
      [
        join(ROOT, 'contract/conformance.py'),
        sock,
        '--as',
        `unpaired=${network}`,
        '--allow-skip',
        '--allow-missing-file',
        join(LISTS, 'conformance-missing.txt'),
        '--allow-needvar-file',
        join(LISTS, 'conformance-needvar.txt'),
        '--allow-key-file',
        join(LISTS, 'conformance-keys.txt'),
        '--skip-file',
        join(LISTS, 'conformance-skip.txt'),
        '--skip-file',
        join(LISTS, 'conformance-go-only.txt'),
        ...Object.entries(VARS).flatMap(([k, v]) => ['--var', `${k}=${v}`]),
      ],
      { stdio: ['ignore', 'pipe', 'pipe'] },
    );
    run = child;
    let out = '';
    child.stdout.on('data', (d) => (out += d));
    child.stderr.on('data', (d) => (out += d));
    const [code] = await once(child, 'close');
    assert.equal(
      code,
      0,
      out
        .split('\n')
        .filter((l) => !l.startsWith('PASS'))
        .join('\n'),
    );
  } finally {
    run?.kill();
    daemon.stop();
    servers.forEach((s) => s.close());
    rmSync(dir, { recursive: true, force: true });
  }
});
