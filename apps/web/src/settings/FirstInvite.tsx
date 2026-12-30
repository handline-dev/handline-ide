/* eslint-disable handline/copy -- the owner-approved words of the first invite */
// What the first invite says once: which Mac keeps everyone's tasks and chats, and, to its own person while it is not shared, a switch
// that shares it as the link is made.
import { useState } from 'react';
import { useDevices } from '#src/settings/data/devices.ts';
import { usePeople } from '#src/settings/data/people.ts';
import { useSetOne } from '#src/settings/data/setOne.ts';
import { Toggle } from '#src/ui/Toggle.tsx';

export function useFirstInvite() {
  const { rows, invites } = usePeople();
  const keeper = useDevices().rows.find((r) => r.master);
  const set = useSetOne(keeper?.node?.id);
  const [on, setOn] = useState(false);
  const first = rows.length === 1 && invites.length === 0 && !!keeper;
  const offered = first && keeper.mine && !!keeper.node && !keeper.node.shared;
  return {
    /** Before the link is made: turns the Share on when the switch was. */
    apply: async () => {
      if (offered && on) await set.setAsync('share', 'team', { device: keeper.node!.id });
    },
    words: first && (
      <div className="flex flex-col gap-3 text-sm">
        <p className="text-muted">{keeper.name} keeps the tasks and chats of everyone in the team.</p>
        {offered && (
          <div className="flex items-center gap-3">
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="font-medium">Share {keeper.name}</span>
              <span className="text-xs text-muted">Teammates&apos; agents can run on it too. Change it later in Settings</span>
            </span>
            <Toggle label={`Share ${keeper.name}`} on={on} onChange={setOn} />
          </div>
        )}
      </div>
    ),
  };
}
