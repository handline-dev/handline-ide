// Taking tasks over from an offline device: the button on a task and in its agent's chat, and the sheet that says where they go.
import { CommonActions, useNavigation, useRoute, type StaticScreenProps } from '@react-navigation/native';
import { AlertCircle, ArrowLeftRight, ChevronsUpDown, KeyRound } from 'lucide-react-native';
import { useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, useWindowDimensions, View } from 'react-native';
import { count } from '@handline/app-core/shared';
import { pickable, startsOver, useTakeOver, type RunOn, type useTaskPlace, type Waits } from '@handline/app-data';
import { ChoiceList, hasChoices, Mark } from '#src/task/RunOn.tsx';
import { Button, TextButton } from '#src/ui/Button.tsx';
import { Pill } from '#src/ui/Pill.tsx';
import { SheetHead } from '#src/ui/SheetHead.tsx';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { SIDE, useTheme, wash } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

const LABEL = 'Change device';

type TaskPlace = NonNullable<ReturnType<typeof useTaskPlace>>['place'];

/** Opens the sheet that moves a task: Change device while its device is offline, where work may be lost, else Run on. */
export function useMoveSheet() {
  const nav = useNavigation();
  return (task: number, place: TaskPlace) =>
    place.held?.kind === 'offline' ? nav.navigate('TakeOver', { tasks: [{ task, from: place.node }] }) : nav.navigate('RunOn', { task });
}

export function TakeOverPill({ task, place, runOn }: { task: number; place: TaskPlace; runOn: RunOn }) {
  const open = useMoveSheet();
  if (!hasChoices(runOn, place.node)) return null;
  return <Pill primary icon={ArrowLeftRight} label={LABEL} busy={runOn.moving} onPress={() => open(task, place)} />;
}

export function TakeOver({ route }: StaticScreenProps<{ tasks: Waits }>) {
  const nav = useNavigation();
  const theme = useTheme();
  const { height } = useWindowDimensions();
  const { device, count: n, choices: all, failed, retry, picked, pick, busy, refusal, go } = useTakeOver(route.params.tasks);
  const choices = all && pickable(all);
  const [listed, setListed] = useState(false);
  const { key } = useRoute();
  const open = useRef(false);
  useEffect(() => {
    open.current = true;
    return () => void (open.current = false);
  }, []);
  const press = async () => {
    const said = await go();
    // Closed meanwhile, what did not move is said over the screen that shows.
    if (!open.current) return said && notice(said);
    // This sheet's own route: a notice may have opened a screen over it.
    if (!said) nav.dispatch((state) => ({ ...CommonActions.goBack(), source: key, target: state.key }));
  };
  const sheet = [s.sheet, { backgroundColor: theme.bg, maxHeight: height * 0.85 }];
  // With none left to list, the front says so, and one that comes back does not open the list by itself.
  if (listed && !choices?.length) setListed(false);
  if (listed && all && choices?.length)
    return (
      <View style={sheet}>
        <SheetHead title="Run on" back={() => setListed(false)} />
        <ChoiceList
          choices={all}
          picked={picked}
          pick={(to) => {
            pick(to);
            setListed(false);
          }}
        />
      </View>
    );
  return (
    <View style={sheet}>
      <SheetHead title={n > 1 ? `${LABEL} for ${count(n, 'task')}` : LABEL} close={() => nav.isFocused() && nav.goBack()} closeRight />
      <View style={s.where}>
        {failed ? (
          <View style={s.line}>
            <Txt tone="muted" style={s.fill}>
              Did not load
            </Txt>
            <TextButton label="Retry" onPress={retry} />
          </View>
        ) : choices?.length === 0 ? (
          <View style={s.line}>
            <Txt tone="muted">No device can take it now</Txt>
          </View>
        ) : (
          <RunOnLine choices={choices} picked={picked} disabled={busy} open={() => setListed(true)} />
        )}
      </View>
      <Txt kind="sub" tone="muted">
        {startsOver(device)}
      </Txt>
      {!!refusal && (
        <View style={[s.refusal, { backgroundColor: wash(theme.block) }]} accessibilityLiveRegion="polite">
          <AlertCircle size={18} color={theme.block} />
          <Txt kind="sub" style={s.said}>
            {refusal}
          </Txt>
        </View>
      )}
      <Button label={LABEL} icon={ArrowLeftRight} tone="primary" busy={busy} disabled={!picked} onPress={() => void press()} />
    </View>
  );
}

type Line = { choices: RunOn['shared'] | undefined; picked: string | undefined; disabled: boolean; open: () => void };

/** The device picked, on one line that opens the list; a bar for its name until the devices are read. */
function RunOnLine({ choices, picked, disabled, open }: Line) {
  const theme = useTheme();
  const on = choices?.find((c) => c.to === picked);
  const name = on?.title ?? 'Pick a device';
  const missing = on?.loginMissing && 'Not logged in';
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={['Run on', choices ? name : 'Loading', missing].filter(Boolean).join(', ')}
      accessibilityState={{ disabled: disabled || !choices }}
      disabled={disabled || !choices}
      onPress={open}
      style={({ pressed }) => [s.line, pressed && { backgroundColor: theme.press }]}
    >
      <Txt style={s.fill}>Run on</Txt>
      {choices ? (
        <View style={s.end}>
          <Txt tone="muted" numberOfLines={1} style={s.name}>
            {name}
          </Txt>
          {missing && <Mark icon={KeyRound} size={13} word={missing} tone="wait" />}
          <ChevronsUpDown size={16} color={theme.muted} />
        </View>
      ) : (
        <SkeletonLine width={136} />
      )}
    </Pressable>
  );
}

const s = StyleSheet.create({
  sheet: { paddingHorizontal: SIDE, paddingBottom: 24, gap: 16 },
  where: { marginTop: -12 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 52 },
  end: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  name: { flexShrink: 1 },
  fill: { flexGrow: 1, flexShrink: 0 },
  said: { flex: 1 },
  refusal: { flexDirection: 'row', alignItems: 'center', gap: 10, borderRadius: 12, paddingHorizontal: 12, paddingVertical: 10 },
});
