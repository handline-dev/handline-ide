// The Team templates picker: search the shipped teams, read one, and use it. `openTeamTemplates` opens it from anywhere.
import { Dialog } from '@base-ui/react/dialog';
import { useRead } from '@handline/app-data';
import { useKept } from '@handline/app-react';
import { Search, Sparkles, Users, X } from 'lucide-react';
import { useState } from 'react';
import { TeamList } from '#src/teams/TeamList.tsx';
import { TeamPane } from '#src/teams/TeamPane.tsx';
import { matchTeams } from '#src/teams/templateSearch.ts';
import { Button, useAction } from '#src/ui/Button.tsx';
import { Input } from '#src/ui/Field.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { LoadFailed } from '#src/ui/LoadFailed.tsx';
import { ListLoading } from '#src/ui/Loading.tsx';
import { modalText, openModal } from '#src/ui/modal.tsx';
import { DialogPopup } from '#src/ui/Scrim.tsx';

/** Opens the picker; `onUse` takes the chosen team's key and the dialog closes when it finishes. Resolves with the key, or undefined when closed. */
export function openTeamTemplates({ onUse, suggested }: { onUse: (team: string) => Promise<unknown>; suggested?: Suggested }) {
  return openModal<string>((close) => <TeamTemplates onUse={onUse} suggested={suggested} close={close} />);
}

/** The template team.suggest names for the workspace, with its one-line why: it opens picked, the line above the list. */
export interface Suggested {
  template: string;
  why: string;
}

function TeamTemplates({
  onUse,
  suggested,
  close,
}: {
  onUse: (team: string) => Promise<unknown>;
  suggested?: Suggested;
  close: (team?: string) => void;
}) {
  const templates = useRead('team.templates', {});
  const [query, setQuery] = useKept('team-templates:search', '');
  const [picked, setPicked] = useState<string | null>(suggested?.template ?? null);
  const use = useAction();
  const teams = templates.data ? matchTeams(templates.data, query) : [];
  const shown = teams.find((team) => team.key === picked) ?? teams[0] ?? null;
  return (
    <DialogPopup className="flex h-190 max-h-full w-240 max-w-full flex-col rounded-md border border-border bg-bg text-fg shadow-popover outline-none transition duration-150 data-[ending-style]:scale-95 data-[ending-style]:opacity-0 data-[starting-style]:scale-95 data-[starting-style]:opacity-0">
      <div className="flex items-center gap-3 px-4 pt-4 pb-3">
        <Dialog.Title className="text-base font-semibold">Team templates</Dialog.Title>
        <label className="relative flex-1">
          <Search size={14} className="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-muted" aria-hidden />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search: web, iPhone, marketing, designer…"
            aria-label="Search team templates"
            className="h-8 pl-8"
          />
        </label>
        <IconButton label={modalText.close} onClick={() => close()}>
          <X size={16} />
        </IconButton>
      </div>
      {suggested && (
        <p className="flex items-center gap-1.5 px-4 pb-2 text-xs text-muted">
          <Sparkles size={12} aria-hidden className="shrink-0" />
          <span className="min-w-0 truncate">Suggested from your work: {suggested.why}</span>
        </p>
      )}
      <div className="flex min-h-0 flex-1 border-t border-border">
        {templates.isPending ? (
          <ListLoading />
        ) : templates.isError ? (
          <LoadFailed what="Team templates" retry={templates.refetch} busy={templates.isFetching} className="p-4" />
        ) : (
          <>
            <div className="scrollbar-auto w-72 shrink-0 overflow-y-auto border-r border-border p-2">
              <TeamList teams={teams} selected={shown?.key ?? null} onSelect={setPicked} />
            </div>
            {shown && <TeamPane key={shown.key} team={shown} />}
          </>
        )}
      </div>
      <div className="flex justify-end border-t border-border p-4">
        <Button
          variant="primary"
          icon={<Users />}
          busy={use.busy}
          disabled={!shown}
          onClick={() => shown && void use.go(() => onUse(shown.key)).then((ok) => ok && close(shown.key))}
        >
          Use this team
        </Button>
      </div>
    </DialogPopup>
  );
}
