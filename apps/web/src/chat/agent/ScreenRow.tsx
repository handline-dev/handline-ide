// While the agent uses a screen (its browser, a simulator), a live view of it over the message box: small, cropped to the screen's own
// ratio; a press or the enlarge button makes it the chat's width. Watch only: taking it over is the Agent screen tab's.
import { useState } from 'react';
import { useScreen } from '@handline/app-data';
import type { AgentScreen } from '@handline/client';
import { KeyRound, Maximize2, Minimize2, SquareArrowOutUpRight } from 'lucide-react';
import { useOpenable } from '#src/layout/openable.tsx';
import { usePersisted } from '#src/persist/kv.ts';
import { screenName } from '#src/chat/agent/ScreenJump.tsx';
import { pickScreen } from '#src/tools/screenPick.ts';
import { ScreenFrameView } from '#src/tools/ScreenFrameView.tsx';
import { ScreenMarks } from '#src/tools/ScreenMarks.tsx';
import { actWord, AgentHold } from '#src/ui/AgentHold.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { Button } from '#src/ui/Button.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useScreens } from '#src/tools/ScreenTab.tsx';

const SMALL = false;
const THUMB = 144; // the small picture's largest width and height, px
const THUMB_HIGH = 96;

/** The screen the agent uses now, null when none is in use. */
export function useLiveScreen(agent: string): AgentScreen | null {
  return useScreens(agent).find((s) => s.in_use) ?? null;
}

export function ScreenRow({ agent, screen }: { agent: string; screen: AgentScreen }) {
  const [big, setBig] = usePersisted('chat/screen-enlarged', SMALL);
  const watched = useScreen(agent, screen.source);
  const tab = useOpenable('screen', { focus: () => pickScreen(agent, screen.source) });
  const { frame, action } = watched;
  const act = actWord(action?.kind);
  const since = useActedAt(action?.n);
  const login = screen.needs === 'login';
  const head = (
    <div className="flex min-w-0 flex-1 flex-col">
      <span className="truncate text-sm">{screenName(screen)}</span>
      <span className={`flex items-center gap-1 truncate text-xs ${login ? 'font-medium text-warning-text' : 'text-muted'}`}>
        {login && <KeyRound size={12} aria-hidden />}
        {/* eslint-disable-next-line handline/copy -- the owner-approved words */}
        {login ? 'Needs you: log in' : act}
        {!login && since && ' · '}
        {!login && since && <Ago at={since} />}
      </span>
    </div>
  );
  const buttons = (
    <span className="flex shrink-0 items-center gap-1">
      {login && (
        <Button size="sm" variant="secondary" icon={<SquareArrowOutUpRight />} {...tab}>
          Open
        </Button>
      )}
      <IconButton label={big ? 'Shrink' : 'Enlarge'} onClick={() => setBig(!big)}>
        {big ? <Minimize2 size={14} /> : <Maximize2 size={14} />}
      </IconButton>
      <IconButton label="Open in the Agent screen tab" {...tab}>
        <SquareArrowOutUpRight size={14} />
      </IconButton>
    </span>
  );
  if (big)
    return (
      <div className="flex flex-col gap-1.5">
        <div className="flex items-center gap-2">
          {head}
          {buttons}
        </div>
        <div
          className="relative flex max-h-96 w-full overflow-hidden rounded-md border border-border"
          style={
            frame ? { aspectRatio: `${frame.width} / ${frame.height}`, maxWidth: (frame.width / frame.height) * 384 } : { height: 160 }
          }
        >
          <ScreenFrameView
            agent={agent}
            source={screen.source}
            watched={watched}
            holds={false}
            take={() => Promise.resolve()}
            watchOnly
            hold={<AgentHold agent={agent} holder={{ kind: 'agent' }} act={actWord(action?.kind)} />}
          />
        </div>
      </div>
    );
  const scale = frame ? Math.min(THUMB / frame.width, THUMB_HIGH / frame.height) : 1;
  return (
    <div className="flex items-center gap-3">
      <button
        type="button"
        aria-label="Enlarge"
        onClick={() => setBig(true)}
        className="relative shrink-0 overflow-hidden rounded-md border border-border bg-surface"
        style={{ width: frame ? frame.width * scale : THUMB, height: frame ? frame.height * scale : 90 }}
      >
        {frame && (
          <>
            <img alt="" draggable={false} src={`data:image/jpeg;base64,${frame.data}`} className="size-full select-none" />
            <ScreenMarks action={action} fit={{ scale, left: 0, top: 0 }} />
          </>
        )}
      </button>
      {head}
      {buttons}
    </div>
  );
}

/** When the agent's latest act (number `n`) came in, null before any. */
function useActedAt(n: number | undefined) {
  const [seen, setSeen] = useState<{ n: number; at: string } | null>(null);
  if (n !== undefined && n !== seen?.n) setSeen({ n, at: new Date().toISOString() });
  return seen?.at ?? null;
}
