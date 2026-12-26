import * as Haptics from 'expo-haptics';
import { useLayoutEffect, useState, type ComponentRef, type ReactNode } from 'react';
import { Animated, PanResponder, ScrollView, View, type LayoutChangeEvent } from 'react-native';

export interface Slot<T> {
  key: string;
  items: T[];
}

/** What a header or a row spreads on its Pressable to start a drag with a long press. */
export interface Grip {
  onLongPress?: () => void;
  delayLongPress: number;
  onPressOut: () => void;
}

type Drag = { kind: 'item'; slot: string; key: string } | { kind: 'slot'; key: string };

const clamp = (n: number, last: number) => Math.max(0, Math.min(n, last));

/** The slots with their items as a list the person can reorder by a long press: an item within its own slot, a slot among the
 *  slots (every slot folds to its header while it moves). The list is the platform's own ScrollView and Animated, since the app
 *  holds no drag-list library. */
export function ReorderList<T extends { key: string }, S extends Slot<T>>({
  slots,
  head,
  row,
  empty,
  top,
  lead,
  onItems,
  onSlots,
  disabled,
}: {
  slots: S[];
  head: (slot: S, grip: Grip, open: boolean) => ReactNode;
  row: (item: T, slot: S, grip: Grip) => ReactNode;
  empty: ReactNode;
  /** Above the slots, outside any drag. */
  top?: ReactNode;
  /** A slot above the others whose items reorder but which itself stays put (the pinned ones). */
  lead?: S;
  onItems: (slot: string, keys: string[], moved: string) => void;
  onSlots: (keys: string[]) => void;
  disabled?: boolean;
}) {
  const [drag, setDrag] = useState<Drag | null>(null);
  const [target, setTarget] = useState(0);
  const [mover] = useState(() => new Mover(setDrag, setTarget));
  const [touches] = useState(() => mover.pan.panHandlers);
  const [attach] = useState(() => mover.attach);
  useLayoutEffect(() => {
    mover.use({ slots, lead, onItems, onSlots, disabled });
  });
  const { dy, grip } = mover;
  const measure = (key: string) => (e: LayoutChangeEvent) => mover.size(key, e.nativeEvent.layout.height);

  const movingSlot = drag?.kind === 'slot';
  const leadOpen = true;
  const leadView = lead && (
    <View>
      {head(lead, grip({ kind: 'slot', key: lead.key }), leadOpen)}
      {lead.items.map((item, i) => {
        const mine = drag?.kind === 'item' && drag.key === item.key;
        const same = drag?.kind === 'item' && drag.slot === lead.key;
        const moved = same && !mine ? shift(i, mover.start, target) : 0;
        return (
          <Animated.View
            key={item.key}
            onLayout={measure(item.key)}
            style={[
              same && !mine && { opacity: 0.55 },
              moved !== 0 && { transform: [{ translateY: moved * (mover.sizes.get(drag!.key) ?? 0) }] },
              mine && liftedStyle(dy),
            ]}
          >
            {row(item, lead, grip({ kind: 'item', slot: lead.key, key: item.key }))}
          </Animated.View>
        );
      })}
    </View>
  );
  const nothing = lead ? null : empty;
  const view =
    slots.length === 0
      ? nothing
      : slots.map((slot, si) => {
          const slotTitle = (
            <View onLayout={measure(`head:${slot.key}`)}>{head(slot, grip({ kind: 'slot', key: slot.key }), !movingSlot)}</View>
          );
          const lifted = drag?.kind === 'slot' && drag.key === slot.key;
          const slotShift = movingSlot ? shift(si, mover.start, target) : 0;
          const high = mover.sizes.get(`head:${slot.key}`) ?? 0;
          return (
            <Animated.View
              key={slot.key}
              style={[
                movingSlot &&
                  !lifted && { opacity: 0.55, transform: [{ translateY: slotShift * (mover.sizes.get(`head:${drag.key}`) ?? high) }] },
                lifted && liftedStyle(dy),
              ]}
            >
              {slotTitle}
              {!movingSlot &&
                slot.items.map((item, i) => {
                  const mine = drag?.kind === 'item' && drag.key === item.key;
                  const same = drag?.kind === 'item' && drag.slot === slot.key;
                  const moved = same && !mine ? shift(i, mover.start, target) : 0;
                  return (
                    <Animated.View
                      key={item.key}
                      onLayout={measure(item.key)}
                      style={[
                        drag?.kind === 'item' && !mine && { opacity: 0.55 },
                        moved !== 0 && { transform: [{ translateY: moved * (mover.sizes.get(drag!.key) ?? 0) }] },
                        mine && liftedStyle(dy),
                      ]}
                    >
                      {row(item, slot, grip({ kind: 'item', slot: slot.key, key: item.key }))}
                    </Animated.View>
                  );
                })}
            </Animated.View>
          );
        });

  return (
    <View style={{ flex: 1 }} {...touches}>
      <ScrollView
        contentInsetAdjustmentBehavior="automatic"
        keyboardDismissMode="on-drag"
        keyboardShouldPersistTaps="handled"
        scrollEnabled={!drag}
      >
        {top}
        {leadView}
        <View ref={attach}>{view}</View>
      </ScrollView>
    </View>
  );
}

