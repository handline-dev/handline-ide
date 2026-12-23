// The browser's xterm: the Terminal, its fit addon and web links, themed from the tokens. Everything else is in core.ts.
import { bytesText, letterOf } from '@handline/app-core/shared';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';
import { font } from '@handline/tokens';
import { DEFAULT_FONT, isEscapeChord, type CreateTerm } from '#src/terminal/core.ts';
import { traceResize } from '#src/terminal/trace.ts';
import '@xterm/xterm/css/xterm.css';

/** Opens a link only after the person has seen where it really goes. Only http(s) is ever offered. */
export function openLink(event: Event, uri: string, confirmFn: (m: string) => boolean = confirm): void {
  let url: URL;
  try {
    url = new URL(uri);
  } catch {
    return;
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return;
  if (!confirmFn(`Open ${url.href}?`)) return;
  window.open(url.href, '_blank', 'noopener,noreferrer');
  event.preventDefault();
}

/** OSC 8 hyperlinks go through the same check as matched URLs; xterm's own fallback would open any scheme. */
export const linkHandler = { activate: (event: MouseEvent, uri: string) => openLink(event, uri) };

/** A paste bigger than this asks first: one stray Cmd+V should not type a whole file into an agent. */
export const PASTE_ASK_BYTES = 4096;

/** Ctrl/Cmd+C copies when text is selected and goes no further; without a selection the key is left alone (Ctrl+C is then the interrupt). */
export function copyKey(
  term: { hasSelection(): boolean; getSelection(): string },
  write: (text: string) => unknown = (t) => navigator.clipboard.writeText(t),
) {
  return (e: Pick<KeyboardEvent, 'type' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey' | 'key'> & { code?: string }): boolean => {
    const chord = (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey;
    const copy = e.type === 'keydown' && chord && letterOf(e) === 'c';
    if (!copy || !term.hasSelection()) return true;
    void Promise.resolve(write(term.getSelection())).catch(() => {}); // a refused clipboard write loses the copy, never the key
    return false;
  };
}

/** Holds a paste over PASTE_ASK_BYTES until the person confirms; `paste` is xterm's own, so bracketed paste is kept. A small paste is left to xterm. */
export function pasteGuard(paste: (text: string) => void, confirmFn: (m: string) => boolean = confirm) {
  return (e: { clipboardData: { getData(type: string): string } | null; preventDefault(): void; stopPropagation(): void }): void => {
    const text = e.clipboardData?.getData('text') ?? '';
    const bytes = new TextEncoder().encode(text).length;
    if (bytes <= PASTE_ASK_BYTES) return;
    e.preventDefault();
    e.stopPropagation();
    if (confirmFn(`Paste ${bytesText(bytes)} into the terminal?`)) paste(text);
  };
}

export const createXterm: CreateTerm = (host) => {
  // The page's terminal colours (styles.css), read again when its theme class changes, so the pane and its frame stay one colour.
  const theme = () => {
    const css = getComputedStyle(host);
    return { background: css.getPropertyValue('--term-bg').trim(), foreground: css.getPropertyValue('--term-ink').trim() };
  };
  const term = new Terminal({
    scrollback: 5000,
    fontFamily: font.mono,
    fontSize: DEFAULT_FONT,
    cursorBlink: false,
    allowProposedApi: true,
    linkHandler,
    theme: theme(),
  });
  const fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new WebLinksAddon(openLink));
  term.open(host);
  const copy = copyKey(term);
  term.attachCustomKeyEventHandler((e) => !isEscapeChord(e) && copy(e)); // the escape chord is the app's
  const themed = new MutationObserver(() => (term.options.theme = theme()));
  themed.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
  host.addEventListener(
    'paste',
    pasteGuard((t) => term.paste(t)),
    { capture: true },
  ); // before xterm's own listener on its textarea
  return {
    term,
    propose: () => fit.proposeDimensions() ?? null,
    onFit: (fn) => {
      let last = '';
      return term.onRender(() => {
        const p = fit.proposeDimensions();
        const now = p ? `${p.cols}x${p.rows}` : '';
        if (p && now !== last) {
          traceResize('fit', `${now}`);
          fn();
        }
        last = now;
      });
    },
    onCursor: (fn) => term.onRender(() => fn(term.buffer.active.cursorY, term.rows)),
    setFontSize: (px) => {
      if (term.options.fontSize !== px) traceResize('font', `${term.options.fontSize} -> ${px}`);
      term.options.fontSize = px;
    },
    mark: (label) => {
      const marker = term.registerMarker(0);
      const tick = marker && term.registerDecoration({ marker, x: 0, width: 1 });
      tick?.onRender((el) => {
        el.classList.add('daemon-tick', 'opacity-60');
        el.title = label; // text only: the label comes from the stream's notices
      });
    },
    focus: () => term.focus(),
    blur: () => term.blur(),
    dispose: () => {
      themed.disconnect();
      term.dispose();
    },
  };
};
