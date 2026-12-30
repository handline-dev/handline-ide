// The town over the whole app in Town mode (town/mode.tsx): a small city (CityView.tsx, city.ts). A workspace is a building, a window
// per agent lit while it works, grey when idle; the founder's glass HQ holds decisions and pinned agents.
import { UnfillBack } from '#src/town/UnfillBack.tsx';
import { useEffect, useEffectEvent, useMemo, useRef, useState, type ReactNode } from 'react';
import { saidNo, useAgents, useDirectory, useNav, usePrefs, useRead, useRequests } from '@handline/app-data';
import { useNow } from '@handline/app-react';
import { usePersisted } from '#src/persist/kv.ts';
import { sweepLaid } from '#src/persist/tabState.ts';
import { PLACES } from '#src/town/placesKept.ts';
import { useTurnCount } from '#src/requests/shared.tsx';
import { townOf, type House } from '#src/town/model.ts';
import { atWork } from '#src/town/motion.ts';
import { TownWindows, useTownShown } from '#src/town/Windows.tsx';
import { setTownGo, townGo } from '#src/town/goto.ts';
import { labelOf, opened, workspaceOf } from '#src/layout/kinds.tsx';
import { agentOf } from '#src/layout/screenLayout.ts';
import { useGoesOver } from '#src/layout/openTab.tsx';
import { takeCarried } from '#src/layout/carry.ts';
import { askFocus } from '#src/chat/focusAsked.ts';
import { useTownHistory } from '#src/town/history.ts';
import { whereabouts } from '#src/town/whereabouts.ts';
import { NONE, type Windows } from '#src/town/windows.ts';
import { Face } from '#src/town/face.tsx';
import { looksOf } from '@handline/app-core/look';
import { Inside } from '#src/town/Inside.tsx';
import type { Offices } from '#src/town/RoomMenu.tsx';
import { TownBar } from '#src/town/TownBar.tsx';
import { CityView, type Sign } from '#src/town/CityView.tsx';
import { CityBar, CityItems, CityMenuArea } from '#src/town/CityMenu.tsx';
import { useNarrow } from '#src/ui/narrow.ts';
import { cityOf, HQ, seatsOf, type Placed, type HouseSpot } from '#src/town/city.ts';
import { turnedSpot } from '#src/town/CityPlan.tsx';
import { RotateCwSquare } from 'lucide-react';
import { MenuItem } from '#src/ui/Menu.tsx';
import { TownList, usePictureShown } from '#src/town/List.tsx';
import { InHouse, JoinedTowns, type Away } from '#src/town/joined.tsx';
import { chatIn } from '#src/town/awayKeys.ts';
import { opensIn, spaceOf, splitSpace } from '#src/connection/clusters.tsx';
import { TellOffice } from '#src/connection/TellOffice.tsx';
import { Tour } from '#src/town/Tour.tsx';
import { TourNote } from '#src/town/TourNote.tsx';
import { useMoveStatuses } from '#src/town/moveStatus.ts';
import { GetStarted } from '#src/onboarding/GetStarted.tsx';

/** The longest the city stays over an office gone into, waiting for its room to be drawn. */
const COVER_MS = 2000;
/** Whose another cluster's building is: its name, as the sidebar says it. */
const placeOf = (a: Away) => (a.online ? a.name : `${a.name} · offline`);
const TOURED_AT_FIRST = false;

