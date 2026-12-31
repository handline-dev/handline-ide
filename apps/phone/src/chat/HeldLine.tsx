// The bar's words for the tasks a pause or a busy device holds: why, the first one, and how many more. A press opens all of them.
import { useNavigation } from '@react-navigation/native';
import { useState } from 'react';
import { Pressable, StyleSheet, useWindowDimensions, type TextLayoutEvent } from 'react-native';
import type { AgentBar } from '@handline/app-core/agents';
import { Txt } from '#src/ui/Txt.tsx';

const LINES = 2;

export function HeldLine({ agent, bar }: { agent: string; bar: AgentBar }) {
  const nav = useNavigation();
  const { width, fontScale } = useWindowDimensions();
  const more = bar.tasks.length - 1;
  const words = { why: bar.subject, task: `T${bar.task}`, title: bar.title ?? '', more: more > 0 ? ` · +${more} more` : '' };
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${words.why} · ${words.task} ${words.title}${words.more}`}
      onPress={() => nav.navigate('HeldTasks', { agent })}
      style={({ pressed }) => [s.fill, pressed && { opacity: 0.5 }]}
    >
      <CutTitle key={[width, fontScale, ...Object.values(words)].join('|')} {...words} />
    </Pressable>
  );
}

/** Two lines with only the title cut. A text view cuts the end of its words, so what runs over is taken off the title until all fits. */
function CutTitle({ why, task, title, more }: { why: string; task: string; title: string; more: string }) {
  const letters = [...title];
  const [kept, setKept] = useState(letters.length);
  const [fits, setFits] = useState(false);
  const measure = ({ nativeEvent: { lines } }: TextLayoutEvent) => {
    const over = lines.slice(LINES).reduce((sum, line) => sum + line.text.length, 0);
    if (over === 0 || kept === 0) return setFits(true);
    setKept(Math.max(0, kept - over - 1));
  };
  const shown = kept < letters.length ? `${letters.slice(0, kept).join('').trimEnd()}…` : title;
  return (
    <Txt kind="sub" onTextLayout={measure} style={!fits && s.unread}>
      {why}
      <Txt kind="sub" tone="muted">{` · ${task}${kept > 0 ? ` ${shown}` : ''}${more}`}</Txt>
    </Txt>
  );
}

const s = StyleSheet.create({ fill: { flex: 1 }, unread: { opacity: 0 } });
