// The sheet that picks the device a task runs on: a press on a row picks it, and the button below moves the task there.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ArrowLeftRight, Check, KeyRound, Users, type LucideIcon } from 'lucide-react-native';
import { useEffect, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, useWindowDimensions, View } from 'react-native';
import { pickable, useTask, useTaskPlace, type RunOn as Choices } from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Whether there is anywhere to move the task to, from the device it is on. */
export const hasChoices = (runOn: Choices, node: string): boolean => pickable([...runOn.shared, ...runOn.own]).some((c) => c.to !== node);

export function RunOn({ route }: StaticScreenProps<{ task: number }>) {
  const nav = useNavigation();
  const theme = useTheme();
  const task = useTask(route.params.task).data;
  const at = useTaskPlace(task);
  const choices = at ? pickable([...at.runOn.shared, ...at.runOn.own]) : [];
  const { height } = useWindowDimensions();
  // Kept from the first choices read: later ones move no check, and the button keeps its word while the sheet closes.
  const [start, setStart] = useState<{ to: string | undefined; label: string } | null>(null);
  const [pressed, setPressed] = useState<string | null>(null);
  // "Any shared device" may stand for the device the task is on, whose own row then moves nothing either.
  const stays = (c: Choices['shared'][number]) => c.current || c.to === at?.place.node;
  if (!start && at && choices.length > 0) {
    // After a move that failed the task's own device is still a row; Take over starts on one that would move it.
    const takeOver = at.place.line?.action === 'take_over';
    setStart({ to: choices.find((c) => (takeOver ? !stays(c) : c.current))?.to, label: takeOver ? 'Take over' : 'Move' });
  }
  // One that dropped out is found no more, so nothing is picked.
  const picked = choices.find((c) => c.to === (pressed ?? start?.to));
  const go = () => {
    if (!picked || !nav.isFocused()) return; // once: a second would close the screen under it
    at?.runOn.move(picked.to);
    nav.goBack();
  };
  const close = () => nav.isFocused() && nav.goBack();
  // A task that ended while this was open runs nowhere.
  const ended = !!task && !at;
  useEffect(() => {
    if (ended && nav.isFocused()) nav.goBack();
  }, [ended, nav]);
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg, maxHeight: height * 0.85 }]}>
      <SheetHead title="Run on" close={close} closeRight />
      <ChoiceList choices={choices} picked={picked?.to} pick={setPressed} />
      {at && (
        // eslint-disable-next-line handline/copy -- the agreed words
        <Txt kind="sub" tone="muted">{`Edits not committed stay on ${at.place.device}.`}</Txt>
      )}
      {start && choices.length > 0 && (
        <Button tone="primary" label={start.label} icon={ArrowLeftRight} disabled={!picked || stays(picked)} onPress={go} />
      )}
    </View>
  );
}

type List = { choices: Choices['shared']; picked: string | undefined; pick: (to: string) => void };

/** The devices, a check on the one picked; it scrolls when they are many. */
export const ChoiceList = ({ choices, picked, pick }: List) => (
  // A view of its own: the native sheet moves and resizes a scroll view that is its direct child.
  <View style={s.list} collapsable={false}>
    <ScrollView alwaysBounceVertical={false}>
      {choices.map((c) => (
        <Choice key={c.to} choice={c} on={c.to === picked} pick={() => pick(c.to)} />
      ))}
      {choices.length === 0 && <Txt tone="muted">No device can take it now</Txt>}
    </ScrollView>
  </View>
);

function Choice({ choice, on, pick }: { choice: Choices['shared'][number]; on: boolean; pick: () => void }) {
  const theme = useTheme();
  const now = choice.leastBusy && `${choice.leastBusy} now`;
  const shared = choice.shared && 'Shared';
  const missing = choice.loginMissing && 'Not logged in';
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[choice.title, now, shared, missing].filter(Boolean).join(', ')}
      accessibilityState={{ selected: on }}
      onPress={pick}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <Txt numberOfLines={1} style={s.name}>
        {choice.title}
      </Txt>
      {now && <Mark word={now} />}
      {shared && <Mark icon={Users} size={14} word={shared} />}
      {missing && <Mark icon={KeyRound} size={13} word={missing} tone="wait" />}
      {on && (
        <View style={s.check}>
          <Check size={22} color={theme.accent} />
        </View>
      )}
    </Pressable>
  );
}

/** A small word after a device's name, kept whole where the name is cut. */
export function Mark({
  icon: Icon,
  size,
  word,
  tone = 'muted',
}: {
  icon?: LucideIcon;
  size?: number;
  word: string;
  tone?: 'muted' | 'wait';
}) {
  const theme = useTheme();
  return (
    <View style={s.mark}>
      {Icon && <Icon size={size} color={theme[tone]} />}
      <Txt kind="meta" tone={tone}>
        {word}
      </Txt>
    </View>
  );
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 24, gap: 16 },
  list: { marginTop: -12, flexShrink: 1 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 52, borderBottomWidth: StyleSheet.hairlineWidth },
  name: { flexShrink: 1 },
  mark: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  check: { marginLeft: 'auto' },
});
