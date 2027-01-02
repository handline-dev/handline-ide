// The agent's own values that the owner changes (settings.list's surfaced ones), as Settings' lines: a choice opens the iOS menu in place, a switch flips.
import { MenuView, type MenuAction } from '@expo/ui/community/menu';
import { ChevronsUpDown } from 'lucide-react-native';
import { useState } from 'react';
import { StyleSheet, Switch, View } from 'react-native';
import { effortLabel, listedModel, modelGroups, modelParts, modelWord, toolOfModel, type ToolModel } from '@handline/app-core/shared';
import {
  EFFORTS,
  switchName,
  useAgentDetail,
  useAgentDevicePick,
  useAgentOptions,
  useNameOf,
  useRead,
  useSettingSwitch,
  useWrite,
  type ReadResult,
} from '@handline/app-data';
import { AccountLine } from '#src/agent/AccountLine.tsx';
import { DeviceLine } from '#src/agent/DeviceLine.tsx';
import { askSwitch, BarView, SWITCH_BARS, useAgentBar } from '#src/chat/AgentBar.tsx';
import { Group, GroupShape, Label, label, Line } from '#src/settings/Group.tsx';
import { SkeletonLine } from '#src/ui/Skeleton.tsx';
import { useTheme } from '#src/ui/theme.ts';
import { Txt } from '#src/ui/Txt.tsx';

type Change = ReturnType<typeof useSettingSwitch>;
type Item = NonNullable<ReadResult<'settings.list'>['data']>['settings'][number];

const RESET = 'reset';
const SHOWN = (s: Item) => !!s.surface && s.scopes.includes('agent');
const RUNS_ON = 'Runs on';
/** Where the agent runs (model, effort, and below them its account and device) comes first; the rest keep their groups. */
const GROUP = (s: Item) => (s.key === 'model' || s.key === 'effort' ? RUNS_ON : s.group);

export function CostGroups({ agent }: { agent: string }) {
  const read = useRead('settings.list', { agent });
  // What runs now and whether a pick asks first are the agent's own, read beside its settings.
  const detail = useAgentDetail(agent);
  const change = useSettingSwitch(agent);
  const device = useAgentDevicePick(agent);
  const list = (read.data?.settings ?? []).filter(SHOWN);
  if (read.isPending || detail.isPending)
    return (
      <>
        <View>
          <Label text={RUNS_ON.toUpperCase()} />
          <GroupShape lines={3} value />
        </View>
        <View>
          <View style={label}>
            <SkeletonLine width={96} kind="meta" />
          </View>
          <GroupShape lines={1} value />
        </View>
      </>
    );
  return (
    <>
      {[RUNS_ON, ...new Set(list.map(GROUP).filter((g) => g !== RUNS_ON))].map((g) => {
        const lines = list.filter((s) => GROUP(s) === g);
        const account = g === RUNS_ON;
        return (
          <View key={g}>
            <Label text={g.toUpperCase()} />
            {account && <SwitchBar agent={agent} />}
            <Group>
              {lines.map((s, i) => (
                <SettingLine key={s.key} s={s} agent={agent} change={change} last={!account && i === lines.length - 1} />
              ))}
              {account && <AccountLine agent={agent} last={!device} />}
              {account && device && <DeviceLine agent={agent} pick={device} />}
            </Group>
          </View>
        );
      })}
    </>
  );
}

/** The chat's bar for a change of model or effort, over the lines it changes; the chat's other bars stay there. */
function SwitchBar({ agent }: { agent: string }) {
  const state = useAgentBar(agent, { moves: false });
  return state.bar && SWITCH_BARS.has(state.bar.kind) ? <BarView agent={agent} state={state} style={st.bar} /> : null;
}

