import path from 'node:path';
import { DaemonClient, RpcError } from '@handline/client';
import { unixSocketTransport } from '@handline/client-node';
import { readFounderKey } from '#src/own.ts';
import type { Own } from '#src/own.ts';
import { LoginPathRetry } from '#src/login-path-retry.ts';
import type { EditorEnv } from '#src/editor.ts';
import type { Engine } from '#src/clusters.ts';

export function pathRetryFor(ask: (timeout: number) => Promise<{ env: EditorEnv; timedOut: boolean }>): LoginPathRetry {
  return new LoginPathRetry({
    ask: async () => {
      const answer = await ask(60_000);
      return answer.timedOut ? undefined : answer.env.PATH;
    },
    send: sendLoginPath,
    delay: 60_000,
  });
}

export function watchOwnPath(retry: LoginPathRetry, home: string, own: Own): void {
  const update = () => retry.update(home, own.daemon().state === 'running');
  own.onDaemon(update);
  update();
}

export function watchEnginePath(retry: LoginPathRetry, home: string, engine: Engine): Engine {
  const update = () => retry.update(home, engine.state === 'running');
  engine.onChange(update);
  update();
  return {
    ...engine,
    get state() {
      return engine.state;
    },
    get reason() {
      return engine.reason;
    },
    close: () => {
      retry.remove(home);
      engine.close();
    },
  };
}

export async function sendLoginPath(home: string, loginPath: string): Promise<'accepted' | 'refused' | 'disconnected'> {
  const client = new DaemonClient({
    client: 'electron',
    connect: (signal) => unixSocketTransport(path.join(home, 'daemon.sock'), signal),
    key: () => readFounderKey(home),
    reconnect: false,
  });
  try {
    await client.start();
    await client.call('daemon.login_path', { path: loginPath });
    return 'accepted';
  } catch (error) {
    return error instanceof RpcError && error.code !== 'transport' && error.code !== 'protocol' ? 'refused' : 'disconnected';
  } finally {
    client.close();
  }
}
