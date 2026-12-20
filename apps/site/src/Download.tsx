import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { ChevronIcon, ClaudeMark, CodexMark, DownloadIcon } from '#src/icons.tsx';
import { releasesPage, useRelease } from '#src/release.ts';

/** Download for Mac (Apple silicon), with a chevron beside it that lists both Mac files. Secondary is the outlined one, without the
 * version line, for beside a page's main button. */
export function Download({ look = 'primary' }: { look?: 'primary' | 'secondary' }) {
  const release = useRelease();
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('pointerdown', away);
    wrap.current?.querySelector<HTMLAnchorElement>('[role=menuitem]')?.focus();
    return () => document.removeEventListener('pointerdown', away);
  }, [open]);

  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && open) {
      setOpen(false);
      toggle.current?.focus();
      return;
    }
    if (!open || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp')) return;
    e.preventDefault();
    const items = [...(wrap.current?.querySelectorAll<HTMLAnchorElement>('[role=menuitem]') ?? [])];
    const at = items.indexOf(document.activeElement as HTMLAnchorElement);
    const step = e.key === 'ArrowDown' ? 1 : -1;
    items[(at + step + items.length) % items.length]?.focus();
  };

  return (
    <div className={`download ${look}`}>
      <div className="split" ref={wrap} onKeyDown={onKey}>
        <a className="split-main" href={release.arm64}>
          <DownloadIcon />
          Download for Mac
        </a>
        <button
          ref={toggle}
          type="button"
          className="split-more"
          aria-label="Choose Mac chip"
          aria-haspopup="menu"
          aria-expanded={open}
          aria-controls={menuId}
          onClick={() => setOpen((o) => !o)}
        >
          <ChevronIcon />
        </button>
        {open && (
          <div className="menu" id={menuId} role="menu">
            <a role="menuitem" href={release.arm64} onClick={() => setOpen(false)}>
              <span>Apple silicon</span>
              <span className="menu-hint">M1 and later</span>
            </a>
            <a role="menuitem" href={release.x64} onClick={() => setOpen(false)}>
              <span>Intel</span>
              <span className="menu-hint">Older Macs</span>
            </a>
          </div>
        )}
      </div>
      {look === 'primary' && (
        <span className="note">
          {release.version && (
            <>
              <a href={releasesPage}>{release.version}</a> ·{' '}
            </>
          )}
          Apple silicon and Intel
        </span>
      )}
      {look === 'primary' && (
        <>
          <span className="works">
            Works with
            <span className="tool">
              <ClaudeMark />
              Claude Code
            </span>
            <span className="tool">
              <CodexMark />
              Codex
            </span>
            on your own plan
          </span>
          <a className="after" href="/start">
            What happens after the download →
          </a>
        </>
      )}
    </div>
  );
}
