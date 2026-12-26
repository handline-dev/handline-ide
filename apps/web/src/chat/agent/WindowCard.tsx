// While an agent controls a Mac app's window: its small live view in the chat, the glow of the agent screen tab on its edge, one line under
// it with what the agent does and Open large and Stop. With the large tab open it folds to one line; once stopped its last picture stays dimmed.
import { useNameOf, useScreen } from '@handline/app-data';
import { Check, Maximize2, Square } from 'lucide-react';
import { screenName } from '#src/chat/agent/ScreenJump.tsx';
import { useOpenable } from '#src/layout/openable.tsx';
import { pickScreen } from '#src/tools/screenPick.ts';
import { useScreenOpen } from '#src/tools/screenOpen.ts';
import { ScreenMarks } from '#src/tools/ScreenMarks.tsx';
import { useScreens } from '#src/tools/ScreenTab.tsx';
import { useStopUse } from '#src/tools/useStopUse.ts';
import { actWord } from '#src/ui/AgentHold.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { IconButton } from '#src/ui/IconButton.tsx';
import { useAgents } from '@handline/app-data';

const WIDE = 320; // the small view's largest width, px

/** At the end of the agent's chat while it controls a window, null otherwise. */
export function WindowCard({ agent }: { agent: string }) {
  const screen = (useAgents().data?.agents.find((a) => a.key === agent)?.screens ?? []).find((s) => s.source === 'window');
  const live = useScreens(agent).some((s) => s.source === 'window' && s.in_use);
  if (!screen || !(live || screen.stopped)) return null;
  return <Card agent={agent} title={screenName(screen)} ended={screen.stopped} />;
}

function Card({ agent, title, ended }: { agent: string; title: string; ended?: string }) {
  const { frame, action } = useScreen(agent, 'window');
  const stopUse = useStopUse(agent, 'window');
  const tab = useOpenable('screen', { focus: () => pickScreen(agent, 'window') });
  const beside = useScreenOpen(agent) && !ended;
  const name = useNameOf()(agent);
  const scale = frame ? Math.min(WIDE / frame.width, 1) : 1;
  const act = actWord(action?.kind);
  return (
    <div className="flex min-w-0 flex-col gap-1.5 pb-3 text-xs">
      {!beside && (
        <>
          <span className="truncate font-medium text-fg">Control {title}</span>
          {frame && (
            <span
              className="relative block overflow-hidden rounded-md border border-border"
              style={{ width: frame.width * scale, height: frame.height * scale }}
            >
              <img
                alt=""
                draggable={false}
                src={`data:image/jpeg;base64,${frame.data}`}
                className={`size-full select-none ${ended ? 'opacity-50' : ''}`}
              />
              {!ended && <ScreenMarks action={action} fit={{ scale, left: 0, top: 0 }} />}
              <span aria-hidden className="hold-edge" data-off={ended ? '' : undefined} />
            </span>
          )}
        </>
      )}
      <div className="flex min-w-0 items-center gap-2 text-muted">
        {ended ? (
          <>
            <Square size={11} aria-hidden fill="currentColor" />
            <span className="min-w-0 truncate">
              Stopped by you · <Ago at={ended} />
            </span>
          </>
        ) : (
          <>
            <Check size={12} aria-hidden className="shrink-0 text-success-text" />
            <span className="min-w-0 truncate">{`Allowed until Stop · ${act}${beside ? ' beside' : ''}`}</span>
            <span className="ml-auto flex shrink-0 items-center gap-1">
              {!beside && (
                <IconButton label="Open large" {...tab}>
                  <Maximize2 size={14} />
                </IconButton>
              )}
              <button
                type="button"
                aria-label={`Stop ${name}`}
                disabled={stopUse.stopped}
                onClick={stopUse.stop}
                className="flex h-6 items-center gap-1 rounded-md px-1.5 text-fg hover:bg-hover"
              >
                <Square size={10} fill="currentColor" aria-hidden />
                Stop
              </button>
            </span>
          </>
        )}
      </div>
    </div>
  );
}
