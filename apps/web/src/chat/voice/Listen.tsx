import { Pause, Volume2 } from 'lucide-react';
import { useEffect, useRef, useState, type MouseEvent } from 'react';
import { setUpVoice } from '#src/chat/voice/VoiceSetup.tsx';
import { VoicePicker } from '#src/chat/voice/VoicePicker.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { listen, useNatural, useReading, useVoice } from '#src/chat/voice/voice.ts';

/** Where message `id` is in the reader: speaking, paused or not being read. */
export function useReadingOf(id: string) {
  const r = useReading();
  const mine = r.id === id && r.status !== 'idle';
  return { speaking: mine && r.status === 'speaking', paused: mine && r.status !== 'speaking', reading: r };
}

/** A message's Listen in its action row; Pause while it is the one spoken, Continue when paused. Only where the app can speak. */
export function ListenButton({ id, who, text }: { id: string; who: string; text: string }) {
  const voice = useVoice();
  const { speaking, paused, reading } = useReadingOf(id);
  const natural = useNatural();
  const at = useRef<HTMLSpanElement>(null);
  const [picking, setPicking] = useState(false);
  useMarkSentence(speaking || paused ? reading.sentence : null, speaking || paused ? (reading.line ?? null) : null);
  if (!voice) return null;
  const press = (e: MouseEvent<HTMLButtonElement>) => {
    if (speaking) voice.reader.pause();
    else if (paused) voice.reader.resume();
    else {
      const line = e.currentTarget.closest('.group');
      if (natural && !natural.asked)
        void setUpVoice()
          .catch(() => {}) // the voice not kept: the message is still read, in the voice the Mac has
          .then(() => listen(voice, { id, who, line }, text));
      else listen(voice, { id, who, line }, text);
    }
  };
  const menu = (e: MouseEvent) => {
    e.preventDefault();
    setPicking(true);
  };
  const button = (
    <IconButton
      className={`size-6! ${speaking ? 'text-accent!' : ''}`}
      label={speaking ? 'Pause' : paused ? 'Continue' : 'Listen'}
      onClick={press}
    >
      {speaking ? <Pause size={14} /> : <Volume2 size={14} />}
    </IconButton>
  );
  const picker = <VoicePicker anchor={at} open={picking} onOpenChange={setPicking} />;
  if (!speaking && !paused)
    return (
      <span ref={at} onContextMenu={menu} className="inline-flex">
        {button}
        {picker}
      </span>
    );
  const share = reading.totalMs > 0 ? Math.min(1, reading.elapsedMs / reading.totalMs) : 0;
  return (
    <span ref={at} onContextMenu={menu} className="relative grid size-7 place-items-center">
      <svg className="pointer-events-none absolute inset-0 -rotate-90" viewBox="0 0 28 28" aria-hidden>
        <circle cx="14" cy="14" r="13" fill="none" strokeWidth="2" className="stroke-border" />
        <circle
          cx="14"
          cy="14"
          r="13"
          fill="none"
          strokeWidth="2"
          pathLength={1}
          strokeDasharray="1"
          strokeDashoffset={1 - share}
          style={{ transition: 'stroke-dashoffset 300ms linear' }}
          className={`${speaking ? 'stroke-accent' : 'stroke-muted'}`}
        />
      </svg>
      {button}
      {picker}
    </span>
  );
}

/** Marks the sentence being spoken in its line on screen, with the CSS highlight `reading` (index.css). */
function useMarkSentence(sentence: string | null, line: Element | null) {
  useEffect(() => {
    const marks = (CSS as { highlights?: Map<string, unknown> }).highlights;
    if (!marks || !sentence || !line) return;
    const range = findText(line, sentence);
    if (!range) return;
    marks.set('reading', new Highlight(range));
    return () => void marks.delete('reading');
  }, [sentence, line]);
}

/** The range of `text` in `root`'s words, spaces matched loosely; null when the screen shows it otherwise. */
function findText(root: Element, text: string): Range | null {
  const nodes: Text[] = [];
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  while (walk.nextNode()) nodes.push(walk.currentNode as Text);
  let flat = '';
  const at: { node: Text; offset: number }[] = [];
  for (const node of nodes)
    for (let i = 0; i < node.data.length; i++) {
      const c = /\s/.test(node.data[i]) ? ' ' : node.data[i];
      if (c === ' ' && flat.endsWith(' ')) continue;
      flat += c;
      at.push({ node, offset: i });
    }
  const want = text.replace(/\s+/g, ' ').trim();
  const start = flat.indexOf(want);
  if (start < 0 || !want) return null;
  const a = at[start];
  const b = at[start + want.length - 1];
  const range = document.createRange();
  range.setStart(a.node, a.offset);
  range.setEnd(b.node, b.offset + 1);
  return range;
}
