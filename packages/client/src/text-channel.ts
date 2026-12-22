import type { CallParams } from '#src/client-options.ts';
import { RpcError } from '#src/errors.ts';
import type { MethodName, Methods } from '#src/protocol.ts';
import { applyNotice, TerminalView } from '#src/terminal-view.ts';
import { attachLater, prependRows, snapshotOf } from '#src/text-attach.ts';

type Call = <M extends MethodName>(method: M, params: CallParams<M>) => Promise<Methods[M]['result']>;

interface Link {
  call: Call;
  callNow: Call;
  connected: () => boolean;
  open: () => boolean;
  styled: () => boolean;
  reattachBytes: (key: string) => Promise<void>;
}

/** Held text and styled views, shared by all screens of this connection. */
export class TextChannel {
  private readonly link: Link;
  private readonly views = new Map<string, TerminalView>();
  private readonly holders = new Map<string, number>();
  private readonly attachingPanes = new Map<TerminalView, Promise<void>>();

  constructor(link: Link) {
    this.link = link;
  }

  async open(key: string, pane?: string): Promise<TerminalView> {
    const existing = this.views.get(key);
    const view = existing ?? new TerminalView(key, pane);
    this.views.set(key, view);
    this.holders.set(key, (this.holders.get(key) ?? 0) + 1);
    try {
      if (pane === undefined || !existing?.terminal) {
        await this.attach(view, { connecting: pane === undefined && !this.link.open() });
      }
    } catch (e) {
      this.release(key);
      throw e;
    }
    return view;
  }

  async close(key: string): Promise<void> {
    const view = this.views.get(key);
    if (!view || !this.release(key)) return;
    if (view.pane !== undefined && !this.link.connected()) return;
    const call = view.pane === undefined ? this.link.call : this.link.callNow;
    await call('terminal.detach', { terminal: view.terminal });
    await this.link.reattachBytes(key);
  }

  private release(key: string): boolean {
    const remaining = (this.holders.get(key) ?? 1) - 1;
    if (remaining > 0) {
      this.holders.set(key, remaining);
      return false;
    }
    this.holders.delete(key);
    this.views.delete(key);
    return true;
  }

  private attach(view: TerminalView, { connecting = !this.link.open() } = {}): Promise<void> {
    if (view.pane === undefined) return this.read(view, connecting);
    const pending = this.attachingPanes.get(view);
    if (pending) return pending;
    const reading = this.read(view, connecting).finally(() => this.attachingPanes.delete(view));
    this.attachingPanes.set(view, reading);
    return reading;
  }

  private async read(view: TerminalView, connecting: boolean): Promise<void> {
    const ask = (format: 'text' | 'styled') => {
      const address = view.pane === undefined ? { agent: view.agent } : { terminal: view.pane };
      if (view.pane !== undefined && !this.held(view)) throw new RpcError('transport', 'terminal view closed');
      return (connecting ? this.link.callNow : this.link.call)('terminal.attach', { ...address, format, history: 100 });
    };
    view.setSnapshot(await snapshotOf(ask, this.link.styled()));
  }

  async reattach(key: string): Promise<void> {
    const view = this.views.get(key);
    if (view) await this.attach(view).catch(() => {});
  }

  reattachAll(): void {
    for (const view of this.views.values())
      void this.attach(view, { connecting: true }).catch((e) => {
        if (e instanceof RpcError && e.code === 'transport') return;
        attachLater(
          () => this.attach(view),
          () => this.held(view) && this.link.open(),
          1000,
        );
      });
  }

  private held(view: TerminalView): boolean {
    return this.views.get(view.agent) === view;
  }

  notice(method: 'frame' | 'resize' | 'holder' | 'marker', params: unknown): void {
    const notice = params as { terminal: string; seq: number };
    const view = [...this.views.values()].find((x) => x.terminal === notice.terminal);
    if (view?.fits(notice.seq)) applyNotice(view, method, params);
    else if (view) void this.attach(view).catch(() => {});
  }

  async loadOlder(view: TerminalView, limit: number): Promise<void> {
    prependRows(
      view,
      await this.link.call('terminal.history', {
        terminal: view.terminal,
        before: view.historyFirst,
        limit,
        format: view.format,
      }),
    );
  }
}
