// The control in the navigation bar of Requests, beside the person: a ··· menu of what was put off, what was decided and the
// workspace shown.
import { useNavigation } from '@react-navigation/native';
import { Ellipsis } from 'lucide-react-native';
import { StyleSheet, View } from 'react-native';
import type { MenuAction } from '@expo/ui/community/menu';
import { useRequests } from '@handline/app-data';
import { MenuButton } from '#src/ui/MenuButton.tsx';
import { useRequestsBar } from '#src/requests/requestsBar.ts';

const ALL = 'all';
// No workspace's key has a colon.
const LATER = 'open:later';
const DECIDED = 'open:decided';

/** The ··· menu: the two lists kept off Requests, then the workspaces to show. */
export function RequestsControls() {
  const { workspaces, workspace, pickWorkspace } = useRequestsBar();
  const nav = useNavigation();
  const later = useRequests().later.length;
  const actions: MenuAction[] = [
    { id: LATER, title: later ? `Later  ${later}` : 'Later', image: 'clock' },
    { id: DECIDED, title: 'Decided', image: 'clock.arrow.circlepath' },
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
  const pick = (id: string) => {
    if (id === LATER) nav.navigate('Later');
    else if (id === DECIDED) nav.navigate('Decided');
    else pickWorkspace(id === ALL ? null : id);
  };
  return (
    <View style={s.slot}>
      <MenuButton label="More" icon={Ellipsis} actions={actions} onPick={pick} />
    </View>
  );
}

const s = StyleSheet.create({ slot: { minWidth: 52, alignItems: 'flex-end', justifyContent: 'center' } });
