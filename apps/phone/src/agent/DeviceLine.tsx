// The device the agent's task runs on, as the last line of its Runs on group: a press opens the sheet that moves the task.
import { ChevronsUpDown } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { pickable, type useAgentPlace } from '@handline/app-data';
import { Line } from '#src/settings/Group.tsx';
import { useMoveSheet } from '#src/task/TakeOver.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type At = NonNullable<ReturnType<typeof useAgentPlace>['at']>;

/** Whether the task could run on another device: Any shared device may only name the one it is on. */
export const movesElsewhere = ({ place, runOn }: At): boolean =>
  pickable([...runOn.shared, ...runOn.own]).some((c) => c.to !== 'automatic' && c.to !== place.node);

export function DeviceLine({ task, at: { place, runOn } }: { task: number; at: At }) {
  const theme = useTheme();
  const openMove = useMoveSheet();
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
      onPress={opens ? () => openMove(task, place) : undefined}
      last
    />
  );
}

const s = StyleSheet.create({
  end: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  text: { flexShrink: 1 },
});
