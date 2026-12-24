// Settings > Data: where each thing the cluster keeps is held. One verdict line (the worst state), then one row per item: the tasks
// and chats, and each workspace. A row opens to where: each device holding the chats, or each folder of a workspace. A workspace with
// something wrong has Ask lead, which opens its lead's chat with the message written and not sent.
import { Box, Check, MessageSquare, Send, TriangleAlert } from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { useFillDraft, useRead, useWrite } from '@handline/app-data';
import { chatOf } from '#src/layout/kinds.tsx';
import { openOnScreen } from '#src/layout/openTab.tsx';
import { Button } from '#src/ui/Button.tsx';
import { useKeepPlace } from '#src/ui/Disclosure.tsx';
import { FoldChevron } from '#src/ui/FoldChevron.tsx';
import { Unfold } from '#src/ui/Grow.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { ChatsPanel, FoldersPanel } from '#src/settings/DataPanels.tsx';
import { NOTE, Pill } from '#src/settings/DataPill.tsx';
import { SettingsPage } from '#src/settings/SettingsPage.tsx';
import { askDraft, dataItems, useDataStatus, verdictOf, type Item, type Tone } from '#src/settings/data/dataStatus.ts';
import { useDevices } from '#src/settings/data/devices.ts';

/** A refused write has already put its reason on the page's error line (useWrite reports it): nothing more to do here. */
const refusedAlready = () => undefined;

function Verdict({ tone, words }: { tone: Tone; words: string }) {
  const Icon = tone === 'green' ? Check : TriangleAlert;
  return (
    <span className={`flex items-center gap-2 text-sm font-medium ${tone === 'green' ? 'text-success' : NOTE[tone]}`}>
      <Icon size={16} />
      {words}
    </span>
  );
}

function ItemRow({
  item,
  open,
  toggle,
  keep,
  ask,
  children,
}: {
  item: Item;
  open: boolean;
  toggle: () => void;
  keep: ReturnType<typeof useKeepPlace>;
  ask?: ReactNode;
  children: ReactNode;
}) {
  const Icon = item.kind === 'chats' ? MessageSquare : Box;
  const folds = item.kind === 'chats' || item.folders.length > 1;
  const face = (
    <>
      {folds ? <FoldChevron open={open} /> : <span className="w-3.5 shrink-0" />}
      <Icon size={16} className="shrink-0 text-muted" />
      <span className="w-44 shrink-0 truncate text-fg">{item.name}</span>
      <Pill tone={item.tone} copies={item.copies} />
      {item.note && <span className={`min-w-0 truncate text-xs ${NOTE[item.tone]}`}>{item.note}</span>}
    </>
  );
  const row = 'flex min-h-11 min-w-0 flex-1 items-center gap-2 text-left text-sm';
  return (
    <div className="border-b border-border last:border-b-0">
      <div className={`flex items-center gap-2 pr-4 pl-4 ${open ? 'bg-surface' : ''}`}>
        {folds ? (
          <button
            {...keep}
            type="button"
            aria-expanded={open}
            onClick={toggle}
            className={`${row} outline-none focus-visible:ring-2 focus-visible:ring-accent`}
          >
            {face}
          </button>
        ) : (
          <div className={row}>{face}</div>
        )}
        {ask}
      </div>
      {folds && <Unfold open={open}>{children}</Unfold>}
    </div>
  );
}

export function DataTab() {
  const { status, loading, error, retry } = useDataStatus();
  const devices = useDevices();
  const workspaces = useRead('workspaces.list', {}).data?.workspaces ?? [];
  const keepCopy = useWrite('data.keep_copy');
  const fill = useFillDraft();
  const [open, setOpen] = useState('');
  const keepPlace = useKeepPlace(open);
  const nameOf = (node: string) => devices.rows.find((r) => r.node?.id === node)?.name ?? node;
  const workspaceName = (key: string) => workspaces.find((w) => w.key === key)?.name ?? key;
  const items = status ? dataItems(status, nameOf, workspaceName) : [];
  const { tone, words } = verdictOf(items);
  const askLead = (item: Extract<Item, { kind: 'workspace' }>) => {
    const lead = workspaces.find((w) => w.key === item.key)?.lead;
    if (!lead) return;
    const draft = askDraft(item, nameOf(item.node));
    fill(lead, draft);
    openOnScreen(chatOf(lead));
  };
  return (
    <SettingsPage keep="settings-data" title="Data">
      {loading && <ListLoading rows={4} label="Loading data" />}
      {error && <LoadFailed what="Data" retry={retry} />}
      {status && (
        <>
          <div className="-mt-2 flex min-h-8 items-center">
            <Verdict tone={tone} words={words} />
          </div>
          <div className="flex flex-col overflow-hidden rounded-xl border border-border bg-bg">
            {items.map((item) => (
              <ItemRow
                key={item.key}
                item={item}
                keep={keepPlace}
                open={open === item.key}
                toggle={() => setOpen(open === item.key ? '' : item.key)}
                ask={
                  item.kind === 'workspace' &&
                  item.tone !== 'green' &&
                  workspaces.find((w) => w.key === item.key)?.lead && (
                    <Button size="sm" icon={<Send />} onClick={() => askLead(item)}>
                      Ask lead
                    </Button>
                  )
                }
              >
                {item.kind === 'chats' ? (
                  <ChatsPanel
                    item={item}
                    rows={devices.rows}
                    nameOf={nameOf}
                    keep={(copy) => void keepCopy.mutateAsync(copy).catch(refusedAlready)}
                  />
                ) : (
                  <FoldersPanel folders={item.folders} />
                )}
              </ItemRow>
            ))}
          </div>
        </>
      )}
    </SettingsPage>
  );
}
