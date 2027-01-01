// The sheet that picks the device a task or an agent runs on: a press on a row picks it, and the button below moves the work there.
import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { ArrowRightLeft, Check, CloudOff, KeyRound, Users, type LucideIcon } from 'lucide-react-native';
import { useEffect, useState, type ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, useWindowDimensions, View } from 'react-native';
import { activityOf } from '@handline/app-core/shared';
import {
  moveConfirmOf,
  pickable,
  startsOver,
  useAgentDevicePick,
  useNameOf,
  useRead,
  useTask,
  useTaskPlace,
  type RunOn as Choices,
} from '@handline/app-data';
import { Button } from '#src/ui/Button.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** Whether there is anywhere to move the task to, from the device it is on. */
export const hasChoices = (runOn: Choices, node: string): boolean =>
  pickable([...runOn.shared, ...runOn.own]).some((c) => c.to !== node && c.to !== 'automatic');

const CHANGE = 'Change device';
// eslint-disable-next-line handline/copy -- the agreed words
const STAYS = 'A device you pick stays until you change it.';

type Menu = {
  choices: Choices['shared'];
  /** The device the work is on; null when none is known. */
  device: string | null;
  /** It is offline or gone, so its uncommitted work may be lost. */
  lost: boolean;
  /** The work has begun there, so Automatic leaves it. */
  started: boolean;
  /** The button takes the work over, and the sheet opens on a device that would take it. */
  takeOver: boolean;
  label: string;
  /** What a move does, under the list. */
  moved: string;
  edits: string | null;
  moving: boolean;
  moves: (to: string) => boolean;
  move: (to: string) => void;
};

/** For a task, or for an agent whatever it works on. */
export function RunOn({ route }: StaticScreenProps<{ task: number } | { agent: string }>) {
  const { params } = route;
  return 'task' in params ? <TaskRunOn task={params.task} /> : <AgentRunOn agent={params.agent} />;
}

function TaskRunOn({ task: id }: { task: number }) {
  const task = useTask(id).data;
  const at = useTaskPlace(task);
  const nameOf = useNameOf();
  const holder = task?.acting ?? task?.to ?? '';
  const agent = useRead('agents.list', {}).data?.agents.find((a) => a.key === holder);
  const turn = !!agent && activityOf(agent) === 'working';
  const lost = at?.place.held?.kind === 'offline';
  const menu = at && {
    ...at.runOn,
    move: lost ? at.runOn.move : at.runOn.moveNow,
    label: lost ? CHANGE : 'Move now',
    moved: moveConfirmOf({ agent: nameOf(holder), device: '', turn, edits: at.runOn.edits }).message,
    choices: [...at.runOn.shared, ...at.runOn.own],
    device: at.place.device,
    lost,
    started: true,
    takeOver: at.place.line?.action === 'take_over',
  };
  // A task that ended while this was open runs nowhere.
  return <PickSheet menu={menu} over={!!task && !at} />;
}

function AgentRunOn({ agent }: { agent: string }) {
  const pick = useAgentDevicePick(agent);
  // Helpers too, which useAgents leaves out.
  const agents = useRead('agents.list', {}).data?.agents;
  const row = agents?.find((a) => a.key === agent);
  const menu = pick && {
    ...pick,
    choices: [...pick.choices.shared, ...pick.choices.own],
    // A task it holds and has not begun is placed when it starts, so Automatic may mean another device than this one.
    started: !!row?.task && pick.choices.shared.some((c) => c.to === 'automatic' && c.leastBusy === pick.device),
    takeOver: pick.lost && pick.editsMayStay,
    label: pick.lost && pick.editsMayStay ? CHANGE : 'Move',
    moved: [STAYS, pick.edits].filter(Boolean).join(' '),
  };
  return <PickSheet menu={menu} over={!!agents && !row} />;
}

