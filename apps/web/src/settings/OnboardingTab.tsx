/* eslint-disable handline/copy -- the owner-approved words, which the design writes as sentences */
// Settings > Onboarding: everything to set up in one place. The top card is what every install needs, each row done or not by what is true
// now and holding its own button; the card under it is what a person sets up when they need it. Show in sidebar once hidden.
import { useGithub, useMyAccounts } from '@handline/app-data';
import { useMe } from '@handline/app-react';
import { Check, Download, Eye, ListChecks, Pencil, Plug, Plus, ShieldCheck, Smartphone, UserPlus, Users } from 'lucide-react';
import type { ReactNode } from 'react';
import { count } from '@handline/app-core/shared';
import { setAppMode } from '#src/layout/appMode.ts';
import { openOnboarding, showChecklist, useOnboarding } from '#src/onboarding/data/progress.ts';
import { AI_VENDORS, type ItemId } from '#src/onboarding/data/steps.ts';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { openAddPerson } from '#src/settings/AddPerson.tsx';
import { GRANT_WORDS, useGrantWalk, useMacGrants } from '#src/settings/data/macGrants.ts';
import { usePeople } from '#src/settings/data/people.ts';
import { closeSettings, type Section as Page } from '#src/settings/open.ts';
import { openPairSheet } from '#src/settings/PairSheet.tsx';
import { Row, Section } from '#src/settings/RegistryRow.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { GitHubMark } from '#src/settings/SignInButtons.tsx';
import { editLook, useLook, useSetLook } from '#src/town/mode.tsx';
import { Button } from '#src/ui/Button.tsx';
import { openConnectTool } from '#src/usage/ConnectTool.tsx';

/** A row's mark, its title and the line under it, and its button. */
function Line({ mark, title, note, children }: { mark: ReactNode; title: string; note: string; children?: ReactNode }) {
  return (
    <Row
      label={
        <span className="flex items-center gap-3">
          {mark}
          <span className="flex min-w-0 flex-col">
            <span>{title}</span>
            <span className="truncate text-xs text-muted">{note}</span>
          </span>
        </span>
      }
    >
      {children}
    </Row>
  );
}

function DoneMark({ done }: { done: boolean }) {
  return (
    <span
      className={`flex size-5 shrink-0 items-center justify-center rounded-full ${done ? 'bg-success text-bg' : 'border border-border'}`}
    >
      {done ? <Check size={12} role="img" aria-label="Done" /> : <span className="sr-only">Not done</span>}
    </span>
  );
}

const icon = (glyph: ReactNode) => <span className="grid size-5 shrink-0 place-items-center text-muted">{glyph}</span>;

/** "Claude Code · 2 accounts" for each tool with a logged-in account of the person's own. */
function useToolsNote() {
  const mine = useMyAccounts().filter((a) => a.login_state === 'ok');
  return AI_VENDORS.map((vendor) => ({ vendor, n: mine.filter((a) => a.vendor === vendor).length }))
    .filter((v) => v.n > 0)
    .map((v) => `${vendorOf(v.vendor).name} · ${count(v.n, 'account')}`)
    .join(', ');
}

/** The items every install needs, each as its row. */
function Items({ go }: { go: (s: Page) => void }) {
  const o = useOnboarding();
  const look = useLook();
  const save = useSetLook();
  const { mine } = usePeople();
  const me = useMe();
  const login = useGithub().data?.connections.find((c) => c.person === me && c.state !== 'disconnecting')?.login;
  const tools = useToolsNote();
  const grants = useMacGrants();
  const { walk, allowAll } = useGrantWalk(grants);
  const pickFolder = () => {
    closeSettings();
    setAppMode('ide');
  };
  const rows: Record<ItemId, (done: boolean) => { title: string; note: string; button?: ReactNode }> = {
    folder: (done) => ({
      title: 'Pick a chat or folder',
      note: 'Where your agents work',
      button: !done && (
        <Button size="sm" variant="primary" icon={<Plus />} onClick={pickFolder}>
          Pick
        </Button>
      ),
    }),
    ai: (done) => ({
      title: 'AI tools',
      note: tools || 'Agents run on your Claude Code or Codex account',
      button: (
        <Button
          size="sm"
          variant={done ? 'secondary' : 'primary'}
          icon={<Plug />}
          onClick={() => void openConnectTool({ vendor: AI_VENDORS[0], accounts: [] })}
        >
          {done ? 'Connect another' : 'Connect'}
        </Button>
      ),
    }),
    github: (done) => ({
      title: 'GitHub',
      note: done && login ? `Signed in as ${login}` : 'Agents push code and open pull requests with it',
      button: !done && (
        <Button size="sm" variant="primary" icon={<GitHubMark />} onClick={() => go('account')}>
          Connect
        </Button>
      ),
    }),
    mac: (done) => ({
      title: 'Mac permissions',
      note: done ? 'All allowed' : `Off: ${grants.missing.map((g) => GRANT_WORDS[g].word).join(', ')}`,
      button: !done && (
        <Button size="sm" variant="primary" icon={<ShieldCheck />} busy={!!walk} onClick={() => void allowAll()}>
          Allow all
        </Button>
      ),
    }),
    look: (done) => ({
      title: 'Your name and look',
      note: mine?.display_name ?? '',
      button: (
        <Button
          size="sm"
          variant={done ? 'secondary' : 'primary'}
          icon={<Pencil />}
          onClick={() => void editLook({ title: 'Your name and look', look, founder: true, save })}
        >
          Edit
        </Button>
      ),
    }),
  };
  return (
    <Section title={o.allDone ? 'All set' : `${o.doneCount} of ${o.total} done`} icon={<ListChecks size={16} />}>
      {o.items.map(({ id, done }) => {
        const row = rows[id](done);
        return (
          <div key={id} data-step={id}>
            <Line mark={<DoneMark done={done} />} title={row.title} note={row.note}>
              {row.button}
            </Line>
          </div>
        );
      })}
    </Section>
  );
}

export function OnboardingTab({ go }: { go: (s: Page) => void }) {
  const o = useOnboarding();
  const { owner, mine } = usePeople();
  const bring = () => {
    closeSettings();
    openOnboarding();
  };
  return (
    <SettingsPage
      keep="settings-onboarding"
      title="Onboarding"
      about="Everything to set up, in one place."
      action={
        o.hidden &&
        !o.allDone && (
          <Button icon={<Eye />} onClick={showChecklist}>
            Show in sidebar
          </Button>
        )
      }
    >
      <Items go={go} />
      <Section title="When you need it" icon={<Plus size={16} />}>
        {o.bringShown && (
          <Line mark={icon(<Download size={16} />)} title="Bring your setup" note="Skills, agents and rules from Claude Code or Codex">
            <Button size="sm" icon={<Download />} onClick={bring}>
              Import
            </Button>
          </Line>
        )}
        <Line
          mark={icon(<Smartphone size={16} />)}
          title="iPhone or another Mac"
          note="Answer from your phone, or run agents on a second Mac"
        >
          <Button size="sm" icon={<Plug />} onClick={() => void openPairSheet()}>
            Connect
          </Button>
        </Line>
        {owner && (
          <Line mark={icon(<Users size={16} />)} title="People" note="Work with others in the same team">
            <Button size="sm" icon={<UserPlus />} onClick={() => void openAddPerson({ named: !!mine?.handle })}>
              Invite
            </Button>
          </Line>
        )}
      </Section>
    </SettingsPage>
  );
}
