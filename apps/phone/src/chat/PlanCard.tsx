// The agent's plan of this turn as one card in its chat, as the Mac app draws it: done steps ticked and muted, the one in hand turning with
// its time, the ones to come dashed. A later plan call of the turn changes this card in place.
import { Check } from 'lucide-react-native';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { agoOrDate } from '@handline/app-core/shared';
import { useNow } from '@handline/app-react';
import type { TranscriptItem } from '@handline/client';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Step = NonNullable<TranscriptItem['steps']>[number];

function Mark({ status }: { status: Step['status'] }) {
  const theme = useTheme();
  if (status === 'completed')
    return (
      <View style={[s.mark, { backgroundColor: theme.muted }]}>
        <Check size={11} color={theme.bg} strokeWidth={3} />
      </View>
    );
  if (status === 'in_progress') return <ActivityIndicator size="small" style={s.mark} />;
  return <View style={[s.mark, s.later, { borderColor: theme.muted }]} />;
}

export function PlanCard({ item }: { item: TranscriptItem }) {
  const theme = useTheme();
  const now = useNow();
  return (
    <View style={[s.card, { borderColor: theme.lineStrong }]} accessibilityLabel="Plan">
      {(item.steps ?? []).map((step, i) => (
        <View key={i} style={s.step}>
          <Mark status={step.status} />
          <Txt kind="body" tone={step.status === 'in_progress' ? undefined : 'muted'} style={s.text}>
            {step.text}
          </Txt>
          {step.status === 'in_progress' && item.started_at && (
            <Txt kind="meta" tone="muted">
              {agoOrDate(item.started_at, now)}
            </Txt>
          )}
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  card: { borderWidth: StyleSheet.hairlineWidth, borderRadius: 12, marginBottom: 8, paddingHorizontal: 12, paddingVertical: 8, gap: 6 },
  step: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 24 },
  text: { flex: 1 },
  mark: { width: 18, height: 18, borderRadius: 9, alignItems: 'center', justifyContent: 'center' },
  later: { borderWidth: 1, borderStyle: 'dashed' },
});
