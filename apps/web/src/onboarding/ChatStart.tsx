// Someone on their own with no team yet: the first thing shown. Their recent Claude Code and Codex chats across every folder, one picked;
// "Build a team from this chat" makes the workspace in that chat's folder and its lead takes the chat over (FirstChat.tsx). "pick a
// folder" leads to the folder pane (FolderStart.tsx); with no chats at all that pane is shown directly.
import { useFirstChat, useRecentChats } from '@handline/app-data';
import { ArrowRight } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { baseName } from '#src/format/path.ts';
import { freeName } from '#src/newTeam.ts';
import { workspaceNameOf } from '#src/onboarding/firstTask.ts';
import { StepHead } from '#src/onboarding/FirstRun.tsx';
import { FolderStart } from '#src/onboarding/FolderStart.tsx';
import { vendorOf } from '#src/onboarding/vendors.tsx';
import { Ago } from '#src/ui/Ago.tsx';
import { Button } from '#src/ui/Button.tsx';
import { Spinner } from '#src/ui/Loading.tsx';
import { ScrollFade } from '#src/ui/ScrollFade.tsx';
import { ToolLogo } from '#src/ui/ToolLogo.tsx';
import { useTakenNames } from '#src/workspace/NameStep.tsx';

export function FirstPane({ onLater }: { onLater?: () => void }) {
  const recent = useRecentChats();
  const [folders, setFolders] = useState(false);
  if (recent.pending) return <Waiting />;
  if (folders || !recent.chats.length) return <FolderStart onLater={onLater} />;
  return <ChatPick recent={recent} onFolders={() => setFolders(true)} />;
}

function Waiting() {
  return (
    <div className="m-auto">
      <Spinner size={16} className="text-muted" />
    </div>
  );
}

function ChatPick({ recent, onFolders }: { recent: ReturnType<typeof useRecentChats>; onFolders: () => void }) {
  const { chats } = recent;
  const [picked, setPicked] = useState<string>();
  const at = chats.find((c) => c.id === picked) ?? chats[0];
  const first = useFirstChat();
  const taken = useTakenNames();
  const build = () => {
    if (!at) return;
    const base = workspaceNameOf(baseName(at.folder));
    const name = freeName(base, taken);
    first.start({ chat: at.id, folder: at.folder, name });
  };
  return (
    <div className="m-auto flex w-full max-w-md flex-col items-center gap-4 overflow-y-auto px-6 py-8">
      {/* eslint-disable-next-line handline/copy -- the founder-approved words */}
      <StepHead title="What will your team work on?" line="Your recent Claude Code and Codex chats" />
      <ScrollFade className="scrollbar-auto max-h-96 w-full">
        <div role="radiogroup" aria-label="Chat" className="flex flex-col gap-2">
          {chats.map((c) => (
            <button
              key={c.id}
              type="button"
              role="radio"
              aria-checked={c.id === at?.id}
              onClick={() => setPicked(c.id)}
              className={`flex h-11 w-full shrink-0 items-center gap-3 rounded-md border px-3 text-left text-sm outline-none focus-visible:ring-2 focus-visible:ring-accent ${
                c.id === at?.id ? 'border-accent' : 'border-border hover:border-muted'
              }`}
            >
              <span title={vendorOf(c.tool).name} className="shrink-0">
                <ToolLogo tool={c.tool} size={16} brand />
              </span>
              <span className="min-w-0 flex-1 truncate">{c.title}</span>
              <span className="shrink-0 text-xs text-muted">
                {baseName(c.folder)} · <Ago at={c.last} />
              </span>
            </button>
          ))}
          {recent.more && <Sentinel onSeen={recent.next} loading={recent.loadingMore} />}
        </div>
      </ScrollFade>
      <Button variant="primary" size="lg" icon={<ArrowRight />} iconEnd className="w-full" busy={!!first.pick} onClick={build}>
        Build a team from this chat
      </Button>
      <p className="text-sm text-muted">
        or{' '}
        <button type="button" onClick={onFolders} className="hover:text-fg">
          pick a folder
        </button>
      </p>
    </div>
  );
}

/** The end of the list: asks for the next page once it scrolls into view, and says so while it loads. */
function Sentinel({ onSeen, loading }: { onSeen: () => void; loading: boolean }) {
  const el = useRef<HTMLDivElement>(null);
  const seen = useRef(onSeen);
  useEffect(() => void (seen.current = onSeen));
  useEffect(() => {
    const node = el.current;
    if (!node) return;
    const io = new IntersectionObserver((entries) => entries.some((e) => e.isIntersecting) && seen.current());
    io.observe(node);
    return () => io.disconnect();
  }, [loading]);
  return (
    <div ref={el} className="flex h-6 items-center justify-center gap-2 text-xs text-muted">
      <Spinner size={12} />
      Loading more chats
    </div>
  );
}
