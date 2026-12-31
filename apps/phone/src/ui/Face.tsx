import { Image } from 'expo-image';
import { useEffect, useMemo, useState } from 'react';
import { AccessibilityInfo, Animated, StyleSheet, Text, View } from 'react-native';
import { lookKey, looksOf } from '@handline/app-core/look';
import { ACTIVITY_WORD, activityOf, type Activity } from '@handline/app-core/shared';
import { useAgents, useDirectoryReady, useNameOf, useOwnerOf } from '@handline/app-data';
import { useMe, useRest } from '@handline/app-react';
import type { AgentLook, AgentView } from '@handline/client';
import { faceOf, faceReady } from '#src/ui/faces.ts';
import { SkeletonMark } from '#src/ui/Skeleton.tsx';
import { useTheme, type Theme } from '#src/ui/theme.ts';

/** A state's dot colour; its word always stands beside it. */
export const dotColour = (act: Activity, t: Theme): string =>
  act === 'working' || act === 'waking' ? t.ok : act === 'you' ? t.wait : act === 'error' ? t.block : t.idle;

/** Someone's face: an agent's head as Town draws it, a person's initial in a circle. `who` is their key; a helper draws as its agent.
 *  An agent's face carries its state as a dot at the bottom right, or that of `state`; a person's has none. Until who is who is read,
 *  a grey circle. */
export function Face({ who, size = 40, state }: { who: string; size?: number; state?: AgentView }) {
  const key = useOwnerOf()(who);
  const agents = useAgents().data?.agents;
  const look = useMemo(() => looksOf(agents ?? []).get(key), [agents, key]);
  const agent = state ?? agents?.find((a) => a.key === key);
  const rest = useRest(agent ? activityOf(agent) : 'asleep', agent?.cache_until);
  const act = agent ? rest : null;
  const known = useDirectoryReady() && !!agents;
  if (!known) return <SkeletonMark size={size} />;
  return (
    <View style={{ width: size, height: size }}>
      {look ? <Head key={lookKey(look)} look={look} size={size} /> : <Initial who={key} size={size} />}
      {act && <StateDot act={act} size={size} />}
    </View>
  );
}

/** The dot sits on the circle's edge at about 45°, half over the face, with a ring in the background colour cutting into it. */
function StateDot({ act, size }: { act: Activity; size: number }) {
  const theme = useTheme();
  const d = Math.round(size * 0.35);
  const ring = Math.max(2, Math.round(size * 0.06));
  const at = size * (0.5 + Math.SQRT1_2 / 2) - d / 2;
  const [blink] = useState(() => new Animated.Value(1));
  const [still, setStill] = useState(true);
  useEffect(() => {
    void AccessibilityInfo.isReduceMotionEnabled().then((on) => setStill(on));
  }, []);
  useEffect(() => {
    if (act !== 'waking' || still) return;
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(blink, { toValue: 0.25, duration: 700, useNativeDriver: true }),
        Animated.timing(blink, { toValue: 1, duration: 700, useNativeDriver: true }),
      ]),
    );
    loop.start();
    return () => loop.stop();
  }, [act, still, blink]);
  const hollow = act === 'asleep';
  return (
    <Animated.View
      accessible
      accessibilityRole="image"
      accessibilityLabel={ACTIVITY_WORD[act]}
      style={{
        position: 'absolute',
        left: at - ring,
        top: at - ring,
        width: d + ring * 2,
        height: d + ring * 2,
        borderRadius: 999,
        backgroundColor: theme.bg,
        alignItems: 'center',
        justifyContent: 'center',
        opacity: act === 'waking' ? blink : 1,
      }}
    >
      <View
        style={{
          width: d,
          height: d,
          borderRadius: 999,
          backgroundColor: hollow ? theme.bg : dotColour(act, theme),
          borderWidth: hollow ? 2 : 0,
          borderColor: theme.idle,
        }}
      />
    </Animated.View>
  );
}

function Head({ look, size }: { look: AgentLook; size: number }) {
  const [uri, setUri] = useState(() => faceReady(look));
  useEffect(() => {
    if (uri) return;
    let live = true;
    faceOf(look).then(
      (u) => live && setUri(u),
      () => undefined, // its place stays empty
    );
    return () => {
      live = false;
    };
  }, [look, uri]);
  return <Image source={uri ? { uri } : undefined} style={{ width: size, height: size }} accessible={false} />;
}

export function Initial({ who, size }: { who: string; size: number }) {
  const theme = useTheme();
  const mine = useMe() === who;
  const name = useNameOf()(who);
  return (
    <View style={[s.initial, { width: size, height: size, backgroundColor: mine ? theme.accent : theme.muted }]}>
      <Text style={[s.letter, { color: theme.onFill, fontSize: size * 0.45 }]}>{(name[0] ?? '?').toUpperCase()}</Text>
    </View>
  );
}

const s = StyleSheet.create({
  initial: { borderRadius: 999, alignItems: 'center', justifyContent: 'center' },
  letter: { fontWeight: '700' },
});
