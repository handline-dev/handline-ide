// Runs in the sandboxed window before the page: the only thing the page gets from the shell is window.handline, which hands it the device
// token the shell paired for it (in memory only: the page's storage is a file agent sessions can read).
import { contextBridge, ipcRenderer, webFrame } from 'electron';
import { makeApi } from '#src/api.ts';
import { CHANNELS } from '#src/bridge.ts';
import type { Grant } from '#src/grant.ts';
import { dropTokens } from '#src/page-tokens.ts';
import { COMPOSING, keepTyping } from '#src/web-focus.ts';

keepTyping(window, (composing) => ipcRenderer.send(COMPOSING, composing));

let given: Grant | null = null;
try {
  given = ipcRenderer.sendSync(CHANNELS.token) as Grant | null;
} catch {
  /* no token: the page says it could not connect */
}
contextBridge.exposeInMainWorld('handline', {
  ...makeApi(ipcRenderer, { zoom: () => webFrame.getZoomFactor(), token: given?.token ?? null }),
});
try {
  dropTokens(localStorage);
  // The one host the page may reach over plain ws besides loopback: this machine's own Tailscale address.
  localStorage.setItem('shell:own-host', given?.ownHost ?? '');
  localStorage.setItem('shell:daemon-failure', given?.failure ?? '');
  localStorage.setItem('shell:token-pending', given?.pending ? '1' : '');
  localStorage.setItem('shell:pair-failure', given?.pairFailure ?? '');
} catch {
  /* blocked storage: the page runs without it */
}
ipcRenderer.on(CHANNELS.deviceToken, (_e, t, why) => {
  if (typeof t !== 'string') return;
  localStorage.setItem('shell:token-pending', ''); // the shell has spoken: a reload does not wait again
  localStorage.setItem('shell:pair-failure', t ? '' : typeof why === 'string' ? why : '');
});
