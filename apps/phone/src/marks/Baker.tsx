// A marked picture's marks drawn into its pixels, as the message goes (the phone's bake): the picture and the marks' shapes are one
// SVG that react-native-svg turns into a PNG, off screen.
import { File as CacheFile, Paths } from 'expo-file-system';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Image as SvgImage, Path, Text as SvgText } from 'react-native-svg';
import { keptMarks, markedText, markStarts, marksToShapes } from '@handline/app-core/shared';
import { shapesToSvg } from '@handline/app-core/requests';
import { MAX_IMAGE, useAttachmentUrl, useUploadImage } from '@handline/app-data';
import { blobAt } from '#src/port.ts';
import type { Marked } from '#src/marks/held.ts';

/** The longest side a baked picture keeps: a photo's full size would be tens of megabytes of pixels to draw. */
const LONGEST = 2048;

/** How much smaller a picture too heavy to send is drawn again. */
const SMALLER = 0.7;

type Job = { picture: Marked; from: number; longest: number; done: (png: string) => void; fail: (e: Error) => void };

function Draw({ job }: { job: Job }) {
  const { picture, from, longest, done, fail } = job;
  const { url, failed, gone } = useAttachmentUrl(picture.id, { thumb: false });
  const svg = useRef<Svg>(null);
  const [loaded, setLoaded] = useState(false);
  const scale = Math.min(1, longest / Math.max(picture.width, picture.height));
  const width = Math.round(picture.width * scale);
  const height = Math.round(picture.height * scale);
  useEffect(() => {
    if (failed || gone) fail(new Error('The picture could not be read'));
  }, [failed, gone, fail]);
  useEffect(() => {
    if (!loaded) return;
    // One frame after the picture has drawn.
    const t = setTimeout(() => svg.current?.toDataURL((png: string) => done(png), { width, height }), 50);
    return () => clearTimeout(t);
  }, [loaded, width, height, done]);
  const stroke = Math.max(3, Math.round(picture.width / 250));
  const shapes = marksToShapes(keptMarks(picture.marks), stroke, { skip: from });
  const { elements } = shapesToSvg(shapes, picture.width, picture.height);
  return (
    <View style={s.off} pointerEvents="none">
      <Svg ref={svg} width={width} height={height} viewBox={`0 0 ${picture.width} ${picture.height}`}>
        {url && <SvgImage href={{ uri: url }} width={picture.width} height={picture.height} onLoad={() => setLoaded(true)} />}
        {elements.map((e, i) =>
          e.type === 'path' ? (
            <Path key={i} d={e.d} stroke={e.stroke} strokeWidth={e.strokeWidth} fill="none" strokeLinecap="round" strokeLinejoin="round" />
          ) : (
            <SvgText key={i} x={e.x} y={e.baseline} fontSize={e.fontSize} fill={e.fill} fontWeight="bold">
              {e.text}
            </SvgText>
          ),
        )}
      </Svg>
    </View>
  );
}

/** What the send adds for the marked pictures: each drawn in with its numbers and uploaded, in chip order, and the words with their
 * lines. `node` goes into the screen, where the drawing happens. */
export function useBakeMarked(): {
  bake: (draft: string, list: Marked[]) => Promise<{ text: string; ids: string[] }>;
  node: ReactNode;
} {
  const upload = useUploadImage();
  const [job, setJob] = useState<Job | null>(null);
  const drawAt = (picture: Marked, from: number, longest: number) =>
    new Promise<string>((done, fail) => setJob({ picture, from, longest, done, fail })).finally(() => setJob(null));
  // A photo's PNG can weigh more than the daemon takes (base64 is a third longer than the bytes it stands for).
  const draw = async (picture: Marked, from: number) => {
    let longest = Math.min(LONGEST, Math.max(picture.width, picture.height));
    for (;;) {
      const base64 = (await drawAt(picture, from, longest)).replace(/^data:[^,]*,/, '');
      if ((base64.length * 3) / 4 <= MAX_IMAGE) return base64;
      longest = Math.round(longest * SMALLER);
    }
  };
  const bake = async (draft: string, list: Marked[]) => {
    const starts = markStarts(list.map((m) => m.marks));
    const ids: string[] = [];
    for (const [i, m] of list.entries()) {
      const base64 = await draw(m, starts[i]);
      const file = new CacheFile(Paths.cache, `marked-${Date.now()}-${i}.png`);
      file.create({ overwrite: true });
      await file.write(base64, { encoding: 'base64' });
      const png = new File([await blobAt(file.uri)], `marked-${i + 1}.png`, { type: 'image/png' });
      file.delete();
      ids.push((await upload({ file: png, name: png.name, mime: 'image/png' })).id);
    }
    return {
      text: markedText(
        draft,
        list.map((m) => m.marks),
      ),
      ids,
    };
  };
  return { bake, node: job && <Draw key={`${job.picture.id}:${job.longest}`} job={job} /> };
}

const s = StyleSheet.create({ off: { position: 'absolute', left: -10000, top: 0, opacity: 0 } });
