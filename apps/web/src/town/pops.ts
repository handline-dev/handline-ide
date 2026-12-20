// The bubble over a person while it speaks (Marks.tsx draws it): what it says, as it says it, for a few seconds. Speech is its message
// to the person viewing (an hl say) and a task comment or turn put to them, each once, read off the chat feed; what agents say among
// themselves or in their own transcripts does not pop. Plain sums (`saidOf`, `spoken`, `showing`); the store lives outside React.
import { useEffect, useState, useSyncExternalStore } from 'react';
import { isPerson, isPersonKey } from '@handline/app-core/shared';
import { useFeed } from '@handline/app-data';
import { useMe, useStore } from '@handline/app-react';
import type { ChatLine } from '@handline/client';
import { cutTo } from '#src/town/marks.ts';
import { useRefs } from '#src/ui/refs.tsx';

/** How long a bubble shows. */
export const POP_MS = 6000;
/** A bubble's text at its longest, in letters. */
export const POP_LETTERS = 48;
/** How long ago something may have been said and still pop: a message seen again in its next state, long after, does not. */
const FRESH_MS = 30_000;
/** How many said things are remembered, so one sent again (a message's next state, or in a second chat) pops once. */
const KEPT = 500;

/** A bubble over `key` saying `text`, begun at `at` (ms). */
export type Pop = { key: string; text: string; at: number };
/** Something said: by `key`, at `at` (ms), `id` the same however often it arrives. */
export type Said = { id: string; key: string; text: string; at: number };

/** What a chat event says to `me`, the person viewing, if anything: an agent's message to them, or a task comment or turn put to them. */
export function saidOf(e: { type: string; agent?: string | null; data?: unknown }, me: string): Said | null {
  if (e.type !== 'chat.line' || !e.agent) return null;
  const { message: m, item } = e.data as ChatLine;
  if (m) return !isPersonKey(m.from) && isPerson(m.to, me) ? { id: `m${m.id}`, key: m.from, text: m.body, at: Date.parse(m.at) } : null;
  const c = item?.task_comment;
  return item && c && (c.kind === 'turn' || c.kind === 'note') && !isPersonKey(c.who)
    ? { id: `c${item.id}`, key: c.who, text: c.text, at: Date.parse(item.at) }
    : null;
}

/** What a bubble keeps of what was said: the first line with words, no Markdown marks, its mentions still keys. */
export function spoken(text: string): string {
  const line =
    text
      .split('\n')
      .map((l) => l.trim())
      .find(Boolean) ?? '';
  return line
    .replace(/^(#+|[-*>]|\d+\.)\s+/, '')
    .replace(/[*_`]/g, '')
    .trim();
}

/** `pops` as drawn: each mention written as its name by `refs` (the screens' own, useRefs), then cut short. */
export const worded = (pops: readonly Pop[], refs: (text: string) => string): Pop[] =>
  pops.map((p) => ({ ...p, text: cutTo(refs(p.text), POP_LETTERS) }));

/** The bubbles on screen at `at`: those begun under POP_MS ago. */
export const showing = (pops: readonly Pop[], at: number): Pop[] => pops.filter((p) => at - p.at < POP_MS);

export type Pops = {
  get: () => readonly Pop[];
  subscribe: (l: () => void) => () => void;
  /** Something was said: its bubble shows, in place of its speaker's last. */
  say: (said: Said) => void;
  /** The office goes away: every bubble with it. */
  stop: () => void;
};

/** An office's bubbles, kept as time passes: each goes when its time is up. */
export function popsOf(clock: () => number = Date.now): Pops {
  const all = new Set<() => void>();
  const seen = new Set<string>();
  let pops: readonly Pop[] = [];
  let timer: ReturnType<typeof setTimeout> | undefined;
  const look = () => {
    clearTimeout(timer);
    const at = clock();
    const now = showing(pops, at);
    if (now.length !== pops.length || now.some((p, i) => p !== pops[i])) pops = now;
    all.forEach((l) => l());
    if (now.length) timer = setTimeout(look, Math.min(...now.map((p) => p.at + POP_MS)) - at);
  };
  return {
    get: () => pops,
    subscribe: (l) => {
      all.add(l);
      return () => void all.delete(l);
    },
    say: ({ id, key, text, at }) => {
      const words = spoken(text);
      if (seen.has(id) || !words || !(clock() - at < FRESH_MS)) return;
      seen.add(id);
      if (seen.size > KEPT) seen.delete(seen.values().next().value!);
      pops = [...pops.filter((p) => p.key !== key), { key, text: words, at: clock() }];
      look();
    },
    stop: () => {
      clearTimeout(timer);
      pops = [];
      seen.clear();
      all.forEach((l) => l());
    },
  };
}

/** The bubbles to draw now: what each agent says to the person viewing while this is on screen. */
export function usePops(): readonly Pop[] {
  const { client } = useStore();
  const me = useMe();
  const [pops] = useState(() => popsOf());
  useFeed('chat');
  useEffect(() => {
    const off = client.onEvent((e) => {
      const said = saidOf(e, me);
      if (said) pops.say(said);
    });
    return () => {
      off();
      pops.stop();
    };
  }, [client, pops, me]);
  const shown = useSyncExternalStore(pops.subscribe, pops.get);
  const refs = useRefs();
  return worded(shown, refs);
}
