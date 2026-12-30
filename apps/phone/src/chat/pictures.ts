// The pictures of a message being written: taken or picked on the phone, sent up as they are added, and kept on it until the message goes,
// so they are there again after iOS ended the app.
import * as DocumentPicker from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import { useEffect } from 'react';
import { atMost, MAX_PER_MESSAGE, takeKept, useData, useDraftOwnership, useImageDrafts, type ImageSource } from '@handline/app-data';
import type { DroppedFile } from '#link';
import { blobAt, dataUriOf } from '#src/port.ts';
import { notice } from '#src/ui/toasts.ts';

const restored = new Set<string>();
type Added = ImageSource & { blob: File };

/** Where a picture or file comes from: the camera, the photo picker, or the Files app. */
export type Way = 'camera' | 'photos' | 'files';

async function picked(room: number, how: Way): Promise<ImagePicker.ImagePickerAsset[]> {
  const options = {
    mediaTypes: ['images'] as ImagePicker.MediaType[],
    quality: 0.85,
    // JPEG for the phone's own HEIC, which the computer does not take.
    preferredAssetRepresentationMode: ImagePicker.UIImagePickerPreferredAssetRepresentationMode.Compatible,
  };
  if (how === 'camera') {
    const { granted } = await ImagePicker.requestCameraPermissionsAsync();
    if (!granted) {
      notice('Camera access is off');
      return [];
    }
    return (await ImagePicker.launchCameraAsync(options)).assets ?? [];
  }
  if (how === 'files') {
    const { assets } = await DocumentPicker.getDocumentAsync({ type: '*/*', multiple: true, copyToCacheDirectory: true });
    return (assets ?? [])
      .slice(0, room)
      .map((a) => ({ uri: a.uri, fileName: a.name, mimeType: a.mimeType ?? 'application/octet-stream', width: 0, height: 0 }));
  }
  const many = { ...options, allowsMultipleSelection: true, selectionLimit: room, orderedSelection: true };
  return (await ImagePicker.launchImageLibraryAsync(many)).assets ?? [];
}

const added = async (a: ImagePicker.ImagePickerAsset): Promise<Added> => {
  const mime = a.mimeType ?? 'image/jpeg';
  const name = a.fileName ?? `photo.${mime.split('/')[1]}`;
  return { blob: new File([await blobAt(a.uri)], name, { type: mime }), name, mime, preview: a.uri };
};

const takers = new Map<string, (files: DroppedFile[]) => void>();
const pickers = new Map<string, (how: Way) => void>();
/** Starts the picker the Attach sheet chose for the box named `name`. */
export const pickInto = (name: string, how: Way) => pickers.get(name)?.(how);
/** Pictures dragged onto the screen of the box named `name`. */
export const dropInto = (name: string, files: DroppedFile[]) => takers.get(name)?.(files);

/** Says that a message carries too many pictures. */
export const tellTooMany = () => notice(atMost('files'));

/** The pictures persisted for this composer and cluster. */
export function usePictures(name: string) {
  const box = `${useData().daemon}/${name}`;
  const up = useImageDrafts({ agent: box, box, anyFile: true, onRefused: notice });
  const ownership = useDraftOwnership(box);
  const { daemon } = useData();
  useEffect(() => {
    if (restored.has(box)) return;
    restored.add(box);
    void takeKept(box, daemon).then(async (back) => {
      for (const item of back) if (!item.files.length) void ownership.remove(item.entry);
      const files = back.flatMap((item) => item.files.map(({ file }) => ({ blob: file, entry: item.entry })));
      const list = await Promise.all(
        files.map(async ({ blob, entry }) => ({ blob, entry, name: blob.name, mime: blob.type, preview: await dataUriOf(blob) })),
      );
      up.add(list, { restored: true });
    });
    // The restore runs once for a box.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [box, daemon]);
  const take = async (files: DroppedFile[]) => {
    const room = MAX_PER_MESSAGE - up.now();
    if (room <= 0) return tellTooMany();
    try {
      const list = await Promise.all(
        files.slice(0, room).map(async (f) => ({
          blob: new File([await blobAt(f.uri)], f.name, { type: f.mime }),
          name: f.name,
          mime: f.mime,
          preview: f.uri,
        })),
      );
      up.add(list);
      if (files.length > room) tellTooMany();
    } catch (e) {
      notice(e instanceof Error ? e.message : String(e));
    }
  };
  const pick = async (how: Way) => {
    const room = MAX_PER_MESSAGE - up.now();
    if (room <= 0) return tellTooMany();
    try {
      up.add(await Promise.all((await picked(room, how)).map(added)));
    } catch (e) {
      notice(e instanceof Error ? e.message : String(e));
    }
  };
  useEffect(() => {
    takers.set(name, (files) => void take(files));
    return () => void takers.delete(name);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [name]);
  useEffect(() => {
    pickers.set(name, (how) => void pick(how));
    return () => void pickers.delete(name);
    // `take` reads the draft count through `up.now()`, which is live.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [name]);
  return {
    drafts: up.drafts,
    ids: up.ids,
    /** More than one message carries: a restored draft can be. */
    over: up.drafts.length > MAX_PER_MESSAGE,
    /** One is still going up, or failed. */
    busy: up.busy,
    retry: up.retry,
    remove: up.remove,
    takeOut: up.takeOut,
  };
}
