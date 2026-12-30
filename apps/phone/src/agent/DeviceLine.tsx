// The device the agent's task runs on, as the last line of its Runs on group: a press opens Run on, which moves the task.
import { useNavigation } from '@react-navigation/native';
import { ChevronsUpDown } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import type { useAgentPlace } from '@handline/app-data';
import { Line } from '#src/settings/Group.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type At = NonNullable<ReturnType<typeof useAgentPlace>['at']>;

/** Whether the task could run on another device: Any shared device may only name the one it is on. */
export const movesElsewhere = ({ place, runOn }: At): boolean =>
  [...runOn.shared, ...runOn.own].some((c) => c.to !== 'shared' && c.to !== place.node);

export function DeviceLine({ task, at: { place, runOn } }: { task: number; at: At }) {
  const theme = useTheme();
  const nav = useNavigation();
  const opens = place.canMove && !runOn.moving;
  return (
    <Line
      label="Device"
      sub={place.state?.kind === 'moving' ? `Moving to ${place.state.to}` : undefined}
      end={
        <View style={s.end}>
          <Txt tone="muted" numberOfLines={1} style={s.text}>
            {place.device}
          </Txt>
          {opens && <ChevronsUpDown size={16} color={theme.muted} />}
        </View>
      }
      onPress={opens ? () => nav.navigate('RunOn', { task }) : undefined}
      last
    />
  );
}

const s = StyleSheet.create({
  end: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  text: { flexShrink: 1 },
});
