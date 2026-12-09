// A watched web tab's page notes the passkey and security key requests (WebAuthn) it waits on: a web tab leaves one pending forever, and
// nobody watching from another device can give it one, so the daemon tells them (webtab.passkey). The page script and the binding it
// calls are the daemon's own for an agent's browser (go/internal/browser/passkey.go), which hl browser reads.
import { leases as appLeases, type DebugLeases, type Lease } from '#src/debug-lease.ts';
import type { EndpointPage } from '#src/web-endpoint.ts';

export const PASSKEY_BINDING = 'hlPasskeyNote';

/** Counts the page's passkey requests that have not settled, calls the binding at each change, and says whether it waits on one. A
 * passkey offered in a sign-in field's suggestions (mediation conditional) waits on nobody and is not counted. */
export const PASSKEY_SCRIPT = `(() => {
	let s = window[Symbol.for("hlPasskey")];
	if (!s) {
		s = window[Symbol.for("hlPasskey")] = {pending: 0};
		const tell = () => { const f = window.${PASSKEY_BINDING}; if (typeof f === "function") f(String(s.pending > 0)); };
		const c = navigator.credentials;
		for (const m of ["get", "create"]) {
			const own = c && c[m];
			if (typeof own !== "function") continue;
			c[m] = function (opts) {
				const p = own.apply(this, arguments);
				if (!opts || !opts.publicKey || opts.mediation === "conditional") return p;
				s.pending++;
				tell();
				const done = () => { s.pending = Math.max(0, s.pending - 1); tell(); };
				p.then(done, done);
				return p;
			};
		}
		addEventListener("pagehide", () => { s.pending = 0; tell(); });
		tell();
	}
	return s.pending > 0;
})()`;

type OnMessage = (...message: [event: unknown, method: string, params: unknown, sessionId?: string]) => void;
/** The part of a page (Electron's WebContents) the follow uses: its debugger, shared with the agent's endpoint through a lease. */
export type PasskeyPage = Pick<EndpointPage, 'debugger'>;

/** Follows the page's passkey requests until the stop it answers: pending is told the state at the start and at each change, and false
 * at the stop when it was waiting. A page whose debugger is not to be had (its developer tools are open) is followed without it. */
export function followPasskeys(
  page: PasskeyPage & { isDestroyed(): boolean },
  pending: (p: boolean) => void,
  leases: DebugLeases = appLeases,
): () => void {
  let lease: Lease;
  try {
    lease = leases.take(page);
  } catch {
    return () => undefined;
  }
  let last: boolean | undefined;
  let stopped = false;
  const tell = (p: boolean) => {
    if (stopped || p === last) return;
    last = p;
    pending(p);
  };
  const onMessage: OnMessage = (...[, method, params, sessionId]) => {
    if (sessionId) return;
    const p = params as { name?: string; payload?: string; frame?: { parentId?: string } };
    if (method === 'Runtime.bindingCalled' && p.name === PASSKEY_BINDING) tell(p.payload === 'true');
    else if (method === 'Page.frameNavigated' && !p.frame?.parentId) tell(false); // the next document says when it waits
  };
  const dbg = page.debugger;
  const onDetach = () => tell(false); // its developer tools took the page: nothing more is heard of it
  dbg.on('message', onMessage);
  dbg.on('detach', onDetach);
  void (async () => {
    await dbg.sendCommand('Page.enable');
    await dbg.sendCommand('Runtime.addBinding', { name: PASSKEY_BINDING });
    await dbg.sendCommand('Page.addScriptToEvaluateOnNewDocument', { source: PASSKEY_SCRIPT });
    const r = (await dbg.sendCommand('Runtime.evaluate', { expression: PASSKEY_SCRIPT, returnByValue: true })) as {
      result?: { value?: unknown };
    };
    tell(r.result?.value === true);
  })().catch(() => undefined);
  return () => {
    if (stopped) return;
    const was = last;
    stopped = true;
    if (!page.isDestroyed()) {
      dbg.removeListener('message', onMessage);
      dbg.removeListener('detach', onDetach);
    }
    lease.give();
    if (was) pending(false);
  };
}
