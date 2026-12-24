import { useNavigation, type StaticScreenProps } from '@react-navigation/native';
import { Globe, Hand, Square, Undo2, X } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { newOperationId, useTagOf, useScreen, useScreenInput, useWrite } from '@handline/app-data';
import { PageTouch } from '#src/browser/PageTouch.tsx';
import { TypeKeys } from '#src/browser/TypeKeys.tsx';
import { actWord, useBrowser } from '#src/browser/useBrowser.ts';
import type { Box } from '#src/browser/frameFit.ts';
import { Face } from '#src/ui/Face.tsx';
import { SIDE } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';
import { useTheme } from '#src/ui/theme.ts';

const GROUND = '#111111';
const BAR = '#f6f6f7';
const SOURCE = 'browser';
const FEW = 100; // the least the daemon lays a page out at

/** An agent's page full screen. Not taken: the page as the agent has it, to look at, with Stop and, while the agent waits, Take over.
 *  Taken: the page laid out at this phone's size, which a press, a drag, two fingers and the keyboard drive; Give back returns it. */
export function BrowserScreen({ route }: StaticScreenProps<{ agent: string }>) {
  const { agent } = route.params;
  const nav = useNavigation();
  const theme = useTheme();
  const { top, bottom } = useSafeAreaInsets();
  const name = useTagOf()(agent);
  const screen = useBrowser(agent);
  const watched = useScreen(agent, SOURCE);
  const send = useScreenInput(agent, SOURCE);
  const take = useWrite('screen.take', agent);
  const release = useWrite('screen.release', agent);
  const stop = useWrite('screen.stop', agent);
  const [box, setBox] = useState<Box | null>(null);
  const mine = watched.holder?.kind === 'device';
  const other = !!watched.holder && watched.holder.kind !== 'agent' && !mine;
  const waits = !!screen && (!screen.in_use || screen.needs === 'login');
  const id = () => ({ request_id: newOperationId() });
  // The page is laid out at the room it gets here: the box below the bar.
  const view =
    box && box.width >= FEW && box.height >= FEW ? { width: Math.round(box.width), height: Math.round(box.height), touch: true } : {};
  // Closing a page the phone holds gives it back first, so the Mac does not keep showing it on the phone.
  const close = () => {
    if (mine) void release.mutateAsync({ agent, source: SOURCE, ...id() }).catch(() => {});
    nav.goBack();
  };
  const frame = watched.frame;
  const address = screen?.url?.replace(/^https?:\/\//, '') ?? '';
  return (
    <View style={[s.fill, { backgroundColor: GROUND, paddingTop: top }]}>
      <View style={s.head}>
        <Pressable accessibilityRole="button" accessibilityLabel="Close" hitSlop={12} onPress={close}>
          <X size={24} color="#fff" />
        </Pressable>
        <Txt bold style={[s.title, s.white]}>
          Browser
        </Txt>
        {!mine && (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Stop"
            disabled={stop.isPending}
            onPress={() => void stop.mutateAsync({ agent, source: SOURCE, ...id() }).then(() => nav.goBack())}
            style={s.stop}
          >
            {stop.isPending ? <ActivityIndicator color="#fff" /> : <Square size={12} color="#fff" fill="#fff" />}
            <Txt bold style={s.white}>
              Stop
            </Txt>
          </Pressable>
        )}
      </View>
      <View style={s.bar}>
        <Globe size={18} color="#555" />
        <Txt kind="sub" numberOfLines={1} style={s.address}>
          {address}
        </Txt>
      </View>
      <View style={s.fill}>
        {frame ? (
          <PageTouch frame={frame} edge={!mine} send={mine ? send : undefined} onBox={setBox} />
        ) : (
          <View style={s.fill} onLayout={(e) => setBox(e.nativeEvent.layout)} />
        )}
        {mine && <TypeKeys send={send} />}
      </View>
      <View style={[s.foot, { paddingBottom: bottom + 8 }]}>
        {mine ? (
          <View style={[s.pill, { backgroundColor: theme.bg, borderColor: theme.line }]}>
            <Hand size={18} color={theme.ink} />
            <Txt bold>You have it</Txt>
            <Txt tone="muted" numberOfLines={1} style={s.shrink}>{`${name} waits`}</Txt>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Give back"
              disabled={release.isPending}
              onPress={() => void release.mutateAsync({ agent, source: SOURCE, ...id() }).catch(() => {})}
              style={s.give}
            >
              {release.isPending ? <ActivityIndicator color={theme.ink} /> : <Undo2 size={18} color={theme.ink} />}
              <Txt>Give back</Txt>
            </Pressable>
          </View>
        ) : (
          !!screen && (
            <View style={[s.pill, { backgroundColor: theme.bg, borderColor: theme.line }]}>
              <Face who={agent} size={28} />
              <Txt bold tone="accent" numberOfLines={1} style={s.shrink}>
                {name}
              </Txt>
              <Txt tone="muted" numberOfLines={1}>
                {other ? 'is held' : waits ? 'waits for you' : actWord(watched.action?.kind)}
              </Txt>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel="Take over"
                disabled={take.isPending}
                onPress={() => void take.mutateAsync({ agent, source: SOURCE, force: other, ...view, ...id() }).catch(() => {})}
                style={[s.takeOver, { backgroundColor: theme.accent }]}
              >
                {take.isPending ? <ActivityIndicator color={theme.accentInk} /> : <Hand size={18} color={theme.accentInk} />}
                <Txt bold style={{ color: theme.accentInk }}>
                  Take over
                </Txt>
              </Pressable>
            </View>
          )
        )}
      </View>
    </View>
  );
}

const s = StyleSheet.create({
  fill: { flex: 1 },
  white: { color: '#fff' },
  head: { flexDirection: 'row', alignItems: 'center', gap: 16, paddingHorizontal: SIDE, height: 68 },
  shrink: { flexShrink: 1 },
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
  pill: {
    maxWidth: '94%',
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    borderRadius: 28,
    borderWidth: StyleSheet.hairlineWidth,
    padding: 6,
    paddingLeft: 14,
  },
  takeOver: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 44, borderRadius: 22, paddingHorizontal: 16 },
  give: { flexDirection: 'row', alignItems: 'center', gap: 6, height: 44, paddingHorizontal: 10 },
});
