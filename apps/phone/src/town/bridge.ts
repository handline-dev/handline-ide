// The messages between the app and the look-only Town page in its WebView: the app sends the scene and whether the page is shown,
// the page says it is ready and which agent was tapped. Each message is one JSON text.
import type { Methods } from '@handline/client';

/** What the page draws: the daemon's own reads, so the page maps them as the desktop Town does. `office` is null until read. */
export type Scene = {
  workspace: string;
  me: string;
  /** The workspace as listed, which holds its lead and its groups; a made-up office has none. */
  listed?: Methods['workspaces.list']['result']['workspaces'][number];
  office: Methods['office.get']['result'] | null;
  agents: Methods['agents.list']['result']['agents'];
  people: Methods['people.list']['result']['people'];
  /** The pictures on the office's easels read so far, as data urls by attachment id. */
  pictures?: Record<string, string>;
  /** A made-up office to be watched: all of it in view, the owner ('you') at their desk with `lead` beside. `talks` speaks now; `gives` is a
   *  paper carried to a desk, walked once for each `n`. */
  sample?: { lead: string; talks: string | null; gives: { n: number; from: string; to: string } | null };
};

export type ToPage = { type: 'scene'; scene: Scene } | { type: 'visible'; visible: boolean };
export type FromPage = { type: 'ready' } | { type: 'agent'; agent: string };

export const toPage = (message: ToPage): string => JSON.stringify(message);

/** The message the page sent, or null for text that is not one of its messages. */
export function fromPage(text: string): FromPage | null {
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    return null;
  }
  if (typeof value !== 'object' || value === null) return null;
  const { type, agent } = value as { type?: unknown; agent?: unknown };
  if (type === 'ready') return { type };
  if (type === 'agent' && typeof agent === 'string' && agent !== '') return { type, agent };
  return null;
}
