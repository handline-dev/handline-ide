import { Mic, MicOff, Settings } from 'lucide-react';
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type RefObject,
} from 'react';
import { toast } from '#src/ui/toast.tsx';
import { HearingPicker } from '#src/chat/voice/HearingPicker.tsx';
import { landing } from '#src/chat/voice/landing.ts';
import { RoundRing } from '#src/chat/voice/Ring.tsx';
import { countdown } from '@handline/app-core/shared';
import { useDictation, useHearing, useVoice } from '#src/chat/voice/voice.ts';
import { Spinner } from '#src/ui/Loading.tsx';

/** How long Space is held on an empty box before it listens; a shorter press types a space. */
const SPACE_HOLD_MS = 300;
const BARS = 18;

/** Ends following the hold under way, for the next one: the app has one dictation, so a hold's words go to the box it began in only. */
let release: (() => void) | null = null;
function takeOver(next: (() => void) | null) {
  const last = release;
  release = next;
  last?.();
}

/** Push-to-talk for the message box: hold the mic, or Space on an empty box. The words land at the caret as they come, stay when
 *  let go, and Esc while holding takes them back out. */
export function useHoldToTalk({
  box,
  draft,
  setDraft,
}: {
  box: RefObject<HTMLTextAreaElement | null>;
  draft: string;
  setDraft: (next: string | ((d: string) => string)) => void;
}) {
  const voice = useVoice();
  const d = useDictation();
  const [holding, setHolding] = useState(false);
  const finishing = holding && d.status === 'finishing';
  const spaceHeld = useRef(false);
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

  // The caret goes after the words that landed, or stays where the person is typing. In a command the box shows the draft without its `!`.
  const caret = useRef<number | null>(null);
  useLayoutEffect(() => {
    if (caret.current === null || !box.current) return;
    const at = caret.current - (draft.length - box.current.value.length);
    box.current.setSelectionRange(at, at);
    caret.current = null;
  }, [draft, box]);

  if (!voice) return { holding: false, mic: null, onKeyDown: () => false, onKeyUp: () => false };

  // The words go in at the caret as they come, and a cancel takes them back out.
  const start = () => {
    const land = landing();
    const put = (words: string) =>
      setDraft((now) => {
        const b = box.current;
        const landed = land(words, now, b ? b.selectionStart + now.length - b.value.length : now.length);
        caret.current = landed.caret;
        return landed.text;
      });
    takeOver(null);
    setHolding(true);
    box.current?.focus();
    voice.dictation.start();
    const off = voice.dictation.subscribe((s) => {
      if (s.ended === 'cancelled') put('');
      else if (s.text) put(s.text);
      if (s.status === 'idle') takeOver(null);
    });
    takeOver(() => {
      off();
      setHolding(false);
    });
  };
  const stop = () => void voice.dictation.stop();
  const press = (e: PointerEvent<HTMLButtonElement>) => {
    if (e.button !== 0 || e.ctrlKey) return; // the right click opens Voice input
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
    const modified = e.metaKey || e.ctrlKey || e.altKey;
    if (e.key !== ' ' || modified || finishing) return false;
    if (holding || spaceTimer.current) {
      e.preventDefault();
      return true;
    }
    if (draft !== '' || e.repeat) return false;
    e.preventDefault();
    spaceHeld.current = false;
    spaceTimer.current = setTimeout(() => {
      spaceHeld.current = true;
      start();
    }, SPACE_HOLD_MS);
    return true;
  };
  const onKeyUp = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key !== ' ' || !spaceTimer.current) return false;
    clearTimeout(spaceTimer.current);
    spaceTimer.current = null;
    if (!spaceHeld.current) setDraft(' ');
    else if (holding) stop();
    return true;
  };

  const talking = holding && !finishing;
  const mic = finishing ? (
    <span className="grid size-7 shrink-0 place-items-center text-muted">
      <Spinner label="Recognising" />
    </span>
  ) : (
    <>
      {talking && <Level level={d.level} />}
      <MicButton talking={talking} press={press} stop={stop} />
    </>
  );
  return { holding: talking, mic, onKeyDown, onKeyUp };
}

/** The mic: held to talk, right-clicked for Voice input. A thin ring fills around it while the best model downloads. */
function MicButton({ talking, press, stop }: { talking: boolean; press: (e: PointerEvent<HTMLButtonElement>) => void; stop: () => void }) {
  const at = useRef<HTMLSpanElement>(null);
  const [picking, setPicking] = useState(false);
  const model = useHearing()?.model;
  const menu = (e: MouseEvent) => {
    e.preventDefault();
    if (!talking) setPicking(true);
  };
  return (
    <span ref={at} onContextMenu={menu} className="relative inline-flex shrink-0">
      <button
        type="button"
        aria-label="Hold to talk"
        title="Hold to talk · hold Space"
        aria-pressed={talking}
        onPointerDown={press}
        onPointerUp={(e) => e.button === 0 && stop()}
        onPointerCancel={stop}
        className={`grid size-7 place-items-center rounded-md outline-none focus-visible:ring-2 focus-visible:ring-accent ${talking ? 'bg-danger text-bg' : 'text-muted hover:bg-hover/30 hover:text-fg'}`}
      >
        <Mic size={15} />
      </button>
      {!talking && model?.state === 'downloading' && <RoundRing share={model.total ? model.got / model.total : 0} width={1.5} />}
      <HearingPicker anchor={at} open={picking} onOpenChange={setPicking} />
    </span>
  );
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
      {countdown(now - since)}
      <span aria-hidden className="flex h-4 items-center gap-px">
        {bars.map((v, i) => (
          <span key={i} className="w-0.5 rounded-full bg-danger" style={{ height: `${Math.max(2, Math.round(v * 16))}px` }} />
        ))}
      </span>
    </span>
  );
}
