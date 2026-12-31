import type { ComponentProps } from 'react';
import { StyleSheet, View, type DimensionValue } from 'react-native';
import { useDirectoryReady } from '@handline/app-data';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { Txt } from '#src/ui/Txt.tsx';

type Props = ComponentProps<typeof Txt> & {
  /** The bar's. */
  width?: DimensionValue;
  /** No name that is still to be read is in it. */
  known?: boolean;
};

/** Text with an agent's or a person's name in it: a grey bar in its place until the names are read, never a raw key. */
export function NameTxt({ width = 72, known, ...text }: Props) {
  const ready = useDirectoryReady();
  if (known || ready) return <Txt {...text} />;
  const style = StyleSheet.flatten(text.style);
  return (
    <View style={[style, style?.textAlign === 'center' && { alignItems: 'center' }]}>
      <SkeletonLine width={width} kind={text.kind} />
    </View>
  );
}
