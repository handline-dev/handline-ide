import { badRequest, invalidParams } from '#src/errors.ts';
import type { Conn } from '#src/conn.ts';
import { METHODS, ROLE_ORDER } from '@handline/contract';

const paths = new WeakMap<object, string>();

export function whoami(conn: Conn) {
  return {
    caller: conn.caller,
    role: conn.role,
    methods: Object.entries(METHODS)
      .filter(([name]) => !(conn.network && name === 'daemon.login_path'))
      .map(([name, method]) => ({
        name,
        since: method.since,
        role: method.role,
        allowed: ROLE_ORDER.indexOf(conn.role) >= ROLE_ORDER.indexOf(method.role),
      })),
  };
}

export function loginPath(daemon: object, conn: Conn, params: Record<string, unknown>) {
  if (conn.network) throw Object.assign(badRequest('no such method: daemon.login_path', 'method'), { rpc: -32601 });
  if (typeof params.path !== 'string' || Buffer.byteLength(params.path) > 32768) throw invalidParams('invalid login path', 'path');
  const folders = [...new Set(params.path.split(':').filter((folder) => folder.startsWith('/')))];
  if (!folders.length) throw invalidParams('invalid login path', 'path');
  const current = paths.get(daemon) ?? process.env.PATH ?? '';
  const merged = [...new Set([...folders, ...current.split(':').filter(Boolean)])].join(':');
  paths.set(daemon, merged);
  return { changed: merged !== current };
}
