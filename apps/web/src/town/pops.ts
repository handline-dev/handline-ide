// The bubble over a person while it speaks (Marks.tsx draws it): what it says, as it says it, for a few seconds. Speech is its message
// to anyone (an hl say) and its reply in a chat, each once, read off the chat feed. Plain sums (`saidOf`, `spoken`, `showing`); the store
// lives outside React.
import { useEffect, useState, useSyncExternalStore } from 'react';
import { useFeed } from '@handline/app-data';
import { useStore } from '@handline/app-react';
import type { ChatMessage, TranscriptItem } from '@handline/client';
import { cutTo } from '#src/town/marks.ts';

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

/** What a chat event says, if it is speech: a message's sender and words, or an agent's reply in its chat. */
export function saidOf(e: { type: string; agent?: string | null; data?: unknown }): Said | null {
  if (e.type === 'chat.message') {
    const m = e.data as ChatMessage;
    return { id: `m${m.id}`, key: m.from, text: m.body, at: Date.parse(m.at) };
  }
  if (e.type !== 'chat.transcript' || !e.agent) return null;
  const item = e.data as TranscriptItem;
  return item.kind === 'reply' && item.text ? { id: `r${item.id}`, key: e.agent, text: item.text, at: Date.parse(item.at) } : null;
}

/** Words as a bubble says them: the first line with words, mentions as @name, no Markdown marks, cut short. */
export function spoken(text: string): string {
  const line =
    text
      .split('\n')
      .map((l) => l.trim())
      .find(Boolean) ?? '';
  const plain = line
    .replace(/<@([^>]+)>/g, '@$1')
    .replace(/^(#+|[-*>]|\d+\.)\s+/, '')
    .replace(/[*_`]/g, '');
  return cutTo(plain, POP_LETTERS);
}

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

/** The bubbles to draw now: what each agent says while this is on screen. */
export function usePops(): readonly Pop[] {
  const { client } = useStore();
  const [pops] = useState(() => popsOf());
  useFeed('chat');
  useEffect(() => {
    const off = client.onEvent((e) => {
      const said = saidOf(e);
      if (said) pops.say(said);
    });
    return () => {
      off();
      pops.stop();
    };
  }, [client, pops]);
  return useSyncExternalStore(pops.subscribe, pops.get);
}
