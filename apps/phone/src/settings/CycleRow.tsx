// One usage window of an account as the list and the account screen draw it: name, bar with its now tick, and "41% · 2h 12m".
import { StyleSheet, View } from 'react-native';
import { untilShort } from '@handline/app-core/usage';
import type { accountWindows } from '@handline/app-core/usage';
import { useNow } from '@handline/app-react';
import { CycleBar } from '#src/settings/CycleBar.tsx';
import { toneOf, useElapsed, usedOf } from '#src/settings/accounts.ts';
import { Txt } from '#src/ui/Txt.tsx';

type AccountWindow = ReturnType<typeof accountWindows>[number];

export function CycleRow({ win, tone }: { win: AccountWindow; tone?: 'ok' | 'wait' | 'block' }) {
  const now = useNow(60_000);
  const elapsed = useElapsed(win.w, win.spanMs);
  const used = win.none ? null : usedOf(win.w);
  if (win.none) return null;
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
