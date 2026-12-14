// The town over the whole app in Town mode (town/mode.tsx): a small city (CityView.tsx, city.ts). A workspace is a building, a window
// per agent lit while it works, grey when idle, with a car per working agent; the founder's glass HQ holds decisions and pinned agents,
// and each other person on the board has a glass HQ of their own (hqs.ts).
import { useEffect, useEffectEvent, useMemo, useRef, useState, type ReactNode } from 'react';
import { useAgents, useNav, useRead, useTasks } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { useNow } from '#src/format/time.ts';
import { usePersisted } from '#src/persist/kv.ts';
import { useRequests } from '#src/requests/data.ts';
import { useTurnCount } from '#src/requests/shared.tsx';
import { townOf, type House } from '#src/town/model.ts';
import { othersHqs } from '#src/town/hqs.ts';
import { TownWindows, useTownShown } from '#src/town/Windows.tsx';
import { setTownGo, townGo } from '#src/town/goto.ts';
import { labelOf, opened, workspaceOf } from '#src/layout/kinds.tsx';
import { agentOf } from '#src/layout/screenLayout.ts';
import { useGoesOver } from '#src/layout/openTab.tsx';
import { takeCarried } from '#src/layout/carry.ts';
import { openSettings } from '#src/settings/open.ts';
import { askFocus } from '#src/chat/focusAsked.ts';
import { lastPlace, stepTown, useTownHistory } from '#src/town/history.ts';
import { NONE, type Windows } from '#src/town/windows.ts';
import { Face } from '#src/town/face.tsx';
import { looksOf } from '#src/town/sheet.ts';
import { Inside } from '#src/town/Inside.tsx';
import type { Visits } from '#src/town/Visit.tsx';
import { InBar, TownBar } from '#src/town/TownBar.tsx';
import { CityView, type Sign } from '#src/town/CityView.tsx';
import { cityOf, HQ, seatsOf } from '#src/town/city.ts';
import { TownList, usePictureShown } from '#src/town/List.tsx';
import { InHouse, JoinedTowns, type Away } from '#src/town/joined.tsx';
import { chatIn } from '#src/town/awayKeys.ts';
import { opensIn, spaceOf, splitSpace } from '#src/connection/clusters.tsx';
import { Tour } from '#src/town/Tour.tsx';
import { TourNote } from '#src/town/TourNote.tsx';
import { SetupCard } from '#src/onboarding/SetupCard.tsx';

const MAX_CARS = 8;
/** The longest the city stays over an office gone into, waiting for its room to be drawn. */
const COVER_MS = 2000;
/** Whose another cluster's building is: its name, as the sidebar says it. */
const placeOf = (a: Away) => (a.online ? a.name : `${a.name} · offline`);
const statusOf = (h: House) => (h.working ? `${h.working} of ${h.people.length} at work` : 'Lights off');
/** The pane's width over its height, kept as it resizes; a callback ref, so it follows the pane back from an office. */
function useAspect(): [(el: HTMLDivElement | null) => void, number] {
  const [el, setEl] = useState<HTMLDivElement | null>(null);
  const [aspect, setAspect] = useState(16 / 9);
  useEffect(() => {
    if (!el) return;
    const seen = new ResizeObserver(([e]) => e.contentRect.height > 0 && setAspect(e.contentRect.width / e.contentRect.height));
    seen.observe(el);
    return () => seen.disconnect();
  }, [el]);
  return [setEl, aspect];
}

const TOURED_AT_FIRST = false;

