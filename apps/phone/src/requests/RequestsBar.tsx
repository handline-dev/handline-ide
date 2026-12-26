// The control in the navigation bar of Requests, beside the person: a ··· menu of the workspace shown.
import { Ellipsis } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import type { MenuAction } from '@expo/ui/community/menu';
import { MenuButton } from '#src/ui/MenuButton.tsx';
import { useRequestsBar } from '#src/requests/requestsBar.ts';

const ALL = 'all';

/** The ··· menu: the workspaces to show. */
export function RequestsControls() {
  const { workspaces, workspace, pickWorkspace } = useRequestsBar();
  const actions: MenuAction[] = [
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
  const pick = (id: string) => pickWorkspace(id === ALL ? null : id);
  return (
    <View style={s.slot}>
      <MenuButton label="More" icon={Ellipsis} actions={actions} onPick={pick} />
    </View>
  );
}

const s = StyleSheet.create({ slot: { minWidth: 52, alignItems: 'flex-end', justifyContent: 'center' } });
