import type { TaskDetail } from '@handline/contract';
import { refs, type FakeAttachments } from '#src/attachments.ts';

/** `t` with TaskDetail.attachments: every image still kept that its texts name, each once. */
export function withPictures(t: TaskDetail, uploads: FakeAttachments): TaskDetail {
  const texts = [
    t.body,
    t.evidence,
    ...(t.turns ?? []).flatMap((u) => [u.ask, u.evidence, ...(u.earlier ?? []).map((e) => e.ask)]),
    ...(t.timeline ?? []).flatMap((r) => [r.text, r.note]),
    ...t.handoffs.map((h) => h.note),
  ];
  const pictures = [...new Set(texts.flatMap((s) => refs(s ?? '')))].flatMap((id) => uploads.info(id) ?? []);
  return pictures.length ? { ...t, attachments: pictures } : t;
}
