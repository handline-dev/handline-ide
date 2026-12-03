import type { Event } from '@handline/client';

export interface Notice {
  title: string;
  body: string;
  /** The agent the event is about, for holding the notice back while that agent is on screen; null when it names none. */
  agent: string | null;
  /** The daemon's deep link for the event; a click hands it to the page. Null: a click only shows the window. */
  target: { screen: string; id: string } | null;
  /** The notifications event's type, which the page needs to pick the route. */
  event: string;
}

const text = (v: unknown): string => (typeof v === 'string' || typeof v === 'number' ? String(v) : '');

/** Text as a notice shows it: Markdown marks and control characters dropped, a <@key> ref left as @key, cut at 200 characters. */
const plain = (v: string): string =>
  [
    ...v
      .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
      .replace(/^\s*(?:#{1,6}\s+|>\s*|[-*+]\s+)/, '')
      .replace(/\*\*|__|`/g, '')
      .replace(/<@([a-z]+[0-9]*)>/g, '@$1'),
  ]
    .filter((c) => {
      const k = c.codePointAt(0)!;
      return k > 0x1f && (k < 0x7f || k > 0x9f);
    })
    .slice(0, 200)
    .join('');

/** The notice an event raises, or null for an event that is not one of the four notifications or an `proposal.raised`. */
export function noticeFor(e: Event): Notice | null {
  // Agent null: a proposal notice asks for a decision, so no agent on screen holds it back.
  if (e.topic === 'proposals') {
    return e.type === 'proposal.raised'
      ? { title: 'Proposal', body: plain(e.title ?? '') || 'A proposal is waiting', agent: null, target: e.target, event: e.type }
      : null;
  }
  if (e.topic !== 'notifications') return null;
  // The daemon sends the agent's name beside its key: this process has no directory to look it up in.
  const who = text(e.data.agent_name) || e.agent || text(e.data.agent);
  switch (e.type) {
    case 'prompt_asked':
      return {
        title: `${who || 'An agent'} is asking`,
        body: plain(e.title ?? '') || 'A prompt is waiting',
        agent: e.agent,
        target: e.target,
        event: e.type,
      };
    case 'task_done': {
      // e.title already reads "T5720 done", so it is left out: the number shows once, in the fallback title.
      const result = plain(text(e.data.result));
      return {
        title: plain(text(e.data.task_title)) || `Task ${text(e.data.task)} done`,
        body: result && who ? `${who}: ${result}` : result || who,
        agent: e.agent,
        target: e.target,
        event: e.type,
      };
    }
    case 'stall':
      return {
        title: `${who || 'An agent'} is stalled`,
        body: plain(e.title ?? '') || 'It has stopped making progress',
        agent: e.agent,
        target: e.target,
        event: e.type,
      };
    case 'account_out':
      return {
        title: `Account ${text(e.data.label ?? e.data.account)} is out`,
        body: plain(e.title ?? '') || 'It has hit its limit',
        agent: e.agent,
        target: e.target,
        event: e.type,
      };
    default:
      return null;
  }
}

/** No notice while the window is focused and the page says that agent's workspace is on screen. */
export const suppressed = (n: Notice, screen: { focused: boolean; agent: string | null }): boolean =>
  screen.focused && n.agent !== null && screen.agent === n.agent;

/** The dock / taskbar badge text for an unread count: empty clears it. */
export const badgeText = (unread: number): string => (unread <= 0 ? '' : unread > 99 ? '99+' : String(unread));
