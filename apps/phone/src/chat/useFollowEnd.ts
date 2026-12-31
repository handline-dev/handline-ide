// The chat's list goes along with its new lines while the person is at its end. The list's own autoscroll stays off: it remembers that it was
// near the end and goes there once more after the person has left.
import type { FlashListRef } from '@shopify/flash-list';
import { useRef, useState, type RefObject } from 'react';
import type { LayoutChangeEvent, NativeScrollEvent, NativeSyntheticEvent } from 'react-native';
import { EndPlace } from '#src/chat/endPlace.ts';
import { useRideKeyboard } from '#src/chat/useRideKeyboard.ts';

/** How far from the newest line, in points, the way back to it shows. */
const FAR = 120;
/** Longer than the system's own animated scroll. */
const GLIDE_MS = 400;
type Scrolled = NativeSyntheticEvent<NativeScrollEvent>;
const sizes = ({ nativeEvent: e }: Scrolled) => ({
  content: e.contentSize.height,
  offset: e.contentOffset.y,
  view: e.layoutMeasurement.height,
});

/** Whether the list cannot scroll far enough to put a line at `viewPosition`: it stands at its end. Asked of the list's own layout: the first
 *  sizes of a chat that just opened are told after the jump in it. */
function reachesEnd<T>(list: FlashListRef<T> | null, to: { index: number; viewPosition: number }, content: number) {
  const line = list?.getLayout(to.index);
  if (!list || !line) return false;
  const view = list.getWindowSize().height;
  const wanted = line.y - (view - line.height) * to.viewPosition;
  // Only the told size counts what stands under the lines.
  return wanted >= Math.max(content, list.getChildContainerDimensions().height) - view;
}

/** `newest` is the key of the last line; `hold` is told whether the person reads above it. */
export function useFollowEnd<T>(
  list: RefObject<FlashListRef<T> | null>,
  { newest, hold }: { newest: string | undefined; hold: (held: boolean) => void },
) {
  const [place] = useState(() => new EndPlace());
  const [away, setAway] = useState(false);
  // The last line when a fold opened near the end: until another comes or the person scrolls, only the fold put the end farther off.
  const [foldedAt, setFoldedAt] = useState<string>();
  const far = away && (foldedAt === undefined || foldedAt !== newest);
  const loaded = useRef(false);
  const ride = useRideKeyboard();
  const tell = () => {
    // On its way to the end it is not away from it.
    setAway(!place.following && place.fromEnd >= FAR);
    ride.tell(place);
    hold(!place.following);
  };
  const jump = useRef(0);
  const landing = useRef<ReturnType<typeof setTimeout>>(undefined);
  const scrollToEnd = (animated: boolean) => list.current?.getScrollResponder()?.scrollToEnd({ animated });
  const pull = () => {
    if (!loaded.current || !place.pulls) return;
    scrollToEnd(true);
    // Lines measured on the way move the list and can cut the glide short of the end.
    clearTimeout(landing.current);
    landing.current = setTimeout(() => place.pulls && place.fromEnd > 1 && scrollToEnd(false), GLIDE_MS);
  };
  const resized = () => {
    tell();
    pull();
  };
  const lifted = () => {
    place.lifted();
    pull();
  };
  return {
    /** Where the keyboard's move takes the list. */
    rideTo: ride.to,
    /** The way back to the newest line shows. */
    far,
    /** To the newest line, and along with the ones after it. */
    toEnd: () => {
      place.toEnd();
      hold(false);
      pull();
    },
    /** To one line, which stays in view while others come. */
    toLine: (index: number, { viewPosition, animated }: { viewPosition: number; animated: boolean }) => {
      place.jumps();
      const mine = ++jump.current;
      setFoldedAt(undefined);
      hold(true);
      // A chat that just opened has its lines placed by the next frame.
      requestAnimationFrame(() => {
        void list.current?.scrollToIndex({ index, viewPosition, animated }).then(() => {
          // A later jump tells where the list lands.
          if (mine !== jump.current) return;
          // Sent to the end meanwhile: the jump's last step took the list back.
          if (!place.following) place.landed(reachesEnd(list.current, { index, viewPosition }, place.content));
          tell();
          pull();
        });
      });
    },
    /** The person comes to the chat: until they do something to the list, it may be put in its place for them. */
    visit: () => place.visited(),
    takeOver: () => place.takenOver(),
    moved: () => place.moved,
    /** A fold opens downward from where it is. */
    unfolding: () => {
      if (!far) setFoldedAt(newest);
      place.leave();
      tell();
    },
    listProps: {
      onLoad: () => {
        loaded.current = true;
      },
      onLayout: (e: LayoutChangeEvent) => {
        place.measured({ view: e.nativeEvent.layout.height });
        resized();
      },
      onContentSizeChange: (_: number, content: number) => {
        place.resized(content);
        resized();
      },
      // Before the list moves with the finger: a pull sent in between would throw it to the end under the finger.
      onTouchStart: () => place.touched(),
      onTouchEnd: lifted,
      onTouchCancel: lifted,
      onScrollBeginDrag: () => place.dragged(),
      onScroll: (e: Scrolled) => {
        place.scrolled(sizes(e));
        tell();
      },
      onScrollEndDrag: (e: Scrolled) => {
        const { contentOffset, targetContentOffset } = e.nativeEvent;
        place.scrolled(sizes(e));
        place.letGo((targetContentOffset ?? contentOffset).y);
        setFoldedAt(undefined);
        tell();
        pull();
      },
      onMomentumScrollEnd: (e: Scrolled) => {
        place.scrolled(sizes(e));
        const thrown = place.rested();
        tell();
        if (thrown) pull();
      },
    },
  };
}