/** What follows from picking `to`: nothing to say of Automatic while no work has begun. */
function footOf({ device, lost, started, edits, moved: does, moves }: Menu, to: string): string | null {
  const moved = moves(to);
  if (moved && lost && edits && device) return startsOver(device);
  // eslint-disable-next-line handline/copy -- the agreed words
  if (to === 'automatic') return started && !moved && device ? `Stays on ${device}.` : null;
  return moved ? does : STAYS;
}

function PickSheet({ menu, over }: { menu: Menu | null; over: boolean }) {
  const nav = useNavigation();
  // Kept from the first choices read: later ones move no check.
  const [start, setStart] = useState<{ to: string | undefined } | null>(null);
  const [pressed, setPressed] = useState<string | null>(null);
  const choices = pickable(menu?.choices ?? []);
  // The device a person picked keeps its check though it is offline.
  const checkable = (menu?.choices ?? []).filter((c) => !c.unavailable || c.current);
  if (!start && menu && choices.length > 0) setStart({ to: checkable.find((c) => (menu.takeOver ? menu.moves(c.to) : c.current))?.to });
  // One that dropped out is found no more, so nothing is picked.
  const picked = checkable.find((c) => c.to === (pressed ?? start?.to));
  const moves = !!picked && !!menu?.moves(picked.to);
  const now = {
    choices: menu?.choices ?? [],
    picked: picked?.to,
    foot: menu && picked && footOf(menu, picked.to),
    longest: checkable.map((c) => (menu && footOf(menu, c.to)) ?? '').reduce((a, b) => (b.length > a.length ? b : a), ' '),
    keeps: !!picked && !moves && !picked.current,
    label: menu?.label ?? '',
    off: !picked || !!menu?.moving || (picked.current && !moves),
  };
  // As it was at the press, while the sheet closes.
  const [sent, setSent] = useState<typeof now | null>(null);
  const shown = sent ?? now;
  const go = () => {
    if (!picked || !nav.isFocused()) return; // once: a second would close the screen under it
    setSent(now);
    menu?.move(picked.to);
    nav.goBack();
  };
  const gone = over || (!!start && !menu);
  useEffect(() => {
    if (gone && nav.isFocused()) nav.goBack();
  }, [gone, nav]);
  return (
    <DeviceSheet
      title="Run on"
      close={() => nav.isFocused() && nav.goBack()}
      choices={shown.choices}
      picked={shown.picked}
      pick={setPressed}
      foot={shown.foot}
      longest={shown.longest}
    >
      {start && (
        <Button
          tone="primary"
          label={shown.keeps ? 'Done' : shown.label}
          icon={shown.keeps ? undefined : ArrowRightLeft}
          disabled={shown.off}
          onPress={go}
        />
      )}
    </DeviceSheet>
  );
}

type Sheet = List & {
  title: string;
  close: () => void;
  foot: string | null | undefined;
  /** The longest the note can be: its room is kept, so a pick moves no row. */
  longest?: string;
  children: ReactNode;
};

/** A sheet that picks a device: the devices, a note on what follows, then its button. */
export function DeviceSheet({ title, close, foot, longest, children, ...list }: Sheet) {
  const theme = useTheme();
  const { height } = useWindowDimensions();
  return (
    <View style={[s.sheet, { backgroundColor: theme.bg, maxHeight: height * 0.85 }]}>
      <SheetHead title={title} close={close} closeRight />
      <ChoiceList {...list} />
      {!!(foot || longest) && (
        <View>
          {!!longest && (
            <View style={s.room} accessibilityElementsHidden>
              <Txt kind="sub">{longest}</Txt>
            </View>
          )}
          {!!foot && (
            <View style={!!longest && StyleSheet.absoluteFill}>
              <Txt kind="sub" tone="muted">
                {foot}
              </Txt>
            </View>
          )}
        </View>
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
  room: { opacity: 0 },
  list: { marginTop: -12, flexShrink: 1 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 52, borderBottomWidth: StyleSheet.hairlineWidth },
  name: { flexShrink: 1 },
  mark: { flexDirection: 'row', alignItems: 'center', gap: 4 },
  dim: { opacity: 0.45 },
  check: { marginLeft: 'auto' },
});
