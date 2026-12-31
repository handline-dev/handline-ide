// The person's answers and messages the computer has not answered yet, kept in the app's storage: the client sends one again after a lost connection
// while the app runs, and this sends it at the next start when iOS ended the app meanwhile. Each goes with the operation id it was
// pressed with, so one that did arrive is not done twice (the daemon knows an id for a day), and the daemon refuses one whose ask is no longer the one shown.
import { RpcError, type CallParams, type MethodName, type Methods } from '@handline/client';

const ANSWERS: ReadonlySet<MethodName> = new Set<MethodName>([
  'task.ok',
  'task.redo',
  'task.queue',
  'task.comment.add',
  'proposal.decide',
  'prompt.answer',
  'inbox.mark_read', // the ask a comment answers
  'chat.send',
]);

export interface KeptAnswer {
  method: MethodName;
  params: Record<string, unknown> & { request_id: string };
}
export interface AnswerStore {
  read: () => KeptAnswer[];
  write: (list: KeptAnswer[]) => void;
}
export type Call = <M extends MethodName>(method: M, params: CallParams<M>) => Promise<Methods[M]['result']>;

/** A daemon's answer, taken or refused, ends the keeping; a lost connection, a closed client or a daemon of another
 *  version does not. */
export const unanswered = (e: unknown) => !(e instanceof RpcError) || e.code === 'transport' || e.code === 'protocol';

export class KeptAnswers {
  private readonly store: AnswerStore;
  private readonly newId: () => string;
  private left: KeptAnswer[];

  constructor(store: AnswerStore, newId: () => string) {
    this.store = store;
    this.newId = newId;
    this.left = [...store.read()];
  }

  private drop(id: string): void {
    this.store.write(this.store.read().filter((x) => x.params.request_id !== id));
  }

  abandon(id: string): void {
    this.drop(id);
  }

  /** Keeps an answer from its press on, also while it waits behind another write; returns it with the operation id it goes with. One
   *  that goes out with other params than it was pressed with (its pictures drawn since) is kept as it went. */
  pressed<M extends MethodName>(method: M, params: CallParams<M>): CallParams<M> {
    if (!ANSWERS.has(method)) return params;
    const id = (params as { request_id?: string }).request_id ?? this.newId();
    const kept = { ...params, request_id: id };
    const list = this.store.read();
    const answer = { method, params: kept };
    const known = list.some((x) => x.params.request_id === id);
    this.store.write(known ? list.map((x) => (x.params.request_id === id ? answer : x)) : [...list, answer]);
    return kept;
  }

  /** Calls the daemon over `call`, keeping an answer until the daemon answered it. */
  async call<M extends MethodName>(call: Call, method: M, params: CallParams<M>): Promise<Methods[M]['result']> {
    if (!ANSWERS.has(method)) return call(method, params);
    const kept = this.pressed(method, params) as KeptAnswer['params'];
    return this.settled(call(method, kept as unknown as CallParams<M>), kept.request_id);
  }

  private async settled<T>(answer: Promise<T>, id: string): Promise<T> {
    try {
      const r = await answer;
      this.drop(id);
      return r;
    } catch (e) {
      if (!unanswered(e)) this.drop(id);
      throw e;
    }
  }

  /** Sends what an earlier run left, in its order, once; `refused` hears each the daemon would not take. */
  async resend(call: Call, refused: (e: unknown) => void): Promise<void> {
    for (const { method, params } of this.left.splice(0)) {
      if (!this.store.read().some((entry) => entry.params.request_id === params.request_id)) continue;
      try {
        await this.settled(call(method, params as unknown as CallParams<typeof method>), params.request_id);
      } catch (e) {
        if (!unanswered(e)) refused(e);
      }
    }
  }
}
