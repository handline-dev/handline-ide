import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Globe, Square, X } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, KeyboardAvoidingView, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { newOperationId, useScreen, useScreenInput, useWrite } from '@handline/app-data';
import { HoldPill } from '#src/browser/HoldPill.tsx';
import { PageTouch } from '#src/browser/PageTouch.tsx';
import { SimStage } from '#src/browser/SimStage.tsx';
import { SimWait } from '#src/browser/SimWait.tsx';
import { TypeKeys } from '#src/browser/TypeKeys.tsx';
import { nameOf, useAgentScreen, type Shown } from '#src/browser/useAgentScreen.ts';
import type { Box } from '#src/browser/frameFit.ts';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const GROUND = '#111111';
const BAR = '#f6f6f7';
const FEW = 100; // the least the daemon lays a page out at

/** An agent's page or simulator full screen. Not taken: the screen as the agent has it, to look at, with Stop and, while the agent waits, Take over.
 *  Taken: a page is laid out at this phone's size; a press, a drag, two fingers and the keyboard drive it; Give back returns it. */
export function BrowserScreen({ route }: StaticScreenProps<{ agent: string; source: Shown }>) {
  const { agent, source } = route.params;
  const nav = useNavigation();
  const { top, bottom } = useSafeAreaInsets();
  const [attempt, setAttempt] = useState(0);
  const screen = useAgentScreen(agent, source);
  const watched = useScreen(agent, source, attempt);
  const send = useScreenInput(agent, source);
  const release = useWrite('screen.release', agent);
  const stop = useWrite('screen.stop', agent);
  const [box, setBox] = useState<Box | null>(null);
  const mine = watched.holder?.kind === 'device';
  const id = () => ({ request_id: newOperationId() });
  // The page is laid out at the room it gets here: the box below the bar.
  const view =
    box && box.width >= FEW && box.height >= FEW ? { width: Math.round(box.width), height: Math.round(box.height), touch: true } : {};
  // Closing a page the phone holds gives it back first, so the Mac does not keep showing it on the phone.
  const close = () => {
    if (mine) void release.mutateAsync({ agent, source, ...id() }).catch(() => {});
    nav.goBack();
  };
  // A simulator that ended has no picture to look at: its last one would look live.
  const sim = source === 'sim';
  const frame = sim && watched.ended ? null : watched.frame;
  const address = screen?.url?.replace(/^https?:\/\//, '') ?? '';
  return (
    <KeyboardAvoidingView behavior="padding" enabled={sim} style={[s.fill, { backgroundColor: GROUND, paddingTop: top }]}>
      <View style={s.head}>
        <Pressable accessibilityRole="button" accessibilityLabel="Close" hitSlop={12} onPress={close}>
          <X size={24} color="#fff" />
        </Pressable>
        <Txt bold style={[s.title, s.white]}>
          {nameOf(source, screen)}
        </Txt>
        {!mine && (!sim || frame) && (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Stop"
            disabled={stop.isPending}
            onPress={() => void stop.mutateAsync({ agent, source, ...id() }).then(() => nav.goBack())}
            style={s.stop}
          >
            {stop.isPending ? <ActivityIndicator color="#fff" /> : <Square size={12} color="#fff" fill="#fff" />}
            <Txt bold style={s.white}>
              Stop
            </Txt>
          </Pressable>
        )}
      </View>
      {!sim && (
        <View style={s.bar}>
          <Globe size={18} color="#555" />
          <Txt kind="sub" numberOfLines={1} style={s.address}>
            {address}
          </Txt>
        </View>
      )}
      <View style={s.fill}>
        {sim && frame && <SimStage frame={frame} send={mine ? send : undefined} />}
        {sim && !frame && <SimWait key={attempt} watched={watched} again={() => setAttempt(attempt + 1)} />}
        {!sim && frame && <PageTouch frame={frame} edge={!mine} send={mine ? send : undefined} onBox={setBox} />}
        {!sim && !frame && <View style={s.fill} onLayout={(e) => setBox(e.nativeEvent.layout)} />}
        {mine && !sim && <TypeKeys send={send} />}
      </View>
      <View style={[s.foot, { paddingBottom: bottom + 8 }]}>
        {(!sim || frame) && <HoldPill agent={agent} source={source} screen={screen} watched={watched} view={sim ? {} : view} />}
      </View>
    </KeyboardAvoidingView>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  white: { color: '#fff' },
  head: { flexDirection: 'row', alignItems: 'center', gap: 16, paddingHorizontal: SIDE, height: 68 },
  title: { flex: 1, fontSize: 20 },
  stop: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    backgroundColor: '#2a2a2d',
    borderRadius: 22,
    paddingHorizontal: 16,
    height: 44,
  },
  bar: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingHorizontal: 12, height: 40, backgroundColor: BAR },
  address: { flex: 1, color: '#555' },
  foot: { alignItems: 'center', paddingTop: 8, minHeight: 8 },
});
