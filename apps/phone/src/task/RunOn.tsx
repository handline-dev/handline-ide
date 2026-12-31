// The sheet that picks the device a task runs on: a press on a row picks it, and the button below moves the task there.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ArrowLeftRight, Check, CloudOff, KeyRound, Users, type LucideIcon } from 'lucide-react-native';
import { useEffect, useState, type ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, useWindowDimensions, View } from 'react-native';
import { pickable, useTask, useTaskPlace, type RunOn as Choices } from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Whether there is anywhere to move the task to, from the device it is on. */
export const hasChoices = (runOn: Choices, node: string): boolean =>
  pickable([...runOn.shared, ...runOn.own]).some((c) => c.to !== node && c.to !== 'automatic');

export function RunOn({ route }: StaticScreenProps<{ task: number }>) {
  const nav = useNavigation();
  const task = useTask(route.params.task).data;
  const at = useTaskPlace(task);
  const all = at ? [...at.runOn.shared, ...at.runOn.own] : [];
  const choices = pickable(all);
  // Kept from the first choices read: later ones move no check, and the button keeps its word while the sheet closes.
  const [start, setStart] = useState<{ to: string | undefined; label: string } | null>(null);
  const [pressed, setPressed] = useState<string | null>(null);
  // "Any shared device" may stand for the device the task is on, whose own row then moves nothing either.
  const stays = (c: Choices['shared'][number]) => c.current || c.to === at?.place.node;
  if (!start && at && choices.length > 0) {
    // After a move that failed the task's own device is still a row; Change device starts on one that would move it.
    const takeOver = at.place.line?.action === 'take_over';
    setStart({ to: choices.find((c) => (takeOver ? !stays(c) : c.current))?.to, label: takeOver ? 'Change device' : 'Move' });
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
    <DeviceSheet
      title="Run on"
      close={close}
      choices={choices.length ? all : []}
      picked={picked?.to}
      pick={setPressed}
      foot={at?.runOn.edits}
    >
      {start && choices.length > 0 && (
        <Button tone="primary" label={start.label} icon={ArrowLeftRight} disabled={!picked || stays(picked)} onPress={go} />
      )}
    </DeviceSheet>
  );
}

type Sheet = List & { title: string; close: () => void; foot: string | null | undefined; children: ReactNode };

/** A sheet that picks a device: the devices, a note on what follows, then its button. */
export function DeviceSheet({ title, close, foot, children, ...list }: Sheet) {
  const theme = useTheme();
  const { height } = useWindowDimensions();
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg, maxHeight: height * 0.85 }]}>
      <SheetHead title={title} close={close} closeRight />
      <ChoiceList {...list} />
      {!!foot && (
        <Txt kind="sub" tone="muted">
          {foot}
        </Txt>
      )}
      {children}
    </View>
  );
}

type List = { choices: Choices['shared']; picked: string | undefined; pick: (to: string) => void };

/** The devices, a check on the one picked and the reason on one that cannot be; it scrolls when they are many. */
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
  const off = choice.unavailable;
  const missing = !off && choice.loginMissing && 'Not logged in';
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[choice.title, now, shared, missing, off].filter(Boolean).join(', ')}
      accessibilityState={{ selected: on, disabled: !!off }}
      disabled={!!off}
      onPress={pick}
      style={({ pressed }) => [s.row, { borderColor: theme.line }, pressed && { backgroundColor: theme.press }]}
    >
      <Txt numberOfLines={1} style={[s.name, !!off && s.dim]}>
        {choice.title}
      </Txt>
      {now && <Mark word={now} />}
      {shared && <Mark icon={Users} size={14} word={shared} dim={!!off} />}
      {missing && <Mark icon={KeyRound} size={13} word={missing} tone="wait" />}
      {off && <Mark icon={choice.offline ? CloudOff : choice.loginMissing ? KeyRound : undefined} size={13} word={off} />}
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
  dim = false,
}: {
  icon?: LucideIcon;
  size?: number;
  word: string;
  tone?: 'muted' | 'wait';
  dim?: boolean;
}) {
  const theme = useTheme();
  return (
    <View style={[s.mark, dim && s.dim]}>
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
  dim: { opacity: 0.45 },
  check: { marginLeft: 'auto' },
});
