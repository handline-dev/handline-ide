import { spaceOf } from '#src/connection/clusters.tsx';
import { goPage } from '#src/layout/openTab.tsx';
import { closeFirstRun, firstRunNow, joinedByLink, type TeamLink } from '#src/onboarding/data/firstRun.ts';
import { HERE, lightDevice } from '#src/settings/data/litDevice.ts';
import { openSettings } from '#src/settings/open.ts';
import { toast } from '#src/ui/toast.tsx';

export function landJoined(team: TeamLink) {
  const run = firstRunNow();
  if (run.at && !run.byLink) {
    joinedByLink(team, { permissions: true });
    return;
  }
  if (run.byLink) closeFirstRun();
  if (!team.id) {
    openSettings({ section: 'devices', cluster: team.id });
    lightDevice(HERE);
    return;
  }
  toast(`Joined ${team.name}`);
  goPage(spaceOf(team.id, 'welcome'), team.name);
}
