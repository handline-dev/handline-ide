import { Text, View } from 'react-native';
import { Image } from 'expo-image';
import { useThumbnailUri } from '@handline/app-data';
import { s } from '#src/styles.ts';

/** An attached picture's thumbnail. */
export function Picture({ id }: { id: string }) {
  const { data: uri, isError } = useThumbnailUri(id);
  if (uri) return <Image source={{ uri }} style={s.picture} contentFit="contain" />;
  return <View style={[s.picture, s.middle]}>{isError && <Text style={s.sub}>Did not load</Text>}</View>;
}
