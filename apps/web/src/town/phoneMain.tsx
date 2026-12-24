// The phone's Town page, built apart from the app (vite.phone.config.ts) into one html file the phone app loads in a web view. The host
// sends the daemon's reads (phoneScene.ts) and says when the page is out of sight; a tap on a person goes back as that person's key.
import '#src/styles.css';
import { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import OfficeWorker from '#src/town/office.worker.ts?worker&inline';
import { workerFrom } from '#src/town/office.ts';
import townPictures from 'virtual:town-assets';
import { PhoneOffice } from '#src/town/PhoneOffice.tsx';
import { heardOf, type Scene, type ToHost } from '#src/town/phoneScene.ts';

workerFrom(() => new OfficeWorker());

// Town's pictures are in the page: one asked for by its path (town/agents/..., whatever the page's base) is given as its data, whether a
// script loads it or the page's own markup draws it.
const pictureOf = (url: string) => townPictures[/town\/.*$/.exec(url)?.[0] ?? ''] ?? url;
const own = Object.getOwnPropertyDescriptor(HTMLImageElement.prototype, 'src');
if (own?.set) {
  const set = own.set;
  Object.defineProperty(HTMLImageElement.prototype, 'src', {
    ...own,
    set(url: string) {
      set.call(this, pictureOf(url));
    },
  });
}
const isHref = (name: string) => /(^|:)href$/.test(name);
const setPlain = SVGImageElement.prototype.setAttribute;
SVGImageElement.prototype.setAttribute = function (name: string, value: string) {
  setPlain.call(this, name, isHref(name) ? pictureOf(value) : value);
};
const setSpaced = SVGImageElement.prototype.setAttributeNS;
SVGImageElement.prototype.setAttributeNS = function (space: string | null, name: string, value: string) {
  setSpaced.call(this, space, name, isHref(name) ? pictureOf(value) : value);
};

type Bridge = { postMessage: (text: string) => void };

/** Says `msg` to the host: the phone app's web view, or the page that embeds this one. */
function tell(msg: ToHost) {
  const host = (window as unknown as { ReactNativeWebView?: Bridge }).ReactNativeWebView;
  const text = JSON.stringify(msg);
  if (host) host.postMessage(text);
  else window.parent.postMessage(text, '*');
}

function Page() {
  const [scene, setScene] = useState<Scene | null>(null);
  const [visible, setVisible] = useState(true);
  useEffect(() => {
    const heard = (e: MessageEvent) => {
      const msg = heardOf(e.data);
      if (msg?.type === 'scene') setScene(msg.scene);
      if (msg?.type === 'visible') setVisible(msg.visible);
    };
    // The web view delivers to the window on Android and to the document on iOS.
    window.addEventListener('message', heard);
    document.addEventListener('message', heard as EventListener);
    tell({ type: 'ready' });
    return () => {
      window.removeEventListener('message', heard);
      document.removeEventListener('message', heard as EventListener);
    };
  }, []);
  if (!scene) return null;
  return <PhoneOffice scene={scene} visible={visible} onAgent={(agent) => tell({ type: 'agent', agent })} />;
}

createRoot(document.getElementById('root')!).render(<Page />);
