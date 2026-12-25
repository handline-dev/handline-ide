import * as Sharing from 'expo-sharing';
import { Folder, Paperclip } from 'lucide-react-native';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { bytesText } from '@handline/app-core/shared';
import { useReadAttachment, why } from '@handline/app-data';
import { cacheFile } from '#src/port.ts';
import { SoundLink } from '#src/ui/SoundLink.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { notice } from '#src/ui/toasts.ts';
import { Txt } from '#src/ui/Txt.tsx';

export interface Attached {
  id: string;
  name: string;
  mime: string;
  size?: number;
}

/** Attached files that are no picture: each opens iOS's share sheet, which also looks inside; a sound plays in place. */
export const FileLinks = ({ files }: { files: Attached[] }) =>
  files
    .filter((f) => !f.mime.startsWith('image/'))
    .map((f) =>
      f.mime === FOLDER ? (
        <FolderName key={f.id} name={f.name} />
      ) : f.mime.startsWith('audio/') ? (
        <SoundLink key={f.id} id={f.id} name={f.name} fallback={<FileLink f={f} />} />
      ) : (
        <FileLink key={f.id} f={f} />
      ),
    );

const FOLDER = 'inode/directory';

function FolderName({ name }: { name: string }) {
  const theme = useTheme();
  return (
    <View style={s.row}>
      <Folder size={16} color={theme.muted} />
      <Txt kind="sub" tone="muted" numberOfLines={1} style={s.name}>
        {name}
      </Txt>
    </View>
  );
}

function FileLink({ f }: { f: Attached }) {
  const theme = useTheme();
  const read = useReadAttachment();
  const [busy, setBusy] = useState(false);
  const share = async () => {
    setBusy(true);
    try {
      await Sharing.shareAsync(cacheFile(await read(f.id), f.name).uri, { mimeType: f.mime });
    } catch (e) {
      notice(why(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={f.name} disabled={busy} onPress={() => void share()} style={s.row}>
      {busy ? <ActivityIndicator size="small" /> : <Paperclip size={16} color={theme.link} />}
      <Txt kind="sub" tone="link" numberOfLines={1} style={s.name}>
        {f.name}
      </Txt>
      {f.size !== undefined && (
        <Txt kind="sub" tone="muted">
          {bytesText(f.size)}
        </Txt>
      )}
    </Pressable>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 6, minHeight: 32 },
  name: { flexShrink: 1 },
});
