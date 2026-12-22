import { execFile, type ExecFileException } from 'node:child_process';
import { clusterFailure, clusterMessages } from '#src/cluster-failure.ts';
import { engineEnv } from '#src/engine-cmd.ts';

// Join includes direct and relay dials plus two RPC deadlines. Browser sign-in exchanges one code.
// Leave retries for a minute. Local logout sets a deadline for each vendor command in Go, with
// no fixed aggregate deadline because the number of account configs varies.
export const deviceTimeouts = { join: 180_000, signIn: 30_000, leave: 90_000, logout: 0 };
type DeviceOperation = keyof typeof deviceTimeouts;
const timeoutMessages: Record<DeviceOperation, string> = {
  join: clusterMessages.joinTimeout,
  signIn: clusterMessages.signInTimeout,
  leave: clusterMessages.leaveTimeout,
  logout: clusterMessages.logout,
};

export function deviceFailure(operation: DeviceOperation, err: ExecFileException, stderr: string): string {
  if (err.killed || err.signal || err.code === 'ETIMEDOUT') return timeoutMessages[operation];
  return clusterFailure(stderr, clusterMessages[operation]);
}

export function hlDevice(
  hl: string,
  { operation, home, path }: { operation: DeviceOperation; home: string; path?: string },
  args: string[],
): Promise<string> {
  return new Promise((resolve, reject) => {
    execFile(
      hl,
      ['device', ...args],
      { env: engineEnv(home, path), timeout: deviceTimeouts[operation], encoding: 'utf8' },
      (err, out, stderr) => (err ? reject(new Error(deviceFailure(operation, err, stderr))) : resolve(out)),
    );
  });
}