interface Props<S extends Slot<{ key: string }>> {
  slots: S[];
  lead?: S;
  onItems: (slot: string, keys: string[], moved: string) => void;
  onSlots: (keys: string[]) => void;
  disabled?: boolean;
}

/** One drag's state, held outside the render: the sizes measured, where the finger started, and the touches. */
class Mover {
  private props: Props<Slot<{ key: string }>> = { slots: [], onItems: () => {}, onSlots: () => {} };
  sizes = new Map<string, number>();
  start = 0;
  dy = new Animated.Value(0);
  private box: ComponentRef<typeof View> | null = null;
  attach = (node: ComponentRef<typeof View> | null) => void (this.box = node);
  use = (props: Props<Slot<{ key: string }>>) => void (this.props = props);
  private drag: Drag | null = null;
  private target = 0;
  private granted = false;
  private top = 0;

  constructor(
    private show: (drag: Drag | null) => void,
    private aim: (target: number) => void,
  ) {}

  size = (key: string, high: number) => void this.sizes.set(key, high);

  private begin(next: Drag) {
    const { slots, lead } = this.props;
    this.start =
      next.kind === 'item'
        ? (slotOf(slots, next.slot, lead)?.items.findIndex((i) => i.key === next.key) ?? 0)
        : slots.findIndex((s) => s.key === next.key);
    this.target = this.start;
    this.aim(this.start);
    this.dy.setValue(0);
    this.drag = next;
    this.show(next);
    void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium);
  }

  private stop = () => {
    const was = this.drag;
    this.granted = false;
    this.drag = null;
    this.show(null);
    this.dy.setValue(0);
    if (!was) return;
    const { slots, lead, onItems, onSlots } = this.props;
    const keys = (was.kind === 'item' ? (slotOf(slots, was.slot, lead)?.items ?? []) : slots).map((i) => i.key);
    const from = keys.indexOf(was.key);
    if (from < 0 || from === this.target) return;
    keys.splice(this.target, 0, ...keys.splice(from, 1));
    if (was.kind === 'item') onItems(was.slot, keys, was.key);
    else onSlots(keys);
  };

  grip = (next: Drag): Grip => ({
    onLongPress: this.props.disabled ? undefined : () => this.begin(next),
    delayLongPress: 350,
    // A press let go without a move ends the drag; one the list took over for the move ends at its release.
    onPressOut: () => {
      if (this.drag && !this.granted) this.stop();
    },
  });

  private move(g: { dy: number; moveY: number }) {
    const was = this.drag;
    if (!was) return;
    const { slots, lead } = this.props;
    let next: number;
    if (was.kind === 'item') {
      const high = this.sizes.get(was.key) || 1;
      this.dy.setValue(g.dy);
      next = clamp(Math.round(this.start + g.dy / high), (slotOf(slots, was.slot, lead)?.items.length ?? 1) - 1);
    } else {
      const high = this.sizes.get(`head:${was.key}`) || 1;
      // The header follows the finger from where it was folded to.
      this.dy.setValue(g.moveY - this.top - (this.start + 0.5) * high);
      next = clamp(Math.floor((g.moveY - this.top) / high), slots.length - 1);
    }
    if (next === this.target) return;
    this.target = next;
    this.aim(next);
    void Haptics.selectionAsync();
  }

  pan = PanResponder.create({
    onStartShouldSetPanResponderCapture: () => false,
    onMoveShouldSetPanResponderCapture: () => !!this.drag,
    onPanResponderGrant: () => {
      this.granted = true;
      // The folded headers sit from the list's top edge: where that is on the screen, to put the finger among them.
      this.box?.measureInWindow((_x, y) => void (this.top = y));
    },
    onPanResponderMove: (_, g) => this.move(g),
    onPanResponderRelease: this.stop,
    onPanResponderTerminate: this.stop,
    onPanResponderTerminationRequest: () => false,
  });
}

const slotOf = <S extends { key: string }>(slots: S[], key: string, lead?: S) =>
  lead?.key === key ? lead : slots.find((s) => s.key === key);

/** Which way the item at `i` makes room, in whole rows, while the one that began at `from` is over `to`. */
function shift(i: number, from: number, to: number): number {
  if (from < to && i > from && i <= to) return -1;
  if (from > to && i < from && i >= to) return 1;
  return 0;
}

const liftedStyle = (dy: Animated.Value) => ({
  zIndex: 2,
  transform: [{ translateY: dy }, { scale: 1.03 }],
  shadowColor: '#000',
  shadowOpacity: 0.25,
  shadowRadius: 8,
  shadowOffset: { width: 0, height: 3 },
  elevation: 6,
});
