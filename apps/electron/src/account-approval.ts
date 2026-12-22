import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import type { AccountApproval, AccountTeam } from '#src/account.ts';
import { engineEnv } from '#src/engine-cmd.ts';

export function openWithApproval(
  at: { hl: string; home: string },
  request: { id: string; useOwnHome: boolean },
  { show, signal }: { show: (approval: AccountApproval) => void; signal: AbortSignal },
): Promise<AccountTeam> {
  if (signal.aborted) return Promise.resolve({ ok: false, code: 'cancelled' });
  return new Promise((resolve) => {
    const child = spawn(at.hl, ['device', 'app-account'], {
      env: engineEnv(at.home),
      stdio: ['pipe', 'pipe', 'ignore'],
      timeout: 12 * 60_000,
    });
    let answer: AccountTeam = { ok: false, code: 'unavailable' };
    const cancel = () => child.stdin.end();
    signal.addEventListener('abort', cancel, { once: true });
    child.stdin.on('error', () => undefined);
    child.on('error', () => child.stdin.destroy());
    createInterface({ input: child.stdout }).on('line', (line: string) => {
      try {
        const update = JSON.parse(line) as { approval: AccountApproval } | AccountTeam;
        if ('approval' in update) {
          if (!signal.aborted) {
            const { approval } = update;
            show({ ...approval, approvers: approval.approvers.filter((device) => device.kind === 'mac' || device.kind === 'ios') });
          }
        } else {
          answer = update;
        }
      } catch {
        child.stdin.destroy();
      }
    });
    child.once('close', () => {
      signal.removeEventListener('abort', cancel);
      resolve(answer);
    });
    child.stdin.write(`${JSON.stringify({ action: 'openWithApproval', ...request })}\n`);
  });
}
