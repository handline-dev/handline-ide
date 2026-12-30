// One usage window of an account as the list and the account screen draw it: name, bar with its now tick, and "41% · 2h 12m".
import { StyleSheet, View } from 'react-native';
import { shownUsed, untilShort } from '@handline/app-core/usage';
import type { accountWindows } from '@handline/app-core/usage';
import { useNow } from '@handline/app-react';
import { CycleBar } from '#src/settings/CycleBar.tsx';
import { toneOf, useElapsed } from '#src/settings/accounts.ts';
import { Txt } from '#src/ui/Txt.tsx';

type AccountWindow = ReturnType<typeof accountWindows>[number];

/** `age`: how old the account's reading is (Account.age_s). */
export function CycleRow({ win, age, tone }: { win: AccountWindow; age: number | null | undefined; tone?: 'ok' | 'wait' | 'block' }) {
  const now = useNow(60_000);
  const elapsed = useElapsed(win.w, win.spanMs);
  if (win.none) return null;
  const used = shownUsed(win.w, age, now);
  const left = untilShort(win.w?.resets_at, now);
  return (
    <View style={s.row}>
      <Txt kind="meta" tone="muted" style={s.name}>
        {win.name}
      </Txt>
      {used === null ? <View style={s.fill} /> : <CycleBar used={used} now={elapsed} tone={tone ?? toneOf(win.w)} />}
      <Txt kind="meta" tone="muted" style={s.figure}>
        {used === null ? '–' : `${used}%${left ? ` · ${left}` : ''}`}
      </Txt>
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 20 },
  fill: { flex: 1 },
  name: { width: 44 },
  figure: { minWidth: 82, textAlign: 'right', fontVariant: ['tabular-nums'] },
});
