// A sound attachment as a file chip that plays in place: the play mark where a file's icon goes, its kind and length under the
// name, and while it plays the time and a thin progress line along the bottom (click the line to seek). One sound plays at a time
// across the app: starting one pauses the one before and Listen's reading.
import { useAttachmentUrl } from '@handline/app-data';
import { CirclePause, CirclePlay } from 'lucide-react';
import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from 'react';
import { dropSound, takeSound } from '#src/chat/sound.ts';
import { countdown } from '@handline/app-core/shared';
import { useVoice } from '#src/chat/voice/voice.ts';

/** `fallback`: what stands in its place when the file cannot play (the plain chip). */
export function SoundChip({ id, name, fallback }: { id: string; name: string; fallback: ReactNode }) {
  const { url, failed, removed, gone } = useAttachmentUrl(id, { thumb: false });
  const audio = useRef<HTMLAudioElement>(null);
  const voice = useVoice();
  const [on, setOn] = useState(false);
  const [at, setAt] = useState(0);
  const [length, setLength] = useState(0);
  const [broken, setBroken] = useState(false);
  useEffect(() => {
    const a = audio.current;
    return () => dropSound(a);
  }, [url]);
  if (failed || removed || gone || broken) return <>{fallback}</>;

  const toggle = () => {
    const a = audio.current;
    if (!a) return;
    if (!a.paused) return a.pause();
    takeSound(a);
    voice?.reader.pause();
    void a.play().catch(() => setBroken(true));
  };
  const seek = (e: MouseEvent<HTMLSpanElement>) => {
    e.stopPropagation();
    const a = audio.current;
    if (!a || !length) return;
    const box = e.currentTarget.getBoundingClientRect();
    a.currentTime = Math.min(1, Math.max(0, (e.clientX - box.left) / box.width)) * length;
  };
  const ext = name.includes('.') ? name.split('.').pop()!.toUpperCase() : '';
  const started = on || at > 0;
  const Mark = on ? CirclePause : CirclePlay;
  const line = started
    ? `${countdown(at * 1000)} / ${countdown(length * 1000)}`
    : [ext, length ? countdown(length * 1000) : ''].filter(Boolean).join(' · ');
  return (
    <button
      type="button"
      onClick={toggle}
      disabled={!url}
      title={on ? `Pause ${name}` : `Play ${name}`}
      className="relative flex h-16 max-w-60 items-center gap-2 overflow-hidden rounded-md border border-border px-3 text-left outline-none hover:bg-hover focus-visible:ring-2 focus-visible:ring-accent"
    >
      {url && (
        <audio
          ref={audio}
          src={url}
          preload="metadata"
          onLoadedMetadata={(e) => setLength(e.currentTarget.duration || 0)}
          onTimeUpdate={(e) => setAt(e.currentTarget.currentTime)}
          onPlay={() => setOn(true)}
          onPause={() => setOn(false)}
          onError={() => setBroken(true)}
        />
      )}
      <Mark size={20} className={`shrink-0 ${on ? 'text-accent' : 'text-muted'}`} />
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-sm text-fg">{name}</span>
        <span className="text-xs text-muted tabular-nums">{line}</span>
      </span>
      {started && (
        <span role="presentation" onClick={seek} className="absolute inset-x-0 bottom-0 h-1.5 cursor-pointer">
          <span className="absolute bottom-0 left-0 h-0.5 bg-accent" style={{ width: `${length ? (at / length) * 100 : 0}%` }} />
        </span>
      )}
    </button>
  );
}
