// Runs in the sandboxed window before the page: the only thing the page gets from the shell is window.handline, which hands it the device
// token the shell paired for it (in memory only: the page's storage is a file agent sessions can read).
import { contextBridge, ipcRenderer, sharedTexture, webFrame, webUtils } from 'electron';
import { makeApi } from '#src/api.ts';
import { CHANNELS } from '#src/bridge.ts';
import type { Grant } from '#src/grant.ts';
import { pagePort } from '#src/page-port/page.ts';
import { dropTokens } from '#src/page-tokens.ts';
import { COMPOSING, keepTyping } from '#src/web-focus.ts';
import { canvasesOf, drawFrames } from '#src/web-paint/page.ts';

// Made first, so nothing the shell sends is missed: every message from the shell comes on it (page-port/main.ts).
const port = pagePort(ipcRenderer);
keepTyping(window, (composing) => ipcRenderer.send(COMPOSING, composing));
drawFrames(sharedTexture, (tab) => canvasesOf(document, tab));

let given: Grant | null = null;
try {
  given = ipcRenderer.sendSync(CHANNELS.token) as Grant | null;
} catch {
  /* no token: the page says it could not connect */
}
contextBridge.exposeInMainWorld('handline', {
  ...makeApi(
    {
      invoke: (channel, arg) => ipcRenderer.invoke(channel, arg),
      on: port.on,
      send: (channel, ...args) => ipcRenderer.send(channel, ...args),
    },
    { zoom: () => webFrame.getZoomFactor(), token: given?.token ?? null, pathOf: (f) => webUtils.getPathForFile(f as File) },
  ),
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
port.on(CHANNELS.deviceToken, (_e, t, why) => {
  if (typeof t !== 'string') return;
  localStorage.setItem('shell:token-pending', ''); // the shell has spoken: a reload does not wait again
  localStorage.setItem('shell:pair-failure', t ? '' : typeof why === 'string' ? why : '');
});
