import type { ErrorCode } from '@handline/contract';

/** A refusal or error the caller gets as a JSON-RPC error. */
export class Failure extends Error {
  code: ErrorCode;
  data: Record<string, unknown>;
  /** The JSON-RPC code when it is not the one of `code`. */
  rpc?: number;
  constructor(code: ErrorCode, message: string, data: Record<string, unknown> = {}) {
    super(message);
    this.code = code;
    this.data = { code, ...data };
  }
}
export const refused = ({ gate, reason, hint, data }: { gate: string; reason: string; hint?: string; data?: Record<string, unknown> }) =>
  new Failure('refused', reason, { reason, gate, hint, ...data });
/** A write whose end already holds: refused, gate `settled`, the reason the whole sentence ("Already approved on iPhone by Alex"). */
export const settled = (
  end: { outcome: string; same: boolean; by?: string; device?: string; at?: number },
  data?: Record<string, unknown>,
) =>
  refused({
    gate: 'settled',
    reason: `Already ${end.outcome}${end.device ? ` on ${end.device}` : ''}${end.by ? ` by ${end.by}` : ''}`,
    data: {
      settled: { outcome: end.outcome, same: end.same, by: end.by ?? null, device: end.device ?? null, at: end.at ?? null },
      ...data,
    },
  });
/** The settled refusal of removing what is not there: removed, the end asked for. */
export const settledGone = (kind: string, name: unknown) =>
  refused({
    gate: 'settled',
    reason: `no ${kind} ${String(name)} here; nothing to remove`,
    data: { settled: { outcome: 'removed', same: true, by: null, device: null, at: null } },
  });
/** `find` of what a write names; one the daemon does not keep is the end given, settled. */
export function orSettled<T>(end: { outcome: string; same: boolean }, find: () => T): T {
  try {
    return find();
  } catch (e) {
    throw e instanceof Failure && e.code === 'not_found' ? settled(end) : e;
  }
}
/** `find` of what a remove names; one that is not there is the settled refusal, not a not_found. */
export function orSettledGone<T>(kind: string, name: unknown, find: () => T): T {
  try {
    return find();
  } catch (e) {
    throw e instanceof Failure && e.code === 'not_found' ? settledGone(kind, name) : e;
  }
}
/** A param of the wrong type or missing: bad_request with the JSON-RPC code for invalid params. */
export const invalidParams = (message: string, field: string) => Object.assign(badRequest(message, field), { rpc: -32602 });
/** setting.set of a key no setting has, with `unknown: "setting"` as the daemon says it. */
export const unknownSetting = (key: unknown) => {
  const f = invalidParams(`"${String(key)}" is not a setting: settings.list names them`, 'key');
  f.data.unknown = 'setting';
  return f;
};
export const badRequest = (message: string, field?: string) => new Failure('bad_request', message, { field });

/** The daemon's error for a refusal of one of the fake stores (chat, tasks): they say `code` and, for a refusal, the `gate`. */
export const storeFailure = (e: { code: 'not_found' | 'refused' | 'bad_request'; message: string; gate?: string; what?: string }) =>
  e.code === 'refused'
    ? refused({ gate: e.gate ?? 'state', reason: e.message })
    : e.code === 'bad_request'
      ? badRequest(e.message)
      : new Failure('not_found', e.message, e.what ? { what: e.what } : {});