export function TownTab() {
  const teams = useRead('workspaces.list', {});
  const all = useAgents();
  const workspaces = teams.data?.workspaces;
  const agents = all.data?.agents;
  // A city laid out before the teams are read is only the HQ, drawn up close, which the real city then replaces: nothing until then.
  const mine = (!!workspaces || teams.isError) && (!!agents || all.isError);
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
  const board = useRead('people.list', {});
  const people = board.data?.people;
  const me = useMe();
  const open = useTasks({ state: 'open' }).data?.items;
  const others = useMemo(
    () => othersHqs({ people: people ?? [], me, tasks: open ?? [], houses: town.houses }),
    [people, me, open, town.houses],
  );
  const [pane, aspect] = useAspect();
  const city = useMemo(
    () =>
      cityOf(
        houses,
        aspect,
        others.map((h) => h.key),
      ),
    [houses, aspect, others],
  );
  const [picked, setPicked] = useState<string | null>(() => lastPlace()?.house ?? null);
  // The office the one shown is visited from, so it only shows.
  const [from, setFrom] = useState<string | null>(() => lastPlace()?.from ?? null);
  // A joined building gone back to waits for its cluster's read, rather than show the city first.
  const pending = !joined || joined.some((a) => a.pending);
  // People too, so the others' HQs do not push the city aside once it is up, and one gone back to is there to show.
  const read = mine && !!joined && !board.isPending && !(pending && picked && splitSpace(picked).cluster);
  const [windows, setWindows] = usePersisted<Windows>('town-places', NONE);
  // The demo office's tour (Tour.tsx) is up in place of the town until it ends or the founder goes anywhere.
  const [touring, setTouring] = useState(false);
  useTownHistory({ house: picked, from, windows }, (p) => {
    setTouring(false);
    setPicked(p.house);
    setFrom(p.from);
    setWindows(p.windows);
  });
  const houseOf = (key: string) => houses.find((h) => h.key === key);
  const pins = useNav().nav.pins;
  const hq = useMemo((): House => {
    const everyone = [...town.houses.flatMap((h) => h.people), ...town.loose];
    const pinned = pins.flatMap((k) => everyone.filter((p) => p.key === k)).map((p) => (p.team ? { ...p, tag: `${p.team} ${p.name}` } : p));
    const people = [...pinned, ...town.loose.filter((p) => !pins.includes(p.key))];
    return {
      key: HQ,
      name: 'Your HQ',
      lead: null,
      people,
      working: people.filter((p) => p.activity === 'working').length,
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
  const house = picked === HQ ? hq : picked ? (others.find((h) => h.key === picked) ?? houseOf(picked)) : undefined;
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
  const covered = !!house && entering === house.key;
  // A room that is never drawn (its read or its drawing fails) does not keep the city up.
  useEffect(() => {
    if (entering === null) return;
    const t = setTimeout(() => setEntering(null), COVER_MS);
    return () => clearTimeout(t);
  }, [entering]);
  const working = houses.reduce((n, h) => n + h.working, 0);
  // The tour is offered once, by a note over the city while the founder has teams; never forced.
  const [toured, setToured] = usePersisted('town-toured', TOURED_AT_FIRST);
  const enter = (key: string) => {
    stepTown();
    setTouring(false);
    // Gone to again (one of its people, from anywhere), an office being visited still is.
    if (key !== picked) setFrom(null);
    setLeft(key);
    setPicked(key);
  };
  // A team just made from here: once it and its lead are listed, the founder goes into its office once, with the lead's chat up.
  const [made, setMade] = useState<{ name: string } | null>(null);
  const fresh = made ? town.houses.find((h) => h.name === made.name && h.lead) : undefined;
  const went = useRef<{ name: string } | null>(null);
  useEffect(() => {
    if (!made || !fresh?.lead || went.current === made) return;
    went.current = made;
    askFocus(fresh.lead.key);
    townGo(fresh.key, fresh.lead);
  }, [made, fresh]);
  const signs = useMemo(() => {
    const out: Record<string, Sign> = {
      [HQ]: {
        name: 'Your HQ',
        sub: `Your turn ${allTurn}`,
        // What waits for the founder is on its screen (WaitsBoard.tsx), not as a count.
        decisions: 0,
        more: 0,
      },
    };
    for (const h of others) out[h.key] = { name: h.name, sub: `Turn ${h.turn}`, decisions: 0, more: 0 };
    // Another cluster's building is dimmed while it does not answer, and named with its cluster while the town shows several.
    const several = new Set(houses.map((h) => h.cluster ?? '')).size > 1;
    for (const h of houses) {
      const lot = city.lots.find((l) => l.key === h.key);
      const from = away.find((a) => a.cluster === h.cluster);
      const { cluster, agent: bare } = splitSpace(h.key);
      out[h.key] = {
        name: h.name,
        page: opensIn(cluster, workspaceOf(bare)),
        sub: from && !from.online ? 'Offline' : statusOf(h),
        place: from && several ? placeOf(from) : undefined,
        decisions: h.turn,
        more: lot ? Math.max(0, h.people.length - seatsOf(lot.w)) : 0,
        dim: !!from && !from.online,
      };
    }
    return out;
  }, [houses, others, away, city, allTurn]);

  const lookAround = () => {
    setToured(true);
    setTouring(true);
  };
  const visitsFrom = (here: string): Visits => ({
    offices: houses.filter((h) => h.key !== here).map(({ key, name }) => ({ key, name, place: signs[key]?.place })),
    go: (key) => {
      enter(key);
      setFrom(here);
    },
    // Another person's HQ is only looked at: its way back is to one's own.
    back: from ? () => enter(from) : others.some((h) => h.key === here) ? () => enter(HQ) : undefined,
  });
  const backToTown = () => {
    stepTown();
    setTouring(false);
    setPicked(null);
    setFrom(null);
  };
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <JoinedTowns now={now} onChange={setAway} />
      <TownBar>
        <TownWindows iconFor={iconFor} windows={[windows, setWindows]}>
          <GoTo houses={workspaces && agents && !pending ? [...houses, hq, ...others] : null} enter={enter} out={backToTown} />
          <ListOr houses={houses}>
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
                        <Inside
                          key={house.key}
                          house={own}
                          cameIn={left === house.key}
                          onBack={backToTown}
                          visits={visitsFrom(house.key)}
                          onShown={() => setEntering(null)}
                        />
                      )}
                    </InHouse>
                  </div>
                )}
                {(!house || covered) && (
                  <div inert={covered} className={covered ? 'absolute inset-0 z-10 flex flex-col' : 'flex min-h-0 min-w-0 flex-1 flex-col'}>
                    {!covered && (
                      <InBar side="left">
                        <span className="px-1 font-medium">Town</span>
                      </InBar>
                    )}
                    <div ref={pane} className="relative flex min-h-0 flex-1">
                      <CityView
                        city={city}
                        cars={Math.min(working, MAX_CARS)}
                        signs={signs}
                        left={left}
                        onEnter={enter}
                        onMade={(name) => setMade({ name })}
                      />
                      {!covered && !toured && town.houses.length > 0 && (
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
        <div className="absolute bottom-3 left-3 z-30 w-60 empty:hidden">
          <SetupCard />
        </div>
      )}
    </div>
  );
}

/** On a phone's width, the list in place of the picture until the picture is asked for. */
function ListOr({ houses, children }: { houses: readonly House[]; children: ReactNode }) {
  const { narrow } = useTownShown();
  const picture = usePictureShown();
  return narrow && !picture ? <TownList houses={houses} /> : children;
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
      else show(c.opens, c.title);
    }
  });
  useEffect(() => arrive(), []);
  useGoesOver({
    agent: toAgent,
    page: (kind, label) => {
      const { cluster, agent: bare } = splitSpace(kind);
      const ws = opened(bare, 'ws');
      const team = ws && spaceOf(cluster, ws);
      if (kind === 'preferences') openSettings();
      else if (team && houses?.some((h) => h.key === team)) enter(team);
      else show(kind, label);
    },
    agents: out,
  });
  return null;
}