function SettingLine({ s, agent, change, last }: { s: Item; agent: string; change: Change; last: boolean }) {
  const theme = useTheme();
  const [width, setWidth] = useState(0);
  const name = useNameOf()(agent);
  const set = useWrite('setting.set');
  const options = useAgentOptions(agent);
  const put = (value: unknown) => set.mutate({ key: s.key, value, agent });
  const reset = () => set.mutate({ key: s.key, agent, reset: true });
  const compaction = s.key === 'compact_at_task_end';
  if (s.kind === 'bool' && !compaction)
    return (
      <Line
        label={s.label}
        sub={s.differs ? 'Changed · tap to reset' : undefined}
        onPress={s.differs ? reset : undefined}
        end={
          <Switch value={s.value === true} disabled={set.isPending} onValueChange={put} trackColor={{ true: theme.ok }} style={st.switch} />
        }
        last={last}
      />
    );
  const models = options.data?.tool_models ?? [];
  const isModel = s.key === 'model';
  const { now, changing, pick } = switchPick({ s, models, change, agent: name });
  const compactions = [
    { id: 'true', title: 'At task end' },
    { id: 'false', title: 'At turn end' },
  ];
  const actions: MenuAction[] = compaction
    ? compactions.map((c) => ({ ...c, state: c.id === now ? 'on' : 'off' }))
    : isModel
      ? modelActions({ models, tools: options.data?.tools ?? [], now })
      : [...new Set([now, ...(s.choices ?? []).map(String)])].map((v) => ({
          id: v,
          title: v && s.key === 'effort' ? effortLabel(v) : v || 'None',
          state: v === now ? 'on' : 'off',
        }));
  if (s.differs) actions.push({ id: RESET, title: 'Back to default', image: 'arrow.counterclockwise' });
  const shown = compaction
    ? (compactions.find((c) => c.id === now)?.title ?? 'At turn end')
    : isModel
      ? modelShown(now, models)
      : valueShown(s.key, now);
  const choose = (id: string) => {
    if (id === RESET) pick('default', reset);
    else pick(id, () => put(compaction ? id === 'true' : id));
  };
  // The menu's host sizes its trigger to its content, so the row is given the width of the group it sits in.
  return (
    <View onLayout={(e) => setWidth(e.nativeEvent.layout.width)}>
      <MenuView actions={actions} style={{ width }} onPressAction={({ nativeEvent }) => choose(nativeEvent.event)}>
        <View pointerEvents="none" style={{ width }}>
          <Line
            label={compaction ? 'Compaction' : s.label}
            sub={s.differs && !changing ? 'Changed' : undefined}
            end={
              <View style={st.value}>
                <Txt tone="muted" numberOfLines={1} style={st.text}>
                  {shown}
                </Txt>
                <ChevronsUpDown size={16} color={theme.muted} />
              </View>
            }
            last={last}
          />
        </View>
      </MenuView>
    </View>
  );
}

interface Picked {
  s: Item;
  models: ToolModel[];
  change: Change;
  agent: string;
}

/** What a line shows: while a switch of its model or effort waits or runs (`changing`), what the agent runs now. `pick` asks first when
 *  the switch would go at once. */
function switchPick({ s, models, change, agent }: Picked) {
  const set = s.value == null ? '' : String(s.value);
  if (s.key !== 'model' && s.key !== 'effort') return { now: set, changing: false, pick: (_: string, go: () => void) => go() };
  const now = change.held ? (change[s.key] ?? '') : set;
  const pick = (value: string, go: () => void) => {
    if (!change.asks || value === now) return go();
    const tool = s.key === 'model' && value !== 'default' ? toolOfModel(models, value) : undefined;
    const other = tool !== undefined && tool !== toolOfModel(models, now);
    const to = switchName({ [s.key]: value, ...(other && { tool }) }, change.names);
    askSwitch({ agent, to, turn: change.turn }, go);
  };
  return { now, changing: now !== set, pick };
}

const modelShown = (now: string, models: ToolModel[]) => (now ? modelWord(now, listedModel(models, now)) : 'None');
const valueShown = (key: string, now: string) => (key === 'effort' && now ? effortLabel(now) : now || 'None');

/** The model menu: each tool's short list, the rest under More models; a tool is named only where more than one shows. */
function modelActions({ models, tools, now }: { models: ToolModel[]; tools: string[]; now: string }): MenuAction[] {
  const own = now ? toolOfModel(models, now) : 'claude';
  const groups = modelGroups({ models, tools, own, model: now || null, efforts: EFFORTS });
  const current = listedModel(models, now)?.id ?? now;
  const item = (m: ToolModel): MenuAction => {
    const { name, version } = modelParts(m.id, m);
    return { id: m.id, title: version ? `${name} ${version}` : name, state: m.id === current ? 'on' : 'off' };
  };
  const named = groups.length > 1;
  const short = groups.flatMap((g) =>
    named ? [{ id: `tool:${g.tool}`, title: g.title, displayInline: true, subactions: g.short.map(item) }] : g.short.map(item),
  );
  const more = groups.flatMap((g) => g.more);
  return more.length ? [...short, { id: 'more', title: 'More models', subactions: more.map(item) }] : short;
}

const st = StyleSheet.create({
  switch: { alignSelf: 'center' },
  value: { flexDirection: 'row', alignItems: 'center', gap: 6, flexShrink: 1 },
  text: { flexShrink: 1 },
  bar: { marginBottom: 8 },
});
