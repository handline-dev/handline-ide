// What an agent did between two things it said: one folded line, its steps under it once opened.
import { ChevronDown, ChevronRight } from 'lucide-react-native';
import type { ReactNode } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { recordLine, runningWords, stepLine, stepsLine, toolVerb } from '@handline/app-core/chat';
import { turnMinutes, type TurnRecord } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';
import type { TranscriptItem, Working } from '@handline/client';
import { Unfold, useFold } from '#src/chat/Unfold.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** The one line of a run: its only step, else how many of each; with no tool run, how many notes. */
const folded = (items: TranscriptItem[]) => {
  const tools = items.filter((i) => i.kind === 'tool');
  if (tools.length > 1) return stepsLine(items);
  return tools.length ? stepLine(tools[0]) : recordLine(items);
};

/** `live`: the turn still runs. */
export function Steps({ r, live }: { r: TurnRecord; live?: Working }) {
  const theme = useTheme();
  const { open, toggle } = useFold(`steps:${r.id}`);
  // A permission still open is drawn at the chat's foot.
  const items = r.items.filter((i) => !(i.kind === 'prompt' && i.open));
  if (!items.length) return live ? <LiveLine live={live} /> : null;
  const what = folded(items);
  const Mark = open ? ChevronDown : ChevronRight;
  return (
    <View>
      <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} hitSlop={8} onPress={toggle} style={s.line}>
        {live ? <ActivityIndicator size="small" /> : <Mark size={16} color={theme.muted} />}
        <Txt kind="sub" tone="muted" numberOfLines={1} style={s.shrink}>
          {live ? runningWords(what) : what}
        </Txt>
        {live && <Minutes live={live} />}
      </Pressable>
      <Unfold open={open}>
        <View style={[s.steps, { borderColor: theme.lineStrong }]}>
          {items.map((i) => (
            <Step key={i.id} i={i} />
          ))}
        </View>
      </Unfold>
    </View>
  );
}

export const LiveLine = ({ live }: { live: Working }) => (
  <WaitLine words={live.line ? `Working · ${live.line}` : 'Working'}>
    <Minutes live={live} />
  </WaitLine>
);

/** The chat's foot while the agent is busy: the spinner and what it does. */
export const WaitLine = ({ words, children }: { words: string; children?: ReactNode }) => (
  <View style={s.line}>
    <ActivityIndicator size="small" />
    <Txt kind="sub" tone="muted" style={s.shrink}>
      {words}
    </Txt>
    {children}
  </View>
);

function Minutes({ live }: { live: Working }) {
  const now = useNow();
  const time = turnMinutes(live.since, now);
  return (
    !!time && (
      <Txt kind="sub" tone="muted">
        {`· ${time}`}
      </Txt>
    )
  );
}

function Step({ i }: { i: TranscriptItem }) {
  const { open, toggle } = useFold(`step:${i.id}`);
  if (i.kind === 'reply') return <Markdown text={i.text ?? ''} />;
  const asked = i.kind === 'prompt';
  const words = asked ? `Asked to ${toolVerb(i.prompt?.tool)}${i.answer ? ` · ${i.answer.label}` : ''}` : stepLine(i);
  const hl = i.tool === 'Bash' && !!i.text;
  return (
    <Pressable disabled={!hl} onPress={toggle}>
      <Txt kind="meta" tone="muted" numberOfLines={3}>
        {i.kind === 'thinking' ? 'Thought' : words}
      </Txt>
      {hl && (
        <Unfold open={open}>
          <Txt kind="meta" style={s.mono}>
            {i.text}
          </Txt>
        </Unfold>
      )}
      {asked && i.prompt?.command && (
        <Txt kind="meta" style={s.mono} numberOfLines={3}>
          {i.prompt.command}
        </Txt>
      )}
    </Pressable>
  );
}

const s = StyleSheet.create({
  line: { flexDirection: 'row', alignItems: 'center', gap: 6, minHeight: 28 },
  shrink: { flexShrink: 1 },
  steps: { marginLeft: 7, marginTop: 4, paddingLeft: 14, gap: 8, borderLeftWidth: StyleSheet.hairlineWidth },
  mono: { fontFamily: 'Menlo', fontSize: 12.5 },
});
