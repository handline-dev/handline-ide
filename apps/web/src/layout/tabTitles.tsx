// A tab's title where it needs more than its kind's label: a joined cluster's agents by that cluster's names, a helper with its badge.
import { useNameOf, useTagOf } from '@handline/app-data';
import { InCluster, splitSpace } from '#src/connection/clusters.tsx';
import { labelOf } from '#src/layout/kinds.tsx';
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
