// The daemon's notices about web tabs, each passed to what keeps that part of a tab.
import type { ShellWebTabNotice } from '@handline/app-core/shared';
import { shell } from '#src/shell.ts';
import { windowFocus } from '#src/theme.ts';
import { webAgents } from '#src/tools/webAgents.ts';
import { downloaded } from '#src/tools/webDownload.tsx';
import { hereFailed } from '#src/tools/webHere.ts';
import { barKeys, linkOpens, pagePresses } from '#src/tools/webLinks.ts';
import { webSizes } from '#src/tools/webSizes.ts';
import { toast } from '#src/ui/toast.tsx';

type Go = Extract<ShellWebTabNotice, { kind: 'webtab_go' }>;
type Move = Extract<ShellWebTabNotice, { kind: 'webtab_move' }>;

/** Takes the daemon's web tab notices and says the window serves web tabs; the shell's webview only. An agent's move of its page goes back to the page layer. */
export function serveAgents(page: { go: (n: Go) => void; move: (n: Move) => void }) {
  const sh = shell();
  if (!sh?.onWebTabNotice || !sh.webTabsReady) return;
  const off = sh.onWebTabNotice((n) => {
    if (n.kind === 'webtab_go') page.go(n);
    else if (n.kind === 'webtab_move') page.move(n);
    else if (n.kind === 'webtab_size') webSizes.agent(n.tab, n.size);
    else if (n.kind === 'webtab_download') downloaded(n);
    else if (n.kind === 'webtab_resume_failed') toast(n.message || 'Could not give the page back', { tone: 'warning' });
    else if (n.kind === 'webtab_here_failed') hereFailed.add(n.tab, n.message);
    else if (n.kind === 'webtab_open_link') linkOpens.emit(n.tab, n.url);
    else if (n.kind === 'webtab_key') barKeys.emit(n.tab, n.act);
    else if (n.kind === 'webtab_pressed') pagePresses.emit(n.tab);
    else if (n.kind === 'window_focus') windowFocus(n);
    else webAgents.apply(n);
  });
  void sh.webTabsReady().catch(() => undefined); // background bookkeeping the person did not ask for: no toast
  return off;
}
