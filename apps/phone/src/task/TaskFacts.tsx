// Under a task's state line, rows with an icon and no label: the machine it runs on, and its time box with the cost.
// The timer row opens the box in parts and the cost by agent and model.
import { ChevronRight, Timer } from 'lucide-react-native';
import { useState } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { span } from '@handline/app-core/shared';
import { spendShares, taskCostText, timeView, usdText } from '@handline/app-core/tasks';
import { useNameOf, useTaskTime } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import type { TaskDetail } from '@handline/client';
import { LeaseRow } from '#src/task/LeaseRow.tsx';
import { RunsOnRow } from '#src/task/RunsOnRow.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** < 1m, 4m, 58m, 1h 40m. */
const length = (seconds: number) => (seconds < 60 ? '< 1m' : span(seconds * 1000).replace(/ ([dhm])\b/g, '$1'));

export function TaskFacts({ t }: { t: TaskDetail }) {
  return (
    <>
      <LeaseRow t={t} />
      <RunsOnRow t={t} />
      <Timer_ t={t} />
    </>
  );
}

/** What is left of the box now (negative once over), and its length; null when the task has no clock. */
function useLeft(t: TaskDetail): { left: number; total: number } | null {
  const now = useNow(30_000);
  const c = t.time;
  if (!c) return null;
  return { left: c.left_s ?? (c.end ? (Date.parse(c.end) - now) / 1000 : c.length_s), total: c.length_s };
}

function Timer_({ t }: { t: TaskDetail }) {
  const theme = useTheme();
  const [shown, setShown] = useState(false);
  const clock = useLeft(t);
  if (!clock) return null;
  const { left, total } = clock;
  const cost = t.spend && t.spend.usd > 0 ? taskCostText(t.spend) : '';
  return (
    <>
      <Pressable accessibilityRole="button" accessibilityLabel="Time box and cost" onPress={() => setShown(true)} style={s.col}>
        <View style={s.row}>
          <Timer size={16} color={theme.muted} />
          <Txt kind="sub" tone={left < 0 ? 'block' : 'ink'} numberOfLines={1} style={s.fill}>
            {left < 0 ? `Over by ${length(-left)} of ${length(total)}` : `${length(left)} left of ${length(total)}`}
          </Txt>
          {!!cost && (
            <Txt kind="sub" tone="muted">
              {usdText(t.spend!.usd)}
            </Txt>
          )}
          <ChevronRight size={16} color={theme.muted} />
        </View>
        <Gauge used={Math.max(0, total - left)} total={total} />
      </Pressable>
      <Modal visible={shown} animationType="slide" presentationStyle="pageSheet" onRequestClose={() => setShown(false)}>
        <BoxSheet t={t} left={left} total={total} close={() => setShown(false)} />
      </Modal>
    </>
  );
}

function Gauge({ used, total }: { used: number; total: number }) {
  const theme = useTheme();
  const share = total ? Math.min(1, used / total) : 0;
  return (
    <View style={[s.track, { backgroundColor: theme.line }]}>
      <View style={{ width: `${share * 100}%`, backgroundColor: theme.accent, height: 4, borderRadius: 2 }} />
    </View>
  );
}

function BoxSheet({ t, left, total, close }: { t: TaskDetail; left: number; total: number; close: () => void }) {
  const theme = useTheme();
  const nameOf = useNameOf();
  const time = useTaskTime(t.id).data;
  const box = time?.box;
  const boxLeft = box?.left_s ?? left;
  const boxLength = box?.length_s ?? total;
  const phases = timeView(time?.segments ?? []).totals;
  const agents = (box?.worked ?? []).map((w) => ({ key: w.agent, word: nameOf(w.agent), seconds: w.seconds }));
  const usd = t.spend?.usd ?? 0;
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg }]}>
      <SheetHead title="Time box" close={close} />
      <ScrollView contentContainerStyle={s.body}>
        <View style={s.col}>
          <Txt kind="title" tone={boxLeft < 0 ? 'block' : 'ink'}>
            {boxLeft < 0 ? `Over by ${length(-boxLeft)}` : `${length(boxLeft)} left`}
          </Txt>
          <Gauge used={Math.max(0, boxLength - boxLeft)} total={boxLength} />
          <Txt kind="sub" tone="muted">{`${length(Math.max(0, boxLength - boxLeft))} of ${length(boxLength)}`}</Txt>
        </View>
        {(phases.length > 0 || agents.length > 0) && (
          <View style={s.col}>
            <Txt kind="sub" tone="muted">
              Time
            </Txt>
            {phases.map((x) => (
              <Line key={x.word} word={x.word} value={length(x.seconds)} />
            ))}
            {agents.length > 0 && <View style={[s.rule, { backgroundColor: theme.line }]} />}
            {agents.map((x) => (
              <Line key={x.key} word={x.word} value={length(x.seconds)} />
            ))}
          </View>
        )}
        {usd > 0 && (
          <View style={s.col}>
            <Txt kind="sub" tone="muted">
              Cost
            </Txt>
            <Line word="Total" value={usdText(usd)} bold />
            <Shares by={t.spend?.by_agent ?? {}} word={nameOf} />
            <View style={[s.rule, { backgroundColor: theme.line }]} />
            <Shares by={t.spend?.by_model ?? {}} word={(k) => k} />
          </View>
        )}
      </ScrollView>
    </View>
  );
}

function Line({ word, value, bold }: { word: string; value: string; bold?: boolean }) {
  return (
    <View style={s.part}>
      <Txt bold={bold} numberOfLines={1} style={s.fill}>
        {word}
      </Txt>
      <Txt bold={bold} tone={bold ? 'ink' : 'muted'}>
        {value}
      </Txt>
    </View>
  );
}

function Shares({ by, word }: { by: Record<string, number>; word: (key: string) => string }) {
  return (
    <>
      {spendShares(by).map((r) => (
        <Line key={r.key} word={word(r.key)} value={usdText(r.usd)} />
      ))}
    </>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  col: { gap: 6 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  track: { height: 4, borderRadius: 2, overflow: 'hidden' },
  sheet: { flex: 1, paddingHorizontal: SIDE },
  body: { gap: 14, paddingBottom: 32 },
  between: { flexDirection: 'row', justifyContent: 'space-between' },
  part: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 32 },
  rule: { height: StyleSheet.hairlineWidth, marginVertical: 4 },
});
