// A building's right-click in the city: into its office, its workspace page, its agents (each to its chat), a new one, and what its
// office's name menu holds (RoomMenu.tsx), then arranging the city. Another cluster's building only opens.
import { inSavedOrder } from '@handline/app-core/shared';
import { markActOf } from '#src/layout/agentList.ts';
import type { ReactNode } from 'react';
import { useAgents, useNameOf, useNav, useRead, toolName } from '@handline/app-data';
import { useMe, useRest } from '@handline/app-react';
import { DoorOpen, PanelsTopLeft, Plus, Users } from 'lucide-react';
import { askFocus } from '#src/chat/focusAsked.ts';
import { newAgent } from '#src/NewAgent.tsx';
import { useWithSeats, type Merged } from '#src/sidebar/Beside.tsx';
import { chatIn } from '#src/town/awayKeys.ts';
import { CityItem, OfficeItems } from '#src/town/RoomMenu.tsx';
import { useTownShown } from '#src/town/Windows.tsx';
import { ActivityIcon } from '#src/ui/activityIcon.tsx';
import { MenuItem, MenuLabel, MenuSeparator, SubMenu } from '#src/ui/Menu.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';

/** A building with a workspace page: `mine` is one of this board's. */
export type Building = { key: string; name: string; page: string; mine: boolean };

type Go = { onOpen: (team: string) => void; onArrangeOffice: (team: string) => void; onArrangeCity: () => void };

export function BuildingItems({ building, ...go }: { building: Building } & Go) {
  const { show } = useTownShown();
  const open = () => go.onOpen(building.key);
  const page = (
    <MenuItem icon={<PanelsTopLeft size={14} />} onClick={() => show(building.page, building.name)}>
      Open page
    </MenuItem>
  );
  if (building.mine) return <OwnItems team={building.key} page={page} {...go} />;
  return (
    <>
      <MenuItem icon={<DoorOpen size={14} />} onClick={open}>
        Open office
      </MenuItem>
      {page}
      <MenuSeparator />
      <CityItem onClick={go.onArrangeCity} />
    </>
  );
}

function OwnItems({ team, page, onOpen, onArrangeOffice, onArrangeCity }: { team: string; page: ReactNode } & Go) {
  // Arrange office is offered as in its name menu: to one the office's rules let arrange it, once it has a layout.
  const office = useRead('office.get', { workspace: team }).data;
  const may = office?.may.arrange && office.layout;
  const arrange = may ? () => onArrangeOffice(team) : undefined;
  const more = (
    <>
      {page}
      <Agents team={team} />
    </>
  );
  return <OfficeItems team={team} onOpen={() => onOpen(team)} more={more} onArrange={arrange} onArrangeCity={onArrangeCity} />;
}

/** Those waiting for the founder, then working, then the rest, each in the sidebar's order. */
const RANK: Partial<Record<ReturnType<typeof markActOf>, number>> = { you: 0, working: 1 };

/** The workspace's agents, as the sidebar lists them, and a new one. */
function Agents({ team }: { team: string }) {
  const { show } = useTownShown();
  const me = useMe();
  const { nav } = useNav();
  const all = useAgents().data?.agents ?? [];
  const inTeam = all.filter((a) => a.workspace === team);
  const rows = useWithSeats(inSavedOrder(inTeam, nav.order));
  const agents = [...rows].sort((a, b) => (RANK[markActOf(a, me)] ?? 2) - (RANK[markActOf(b, me)] ?? 2));
  const workspace = useRead('workspaces.list', {}).data?.workspaces.find((w) => w.key === team);
  const nameOf = useNameOf(team);
  const chat = (key: string) => show(chatIn(key), nameOf(key));
  const add = () => {
    if (!workspace) return;
    void newAgent(workspace).then((made) => {
      if (!made) return;
      askFocus(made);
      chat(made);
    });
  };
  return (
    <>
      {agents.length > 0 && (
        <SubMenu label="Agents" icon={<Users size={14} />}>
          <MenuLabel>{agents.length === 1 ? '1 agent' : `${agents.length} agents`}</MenuLabel>
          <ScrollFade className="max-h-66">
            {agents.map((a) => (
              <AgentItem key={a.key} agent={a} name={nameOf(a.key)} onClick={() => chat(a.key)} />
            ))}
          </ScrollFade>
        </SubMenu>
      )}
      <MenuItem icon={<Plus size={14} />} disabled={!workspace} onClick={add}>
        New agent…
      </MenuItem>
    </>
  );
}

/** An agent with the sidebar's state mark, its name muted as there once its prompt cache has ended or it waits on a login. */
function AgentItem({ agent, name, onClick }: { agent: Merged; name: string; onClick: () => void }) {
  const me = useMe();
  const act = markActOf(agent, me);
  const rested = useRest(act, agent.cache_until);
  const tool = agent.needs_login?.vendor;
  const mark = tool ? (
    <span role="img" aria-label={`Needs your ${toolName(tool)} account`}>
      <ToolLogo tool={tool} size={14} />
    </span>
  ) : (
    <ActivityIcon act={rested} cacheUntil={agent.cache_until} />
  );
  return (
    <MenuItem icon={mark} onClick={onClick}>
      <span className={rested === 'asleep' || tool ? 'text-muted' : undefined}>{name}</span>
    </MenuItem>
  );
}
