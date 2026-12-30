// What the agent may do and reach, as lists: its schedules (read only), the commands always allowed, its sandbox and what it lets through,
// its MCP servers, environment and the rules it works under.
import { useState } from 'react';
import { ScrollView, StyleSheet, Switch, View } from 'react-native';
import { allowancesOf, count, day, nextWord } from '@handline/app-core/shared';
import { ruleText, useAgentContext, useAgentDetail, useNameOf, useRead, useWrite } from '@handline/app-data';
import { Rows } from '#src/agent/ContextParts.tsx';
import { SwipeRow } from '#src/agent/SwipeRow.tsx';
import { Group, GroupShape, Line } from '#src/settings/Group.tsx';
import { SIDE, useTheme } from '#src/ui/theme.ts';
import { Waiting } from '#src/ui/Screen.tsx';
import { Txt } from '#src/ui/Txt.tsx';

const WORD = { host: 'May reach', command: 'Runs outside the sandbox', write: 'May write', cert: '' } as const;

/** A list of these until it is read. */
const ListWaiting = (read: { failed: boolean; retry: () => void }) => (
  <Waiting {...read}>
    <View style={s.page}>
      <GroupShape lines={3} two />
    </View>
  </Waiting>
);

export function SchedulesList({ agent }: { agent: string }) {
  const data = useRead('schedules.list', { agent }, { refetchMs: 30_000 }).data;
  const nameOf = useNameOf();
  if (!data) return null;
  const { schedules, unreadable } = data;
  return (
    <Rows empty={!schedules.length && !unreadable.length}>
      {unreadable.map((u) => (
        <Line key={u.agent} label={`${nameOf(u.agent)}'s schedules unreadable`} sub="None sent" subTone="wait" last={!schedules.length} />
      ))}
      {schedules.map((x, i) => (
        <Line
          key={x.id}
          label={x.sentence ?? 'Custom times'}
          sub={[x.message, x.due ? 'Due now' : x.next ? `Next ${nextWord(x.next)}` : 'Never sent again'].join(' · ')}
          last={i === schedules.length - 1}
        />
      ))}
    </Rows>
  );
}

/** The exact commands always allowed, each removable by a swipe (from its next fresh session). */
export function AllowedList({ agent }: { agent: string }) {
  const rules = useRead('access.list', { agent }).data?.rules;
  const remove = useWrite('access.rule_remove', agent);
  if (!rules) return null;
  return (
    <Rows empty={!rules.length}>
      {rules.map((r, i) => (
        <SwipeRow key={r.rule} label={`Stop always allowing ${ruleText(r.rule)}`} onRemove={() => remove.mutate({ agent, rule: r.rule })}>
          <Line label={ruleText(r.rule)} sub={day(r.at)} last={i === rules.length - 1} />
        </SwipeRow>
      ))}
    </Rows>
  );
}

/** The sandbox switch, then what it lets the agent do beyond the package registries, each removable by a swipe. */
export function SandboxList({ agent }: { agent: string }) {
  const theme = useTheme();
  const settings = useAgentDetail(agent).data?.settings;
  const set = useWrite('setting.set', agent);
  if (!settings) return null;
  const on = settings.sandbox === 'on';
  const text = settings.sandbox_allow ?? '';
  const allowed = allowancesOf(text);
  return (
    <ScrollView contentContainerStyle={s.page}>
      <Group>
        <Line
          label="Run in a sandbox"
          sub={on && !allowed.length ? 'Package registries only' : undefined}
          end={
            <Switch
              value={on}
              disabled={set.isPending}
              onValueChange={(v) => set.mutate({ key: 'sandbox', value: v, agent })}
              trackColor={{ true: theme.ok }}
              style={s.switch}
            />
          }
          last
        />
      </Group>
      {allowed.length > 0 && (
        <Group>
          {allowed.map((a, i) => (
            <SwipeRow
              key={a.line}
              label={`Stop allowing ${a.kind === 'cert' ? 'the certificate check' : a.value}`}
              onRemove={() => set.mutate({ key: 'sandbox_allow', value: a.rest, agent })}
            >
              <Line
                label={a.kind === 'cert' ? 'Go tools: macOS certificate check' : a.value}
                sub={[WORD[a.kind], `allowed ${day([a.day, '00:00'].join('\u0054'))}`].filter(Boolean).join(' · ')}
                last={i === allowed.length - 1}
              />
            </SwipeRow>
          ))}
        </Group>
      )}
    </ScrollView>
  );
}

