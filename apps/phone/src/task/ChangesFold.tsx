import { useNavigation } from '@react-navigation/native';
import { ChevronRight, FileDiff } from 'lucide-react-native';
import { Pressable, StyleSheet } from 'react-native';
import { useRead } from '@handline/app-data';
import { FoldRow } from '#src/task/FoldRow.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

/** What the task's code change touches: one closed row with the totals, the files under it, each opening its diff. */
export function ChangesFold({ task, open, toggle }: { task: number; open: boolean; toggle: () => void }) {
  const nav = useNavigation();
  const theme = useTheme();
  const files = useRead('task.changes', { task }).data?.files ?? [];
  if (files.length === 0) return null;
  const added = files.reduce((n, f) => n + f.added, 0);
  const deleted = files.reduce((n, f) => n + f.deleted, 0);
  return (
    <FoldRow
      icon={FileDiff}
      label={`${files.length} ${files.length === 1 ? 'file' : 'files'} +${added} −${deleted}`}
      open={open}
      toggle={toggle}
      held={false}
    >
      {files.map((f) => {
        const at = f.path.lastIndexOf('/');
        return (
          <Pressable
            key={`${f.repo}:${f.path}`}
            accessibilityRole="button"
            onPress={() => nav.navigate('File', { path: f.path, task })}
            style={({ pressed }) => [s.file, pressed && { backgroundColor: theme.press }]}
          >
            <Txt numberOfLines={1} style={s.name}>
              {f.path.slice(at + 1)}
              {at >= 0 && <Txt tone="muted">{`  ${f.path.slice(0, at)}`}</Txt>}
            </Txt>
            <Txt kind="sub" tone="ok" bold>{`+${f.added}`}</Txt>
            <Txt kind="sub" tone="block" bold>{`−${f.deleted}`}</Txt>
            <ChevronRight size={16} color={theme.muted} />
          </Pressable>
        );
      })}
    </FoldRow>
  );
}

const s = StyleSheet.create({
  file: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 40, paddingLeft: SIDE + 32, paddingRight: SIDE },
  name: { flex: 1 },
});
