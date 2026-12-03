/** A set of handlers for one kind of notice: add returns the undo, emit calls each in turn. */
export class Listeners<T> {
  private fns = new Set<(value: T) => void>();
  add(fn: (value: T) => void): () => void {
    this.fns.add(fn);
    return () => {
      this.fns.delete(fn);
    };
  }
  emit(value: T): void {
    for (const fn of this.fns) fn(value);
  }
}

/** A call the daemon makes to this client, answered by the handler set for its method; a throw is its refusal. A step given to
 * after, before the handler returns, runs once the answer is written (a transport without sent: once send returns), and not when
 * the write fails or the handler throws. */
export type ServedHandler = (params: unknown, after: (step: () => void) => void) => unknown;

/** The calls this client answers when the daemon asks (a request with an id, such as app.update to the Mac app). */
export class Served {
  private handlers = new Map<string, ServedHandler>();

  /** Answers method with fn from now on; returns the undo. */
  set(method: string, fn: ServedHandler): () => void {
    this.handlers.set(method, fn);
    return () => {
      if (this.handlers.get(method) === fn) this.handlers.delete(method);
    };
  }

  /** Answers one request on send: the handler's result, or a refusal with what it threw; a method with no handler is not found. */
  async answer(msg: { id: unknown; method: string; params?: unknown }, send: (line: string) => void | Promise<void>): Promise<void> {
    const fn = this.handlers.get(msg.method);
    const steps: (() => void)[] = [];
    const reply = async (body: object) => {
      try {
        await send(JSON.stringify({ jsonrpc: '2.0', id: msg.id, ...body }));
      } catch {
        return; // the connection is gone: the daemon's call ends with it
      }
      for (const step of steps) queueMicrotask(step); // a step that throws is the process's uncaught error, and stops no other
    };
    if (!fn) return reply({ error: { code: -32601, message: `this client does not serve ${msg.method}`, data: { code: 'not_found' } } });
    let result: unknown;
    try {
      result = (await fn(msg.params ?? {}, (step) => steps.push(step))) ?? {};
    } catch (e) {
      steps.length = 0;
      return reply({ error: { code: -32000, message: e instanceof Error ? e.message : String(e), data: { code: 'refused' } } });
    }
    return reply({ result });
  }
}
