import { useEffect, useState } from 'react';
import { Animated, PanResponder } from 'react-native';

/** Where the sheet is (`place`, 0 pulled up) and how far down it rests (`limit`); the pull's handlers read it as it is when the finger moves. */
class Sheet {
  place: number;
  limit: number;
  to: (place: number) => void = () => undefined;
  bind(to: (place: number) => void) {
    this.to = to;
  }
  constructor(rest: number) {
    this.place = rest;
    this.limit = rest;
  }
  /** The resting place moved: a collapsed sheet follows it, a pulled-up one stays. */
  rest(limit: number, shift: Animated.Value) {
    this.limit = limit;
    if (this.place === 0) return;
    this.place = limit;
    shift.setValue(limit);
  }
  settle(place: number) {
    this.place = place;
  }
  clamp(at: number) {
    return Math.max(0, Math.min(this.limit, at));
  }
  release(dy: number, vy: number) {
    const flung = vy > 0.3 || (vy > -0.3 && this.place + dy > this.limit / 2);
    const tapped = Math.abs(dy) <= 6;
    const down = tapped ? this.place === 0 : flung;
    this.to(down ? this.limit : 0);
  }
}

function pull(shift: Animated.Value, sheet: Sheet) {
  return PanResponder.create({
    onStartShouldSetPanResponder: () => true,
    onPanResponderMove: (_e, g) => shift.setValue(sheet.clamp(sheet.place + g.dy)),
    onPanResponderRelease: (_e, g) => sheet.release(g.dy, g.vy),
  });
}

/** A sheet pulled between two places: `rest` points down (collapsed) and 0 (pulled up). A tap on the handle flips it, a pull follows the finger and settles by where it was let go. */
export function useSheetDrag(rest: number) {
  const [shift] = useState(() => new Animated.Value(rest));
  const [open, setOpen] = useState(false);
  const [sheet] = useState(() => new Sheet(rest));
  const [pan] = useState(() => pull(shift, sheet));
  useEffect(() => {
    sheet.bind((place) => {
      sheet.settle(place);
      setOpen(place === 0);
      Animated.spring(shift, { toValue: place, useNativeDriver: true, bounciness: 0 }).start();
    });
  }, [sheet, shift]);
  useEffect(() => sheet.rest(rest, shift), [sheet, rest, shift]);
  return { shift, open, handlers: pan.panHandlers };
}
