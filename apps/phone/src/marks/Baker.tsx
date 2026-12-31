// A marked picture's marks drawn into its pixels, as the message goes (the phone's bake): the picture and the marks' shapes are one
// SVG that react-native-svg turns into a PNG, off screen.
import { File as CacheFile, Paths } from 'expo-file-system';
import { useEffect, useRef, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import Svg, { Image as SvgImage, Path, Text as SvgText } from 'react-native-svg';
import { keptMarks, markStarts, marksToShapes } from '@handline/app-core/shared';
import { shapesToSvg } from '@handline/app-core/requests';
import { MAX_IMAGE, setFileMaker, useAttachmentUrl, useUploadImage } from '@handline/app-data';
import type { Attachment } from '@handline/client';
import { blobAt } from '#src/port.ts';
import type { Marked } from '#src/marks/held.ts';

/** The longest side a baked picture keeps: a photo's full size would be tens of megabytes of pixels to draw. */
const LONGEST = 2048;

/** A picture that has not drawn by then does not: the messages after it wait for its turn to end. */
const DRAWN_BY = 30_000;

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
  // Counted from when the picture is here: with no connection it waits for one, as a message does.
  const here = !!url;
  useEffect(() => {
    if (!here) return;
    const t = setTimeout(() => fail(new Error('The picture could not be drawn')), DRAWN_BY);
    return () => clearTimeout(t);
  }, [here, fail]);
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

/** What the pictures of a message are made from: the marked ones, drawn in with their numbers in chip order, then those that go as they are. */
export interface MarkedFiles {
  marked: Marked[];
  plain: Attachment[];
}
const gone = () => new Error('The picture was not sent');

/** Where the marked pictures of a cluster's messages are drawn, beside every screen: a message on its way is finished also when its chat
 * was left. */
export function Baker({ cluster }: { cluster: string }) {
  // The message, or the box it is in, says a refusal.
  const upload = useUploadImage({ inline: true });
  const [job, setJob] = useState<Job | null>(null);
  const drawing = useRef<Job | null>(null);
  const over = useRef(false);
  const last = useRef<Promise<unknown>>(Promise.resolve());
  useEffect(() => {
    over.current = false;
    return () => {
      over.current = true;
      drawing.current?.fail(gone());
    };
  }, []);
  const show = (next: Job | null) => {
    drawing.current = next;
    setJob(next);
  };
  const drawAt = (picture: Marked, from: number, longest: number) =>
    new Promise<string>((done, fail) => {
      if (over.current) return fail(gone());
      show({ picture, from, longest, done, fail });
    }).finally(() => show(null));
  // A photo's PNG can weigh more than the daemon takes (base64 is a third longer than the bytes it stands for).
  const draw = async (picture: Marked, from: number) => {
    let longest = Math.min(LONGEST, Math.max(picture.width, picture.height));
    for (;;) {
      const base64 = (await drawAt(picture, from, longest)).replace(/^data:[^,]*,/, '');
      if ((base64.length * 3) / 4 <= MAX_IMAGE) return base64;
      longest = Math.round(longest * SMALLER);
    }
  };
  const bakeAll = async (list: Marked[]) => {
    const starts = markStarts(list.map((m) => m.marks));
    const files: Attachment[] = [];
    for (const [i, m] of list.entries()) {
      const base64 = await draw(m, starts[i]);
      const file = new CacheFile(Paths.cache, `marked-${Date.now()}-${i}.png`);
      file.create({ overwrite: true });
      await file.write(base64, { encoding: 'base64' });
      const png = new File([await blobAt(file.uri)], `marked-${i + 1}.png`, { type: 'image/png' });
      file.delete();
      files.push(await upload({ file: png, name: png.name, mime: 'image/png' }));
    }
    return files;
  };
  // One message's pictures at a time: there is one place to draw.
  const make = (from: unknown) => {
    const { marked, plain } = from as MarkedFiles;
    const next = last.current.then(() => bakeAll(marked));
    last.current = next.catch(() => {});
    return next.then((drawn) => [...drawn, ...plain]);
  };
  useEffect(() => setFileMaker(cluster, make));
  return job && <Draw key={`${job.picture.id}:${job.longest}`} job={job} />;
}

const s = StyleSheet.create({ off: { position: 'absolute', left: -10000, top: 0, opacity: 0 } });
