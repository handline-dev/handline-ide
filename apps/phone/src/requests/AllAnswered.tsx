import { useNavigation } from '@react-navigation/native';
import { Pressable, StyleSheet, View } from 'react-native';
import { activityOf, byWorkspace } from '@handline/app-core/shared';
import { useAgents, useDirectory } from '@handline/app-data';
import { Face } from '#src/ui/Face.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';
import { TeamMark } from '#src/ui/TeamMark.tsx';

/** Nothing waits: who works now, team by team. */
export function AllAnswered() {
  const nav = useNavigation();
  const theme = useTheme();
  const dir = useDirectory();
  const read = useAgents();
  const working = (read.data?.agents ?? []).filter((a) => !a.hired_from && activityOf(a) === 'working');
  return (
    <View>
      <Txt kind="head" style={s.said}>
        All answered
      </Txt>
      {byWorkspace(dir, working).map(({ workspace, agents }) => (
        <View key={workspace?.key ?? ''} style={[s.team, { borderColor: theme.line }]}>
          <View style={s.head}>
            {workspace && <TeamMark workspace={workspace} />}
            <Txt kind="sub" tone="muted" bold>
              {workspace?.name ?? ''}
            </Txt>
            <Txt kind="sub" tone="muted">{`${agents.length} working`}</Txt>
          </View>
          <View style={s.faces}>
            {agents.map((a) => (
              <Pressable
                key={a.key}
                accessibilityRole="button"
                accessibilityLabel={a.name}
                hitSlop={4}
                onPress={() => nav.navigate('Chat', { agent: a.key })}
              >
                <Face who={a.key} size={40} />
              </Pressable>
            ))}
          </View>
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  said: { textAlign: 'center', paddingVertical: 32 },
  team: { paddingHorizontal: SIDE, paddingVertical: 14, gap: 10, borderBottomWidth: StyleSheet.hairlineWidth },
  head: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  faces: { flexDirection: 'row', flexWrap: 'wrap', gap: 14 },
});
