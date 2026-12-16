import { StyleSheet, View } from 'react-native';
import { ACTIVITY_WORD } from '@handline/app-core/shared';
import { useAgents, useNameOf } from '@handline/app-data';
import { dotColour, useActivity } from '#src/chat/Agents.tsx';
import { Face } from '#src/ui/Face.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** An agent in a screen's header: its face and name over `line`, or over what it does. */
export function HeaderAgent({ who, line }: { who: string | null; line?: string }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const act = useActivity(useAgents().data?.agents.find((a) => a.key === who));
  return (
    <View style={s.row} accessible accessibilityRole="header">
      {who && <Face who={who} size={32} />}
      <View>
        <Txt kind="head" numberOfLines={1} style={s.name}>
          {who ? nameOf(who) : 'Handline'}
        </Txt>
        <View style={s.line}>
          {line === undefined && <View style={[s.dot, { backgroundColor: dotColour(act, theme) }]} />}
          <Txt kind="meta" tone="muted" numberOfLines={1}>
            {line ?? ACTIVITY_WORD[act]}
          </Txt>
        </View>
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  name: { maxWidth: 170, lineHeight: 20 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 5 },
  dot: { width: 7, height: 7, borderRadius: 4 },
});
