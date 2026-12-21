import { Later } from '#src/conn.ts';
import { keptParams } from '#src/attachments.ts';
import { badRequest } from '#src/errors.ts';

/** A write's successful reply, kept by request_id: the same id with the same params returns it, repeating nothing. */
export class Replies {
  private kept = new Map<string, { params: string; result: Record<string, unknown> }>();

  /** `fresh` lets a reply that holds a moving state (a delivery receipt) be brought up to date when it is replayed. */
  once(
    p: Record<string, unknown>,
    make: () => Record<string, unknown>,
    { fresh, writer, method }: { fresh: (r: Record<string, unknown>) => Record<string, unknown>; writer?: string; method?: string },
  ): Record<string, unknown> {
    const { request_id, ...rest } = p as { request_id: string };
    const key = JSON.stringify([writer, request_id]);
    const sig = JSON.stringify([method, keptParams(rest)]);
    const kept = this.kept.get(key);
    if (kept) {
      if (kept.params !== sig) throw badRequest('That request_id was used for different params.', 'request_id');
      return { ...fresh(kept.result), replayed: true };
    }
    const result = make();
    if (result instanceof Later) return result; // a held answer is not kept: the same request_id asks again
    const { device_code: _, ...keep } = result; // a codex login's one-time code is never kept
    this.kept.set(key, { params: sig, result: keep });
    return result;
  }
}
