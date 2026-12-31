// What the asks about a Mac share, one that wants to join and one to be shared: the laptop, the row in Requests and the bar of answers.
import { useNavigation } from '@react-navigation/native';
import { Check, Laptop, type LucideIcon } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import { Button, TextButton } from '#src/ui/Button.tsx';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { NameTxt } from '#src/ui/NameTxt.tsx';
import { Txt } from '#src/ui/Txt.tsx';

/** The laptop where an agent's face goes, in a light accent circle. */
export function MacIcon({ size = 40 }: { size?: number }) {
  const theme = useTheme();
  return (
    <View style={[s.icon, { width: size, height: size, borderRadius: size / 2, backgroundColor: theme.accentWash }]}>
      <Laptop size={size / 2} color={theme.link} />
    </View>
  );
}

/** How a settled ask ended, as its Decided row says it. */
export type AskEnd = { icon: LucideIcon; word: string; ok: boolean };

type RowProps = {
  /** The Item screen it opens. */
  row: string;
  /** Who or what asks, and when. */
  by: string;
  /** `by` has a person's name in it. */
  byPerson?: boolean;
  title: string;
  /** `line`: what waiting it says under the title, undefined while that loads; `end`: how it ended instead. */
  of: { line: string | undefined } | { end: AskEnd };
};

export function DeviceAskRow({ row, by, byPerson, title, of }: RowProps) {
  const nav = useNavigation();
  const theme = useTheme();
  const end = 'end' in of ? of.end : null;
  const said = 'end' in of ? of.end.word : of.line;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={end ? `${title}, ${end.word}` : `Approve, ${title}`}
      onPress={() => nav.navigate('Item', { row })}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <MacIcon />
      <View style={s.words}>
        <View style={s.meta}>
          <NameTxt known={!byPerson} width={104} kind="meta" tone="muted" numberOfLines={1} style={s.shrink}>
            {by}
          </NameTxt>
          {!end && (
            <View style={[s.mark, { backgroundColor: theme.accentWash }]}>
              <Txt kind="meta" bold style={{ color: theme.link }}>
                Approve
              </Txt>
            </View>
          )}
        </View>
        <Txt kind="head" numberOfLines={1}>
          {title}
        </Txt>
        <View style={s.meta}>
          {end && <end.icon size={16} color={end.ok ? theme.ok : theme.muted} />}
          {said === undefined ? (
            <SkeletonLine width={230} kind="sub" />
          ) : (
            <Txt kind="sub" tone="muted" numberOfLines={1} style={s.shrink}>
              {said}
            </Txt>
          )}
        </View>
      </View>
    </Pressable>
  );
}

/** Approve, wide and blue, loading until the daemon answers; `no` under it refuses. `busy`: the answer being sent. */
export function AskBar({ no, busy, answer }: { no: string; busy: boolean | undefined; answer: (approve: boolean) => void }) {
  const sending = busy !== undefined;
  return (
    <View style={s.bar}>
      <Button label="Approve" icon={Check} tone="primary" busy={busy === true} disabled={sending} onPress={() => answer(true)} />
      <View style={s.no}>
        <TextButton label={no} disabled={sending} onPress={() => answer(false)} />
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  icon: { alignItems: 'center', justifyContent: 'center' },
  row: { flexDirection: 'row', gap: 12, paddingHorizontal: SIDE, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth },
  words: { flex: 1, gap: 2 },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  shrink: { flexShrink: 1 },
  mark: { borderRadius: 6, paddingHorizontal: 7, paddingVertical: 1 },
  bar: { paddingHorizontal: 16, paddingTop: 10, paddingBottom: 6, gap: 4 },
  no: { alignItems: 'center', paddingVertical: 10 },
});
