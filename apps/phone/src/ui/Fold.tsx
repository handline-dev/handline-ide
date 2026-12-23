// A long text cut at four lines, with More, which opens it in place.
import { useState } from 'react';
import { StyleSheet, useWindowDimensions, View } from 'react-native';
import Animated, { LinearTransition } from 'react-native-reanimated';
import { previewText } from '@handline/app-core/shared';
import { useDirectory } from '@handline/app-data';
import { TextButton } from '#src/ui/Button.tsx';
import { Markdown } from '#src/ui/Markdown.tsx';
import { Txt } from '#src/ui/Txt.tsx';

const LINES = 4;

export function Fold({ text }: { text: string }) {
  const dir = useDirectory();
  const { fontScale } = useWindowDimensions();
  const [long, setLong] = useState<boolean | null>(null);
  const [open, setOpen] = useState(false);
  // Four lines of Markdown's text with the gaps of four paragraphs: a text one line over is not worth a More.
  const room = LINES * 24 * fontScale + (LINES - 1) * 10;
  const more = () => {
    setOpen(true);
  };
  if (long && !open)
    return (
      <Animated.View layout={LinearTransition} style={s.cut}>
        <Txt numberOfLines={LINES}>{previewText(dir, text)}</Txt>
        <TextButton label="More" onPress={more} />
      </Animated.View>
    );
  return (
    // Held to four lines until its height is known, so a long one does not show whole first.
    <Animated.View layout={LinearTransition} style={long === null && { maxHeight: room, overflow: 'hidden' }}>
      <View onLayout={(e) => long === null && setLong(e.nativeEvent.layout.height > room + 1)}>
        <Markdown text={text} />
      </View>
    </Animated.View>
  );
}

const s = StyleSheet.create({ cut: { gap: 4, alignItems: 'flex-start' } });
