// The control in the navigation bar of Requests, beside the person: a ··· menu (Select, and the workspace shown), Done while picking.
import { Ellipsis } from 'lucide-react-native';
import { Pressable, StyleSheet, View } from 'react-native';
import type { MenuAction } from '@expo/ui/community/menu';
import { MenuButton } from '#src/ui/MenuButton.tsx';
import { useRequestsBar } from '#src/requests/requestsBar.ts';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

const ALL = 'all';
const SELECT = 'select';

/** The ··· menu: Select, then the workspaces to show. While picking, Done takes its place. */
export function RequestsControls() {
  const { selecting, toggleSelect, workspaces, workspace, pickWorkspace } = useRequestsBar();
  const theme = useTheme();
  const actions: MenuAction[] = [
    { id: SELECT, title: 'Select', image: 'checkmark.circle' },
    {
      id: 'workspace',
      title: 'Workspace',
      displayInline: true,
      subactions: [
        { id: ALL, title: 'All workspaces', state: workspace ? 'off' : 'on' },
        ...workspaces.map((w) => ({ id: w.key, title: w.name, state: workspace === w.key ? ('on' as const) : ('off' as const) })),
      ],
    },
  ];
  const pick = (id: string) => (id === SELECT ? toggleSelect() : pickWorkspace(id === ALL ? null : id));
  return (
    <View style={s.slot}>
      {selecting ? (
        <Pressable accessibilityRole="button" hitSlop={8} onPress={toggleSelect}>
          <Txt bold style={{ color: theme.accent }}>
            Done
          </Txt>
        </Pressable>
      ) : (
        <MenuButton label="More" icon={Ellipsis} actions={actions} onPick={pick} />
      )}
    </View>
  );
}

const s = StyleSheet.create({ slot: { minWidth: 52, alignItems: 'flex-end', justifyContent: 'center' } });
