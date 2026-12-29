// The Activity of a task as one list: its comments, and its events in words (a handoff is one line, its note opens on "Read note").
// Comments come from the task's comments, which a write patches at once; the other entries from the daemon's timeline.
import type { TaskDetail } from '@handline/client';
import { isPerson } from '#src/chat.ts';
import { findImageRefs } from '#src/images.ts';

type Entry = TaskDetail['timeline'][number];

export interface ActivityItem {
  kind: 'comment' | 'event' | 'run';
  at: string;
  who: string;
  /** What happened, as a sentence; empty for a comment. */
  line: string;
  /** An event's round mark, by its lucide name. */
  icon?: 'Hand' | 'UserRound' | 'Check' | 'Trash2' | 'Pencil' | 'Undo2' | 'Send' | 'Play' | 'CircleDot';
  /** The names written in an event's line. */
  names?: string[];
  /** The text behind an event (a handoff's note), shown on request. */
  note: string;
  comment: number | null;
  /** The comment this one answers, for a reply. */
  replyTo?: number | null;
  /** The earlier comment this one is the new version of (Comment.revises). */
  revises?: number;
  /** For a founder's comment: where its tell stands with each agent it was told to. */
  readers?: TaskDetail['comments'][number]['readers'];
  /** A comment's pictures, still kept; on a video's poster, `video` names the video it plays. */
  images?: {
    id: string;
    name: string;
    mime: string;
    size: number;
    width?: number;
    height?: number;
    video?: { id: string; name: string };
  }[];
  /** All of a comment's files, for the sizes of the pictures its text names. */
  files?: TaskDetail['comments'][number]['files'];
  edited: boolean;
  /** For a turn passed: handed on (push) or given back (pop), and to whom; on a comment, the turn passed with it. */
  turn?: 'push' | 'pop';
  turnTo?: string;
  /** For a comment that opens with a person: that person, as the daemon read it (Comment.to); a word to them that passes no turn. */
  to?: string;
  /** A later step for the person that is still open (Comment.later_open). */
  later?: boolean;
  /** The agent's page the comment asks the person to use (Comment.page). */
  page?: TaskDetail['comments'][number]['page'];
  /** On a run: the command the agent asked the founder to run, as proposal.list shows it. */
  proposal?: Entry['proposal'];
}

// @sort-keys
const STATE_WORD: Record<string, string> = {
  blocked: 'set it waiting',
  discarded: 'discarded it',
  doing: 'started it',
  done: 'marked it done',
  draft: 'moved it back to draft',
  opened: 'opened it',
  queued: 'put it in the queue',
  review: 'reported it',
};

// @sort-keys
const STATE_ICON: Record<string, ActivityItem['icon']> = { discarded: 'Trash2', doing: 'Play', done: 'Check' };

/** "handline.pc marked it done" from a state entry whose text is `from -> to`. */
const stateLine = (who: string, text: string): Pick<ActivityItem, 'line' | 'icon'> => {
  const to = text.split('->').pop()?.trim() ?? '';
  return { line: `${who} ${STATE_WORD[to] ?? `moved it to ${to || 'another state'}`}`, icon: STATE_ICON[to] ?? 'CircleDot' };
};

/** Writes a key out (useNameOf); the identity when none is given. */
type NameOf = (key: string) => string;
const asIs: NameOf = (k) => k;

/** The person as "you", anyone else by name. */
const named = ({ who, me, nameOf, you = 'you' }: { who: string; me: string; nameOf: NameOf; you?: string }) =>
  isPerson(who, me) ? you : nameOf(who);

/** A turn passed, in words: "handline.ui asked you" with its ask, "You gave the turn back to handline.ui". */
function turnLine(e: Entry, me: string, nameOf: NameOf): { line: string; to: string } {
  const [from = e.who, to = ''] = e.who.split('→').map((x) => x.trim());
  if (e.turn === 'pop')
    return { line: `${named({ who: from, me, nameOf, you: 'You' })} gave back to ${named({ who: to, me, nameOf })}`, to };
  return {
    line: isPerson(to, me) ? `${nameOf(from)} asked you` : `${named({ who: from, me, nameOf, you: 'You' })} gave the turn to ${nameOf(to)}`,
    to,
  };
}

/** A request in words: one the daemon delivered on someone's behalf says why (the queue reached it, or a new holder). */
function requestLine(e: Entry, me: string, nameOf: NameOf): string {
  const [from = '', to = ''] = e.who.split('→').map((x, at) => named({ who: x.trim(), me, nameOf, you: at ? 'you' : 'You' }));
  if (e.forwards === 'queue') return `It reached ${to} from the queue`;
  if (e.forwards === 'resend') return `Sent again to ${to}, new holder`;
  return `${from} gave it to ${to}`;
}

