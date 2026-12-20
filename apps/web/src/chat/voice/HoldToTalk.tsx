import { Mic, MicOff, Settings } from 'lucide-react';
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type RefObject } from 'react';
import { toast } from '#src/ui/toast.tsx';
import { clock, useDictation, useVoice } from '#src/chat/voice/voice.ts';

/** How long Space is held on an empty box before it listens; a shorter press types a space. */
const SPACE_HOLD_MS = 300;
const BARS = 18;

/** Push-to-talk for the message box: hold the mic, or Space on an empty box. The words land at the caret as they come, stay when
 *  let go, and Esc while holding takes them back out. */
export function useHoldToTalk({
  box,
  draft,
  setDraft,
}: {
  box: RefObject<HTMLTextAreaElement | null>;
  draft: string;
  setDraft: (v: string) => void;
}) {
  const voice = useVoice();
  const d = useDictation();
  const [holding, setHolding] = useState(false);
  const spaceTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (!d.denied || !voice) return;
    toast('Microphone is off', {
      tone: 'warning',
      icon: <MicOff size={14} />,
      action: { label: 'Settings', icon: <Settings size={14} />, run: () => voice.dictation.openSettings() },
    });
  }, [d.denied, voice]);

  // What the person writes picks the language the system listener hears in; a model that finds the language itself ignores it.
  useEffect(() => voice?.dictation.note(draft), [voice, draft]);

  if (!voice) return { holding: false, mic: null, onKeyDown: () => false, onKeyUp: () => false };

  // The box as it was, split at the caret: the words go between as they come, and a cancel puts it back.
  const start = () => {
    const at = box.current?.selectionStart ?? draft.length;
    const before = draft.slice(0, at);
    const after = draft.slice(at);
    const gap = before && !/\s$/.test(before) ? ' ' : '';
    setHolding(true);
    box.current?.focus();
    voice.dictation.start();
    const off = voice.dictation.subscribe((s) => {
      if (s.ended === 'cancelled') setDraft(before + after);
      else if (s.text) setDraft(before + gap + s.text + after);
      if (s.status !== 'idle') return;
      off();
      setHolding(false);
    });
  };
  const stop = () => void voice.dictation.stop();
  const press = (e: PointerEvent<HTMLButtonElement>) => {
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    start();
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (holding && e.key === 'Escape') {
      e.preventDefault();
      voice.dictation.cancel();
      return true;
    }
    if (e.key !== ' ' || e.metaKey || e.ctrlKey || e.altKey) return false;
    if (holding || spaceTimer.current) {
      e.preventDefault();
      return true;
    }
    if (draft !== '' || e.repeat) return false;
    e.preventDefault();
    spaceTimer.current = setTimeout(start, SPACE_HOLD_MS);
    return true;
  };
  const onKeyUp = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== ' ' || !spaceTimer.current) return false;
    clearTimeout(spaceTimer.current);
    spaceTimer.current = null;
    if (holding) stop();
    else setDraft(' ');
    return true;
  };

  const mic = (
    <>
      {holding && <Level level={d.level} />}
      <button
        type="button"
        aria-label="Hold to talk"
        title="Hold to talk · hold Space"
        aria-pressed={holding}
        onPointerDown={press}
        onPointerUp={stop}
        onPointerCancel={stop}
        className={`grid size-7 shrink-0 place-items-center rounded-md outline-none focus-visible:ring-2 focus-visible:ring-accent ${holding ? 'bg-danger text-bg' : 'text-muted hover:bg-hover/30 hover:text-fg'}`}
      >
        <Mic size={15} />
      </button>
    </>
  );
  return { holding, mic, onKeyDown, onKeyUp };
}

/** The hold's timer and a waveform of the last moments' loudness. */
function Level({ level }: { level: number }) {
  const [bars, setBars] = useState<number[]>(() => Array<number>(BARS).fill(0));
  const [since] = useState(Date.now);
  const [now, setNow] = useState(since);
  const last = useRef(level);
  useEffect(() => {
    last.current = level;
  }, [level]);
  useEffect(() => {
    const t = setInterval(() => {
      setBars((b) => [...b.slice(1), last.current]);
      setNow(Date.now());
    }, 80);
    return () => clearInterval(t);
  }, []);
  return (
    <span className="flex items-center gap-2 px-1 text-xs text-danger tabular-nums">
      {clock(now - since)}
      <span aria-hidden className="flex h-4 items-center gap-px">
        {bars.map((v, i) => (
          <span key={i} className="w-0.5 rounded-full bg-danger" style={{ height: `${Math.max(2, Math.round(v * 16))}px` }} />
        ))}
      </span>
    </span>
  );
}
