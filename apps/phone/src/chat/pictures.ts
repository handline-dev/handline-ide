// The pictures of a message being written: taken or picked on the phone, sent up as they are added, and kept on it until the message goes,
// so they are there again after iOS ended the app.
import * as ImagePicker from 'expo-image-picker';
import { useEffect } from 'react';
import { ActionSheetIOS } from 'react-native';
import {
  atMost,
  dropAllKept,
  dropKept,
  keepAdded,
  MAX_PER_MESSAGE,
  takeKept,
  useData,
  useImageDrafts,
  type ImageSource,
} from '@handline/app-data';
import { blobAt, dataUriOf } from '#src/port.ts';
import { notice } from '#src/ui/toasts.ts';

/** By box: each shown picture's entry among the kept files. */
const entries = new Map<string, Map<number, string>>();
const restored = new Set<string>();
type Added = ImageSource & { blob: File };

const CHOICES = ['Take photo', 'Choose photos', 'Cancel'];
const choose = () =>
  new Promise<string>((ok) =>
    ActionSheetIOS.showActionSheetWithOptions({ options: CHOICES, cancelButtonIndex: 2 }, (i) => ok(CHOICES[i] ?? 'Cancel')),
  );

async function picked(room: number): Promise<ImagePicker.ImagePickerAsset[]> {
  const how = await choose();
  const options = {
    mediaTypes: ['images'] as ImagePicker.MediaType[],
    quality: 0.85,
    // JPEG for the phone's own HEIC, which the computer does not take.
    preferredAssetRepresentationMode: ImagePicker.UIImagePickerPreferredAssetRepresentationMode.Compatible,
  };
  if (how === 'Take photo') {
    const { granted } = await ImagePicker.requestCameraPermissionsAsync();
    if (!granted) {
      notice('Camera access is off');
      return [];
    }
    return (await ImagePicker.launchCameraAsync(options)).assets ?? [];
  }
  if (how !== 'Choose photos') return [];
  const many = { ...options, allowsMultipleSelection: true, selectionLimit: room, orderedSelection: true };
  return (await ImagePicker.launchImageLibraryAsync(many)).assets ?? [];
}

const added = async (a: ImagePicker.ImagePickerAsset): Promise<Added> => {
  const mime = a.mimeType ?? 'image/jpeg';
  const name = a.fileName ?? `photo.${mime.split('/')[1]}`;
  return { blob: new File([await blobAt(a.uri)], name, { type: mime }), name, mime, preview: a.uri };
};

/** The name a box's unsent words and pictures are kept under: agents and tasks are numbered alike in every cluster. */
export const useBox = (box: string) => `${useData().daemon}/${box}`;

/** Says that a message carries too many pictures. */
export const tellTooMany = () => notice(atMost('images'));

/** The pictures of the box `box` (useBox). */
export function usePictures(box: string) {
  const up = useImageDrafts({ agent: box, onRefused: notice });
  const kept = entries.get(box) ?? new Map<number, string>();
  entries.set(box, kept);
  const add = (list: Added[], how?: { restored: boolean }) =>
    up.add(list, how).forEach((key, i) => {
      const { name, blob: file } = list[i];
      kept.set(key, keepAdded(box, { kind: 'file', name, files: [{ path: name, file }] }));
    });
  useEffect(() => {
    if (restored.has(box)) return;
    restored.add(box);
    void takeKept(box).then(async (back) => {
      const files = back.flatMap((d) => d.files.map((f) => f.file));
      const list = await Promise.all(
        files.map(async (blob) => ({ blob, name: blob.name, mime: blob.type, preview: await dataUriOf(blob) })),
      );
      add(list, { restored: true });
    });
    // add reads this render's hooks; it runs once for a box
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [box]);
  return {
    drafts: up.drafts,
    ids: up.ids,
    /** More than one message carries: a restored draft can be. */
    over: up.drafts.length > MAX_PER_MESSAGE,
    /** One is still going up, or failed. */
    busy: up.busy,
    retry: up.retry,
    pick: async () => {
      const room = MAX_PER_MESSAGE - up.now();
      if (room <= 0) return tellTooMany();
      try {
        add(await Promise.all((await picked(room)).map(added)));
      } catch (e) {
        notice(e instanceof Error ? e.message : String(e));
      }
    },
    remove: (key: number) => {
      const id = kept.get(key);
      if (id) dropKept(box, id);
      kept.delete(key);
      up.remove(key);
    },
    clear: () => {
      kept.clear();
      void dropAllKept(box);
      up.clear();
    },
  };
}
