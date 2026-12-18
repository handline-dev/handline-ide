// A daemon error, sorted once into what a view should do about it.
import { heldFromData, type HeldWorktree } from '@handline/app-core/shared';
import { RpcError } from '@handline/client';

export type Failure =
  | { kind: 'transport' } // nothing in the view: the connection banner speaks and a reconnect refetches
  | { kind: 'not_found'; message: string } // the view's empty state
  | { kind: 'refused'; reason: string; hint?: string; gate?: string; task?: number; held?: HeldWorktree[] } // `task`: with gate duplicate_title, the open task it repeats; `held`: with gate dirty on agent.retire, the worktrees that hold work
  | { kind: 'not_served' } // an unknown method, or gate `unsupported`
  | { kind: 'busy'; retryAfterMs: number }
  | { kind: 'protocol'; message: string } // the whole app's fatal sentence, not a view error
  | { kind: 'other'; message: string }; // an error block with Retry

export function classify(e: unknown): Failure {
  if (!(e instanceof RpcError)) return { kind: 'other', message: e instanceof Error ? e.message : String(e) };
  switch (e.code) {
    case 'transport':
      return { kind: 'transport' };
    case 'not_found':
      return { kind: 'not_found', message: e.message };
    case 'protocol':
      return { kind: 'protocol', message: e.reason ?? e.message };
    case 'daemon_busy':
      return { kind: 'busy', retryAfterMs: Number(e.data?.retry_after_ms ?? 1000) };
    case 'refused':
      return e.gate === 'unsupported'
        ? { kind: 'not_served' }
        : {
            kind: 'refused',
            reason: e.reason ?? e.message,
            hint: e.hint,
            gate: e.gate,
            task: typeof e.data?.task === 'number' ? e.data.task : undefined,
            held: e.gate === 'dirty' ? heldFromData(e.data) : undefined,
          };
    case 'bad_request':
      return e.data?.method || e.data?.field === 'method' || e.data?.unknown === 'setting'
        ? { kind: 'not_served' }
        : { kind: 'other', message: e.message };
    default:
      return { kind: 'other', message: e.message };
  }
}

/** A press that came after its ask had ended (answered, decided or gone elsewhere): a result, not a failure; nothing was sent. */
export const isSettled = (e: unknown): boolean => {
  const f = classify(e);
  return f.kind === 'refused' && (f.gate === 'prompt_settled' || f.gate === 'proposal_settled');
};

/** A call's `catch` where an ask that has ended already is as good as done. */
export const unlessSettled = (e: unknown): void => {
  if (!isSettled(e)) throw e;
};

/** Whether the daemon answered a read with no. A read that only could not reach it (useOrLost) has no answer yet. */
export const saidNo = (read: { isError: boolean; error: unknown }): boolean => read.isError && classify(read.error).kind !== 'transport';

/** The sentence a refusal or failure shows, with the gate's hint in brackets. */
export function sentence(f: Failure): string {
  switch (f.kind) {
    case 'refused':
      return f.hint ? `${f.reason} (${f.hint})` : f.reason;
    case 'not_found':
    case 'protocol':
    case 'other':
      return f.message;
    case 'busy':
      return 'Busy · try again soon';
    case 'not_served':
      return 'Needs a newer Handline';
    case 'transport':
      return '';
  }
}

/** What went wrong with `e`, as the sentence a screen shows; empty when there is no error. */
export const why = (e: unknown): string => (e ? sentence(classify(e)) : '');

/** React Query's retry rule: only a busy daemon is asked again, a few times, after the wait it named. */
export const retryRead = (count: number, e: unknown) => count < 3 && classify(e).kind === 'busy';
export const retryDelay = (_count: number, e: unknown) => {
  const f = classify(e);
  return f.kind === 'busy' ? f.retryAfterMs : 1000;
};

/** The daemon said no: the same call again cannot help. */
export const isRefused = (e: unknown): boolean => classify(e).kind === 'refused';
