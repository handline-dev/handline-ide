// A sound attachment in the same row as any other file: the play mark where a file's paperclip goes, its kind and length after the
// name, and while it plays the time and a thin progress line under it (tap the line to seek). One sound plays at a time across the
// app: starting one pauses the one before and Listen's reading.
import { CirclePause, CirclePlay } from 'lucide-react-native';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, View, type LayoutChangeEvent } from 'react-native';
import { useAttachmentUrl } from '@handline/app-data';
import { Voice as NativeVoice } from '#link';
import { useSound } from '#src/sound.ts';
import { phoneVoice } from '#src/voice.ts';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

// What pauses the sound playing now, so starting another pauses it.
let pausePlaying: (() => void) | null = null;

const clock = (seconds: number) => {
  const whole = Math.floor(seconds);
  return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`;
};

/** `fallback`: the plain file row, for a file that cannot play. */
export function SoundLink({ id, name, fallback }: { id: string; name: string; fallback: ReactNode }) {
  const theme = useTheme();
  const { url, failed, removed, gone } = useAttachmentUrl(id, { thumb: false });
  const sound = useSound(url ?? null);
  const [width, setWidth] = useState(0);
  // One function per row for its whole life, so the module can tell which row plays; it calls the player's live pause.
  const live = useRef(sound.pause);
  useEffect(() => {
    live.current = sound.pause;
  });
  const [pauseMe] = useState(() => () => live.current());
  useEffect(
    () => () => {
      if (pausePlaying === pauseMe) pausePlaying = null;
    },
    [pauseMe],
  );
  if (failed || removed || gone) return <>{fallback}</>;

  const toggle = () => {
    if (!sound.playing) {
      if (pausePlaying && pausePlaying !== pauseMe) pausePlaying();
      pausePlaying = pauseMe;
      phoneVoice(NativeVoice).reader.pause();
    }
    sound.toggle();
  };
  const started = sound.playing || sound.at > 0;
  const ext = name.includes('.') ? name.split('.').pop()!.toUpperCase() : '';
  const line = started
    ? `${clock(sound.at)} / ${clock(sound.duration)}`
    : [ext, sound.duration ? clock(sound.duration) : ''].filter(Boolean).join(' · ');
  const Mark = sound.playing ? CirclePause : CirclePlay;
  const onLayout = (e: LayoutChangeEvent) => setWidth(e.nativeEvent.layout.width);
  return (
    <View onLayout={onLayout}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={sound.playing ? `Pause ${name}` : `Play ${name}`}
        disabled={!sound.loaded}
        onPress={toggle}
        hitSlop={6}
        style={s.row}
      >
        <Mark size={16} color={sound.playing ? theme.accent : theme.muted} />
        <Txt kind="sub" numberOfLines={1} style={s.name}>
          {name}
        </Txt>
        <Txt kind="meta" tone="muted" style={s.time}>
          {line}
        </Txt>
      </Pressable>
      {started && (
        <Pressable
          accessibilityLabel={`Seek in ${name}`}
          hitSlop={{ top: 8, bottom: 8 }}
          onPress={(e) => width && sound.duration && sound.seek((e.nativeEvent.locationX / width) * sound.duration)}
          style={s.track}
        >
          <View style={[s.done, { backgroundColor: theme.accent, width: `${sound.duration ? (sound.at / sound.duration) * 100 : 0}%` }]} />
        </Pressable>
      )}
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 6, minHeight: 32 },
  name: { flexShrink: 1 },
  time: { fontVariant: ['tabular-nums'] },
  track: { height: 2 },
  done: { height: 2 },
});
