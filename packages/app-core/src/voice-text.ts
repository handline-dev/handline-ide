// What reading a message aloud says: its words without the Markdown, code blocks skipped, cut into sentences, in a voice of the
// text's own language.

/** A system voice as the platform lists it. `quality` is Apple's: 1 default, 2 enhanced, 3 premium. */
export interface VoiceInfo {
  id: string;
  name: string;
  lang: string;
  quality: number;
}

/** The words of a Markdown message as they are read: code blocks, pictures and bare links left out, the marks around words dropped. */
export function speakable(markdown: string): string {
  return markdown
    .replace(/^ {0,3}(`{3,}|~{3,})[^\n]*\n[\s\S]*?(^ {0,3}\1[^\S\n]*$|(?![\s\S]))/gm, '\n')
    .replace(/<[^>\n]+>/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/https?:\/\/\S+/g, ' ')
    .replace(/`([^`\n]*)`/g, '$1')
    .replace(/^ {0,3}#{1,6}\s+/gm, '')
    .replace(/^\s*>\s?/gm, '')
    .replace(/^\s*(?:[-*+]|\d+[.)])\s+/gm, '')
    .replace(/^\s*[-*_]{3,}\s*$/gm, '')
    .replace(/^\s*\|?[\s:|-]+\|[\s:|-]*$/gm, '')
    .replace(/\|/g, ' ')
    .replace(/(\*\*|__|~~|\*|_)(?=\S)([^\n]*?\S)\1/g, '$2')
    .replace(/[^\S\n]+/g, ' ')
    .replace(/ *\n */g, '\n')
    .trim();
}

const END = /(?<=[.!?…。！？]["'”’)\]]*)\s+/u;

const LONGEST = 300;

/** The sentences a text is read in: a line is a sentence at least, and within one a sentence ends at its mark and a space. One longer
 * than 300 characters is cut at its last comma or space before that. */
export function sentences(text: string): string[] {
  return text
    .split(/\n+/)
    .flatMap((line) => line.split(END))
    .flatMap(cut)
    .map((s) => s.trim())
    .filter((s) => /[\p{L}\p{N}]/u.test(s));
}

function cut(s: string): string[] {
  const out: string[] = [];
  let rest = s;
  while (rest.length > LONGEST) {
    const head = rest.slice(0, LONGEST);
    const at = Math.max(head.search(/[,，、;:][^,，、;:]*$/) + 1, head.lastIndexOf(' '));
    const end = at > LONGEST / 2 ? at : LONGEST;
    out.push(rest.slice(0, end));
    rest = rest.slice(end);
  }
  return [...out, rest];
}

/** The language a text is in, by its letters: Korean, Japanese and Chinese by their scripts; else `fallback`'s when that is written in
 * Latin letters, else English. */
export function languageOf(text: string, fallback: string): string {
  const count = (re: RegExp) => (text.match(re) ?? []).length;
  const hangul = count(/\p{Script=Hangul}/gu);
  const kana = count(/[\p{Script=Hiragana}\p{Script=Katakana}]/gu);
  const han = count(/\p{Script=Han}/gu);
  const latin = count(/\p{Script=Latin}/gu);
  const top = Math.max(hangul, kana + han, latin);
  if (top === 0) return base(fallback);
  if (hangul === top) return 'ko';
  if (kana + han === top) return kana > 0 ? 'ja' : 'zh';
  const own = base(fallback);
  return ['ko', 'ja', 'zh'].includes(own) ? 'en' : own;
}

const base = (tag: string): string => tag.split(/[-_]/)[0].toLowerCase() || 'en';
const region = (tag: string): string => tag.split(/[-_]/)[1]?.toUpperCase() ?? '';

const HOME: Record<string, string> = { ko: 'KR', ja: 'JP', zh: 'CN', en: 'US', fr: 'FR', de: 'DE', es: 'ES', it: 'IT', pt: 'BR' };

/** The voice to read `lang` in: Apple's plain voices before its character and novelty ones, then the best quality, then the person's
 * own region, then the language's home region. Null when no voice speaks it. */
export function pickVoice(voices: readonly VoiceInfo[], lang: string, device: string): VoiceInfo | null {
  const want = base(lang);
  const own = base(device) === want ? region(device) : '';
  const score = (v: VoiceInfo): number => {
    const r = region(v.lang);
    const place = r === own && own ? 2 : r === HOME[want] ? 1 : 0;
    const plain = /eloquence|speech\.synthesis|novelty/i.test(v.id) ? 0 : 1;
    return plain * 100 + v.quality * 10 + place;
  };
  let best: VoiceInfo | null = null;
  for (const v of voices) if (base(v.lang) === want && (!best || score(v) > score(best))) best = v;
  return best;
}

/** The locale a voice of `lang` is asked for when the platform picks it: `device` when it is that language, else its home region. */
export function localeOf(lang: string, device: string): string {
  const want = base(lang);
  if (base(device) === want && region(device)) return `${want}-${region(device)}`;
  return HOME[want] ? `${want}-${HOME[want]}` : want;
}
