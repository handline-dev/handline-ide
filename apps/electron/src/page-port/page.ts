// The page's end of the port the shell sends on (main.ts): made in the preload, its other end given to the shell at once.
import { CHANNELS } from '#src/bridge.ts';
import type { PortMessage } from '#src/page-port/main.ts';

type Listener = (event: unknown, arg?: unknown, more?: unknown) => void;

/** The part of ipcRenderer this needs. */
export interface PortIpc {
  postMessage(channel: string, message: unknown, transfer: MessagePort[]): void;
}

/** Listens for the shell's messages by channel, as ipcRenderer.on did: a listener is called with no event, then the message's args. */
export function pagePort(ipc: PortIpc): { on(channel: string, f: Listener): void } {
  const { port1, port2 } = new MessageChannel();
  const listeners = new Map<string, Set<Listener>>();
  port1.onmessage = (m: MessageEvent<PortMessage>) => {
    const { channel, args } = (m.data ?? {}) as Partial<PortMessage>;
    if (typeof channel !== 'string' || !Array.isArray(args)) return;
    for (const f of listeners.get(channel) ?? []) f(undefined, ...args);
  };
  ipc.postMessage(CHANNELS.port, null, [port2]);
  return {
    on(channel, f) {
      const set = listeners.get(channel) ?? new Set();
      set.add(f);
      listeners.set(channel, set);
    },
  };
}
