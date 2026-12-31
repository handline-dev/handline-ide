/** Within this many points of the newest line the person is at the chat's end. */
const AT_END = 24;

/** Whether a chat goes along with its new lines. Only the person's own scrolling, a line they jumped to and a fold they opened end it, and
 *  nothing moves the list under their finger. */
export class EndPlace {
  following = true;
  /** The person did something to the list in this visit. */
  moved = false;
  content = 0;
  private offset = 0;
  private view = 0;
  private sized = 0;
  private jumping = false;
  /** What the person's finger does to the list: rests on it, moves it, or has let it go in motion. */
  private hand: 'off' | 'touches' | 'drags' | 'threw' = 'off';

  get fromEnd() {
    return this.content - this.offset - this.view;
  }
  /** Whether a change in height takes the list to its end. */
  get pulls() {
    return this.following && this.hand === 'off';
  }
  measured(now: { content?: number; offset?: number; view?: number }) {
    this.content = now.content ?? this.content;
    this.offset = now.offset ?? this.offset;
    this.view = now.view ?? this.view;
  }
  /** The lines take another height. Shorter with the end in view, as when a fold closes there: the person is at the end again. */
  resized(content: number) {
    const shorter = content < this.sized;
    this.sized = content;
    this.measured({ content });
    if (shorter && !this.jumping && this.hand === 'off' && this.fromEnd < AT_END) this.following = true;
  }
  visited() {
    this.moved = false;
  }
  takenOver() {
    this.moved = true;
  }
  touched() {
    this.hand = 'touches';
    this.moved = true;
  }
  /** The finger is off without having moved the list. */
  lifted() {
    if (this.hand === 'touches') this.hand = 'off';
  }
  dragged() {
    this.moved = true;
    this.hand = 'drags';
  }
  scrolled(now: { content: number; offset: number; view: number }) {
    const up = now.offset < this.offset;
    this.measured(now);
    if (this.hand !== 'drags' && this.hand !== 'threw') return;
    // A line that comes meanwhile puts the end farther off without the person having left it: only the finger's way up leaves, not the
    // list's own bounce at its end.
    if (this.fromEnd < AT_END) this.following = true;
    else if (up && this.hand === 'drags') this.following = false;
  }
  /** `restsAt`: the offset the throw ends at, which decides: a line may come before the list gets there. */
  letGo(restsAt: number) {
    this.hand = Math.abs(restsAt - this.offset) >= 1 ? 'threw' : 'off';
    if (this.content - restsAt - this.view < AT_END) this.following = true;
    else if (restsAt < this.offset) this.following = false;
  }
  /** The list came to rest: whether from the person's throw. A pull tells of its end too, and one the finger cut short does while it drags. */
  rested() {
    if (this.hand !== 'threw') return false;
    this.hand = 'off';
    return true;
  }
  /** The list goes to a line by itself. */
  jumps() {
    this.following = false;
    this.jumping = true;
  }
  /** It got there: it follows again only when that took it to its end. */
  landed(atEnd: boolean) {
    this.jumping = false;
    if (this.hand === 'off') this.following = atEnd;
  }
  leave() {
    this.moved = true;
    this.following = false;
  }
  toEnd() {
    this.moved = true;
    this.hand = 'off';
    this.jumping = false;
    this.following = true;
  }
}
