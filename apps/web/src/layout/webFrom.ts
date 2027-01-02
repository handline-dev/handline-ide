// Whose localhost a Web tab loads: the agent it was opened from, on whose machine a machine's own address is. Two tabs on one such
// address are the same tab only when they are one agent's; any other address is the same tab whoever opened it.
import { isLoopbackUrl } from '@handline/client';
import { sameTab } from '#src/layout/address.ts';
import { read } from '#src/persist/kv.ts';
import { webAgents } from '#src/tools/webAgents.ts';

/** `from`: the agent a page is opened from, as the page's cluster keys it; null for no agent, so its localhost is this Mac's. */
export type RecordedServer = { node: string; id: string; address: string; port: number };
export type From = { from?: string | null; running?: RecordedServer };
/** Only links to the synthetic origin name this recorded listener. */
export const runningForUrl = (running: RecordedServer | undefined, url: string): RecordedServer | undefined =>
  running && URL.parse(url)?.origin === new URL(`http://localhost:${running.port}`).origin ? running : undefined;
/** What is asked to open. */
export type Asked = From & { opens: string };
type WebTab = From & { id: string; opens?: string };

/** The address of a page's tab, a joined cluster's too; null for any other tab. */
export const pageOf = (opens?: string): string | null => /^(?:@[^/]+\/)?web:(?<url>.*)$/s.exec(opens ?? '')?.groups?.url ?? null;

/** The agent a Web tab is of now: the one it was given to since it opened, else the one it was opened from. */
const agentNow = (t: WebTab) => read<string | null>(`tab/${t.id}/from`, null) ?? webAgents.get().owners[t.id] ?? t.from ?? null;
const sameRunning = (a?: RecordedServer, b?: RecordedServer) => {
  if (!a || !b) return false;
  const sameProcess = a.node === b.node && a.id === b.id;
  return sameProcess && a.address === b.address && a.port === b.port;
};

/** Whether `t` is the tab `asked` names. */
export const isTab = (t: WebTab, asked: Asked): boolean =>
  sameTab(t.opens, asked.opens) &&
  (t.running || asked.running
    ? sameRunning(t.running, asked.running)
    : !isLoopbackUrl(pageOf(asked.opens) ?? '') || agentNow(t) === (asked.from ?? null));

/** What opens `t` again under another id: a page's names the agent it is of now. */
export const askedOf = (t: WebTab & { opens: string }): Asked =>
  pageOf(t.opens) === null ? { opens: t.opens } : { opens: t.opens, from: agentNow(t), ...(t.running ? { running: t.running } : {}) };
