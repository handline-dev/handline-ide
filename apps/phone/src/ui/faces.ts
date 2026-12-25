// Each look's face as a picture, drawn once and kept while the app runs.
import { Asset } from 'expo-asset';
import { File } from 'expo-file-system';
import { decode, encode } from 'fast-png';
import { KINDS, lookKey } from '@handline/app-core/look';
import type { AgentLook } from '@handline/client';
import { drawFace, drawOwnFace, headName, isOwn, type Pixels } from '#src/ui/drawFace.ts';

const DEEP = true;
const files = require.context('../../assets/people', DEEP, /\.png$/);

const sheets = new Map<string, Promise<Pixels>>();
function sheet(name: string): Promise<Pixels> {
  let p = sheets.get(name);
  if (!p) {
    p = (async () => {
      const asset = await Asset.fromModule(files(`./${name}.png`)).downloadAsync();
      return decode(await new File(asset.localUri!).bytes()) as Pixels; // each is kept as red, green, blue and alpha
    })();
    p.catch(() => sheets.delete(name));
    sheets.set(name, p);
  }
  return p;
}

async function plain(look: AgentLook): Promise<Pixels> {
  const kind = look.kind && KINDS.includes(look.kind) ? `${look.kind}/` : '';
  const [body, heads] = await Promise.all([sheet(`body/${kind}walk-front`), sheet(`heads/${headName(look)}`)]);
  return drawFace(look, { body, heads });
}

const made = new Map<string, string>();
const making = new Map<string, Promise<string>>();

/** The face already drawn for `look`, so a row scrolled in shows it at once. */
export const faceReady = (look: AgentLook): string | undefined => made.get(lookKey(look));

export function faceOf(look: AgentLook): Promise<string> {
  const key = lookKey(look);
  let p = making.get(key);
  if (!p) {
    p = (async () => {
      const pixels = isOwn(look) ? drawOwnFace(look, await sheet('founder')) : await plain(look);
      const png = encode({ ...pixels, channels: 4, depth: 8 });
      let text = '';
      for (let i = 0; i < png.length; i += 8192) text += String.fromCharCode(...png.subarray(i, i + 8192));
      const uri = `data:image/png;base64,${btoa(text)}`;
      made.set(key, uri);
      return uri;
    })();
    p.catch(() => making.delete(key));
    making.set(key, p);
  }
  return p;
}
