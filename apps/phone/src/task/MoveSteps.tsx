// The steps of a move to another device, under the device's name: over, under way and to come, their marks in the column of its icon.
import { Check } from 'lucide-react-native';
import { ActivityIndicator, StyleSheet, useWindowDimensions, View } from 'react-native';
import { useMoveSteps } from '@handline/app-data';
import { useTheme } from '#src/ui/theme.ts';
import { LINE_HEIGHT, Txt } from '#src/ui/Txt.tsx';

const SAID = { over: 'Done', now: 'Under way', next: 'Waiting' } as const;

export function MoveSteps({ move }: { move: Parameters<typeof useMoveSteps>[0] }) {
  const { fontScale } = useWindowDimensions();
  const steps = useMoveSteps(move);
  if (!steps.length) return null;
  return (
    <View style={s.steps}>
      {steps.map(({ step, words, state }) => (
        <View key={step} accessible accessibilityLabel={`${words}, ${SAID[state]}`} style={s.step}>
          <View style={[s.mark, { height: LINE_HEIGHT.sub * fontScale }]}>
            <Mark state={state} />
          </View>
          <Txt kind="sub" tone={state === 'next' ? 'muted' : 'ink'} style={s.fill}>
            {words}
          </Txt>
        </View>
      ))}
    </View>
  );
}

function Mark({ state }: { state: ReturnType<typeof useMoveSteps>[number]['state'] }) {
  const theme = useTheme();
  if (state === 'over') return <Check size={16} color={theme.ok} />;
  if (state === 'now') return <ActivityIndicator size="small" />;
  return <View style={[s.dot, { backgroundColor: theme.muted }]} />;
}

const s = StyleSheet.create({
  steps: { gap: 6 },
  step: { flexDirection: 'row', gap: 8 },
  mark: { width: 16, alignItems: 'center', justifyContent: 'center' },
  dot: { width: 6, height: 6, borderRadius: 3 },
  fill: { flex: 1 },
});
