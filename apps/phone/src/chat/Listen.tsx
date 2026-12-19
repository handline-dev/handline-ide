// Reading an agent's message aloud: Listen from its iOS long-press menu, and a pill under it while it is read.
import { Pause, Volume2 } from 'lucide-react-native';
import { Button, ContextMenu, Host, RNHostView } from '@expo/ui/swift-ui';
import { useSyncExternalStore, type ReactElement } from 'react';
import { Pressable, StyleSheet } from 'react-native';
import Svg, { Circle } from 'react-native-svg';
import type { ReaderState } from '@handline/app-core/voice';
import { Voice as NativeVoice } from '#link';
import { phoneVoice } from '#src/voice.ts';
import { useTheme } from '#src/ui/theme.ts';

const reader = () => phoneVoice(NativeVoice).reader;

// The reader's state is a new object on each call: the last one told is kept so the snapshot holds between ticks.
let told: ReaderState | null = null;
const onReader = (f: () => void) =>
  reader().subscribe((s) => {
    told = s;
    f();
  });
const useReading = () => useSyncExternalStore(onReader, () => told);

/** The iOS long-press menu of an agent's message: Listen reads it, replacing whatever was being read. */
export function ListenMenu({ id, text, children }: { id: string; text: string; children: ReactElement }) {
  return (
    <Host matchContents={{ vertical: true }}>
      <ContextMenu>
        <ContextMenu.Items>
          <Button label="Listen" systemImage="speaker.wave.2" onPress={() => void reader().speak(id, text)} />
        </ContextMenu.Items>
        <ContextMenu.Trigger>
          <RNHostView matchContents={{ vertical: true }}>{children}</RNHostView>
        </ContextMenu.Trigger>
      </ContextMenu>
    </Host>
  );
}

/** Under message `id` while it is read: Pause in a ring that fills as it is read, accent; paused, Listen and the ring muted. Tap toggles. */
export function ListenPill({ id }: { id: string }) {
  const theme = useTheme();
  const r = useReading();
  if (!r || r.id !== id || r.status === 'idle') return null;
  const speaking = r.status === 'speaking';
  const colour = speaking ? theme.accent : theme.muted;
  const Icon = speaking ? Pause : Volume2;
  const share = r.totalMs > 0 ? Math.min(1, r.elapsedMs / r.totalMs) : 0;
  const round = 2 * Math.PI * RING_R;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={speaking ? 'Pause' : 'Continue'}
      hitSlop={8}
      onPress={() => (speaking ? reader().pause() : reader().resume())}
      style={s.ring}
    >
      <Svg width={28} height={28} style={StyleSheet.absoluteFill}>
        <Circle cx={14} cy={14} r={RING_R} stroke={theme.line} strokeWidth={2} fill="none" />
        <Circle
          cx={14}
          cy={14}
          r={RING_R}
          stroke={colour}
          strokeWidth={2}
          fill="none"
          strokeDasharray={round}
          strokeDashoffset={round * (1 - share)}
          transform="rotate(-90 14 14)"
        />
      </Svg>
      <Icon size={14} color={colour} />
    </Pressable>
  );
}

const RING_R = 13;

const s = StyleSheet.create({
  ring: { alignItems: 'center', alignSelf: 'flex-start', height: 28, justifyContent: 'center', marginTop: 6, width: 28 },
});
