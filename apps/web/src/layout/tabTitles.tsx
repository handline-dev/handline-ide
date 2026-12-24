// A tab's title where it needs more than its kind's label: a joined cluster's agents by that cluster's names, a helper with its badge.
import { useNameOf, useTagOf } from '@handline/app-data';
import { InCluster, spaceOf, splitSpace } from '#src/connection/clusters.tsx';
import { labelOf, ownedBy } from '#src/layout/kinds.tsx';
import { screenName } from '#src/chat/agent/ScreenJump.tsx';
import { useLiveScreen } from '#src/chat/agent/ScreenRow.tsx';
import { HelperTag } from '#src/ui/HelperTag.tsx';

/** A joined cluster's tab (`@<cluster>/<opens>`) is named with that cluster's agents, as the sidebar names them. */
export function joinedLabel(opens: string | undefined) {
  const { cluster, agent: inner } = splitSpace(opens ?? '');
  if (!cluster) return null;
  return {
    label: (
      <InCluster id={cluster}>
        <JoinedTitle opens={inner} />
      </InCluster>
    ),
  };
}
/** A helper's chat tab: the Helper badge before its numbered name. */
export function helperLabel(opens: string | undefined, title: string) {
  return opens?.startsWith('chat:') ? { label: <HelperTitle agent={opens.slice(5)} title={title} /> } : {};
}
function HelperTitle({ agent, title }: { agent: string; title: string }) {
  const helper = useTagOf()(agent) !== useNameOf()(agent);
  return (
    <>
      {helper && <HelperTag className="mr-1" />}
      {title}
    </>
  );
}
function JoinedTitle({ opens }: { opens: string }) {
  const nameOf = useTagOf();
  return <>{labelOf(opens, nameOf)}</>;
}

/** An agent's screen tab is named by the screen it shows (the device), as its chip under the message box names it. */
export function screenLabel(opens: string | undefined) {
  const { cluster, agent: inner } = splitSpace(opens ?? '');
  const own = ownedBy(inner);
  return own?.kind === 'screen' ? { label: <ScreenTitle agent={spaceOf(cluster, own.agent)} /> } : null;
}
function ScreenTitle({ agent }: { agent: string }) {
  const screen = useLiveScreen(agent);
  return <>{screen ? screenName(screen) : 'Agent screen'}</>;
}
