// Your turn and Done stay in view: at the top once scrolled past, at the bottom while their section is still below. They are drawn over
// the list, from where the list is, so nothing about the list's own cells has to move. An arrow points to the rows while none is in view.
import { StyleSheet, View } from 'react-native';
import Animated, { useAnimatedStyle, withTiming, type SharedValue } from 'react-native-reanimated';
import { HEAD_HEIGHT, SectionHead, type Section } from '#src/requests/SectionHead.tsx';

interface Scroll {
  scrolled: SharedValue<number>;
  inset: SharedValue<number>;
  lead: SharedValue<number>;
  viewHeight: SharedValue<number>;
  ys: { progress: SharedValue<number>; turn: SharedValue<number>; done: SharedValue<number>; end: SharedValue<number> };
}

const H = HEAD_HEIGHT;
const AWAY = -1000;

/** For one of the two: its place on screen (AWAY when it is not pinned), and the arrow: 0 none, 1 up, 2 down. */
function stateOf(section: 'turn' | 'done', v: Scroll): { y: number; arrow: number } {
  'worklet';
  const top = v.inset.value;
  const T = v.scrolled.value + top; // content y at the top of what is seen
  const B = v.scrolled.value + v.viewHeight.value; // and at its bottom
  const tY = v.ys.turn.value;
  const dY = v.ys.done.value;
  const eY = v.ys.end.value;
  const turnTop = tY >= 0 && tY < T && (dY < 0 || T < eY);
  const turnBelow = tY >= 0 && tY > B - 1;
  if (section === 'turn') {
    if (turnTop) return { y: top, arrow: dY >= 0 && dY < T + H + 1 ? 1 : 0 };
    if (turnBelow) return { y: v.viewHeight.value - H * (dY >= 0 ? 2 : 1), arrow: 2 };
    return { y: AWAY, arrow: 0 };
  }
  const doneTop = dY >= 0 && dY < T + (turnTop ? H : 0) && T < eY;
  const doneBelow = dY >= 0 && dY > B - 1;
  if (doneTop) return { y: top + (turnTop ? H : 0), arrow: eY <= T + H * (turnTop ? 2 : 1) + 1 ? 1 : 0 };
  if (doneBelow) return { y: v.viewHeight.value - H, arrow: 2 };
  return { y: AWAY, arrow: 0 };
}

/** In progress: pinned under the bar while its rows are all above the screen (the list rests on Your turn, one header lower), pushed off by Your turn's header. */
function progressState(v: Scroll): { y: number; arrow: number } {
  'worklet';
  const top = v.inset.value;
  const T = v.scrolled.value + top;
  const pY = v.ys.progress.value;
  const tY = v.ys.turn.value;
  const drawn = v.lead.value > 0 && pY >= 0 && tY >= 0;
  const rowsAbove = pY < T && tY >= T && tY <= T + H + 1;
  if (!drawn || !rowsAbove) return { y: AWAY, arrow: 0 };
  return { y: top + Math.min(0, tY - T - H), arrow: 1 };
}

function useProgressPlace(v: Scroll) {
  return useAnimatedStyle(() => ({ position: 'absolute', left: 0, right: 0, transform: [{ translateY: progressState(v).y }] }));
}

function useProgressArrow(v: Scroll) {
  return useAnimatedStyle(() => ({ opacity: progressState(v).arrow }));
}

function usePlace(section: 'turn' | 'done', v: Scroll) {
  return useAnimatedStyle(() => ({ position: 'absolute', left: 0, right: 0, transform: [{ translateY: stateOf(section, v).y }] }));
}

function useArrow(section: 'turn' | 'done', v: Scroll) {
  return useAnimatedStyle(() => {
    const a = stateOf(section, v).arrow;
    return {
      opacity: withTiming(a ? 1 : 0, { duration: 150 }),
      transform: [{ rotate: withTiming(a === 2 ? '180deg' : '0deg', { duration: 150 }) }],
    };
  });
}

export function PinnedHeads({
  v,
  counts,
  check,
  goTo,
}: {
  v: Scroll;
  counts: { progress: number; turn: number; done: number };
  check: (section: Section) => { on: boolean; toggle: () => void } | undefined;
  goTo: (section: Section) => void;
}) {
  const progressPlace = useProgressPlace(v);
  const progressArrow = useProgressArrow(v);
  const turnPlace = usePlace('turn', v);
  const donePlace = usePlace('done', v);
  const turnArrow = useArrow('turn', v);
  const doneArrow = useArrow('done', v);
  return (
    <View style={s.layer} pointerEvents="box-none">
      {counts.progress > 0 && (
        <Animated.View style={progressPlace}>
          <SectionHead
            section="progress"
            count={counts.progress}
            arrow={progressArrow}
            check={check('progress')}
            onPress={() => goTo('progress')}
          />
        </Animated.View>
      )}
      <Animated.View style={turnPlace}>
        <SectionHead section="turn" count={counts.turn} arrow={turnArrow} check={check('turn')} onPress={() => goTo('turn')} />
      </Animated.View>
      {counts.done > 0 && (
        <Animated.View style={donePlace}>
          <SectionHead section="done" count={counts.done} arrow={doneArrow} check={check('done')} onPress={() => goTo('done')} />
        </Animated.View>
      )}
    </View>
  );
}

const s = StyleSheet.create({ layer: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0 } });
