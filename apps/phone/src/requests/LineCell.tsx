// The list of Requests tells where its section markers are laid out, through the cell each is drawn in.
import { createContext, useContext, type ReactNode } from 'react';
import { FlatList, View, type LayoutChangeEvent, type StyleProp, type ViewStyle } from 'react-native';
import Animated from 'react-native-reanimated';
import { isMark, type Mark } from '#src/requests/useSectionScroll.ts';

// The list without the animated list's own cell, which would replace the cell that tells where the line is.
export const ScrollingList = Animated.createAnimatedComponent(FlatList) as unknown as typeof Animated.FlatList;
export const Marked = createContext<(mark: Mark, y: number) => void>(() => {});

/** A cell: the section markers tell where they are whenever they move. */
export function Cell({
  item,
  style,
  onLayout,
  children,
  ...rest
}: {
  item: unknown;
  style?: StyleProp<ViewStyle>;
  onLayout?: (e: LayoutChangeEvent) => void;
  children?: ReactNode;
}) {
  const moved = useContext(Marked);
  const measured = (e: LayoutChangeEvent) => {
    onLayout?.(e);
    if (isMark(item)) moved(item, e.nativeEvent.layout.y);
  };
  return (
    <View {...rest} style={style} onLayout={measured}>
      {children}
    </View>
  );
}