/** A comment's words without a leading @mention of any of `to` (id or name), which the app draws as a chip. */
export const addressText = (text: string, to: readonly string[]): string => {
  // A picked mention is stored as <@key>, a typed one as @name.
  const m = /^\s*(?:<@(?<key>[\w.-]+)>|@(?<name>[\w.-]+))[:,]?\s*/.exec(text);
  const who = m?.groups?.key ?? m?.groups?.name;
  return m && who && to.some((n) => n.toLowerCase() === who.toLowerCase()) ? text.slice(m[0].length) : text;
};
/** Whom the founder's own comment went to: the agents the daemon told it to (its readers), never the founder. */
export const toldOf = (i: Pick<ActivityItem, 'readers'>, me: string): string[] =>
  (i.readers ?? []).map((r) => r.agent).filter((a) => !isPerson(a, me));

/** The comments, and the rest of the timeline as events in words, oldest first; `me` is the person, written "you", and every
 * other who in a line is written out by `nameOf`. */
export function activityOf({
  comments,
  timeline,
  me = '',
  nameOf = asIs,
}: {
  comments: TaskDetail['comments'];
  timeline: readonly Entry[];
  me?: string;
  nameOf?: NameOf;
}): ActivityItem[] {
  // A turn passed or given back with a comment is drawn as that comment, headed with whom it went to.
  const passed = new Map(
    timeline.flatMap((e) =>
      e.kind === 'turn' && e.comment != null ? [[e.comment, { to: turnLine(e, me, nameOf).to, turn: e.turn }] as const] : [],
    ),
  );
  const passedWith = (id: number): Pick<ActivityItem, 'turn' | 'turnTo'> => {
    const p = passed.get(id);
    return p ? { turn: p.turn === 'pop' ? 'pop' : 'push', turnTo: p.to } : {};
  };
  const said: ActivityItem[] = comments.map((m) => {
    const named = new Set(findImageRefs(m.text).map((r) => r.id));
    return {
      kind: 'comment',
      at: m.at,
      who: m.author,
      line: '',
      note: m.text,
      comment: m.id,
      replyTo: m.reply_to ?? null,
      readers: m.readers,
      // A file the text names is drawn there, in the text: listed again under it, it would show twice. A video is drawn as its poster.
      images: (m.files ?? [])
        .filter((f) => f.kind !== 'video' && !f.gone && !named.has(f.id))
        .map((f) => {
          const v = m.files?.find((x) => x.poster === f.id);
          const size = f.width && f.height ? { width: f.width, height: f.height } : {};
          const video = v ? { video: { id: v.id, name: v.name } } : {};
          return { id: f.id, name: f.name, mime: f.mime, size: f.bytes, ...size, ...video };
        }),
      files: m.files,
      edited: !!m.edited_at,
      ...(m.later && m.later_open ? { later: true } : {}),
      ...(m.to ? { to: m.to } : {}),
      ...(m.page ? { page: m.page } : {}),
      ...(m.revises != null ? { revises: m.revises } : {}),
      ...passedWith(m.id),
    };
  });
  const shown = new Set(comments.map((m) => m.id));
  const events = timeline.flatMap((e): ActivityItem[] => {
    const names = e.who.split('→').map((x) => nameOf(x.trim()));
    const base = { kind: 'event' as const, at: e.at, who: e.who, names, comment: e.comment, edited: false };
    switch (e.kind) {
      case 'comment':
        return [];
      case 'run':
        return e.proposal ? [{ ...base, kind: 'run', line: '', note: e.text, proposal: e.proposal }] : [];
      case 'turn': {
        if (e.comment != null && shown.has(e.comment)) return [];
        // The person giving the turn back says nothing new: their comment is the answer.
        if (e.turn === 'pop' && isPerson(e.who.split('→')[0]?.trim() ?? '', me)) return [];
        const { line, to } = turnLine(e, me, nameOf);
        return [{ ...base, icon: 'Hand', line, note: e.text, turn: e.turn === 'pop' ? 'pop' : 'push', turnTo: to }];
      }
      case 'handoff': {
        const [from = e.who, to = ''] = e.who.split('→').map((x) => x.trim());
        const by = named({ who: from, me, nameOf, you: 'You' });
        const line = !to ? `${by} handed it over` : isPerson(to, me) ? `${by} assigned you` : `${by} handed it to ${nameOf(to)}`;
        return [{ ...base, icon: 'UserRound', who: from, line, note: e.text }];
      }
      case 'state':
        return [{ ...base, ...stateLine(nameOf(e.who), e.text), note: e.note ?? '' }];
      case 'edit':
        return [{ ...base, icon: 'Pencil', line: `${nameOf(e.who)} changed the brief`, note: e.text }];
      case 'reject':
        return [{ ...base, icon: 'Undo2', line: `${nameOf(e.who)} sent it back`, note: e.text }];
      case 'request':
        return [{ ...base, icon: 'Send', line: requestLine(e, me, nameOf), note: e.text }];
      case 'lesson':
        return []; // drawn by T9200
    }
  });
  return [...said, ...events].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
}

/** The row that draws the ask of comment `id`: its comment when shown, else the newest event that carries it (a hidden writer's turn). */
export function askRowOf(items: readonly ActivityItem[], id: number | null | undefined): ActivityItem | null {
  if (id == null) return null;
  return (
    items.find((i) => i.kind === 'comment' && i.comment === id) ??
    [...items].reverse().find((i) => i.kind === 'event' && i.comment === id) ??
    null
  );
}
