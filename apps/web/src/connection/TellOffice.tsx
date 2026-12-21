// Tells every cluster the office the app shows (presence.office): the workspace's own cluster its key, the others none.
import { useDirectory, useDirectoryReady, useTellOffice } from '@handline/app-data';
import { InCluster, splitSpace, useJoined } from '#src/connection/clusters.tsx';

/** What is shown, its key with its cluster (`@<cluster>/<key>`): a workspace, or an agent, which stands for its workspace. */
export type ShownOffice = { workspace: string } | { agent: string } | null;

export function TellOffice({ shown }: { shown: ShownOffice }) {
  const clusters = ['', ...useJoined().map((j) => j.id)];
  const at = splitSpace(!shown ? '' : 'agent' in shown ? shown.agent : shown.workspace);
  return clusters.map((id) => (
    <InCluster key={id} id={id}>
      {!shown || at.cluster !== id ? (
        <Tell workspace={null} />
      ) : 'agent' in shown ? (
        <TellOf agent={at.agent} />
      ) : (
        <Tell workspace={at.agent} />
      )}
    </InCluster>
  ));
}

function Tell({ workspace }: { workspace: string | null | undefined }) {
  useTellOffice(workspace);
  return null;
}

function TellOf({ agent }: { agent: string }) {
  const { agents } = useDirectory();
  const ready = useDirectoryReady();
  return <Tell workspace={ready ? (agents.find((a) => a.key === agent)?.workspace ?? null) : undefined} />;
}
