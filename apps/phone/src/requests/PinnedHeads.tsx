// The section headers that stay in view (pinnedPlaces says where). They are drawn over the list, from where the list is, so nothing about
// the list's own cells has to move. An arrow points to a section's rows while none is in view.
import { StyleSheet, View } from 'react-native';
import { useState } from 'react';
import Animated, { runOnJS, useAnimatedReaction, useAnimatedStyle, withTiming, type SharedValue } from 'react-native-reanimated';
import type { Places } from '#src/requests/pinnedPlaces.ts';
import { SectionHead, type Section } from '#src/requests/SectionHead.tsx';

function PinnedHead({
  section,
  places,
  count,
  goTo,
  onReadAll,
  reading,
}: {
  section: Section;
  places: SharedValue<Places>;
  count: number;
  goTo: (section: Section) => void;
  onReadAll: () => void;
  reading: boolean;
}) {
  const [arrowVisible, setArrowVisible] = useState(false);
  useAnimatedReaction(
    () => places.value[section].arrow !== 'none',
    (visible, previous) => {
      if (visible !== previous) runOnJS(setArrowVisible)(visible);
    },
  );
  const place = useAnimatedStyle(() => ({
    position: 'absolute',
    left: 0,
    right: 0,
    transform: [{ translateY: places.value[section].y }],
  }));
  const arrow = useAnimatedStyle(() => {
    const to = places.value[section].arrow;
    return {
      opacity: withTiming(to === 'none' ? 0 : 1, { duration: 150 }),
      transform: [{ rotate: withTiming(to === 'down' ? '180deg' : '0deg', { duration: 150 }) }],
    };
  });
  return (
    <Animated.View style={place}>
      <SectionHead
        section={section}
        count={count}
        arrow={section !== 'done' || arrowVisible ? arrow : undefined}
        onPress={() => goTo(section)}
        onReadAll={
          arrowVisible
            ? undefined
            : () => {
                if (places.get()[section].arrow === 'none') onReadAll();
              }
        }
        reading={reading}
      />
    </Animated.View>
  );
}

export function PinnedHeads({
  places,
  counts,
  goTo,
  onReadAll,
  reading,
}: {
  places: SharedValue<Places>;
  counts: Record<Section, number>;
  goTo: (section: Section) => void;
  onReadAll: () => void;
  reading: boolean;
}) {
  return (
    <View style={s.layer} pointerEvents="box-none">
      {counts.progress > 0 && (
        <PinnedHead section="progress" places={places} count={counts.progress} goTo={goTo} onReadAll={onReadAll} reading={reading} />
      )}
      <PinnedHead section="turn" places={places} count={counts.turn} goTo={goTo} onReadAll={onReadAll} reading={reading} />
      {counts.done > 0 && (
        <PinnedHead section="done" places={places} count={counts.done} goTo={goTo} onReadAll={onReadAll} reading={reading} />
      )}
    </View>
  );
}

const s = StyleSheet.create({ layer: { position: 'absolute', top: 0, left: 0, right: 0, bottom: 0 } });