export function TownTab() {
  const teams = useRead('workspaces.list', {});
  const all = useAgents();
  // In the person's order, as the sidebar lists them: read with it, so no building moves once shown.
  const ordered = useDirectory().workspaces;
  const prefs = usePrefs();
  const workspaces = teams.data && (prefs.data || saidNo(prefs)) ? ordered : undefined;
  const agents = all.data?.agents;
  // A city laid out before the teams are read is only the HQ, drawn up close, which the real city then replaces: nothing until then.
  const mine = (!!workspaces || saidNo(teams)) && (!!agents || saidNo(all));
  const { turn, workspaces: counts } = useRequests();
  const allTurn = useTurnCount();
  // A prompt cache runs out with no event, so the town looks again each minute.
  const now = useNow(60_000);
  const seats = useRead('agents.list', {}).data?.agents;
  const town = useMemo(
    () => townOf({ workspaces: workspaces ?? [], agents: agents ?? [], seats: seats ?? [], turn, counts, now }),
    [workspaces, agents, seats, turn, counts, now],
  );
  // The joined clusters' buildings stand after this board's; null until they are read, so the city is laid out once.
  const [joined, setAway] = useState<Away[] | null>(null);
  const away = useMemo(() => joined ?? [], [joined]);
  const houses = useMemo(() => [...town.houses, ...away.flatMap((a) => a.houses)], [town.houses, away]);
  // The houses the founder put somewhere, kept on this device: a key whose workspace is gone is dropped as the next one is put.
  const [placed, setPlaced] = usePersisted<Placed>('town-houses', {});
  const place = (key: string, spot: HouseSpot) =>
    setPlaced((p) => ({ ...Object.fromEntries(Object.entries(p).filter(([k]) => houses.some((h) => h.key === k))), [key]: spot }));
  const city = useMemo(() => cityOf(houses, placed), [houses, placed]);
  const [picked, setPicked] = useState<string | null>(() => whereabouts.get().house);
  // A joined building gone back to waits for its cluster's read, rather than show the city first.
  const pending = !joined || joined.some((a) => a.pending);
  const read = mine && !!joined && !(pending && picked && splitSpace(picked).cluster);
  const [windows, setWindows] = usePersisted<Windows>(PLACES, NONE);
  useEffect(() => sweepLaid(), [windows]);
  // The demo office's tour (Tour.tsx) is up in place of the town until it ends or the founder goes anywhere.
  const [touring, setTouring] = useState(false);
  useTownHistory(picked, (house) => {
    setTouring(false);
    setPicked(house);
  });
  const houseOf = (key: string) => houses.find((h) => h.key === key);
  const {
    nav: { pins },
  } = useNav();
  // The city being arranged (CityMenu.tsx), and an office to arrange once gone into from its building's menu.
  const [arranging, setArranging] = useState(false);
  const [toArrange, setToArrange] = useState<string | null>(null);
  const narrow = useNarrow();
  const hq = useMemo((): House => {
    const everyone = [...town.houses.flatMap((h) => h.people), ...town.loose];
    const pinned = pins.flatMap((k) => everyone.filter((p) => p.key === k)).map((p) => (p.team ? { ...p, tag: `${p.team} ${p.name}` } : p));
    const people = [...pinned, ...town.loose.filter((p) => !pins.includes(p.key))];
    return {
      key: HQ,
      name: 'Your HQ',
      lead: null,
      people,
      working: people.filter((p) => atWork(p.activity)).length,
      turn: allTurn,
      hq: true,
    };
  }, [town, pins, allTurn]);
  // A person's chat tab shows their face.
  const looks = useMemo(() => looksOf([...hq.people, ...houses.flatMap((h) => h.people)]), [hq, houses]);
  const iconFor = (opens: string | undefined) => {
    const { cluster, agent } = splitSpace(opens ?? '');
    const who = agent.startsWith('chat:') ? spaceOf(cluster, agent.slice(5)) : null;
    const look = who === null ? undefined : looks.get(who);
    return look && <Face look={look} />;
  };
  const house = picked === HQ ? hq : picked ? houseOf(picked) : undefined;
  // Arranging ends with the city out of sight, the phone's list in its place included.
  if (arranging && (house || touring || narrow)) setArranging(false);
  // Gone into an office from the city, the city stays over it till the room is first drawn, so the pane never shows empty in between.
  // Only a city on screen covers: one it would be drawn anew for (from the tour, or a building still being read) shows nothing sooner.
  const onCity = read && !touring && picked === null;
  const [was, setWas] = useState({ picked, onCity });
  const [entering, setEntering] = useState<string | null>(null);
  // The founder comes back out of a house at its own door; the city first shown starts at the HQ.
  const [left, setLeft] = useState<string | null>(null);
  if (was.picked !== picked || was.onCity !== onCity) {
    setWas({ picked, onCity });
    if (was.picked !== picked) setEntering(was.onCity ? picked : null);
    // However it goes back to the city (its door, Back, the bar), the founder steps out of the house it was in.
    if (was.picked && !picked) setLeft(was.picked);
  }
  // The office in view, for the others to see: until the city is read, the one it was left in.
  const office = touring || picked === HQ ? null : read ? (house?.key ?? null) : picked;
  const covered = !!house && entering === house.key;
  // A room that is never drawn (its read or its drawing fails) does not keep the city up.
  useEffect(() => {
    if (entering === null) return;
    const t = setTimeout(() => setEntering(null), COVER_MS);
    return () => clearTimeout(t);
  }, [entering]);
  // The tour is offered once, by a note over the city while the founder has teams; never forced.
  const [toured, setToured] = usePersisted('town-toured', TOURED_AT_FIRST);
  // A team just made from here: once it and its lead are listed, the founder goes to its building and, once it is up, into its office
  // with the lead's chat up. Gone in anywhere before then, it is not taken there later.
  const [made, setMade] = useState<{ name: string } | null>(null);
  const enter = (key: string) => {
    setToArrange(null);
    setTouring(false);
    setMade(null);
    setLeft(key);
    setPicked(key);
  };
  const fresh = made ? town.houses.find((h) => h.name === made.name && h.lead) : undefined;
  const goIn = () => {
    if (!fresh?.lead) return;
    setMade(null);
    askFocus(fresh.lead.key);
    townGo(fresh.key, fresh.lead);
  };
  // A workspace picked in the IDE: the city opens before its building.
  const [sought] = useState(whereabouts.sought);
  useEffect(() => whereabouts.found(), []);
  const moves = useMoveStatuses();
  const signs = useMemo(() => {
    const out: Record<string, Sign> = {
      [HQ]: {
        name: 'Your HQ',
        sub: '',
        // What waits for the founder is on its screen (WaitsBoard.tsx), not as a count.
        decisions: 0,
        more: 0,
      },
    };
    // Another cluster's building is dimmed while it does not answer, and named with its cluster while the town shows several.
    const several = new Set(houses.map((h) => h.cluster ?? '')).size > 1;
    for (const h of houses) {
      const lot = city.lots.find((l) => l.key === h.key);
      const from = away.find((a) => a.cluster === h.cluster);
      const { cluster, agent: bare } = splitSpace(h.key);
      out[h.key] = {
        name: h.name,
        page: opensIn(cluster, workspaceOf(bare)),
        sub: from && !from.online ? 'Offline' : '',
        place: from && several ? placeOf(from) : undefined,
        decisions: h.turn,
        more: lot ? Math.max(0, h.people.length - seatsOf(lot.w)) : 0,
        dim: !!from && !from.online,
        moving: moves.get(h.key),
      };
    }
    return out;
  }, [houses, away, city, moves]);

  const lookAround = () => {
    setToured(true);
    setTouring(true);
  };
  const officesFrom = (here: string): Offices => ({
    list: houses.map(({ key, name, people }) => ({ key, name, place: signs[key]?.place, people: people.length })),
    here,
    go: enter,
  });
  // An office gone, or not answering yet, shows the city. Once the founder walks there it is in the city, not called back in later.
  const letGo = () => setPicked(null);
  const backToTown = () => {
    setToArrange(null);
    setTouring(false);
    setPicked(null);
  };
  const arrangeCity = () => {
    backToTown();
    setArranging(true);
  };
  const arrangeOffice = (key: string) => {
    enter(key);
    setToArrange(key);
  };
  const order = useMemo(() => (workspaces ?? []).map((w) => w.key), [workspaces]);
  const cityMenu = (key: string | null) => {
    // Arranged, a house's menu turns it, as a piece is turned in an office.
    if (arranging) {
      const spot = key === null ? null : turnedSpot(city, key);
      return (
        <MenuItem icon={<RotateCwSquare size={14} />} end="R" disabled={!spot} onClick={() => key !== null && spot && place(key, spot)}>
          Rotate
        </MenuItem>
      );
    }
    const sign = key === null ? undefined : signs[key];
    return (
      <CityItems
        building={key !== null && sign?.page ? { key, name: sign.name, page: sign.page, mine: order.includes(key) } : null}
        onOpen={enter}
        onArrangeOffice={arrangeOffice}
        onArrangeCity={() => setArranging(true)}
      />
    );
  };
  // The note that offers a look round is not shown over the plan.
  const tourOpen = !toured && !arranging;
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <JoinedTowns now={now} onChange={setAway} />
      <TownBar>
        <TownWindows iconFor={iconFor} windows={[windows, setWindows]}>
          <GoTo houses={workspaces && agents && !pending ? [...houses, hq] : null} enter={enter} out={backToTown} />
          <ListOr houses={houses} office={office}>
            {touring ? (
              <Tour onDone={() => setTouring(false)} />
            ) : !read ? (
              <div className="min-h-0 flex-1" />
            ) : (
              <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
                {house && (
                  <div className={`flex min-h-0 min-w-0 flex-1 flex-col ${covered ? 'isolate' : ''}`}>
                    <InHouse house={house}>
                      {(own) => (
                        <UnfillBack back={backToTown}>
                          {(back) => (
                            <Inside
                              key={house.key}
                              house={own}
                              cameIn={left === house.key}
                              onBack={back}
                              offices={officesFrom(house.key)}
                              arrange={toArrange === house.key}
                              onArranging={() => setToArrange(null)}
                              onArrangeCity={arrangeCity}
                              onShown={() => setEntering(null)}
                            />
                          )}
                        </UnfillBack>
                      )}
                    </InHouse>
                  </div>
                )}
                {(!house || covered) && (
                  <div inert={covered} className={covered ? 'absolute inset-0 z-10 flex flex-col' : 'flex min-h-0 min-w-0 flex-1 flex-col'}>
                    {!covered && <CityBar arranging={arranging} onArrange={() => setArranging(true)} onDone={() => setArranging(false)} />}
                    <div className="relative flex min-h-0 flex-1">
                      <CityMenuArea menu={narrow ? undefined : cityMenu}>
                        <CityView
                          city={city}
                          signs={signs}
                          onPlace={place}
                          arranging={arranging}
                          left={left}
                          before={sought}
                          toward={fresh?.key ?? null}
                          onThere={goIn}
                          onWalk={picked && !house ? letGo : undefined}
                          onEnter={enter}
                          onMade={(name) => setMade({ name })}
                        />
                      </CityMenuArea>
                      {!covered && tourOpen && town.houses.length > 0 && (
                        <TourNote teams={town.houses.length} onLook={lookAround} onClose={() => setToured(true)} />
                      )}
                    </div>
                  </div>
                )}
              </div>
            )}
          </ListOr>
        </TownWindows>
      </TownBar>
      {/* Setup not finished shows its card in the corner, but not over the tour, whose panel holds the one next step. */}
      {!touring && (
        <div className="absolute bottom-3 left-3 z-30 hidden w-60 rounded-md border border-border bg-bg px-2 has-[section]:block">
          <GetStarted />
        </div>
      )}
    </div>
  );
}

