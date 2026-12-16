// A transcript item as chat.page, chat.transcript, chat.locate and the live event carry it: only what a folded step shows; chat.step gives it whole.
import type { TranscriptItem } from '@handline/contract';

const ROW_MAX = 200;

/** How many lines s holds, a last one with no newline included. */
export const linesIn = (s: string) => (s.match(/\n/g)?.length ?? 0) + (s && !s.endsWith('\n') ? 1 : 0);

export function lean(i: TranscriptItem): TranscriptItem {
  if (i.kind === 'thinking') {
    const { text, ...rest } = i;
    const n = linesIn(text ?? '');
    return n ? { ...rest, lines: n } : rest;
  }
  if (i.kind !== 'tool') return i;
  const { output, diff: _diff, ...rest } = i;
  const n = linesIn(output ?? '');
  const first = (i.text ?? '').split('\n').find((l) => l.trim()) ?? '';
  const text = [...first.replace(/\r$/, '')].slice(0, ROW_MAX).join('');
  return { ...rest, ...(i.text !== undefined ? { text } : {}), ...(n ? { lines: n } : {}) };
}

/** The item whole, as chat.step gives it: `running` is the transcript's to say. */
export function whole(i: TranscriptItem): TranscriptItem {
  const { running: _running, ...rest } = i;
  const n = i.kind === 'tool' ? linesIn(i.output ?? '') : 0;
  return n ? { ...rest, lines: n } : rest;
}
