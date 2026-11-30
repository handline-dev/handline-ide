// What a web tab shows over its page while an agent uses it: the edge glow, where it acts or looks, and once the person's press
// paused it, Continue. Drawn in the page's marks layer, which takes no click; only Continue does.
import { useNameOf } from '@handline/app-data';
import { ArrowRight, MousePointer2 } from 'lucide-react';
import { useEffect, useState, useSyncExternalStore } from 'react';
import { shell } from '#src/shell.ts';
import { Button } from '#src/ui/Button.tsx';
import { toast } from '#src/ui/toast.tsx';
import { LOOK_MS, webAgents, type Look } from '#src/tools/webAgents.ts';

/** Acts that press: a pointer and its ring at the target's middle. Acts that type: the field outlined. Others: the target outlined. */
const PRESS = new Set(['click', 'drag', 'tap', 'upload', 'download']);

export function WebDrive({ tab }: { tab: string }) {
  const d = useSyncExternalStore(webAgents.subscribe, () => webAgents.get().tabs[tab]);
  const name = useNameOf()(d?.agent ?? '');
  const look = useFresh(d?.look ?? null);
  if (!d?.agent && !d?.held) return null;
  if (d.held) return <Paused tab={tab} name={name} />;
  return (
    <div
      className="absolute inset-0 border-2 border-accent"
      style={{ boxShadow: 'inset 0 0 28px color-mix(in oklab, var(--color-accent) 30%, transparent)' }}
    >
      {look?.box && <Mark look={look} box={look.box} name={name} />}
    </div>
  );
}

/** A look until LOOK_MS after it came. */
function useFresh(look: Look | null) {
  const [gone, setGone] = useState<Look | null>(null);
  useEffect(() => {
    if (!look) return;
    const t = setTimeout(() => setGone(look), Math.max(0, look.at + LOOK_MS - Date.now()));
    return () => clearTimeout(t);
  }, [look]);
  return look === gone ? null : look;
}

function Mark({ look, box, name }: { look: Look; box: NonNullable<Look['box']>; name: string }) {
  const press = PRESS.has(look.act);
  const typing = look.act === 'type' || look.act === 'select';
  const tag = <span className="rounded-sm bg-accent px-1 text-xs text-accent-fg">{name}</span>;
  const cx = box.x + box.width / 2;
  const cy = box.y + box.height / 2;
  return (
    <>
      {!press && (
        <div
          className="absolute rounded-md border-2 border-accent"
          style={{ left: box.x - 3, top: box.y - 3, width: box.width + 6, height: box.height + 6 }}
        />
      )}
      {press ? (
        <div className="absolute" style={{ left: cx, top: cy }}>
          <span className="absolute -top-2.5 -left-2.5 size-5 rounded-full border-2 border-accent" />
          <MousePointer2 size={18} className="fill-accent text-accent-fg" />
          <span className="absolute top-4 left-3">{tag}</span>
        </div>
      ) : (
        <div className="absolute" style={typing ? { left: box.x + box.width + 8, top: cy - 8 } : { left: box.x - 3, top: box.y - 24 }}>
          {tag}
        </div>
      )}
    </>
  );
}

function Paused({ tab, name }: { tab: string; name: string }) {
  const { busy, go } = useContinue(tab);
  return (
    <div className="pointer-events-auto absolute right-3 bottom-3 flex items-center gap-2 rounded-lg border border-border bg-bg py-1 pr-1 pl-3 text-sm">
      <span className="text-muted">{name} paused</span>
      <Button variant="primary" icon={<ArrowRight />} iconEnd size="sm" busy={busy} onClick={go}>
        Continue
      </Button>
    </div>
  );
}

/** Gives a paused tab back to its agent; a refusal is a toast and the page stays the person's. */
export function useContinue(tab: string) {
  const [busy, setBusy] = useState(false);
  const go = () => {
    const call = shell()?.webTabContinue;
    if (!call) return;
    setBusy(true);
    call({ tab })
      .then((r) => (r.ok ? webAgents.resumed(tab) : toast(r.message || 'Could not continue', { tone: 'warning' })))
      .catch(() => toast('Could not continue', { tone: 'warning' }))
      .finally(() => setBusy(false));
  };
  return { busy, go };
}
