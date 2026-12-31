// The device the agent runs on, as the last line of its Runs on group: a press opens the sheet that picks another, or Automatic.
import { useNavigation } from '@react-navigation/native';
import { ChevronsUpDown } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import { useAgentPlace, type useAgentDevicePick } from '@handline/app-data';
import { Line } from '#src/settings/Group.tsx';
import { useMoveSheet } from '#src/task/TakeOver.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Pick = NonNullable<ReturnType<typeof useAgentDevicePick>>;

export function DeviceLine({ agent, pick }: { agent: string; pick: Pick }) {
  const theme = useTheme();
  const nav = useNavigation();
  const openMove = useMoveSheet();
  const { at, task } = useAgentPlace(agent);
  const { name, chosen, canMove, deviceMove } = pick;
  // Its task is taken over from an offline device, where work may be lost.
  const open = () =>
    at && task !== undefined && at.place.held?.kind === 'offline' ? openMove(task, at.place) : nav.navigate('RunOn', { agent });
  return (
    <Line
      label="Device"
      sub={deviceMove?.kind === 'moving' ? `Moving to ${deviceMove.to}` : undefined}
      end={
        <View style={s.end}>
          <View style={s.value}>
            <Txt tone="muted" numberOfLines={1} style={s.text}>
              {name ?? 'Automatic'}
            </Txt>
            {name && !chosen && <Txt tone="muted">{' · Automatic'}</Txt>}
          </View>
          {canMove && <ChevronsUpDown size={16} color={theme.muted} />}
        </View>
      }
      onPress={canMove ? open : undefined}
      last
    />
  );
}

const s = StyleSheet.create({
  end: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  value: { flexDirection: 'row', flexShrink: 1 },
  text: { flexShrink: 1 },
});