export function McpList({ agent }: { agent: string }) {
  const read = useAgentDetail(agent);
  if (!read.data) return <ListWaiting failed={read.isError} retry={() => void read.refetch()} />;
  const servers = read.data.mcp_servers ?? [];
  return (
    <Rows empty={!servers.length}>
      {servers.map((m, i) => (
        <Line
          key={m.name}
          label={m.name}
          sub={m.transport === 'stdio' ? `stdio · ${m.target}` : m.target}
          last={i === servers.length - 1}
        />
      ))}
    </Rows>
  );
}

/** The environment variables it runs with, each with Back to default while it differs. */
export function EnvList({ agent }: { agent: string }) {
  const read = useRead('settings.list', { agent });
  const set = useWrite('setting.set');
  if (!read.data) return <ListWaiting failed={read.isError} retry={() => void read.refetch()} />;
  const env = read.data.settings.filter((x) => x.group === 'Environment');
  return (
    <Rows empty={!env.length}>
      {env.map((v, i) => (
        <Line
          key={v.key}
          label={v.label}
          sub={v.value == null ? '' : String(v.value)}
          end={
            v.differs ? (
              <Txt tone="link" onPress={() => set.mutate({ key: v.key, agent, reset: true })}>
                Reset
              </Txt>
            ) : undefined
          }
          last={i === env.length - 1}
        />
      ))}
    </Rows>
  );
}

/** The rules of its projects and its role, each opening its text under the row. */
export function RulesList({ agent }: { agent: string }) {
  const detail = useAgentDetail(agent);
  const context = useAgentContext(agent);
  const [open, setOpen] = useState<string>();
  if (!detail.data || !context.data) {
    const retry = () => {
      if (!detail.data) void detail.refetch();
      if (!context.data) void context.refetch();
    };
    return <ListWaiting failed={detail.isError || context.isError} retry={retry} />;
  }
  const rules = detail.data.project_rules ?? [];
  const role = context.data.role?.text ?? '';
  const entries = [
    ...rules.map((r) => ({ key: r.path, name: r.name, lines: r.lines })),
    ...(role ? [{ key: 'role', name: 'Role', lines: role.split('\n').length }] : []),
  ];
  return (
    <Rows empty={!entries.length}>
      {entries.map((e, i) => (
        <Rule
          key={e.key}
          agent={agent}
          e={e}
          role={role}
          open={open === e.key}
          toggle={() => setOpen(open === e.key ? undefined : e.key)}
          last={i === entries.length - 1}
        />
      ))}
    </Rows>
  );
}

function Rule({
  agent,
  e,
  role,
  open,
  toggle,
  last,
}: {
  agent: string;
  e: { key: string; name: string; lines: number };
  role: string;
  open: boolean;
  toggle: () => void;
  last: boolean;
}) {
  return (
    <>
      <Line
        label={e.name}
        sub={count(e.lines, 'line')}
        end={<Txt tone="link">{open ? 'Hide' : 'Show'}</Txt>}
        onPress={toggle}
        last={last && !open}
      />
      {open && (e.key === 'role' ? <Body text={role} /> : <FileBody agent={agent} path={e.key} />)}
    </>
  );
}

function FileBody({ agent, path }: { agent: string; path: string }) {
  const text = useRead('file.read', { agent, path }).data?.text;
  return <Body text={text ?? 'Loading…'} />;
}

const Body = ({ text }: { text: string }) => (
  <Txt kind="meta" style={s.body}>
    {text}
  </Txt>
);

const s = StyleSheet.create({
  page: { gap: 16, paddingHorizontal: SIDE, paddingTop: 12, paddingBottom: 32 },
  switch: { alignSelf: 'center' },
  body: { padding: 16, fontFamily: 'Menlo' },
});
