// A task in line for a machine resource: the run's name and its place; the row opens who has it and the line.
import { Hourglass, Play, Plug } from 'lucide-react-native';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { agoOrDate } from '@handline/app-core/shared';
import { useLeaseWaits } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

export function LeaseRow({ t }: { t: TaskDetail }) {
  const theme = useTheme();
  const [shown, setShown] = useState(false);
  const wait = useLeaseWaits().get(t.id);
  const open = t.state !== 'done' && t.state !== 'discarded';
  if (!wait || !open) return null;
  if (wait.kind === 'port')
    return (
      <View style={s.row}>
        <Plug size={16} color={theme.muted} />
        <Txt kind="sub">Waiting for a port</Txt>
      </View>
    );
  return (
    <>
      <Pressable accessibilityRole="button" accessibilityLabel={`In line for ${wait.run}`} onPress={() => setShown(true)} style={s.row}>
        <Hourglass size={16} color={theme.muted} />
        <Txt kind="sub" numberOfLines={1}>
          {wait.run}
        </Txt>
        {wait.position > 1 && <Txt kind="sub" tone="muted">{`#${wait.position}`}</Txt>}
      </Pressable>
      <Modal visible={shown} animationType="slide" presentationStyle="pageSheet" onRequestClose={() => setShown(false)}>
        <Line wait={wait} task={t.id} close={() => setShown(false)} />
      </Modal>
    </>
  );
}

function Line({
  wait,
  task,
  close,
}: {
  wait: Extract<ReturnType<ReturnType<typeof useLeaseWaits>['get']>, { kind: 'run' }>;
  task: number;
  close: () => void;
}) {
  const theme = useTheme();
  const now = useNow(30_000);
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead title={wait.run} close={close} />
      {wait.holders.map((h) => (
        <View key={h.key} style={s.part}>
          <Play size={16} color={theme.run} />
          <Txt numberOfLines={1} style={s.fill}>
            {h.name}
          </Txt>
          <Txt tone="muted">{`In use · ${h.since ? agoOrDate(h.since, now) : 'now'}`}</Txt>
        </View>
      ))}
      {wait.waiting.map((w) => (
        <View key={`${w.key}:${w.position}`} style={s.part}>
          <Txt tone="muted" style={s.place}>
            {w.position}
          </Txt>
          <Txt bold={w.task === task} numberOfLines={1} style={s.fill}>
            {w.task === task ? `T${task}` : w.name}
          </Txt>
          {w.task === task && <Txt tone="muted">This task</Txt>}
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  fill: { flex: 1 },
  sheet: { flex: 1, paddingHorizontal: SIDE, gap: 4 },
  part: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 36 },
  place: { width: 16, textAlign: 'center' },
});
