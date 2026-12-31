import { useLayoutEffect, useRef, useState, type ComponentRef } from 'react';
import { useWindowDimensions, type LayoutChangeEvent, type View } from 'react-native';
import { LINE_HEIGHT } from '#src/ui/Txt.tsx';

/** Whether a bar's words run over two lines beside its buttons, read before the bar is drawn. Once over, the same words stay so, or a
 *  button that turns to its spinner would move the bar. `said` is all the bar says, its buttons included. */
export function useRunsOver(said: string, buttons: boolean) {
  const { width, fontScale } = useWindowDimensions();
  const words = useRef<ComponentRef<typeof View>>(null);
  const [over, setOver] = useState('');
  const key = [width, fontScale, said].join('|');
  const most = buttons ? 2.5 * LINE_HEIGHT.sub * fontScale : Infinity;
  useLayoutEffect(() => {
    if ((words.current?.getBoundingClientRect().height ?? 0) > most) setOver(key);
  }, [key, most]);
  // A button that shows later leaves the same words less room.
  const onLayout = (e: LayoutChangeEvent) => e.nativeEvent.layout.height > most && setOver(key);
  return { words: { ref: words, onLayout }, over: over === key };
}
