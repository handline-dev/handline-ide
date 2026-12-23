// A joined cluster that cannot be reached keeps its name in Settings, with Try again and Leave in place of its pages.
import { LogOut, Power, RotateCw } from 'lucide-react';
import { leaveCluster } from '#src/connection/join.tsx';
import type { Joined } from '#src/connection/clusters.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { Button } from '#src/ui/Button.tsx';

export function OfflineCluster({ cluster }: { cluster: Joined }) {
  return (
    <SettingsPage
      keep="settings-offline"
      title={cluster.name}
      action={
        <Button icon={<LogOut />} onClick={(e) => void leaveCluster(e.currentTarget, cluster.id, cluster.name)}>
          Leave
        </Button>
      }
    >
      <div className="flex items-center gap-3 border-y border-border py-3 text-sm">
        <Power size={16} className="shrink-0 text-warning-text" />
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="font-medium">{cluster.name} is offline</span>
          <span className="text-muted">Its main computer is off</span>
        </span>
        <Button icon={<RotateCw />} onClick={() => cluster.store.client.retryNow()}>
          Try again
        </Button>
      </div>
    </SettingsPage>
  );
}