/** On a phone's width, the list in place of the picture until the picture is asked for. */
function ListOr({ houses, office, children }: { houses: readonly House[]; office: string | null; children: ReactNode }) {
  const { narrow } = useTownShown();
  const picture = usePictureShown();
  const list = narrow && !picture;
  return (
    <>
      <TellOffice shown={office === null || list ? null : { workspace: office }} />
      {list ? <TownList houses={houses} /> : children}
    </>
  );
}

/** Takes every going while the town is up: goto.ts's, and goAgent's and goPage's from anywhere (a face, a task's agent, the palette, the
 *  menu, a notice). An agent is gone to in its office with its chat up, a team into its office, all the agents out to the city, Settings
 *  over the town, anything else in the town's windows. */
function GoTo({ houses, enter, out }: { houses: readonly House[] | null; enter: (key: string) => void; out: () => void }) {
  const { show } = useTownShown();
  // An agent gone to before the teams are read (a notice clicked as the app opens) is gone to once they are.
  const waiting = useRef<string | null>(null);
  const to = (house: string, person?: { key: string; name: string }) => {
    enter(house);
    if (person) show(chatIn(person.key), person.name);
  };
  setTownGo(to);
  const toAgent = (key: string) => {
    if (!houses) return void (waiting.current = key);
    const people = houses.flatMap((h) => h.people.map((p) => ({ house: h.key, p })));
    const found = people.find(({ p }) => p.key === key) ?? people.find(({ p }) => p.name === key);
    if (found) to(found.house, found.p);
    else {
      const chat = chatIn(key);
      show(chat, labelOf(chat));
    }
  };
  useEffect(() => {
    const key = waiting.current;
    if (!houses || key === null) return;
    waiting.current = null;
    toAgent(key);
  });
  // Come from the IDE: what it showed comes up here, an agent's chat in that agent's office.
  const arrive = useEffectEvent(() => {
    for (const c of takeCarried()) {
      const { agent: bare } = splitSpace(c.opens);
      if (bare.startsWith('chat:')) toAgent(agentOf(c.opens) ?? bare);
      else show(c.opens, c.title, { from: c.from, tab: c.tab });
    }
  });
  useEffect(() => arrive(), []);
  useGoesOver({
    agent: toAgent,
    page: (kind, label) => {
      const { cluster, agent: bare } = splitSpace(kind);
      const ws = opened(bare, 'ws');
      const team = ws && spaceOf(cluster, ws);
      if (team && houses?.some((h) => h.key === team)) enter(team);
      else show(kind, label);
    },
    agents: out,
  });
  return null;
}
