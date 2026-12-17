"""Builds the Town agents' pictures from the layers in apps/web/public/town/source (see README.md).

    uv run -q --with pillow --with numpy python tools/sprites/people.py

Writes apps/web/public/town/agents/body/<pose>-<view>.png, the body every person shares, headless, one 48x80 cell a frame, left to
right, in its sweater, and body/<kind>/<pose>-<view>.png the same in each other kind of top; apps/web/public/town/agents/heads/<name>.png, each person's head, in the key colours of any skin; agents/worn/<kind>.png, what a kind of top wears on the head; and
packages/app-core/src/figures.gen.ts: where each frame's head goes, the people's heads, the colours and skins they can have, and where
each person's figure is. The app puts a person's head on the body, in their colours, when it loads them (dress.ts)."""
import json
import os
import shutil

import numpy as np
from PIL import Image

WEB = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'apps', 'web')
CORE = os.path.join(WEB, '..', '..', 'packages', 'app-core')
HERE = os.path.join(WEB, 'public', 'town', 'source')
CW, CH, BW, HW, HH = 48, 80, 48, 48, 44
# How many rows a head's chin reaches down over its body's neck.
SINK = 4
# Body columns: 0 seated from behind, 1 seated with a mug, 2-4 walking toward us (standing, left foot, right foot), 5-7 away, 8-10 to
# the left, 11 typing, 12 lifting the mug to the mouth, 13 seated to the left with a mug on the lap, 14 typing from behind, 15 the legs
# alone of one seated on a chair toward us.
# Heads: 0 toward us, 1 away, 2 to the left.
FRONT, BACK, LEFT = 0, 1, 2
# Seated from behind, a body is placed by its neck, on this row of the cell, and its torso is shortened so its hem (the row this many
# over its last, above its trousers and shoes) lies on SEAT_BEHIND: the row the office draws its chair's seat on, its head over the
# chair's back (people.ts). Its legs run forward under the desk: of its trousers only the top row stays, so its heels show just under
# the seat, either side of the chair's stem, and the chair's foot shows under them.
BEHIND, NECK_BEHIND, HEM, SEAT_BEHIND, SHINS = {0, 14}, 43, 7, 61, 3
# Every other body stands (or sits) on this row of the cell, one empty row under it; a walk on its standing frame's, so it does not bob.
FEET = CH - 2
WALK = range(2, 11)
LEFT_WALK = range(8, 11)
# The body lifting the mug: what of it lies above its neck (the hands and the mug) is drawn over the head.
SIP = 12
# On a chair toward us, a body is its column's rows above its waist (by column) over the legs of column LEGS.
LEGS, WAIST = 15, {1: 43, SIP: 38}
# A top that reaches SKIRTS rows below the waist is a coat: seated on a chair its skirts lie over the legs.
SKIRTS = 4
# Each sheet: its cells as (body column, head), and whether it faces right (the left-facing art mirrored).
SHEETS = {
    'walk-front': ([(2, FRONT), (3, FRONT), (2, FRONT), (4, FRONT)], False),
    'walk-back': ([(5, BACK), (6, BACK), (5, BACK), (7, BACK)], False),
    'walk-side': ([(8, LEFT), (9, LEFT), (8, LEFT), (10, LEFT)], True),
    'type-front': ([(11, FRONT)], False),
    'type-back': ([(14, BACK)], False),
    'sit-front': ([(1, FRONT)], False),
    'sit-back': ([(0, BACK)], False),
    'sip-front': ([(1, FRONT), (SIP, FRONT), (SIP, FRONT), (SIP, FRONT)], False),
    'chair-front': ([(1, FRONT), (SIP, FRONT), (SIP, FRONT), (SIP, FRONT)], False),
    'sofa-front': ([(1, FRONT)], False),
    'sofa-side': ([(13, LEFT)], True),
    'carry-front': ([(2, FRONT), (3, FRONT), (2, FRONT), (4, FRONT)], False),
    'carry-side': ([(8, LEFT), (9, LEFT), (8, LEFT), (10, LEFT)], True),
}
# Walking with a paper (paper.png: toward us, then to the left, in a body cell). Toward us, the walk's arms from row ARMS[0] to before
# ARMS[1] are those of the body holding the mug (column 1, whose arms lie HELD rows lower), beside the paper's middle columns PAPER_X,
# which keep the walk's chest; the paper and the hands go over them. To the left, the paper is on the standing body (column 8) and moves
# with the neck; in a step the arm swung forward (the body's pixels in rows SWING left of column FORE) is taken away, all but a thing a
# top carries there, and the hand of the standing body's arm (box NEAR_HAND, rows then columns) goes on the paper's edge.
CARRY = {'carry-front', 'carry-side'}
ARMS, HELD, PAPER_X = (28, 41), 3, (21, 31)
STAND, SWING, FORE, NEAR_HAND = 8, (31, 42), 18, ((37, 40), (23, 28))
# The standing body's arm to the left, whose colours are a sleeve's (rows then columns): a thing in other colours is the top's own.
NEAR_ARM = ((17, 40), (22, 30))
# The body's colours a person's own take the place of: the sweater's and the trousers' ramps, light to dark, and the hands' skin.
SWEATER = [(86, 141, 164), (63, 107, 131), (43, 77, 98), (31, 52, 64)]
TROUSERS = [(72, 72, 72), (54, 54, 54), (34, 34, 35)]
SKIN = [(253, 210, 161), (213, 153, 97)]
# The shoes' colours, the same on everyone.
SHOES = {(92, 61, 40), (61, 38, 22), (38, 25, 17)}
RAMPS = SHOES.union(SWEATER, TROUSERS, SKIN)
OUTLINE = (1, 1, 1, 255)
# A head's own colours a person's take the place of: its skin, light to dark, and its eyes, brows and mouth lines, dark to light (people.json's
# `features`, in this order).
FACE = [*SKIN, (157, 100, 75)]
FEATURES = [(58, 37, 29), (95, 60, 45), (121, 71, 47)]
# On a skin darker than DIM (luma), the features are INK and the skin's darkest shade, the mouth's, is DEEPER times itself, or they sink
# into the face.
DIM, INK, DEEPER = 115, (26, 16, 14), 0.72


def squat(cell, neck):
    """A body seated from behind with its torso shortened, rows dropped evenly from its middle, so its hem lands on SEAT_BEHIND, and its
    shins dropped, its heels right under its seat."""
    hem = last_row(cell) - HEM
    drop = max(NECK_BEHIND - neck + hem - SEAT_BEHIND, 0)
    band = range(max(neck + 4, hem - 3 * drop), hem - 1)
    gone = {band[int(i)] for i in np.linspace(0, len(band) - 1, drop)} if drop else set()
    gone |= set(range(hem + 2, hem + 2 + SHINS))
    rows = [r for r in range(cell.shape[0]) if r not in gone]
    out = np.zeros_like(cell)
    out[:len(rows)] = cell[rows]
    return out


def over(base, top):
    """`top` drawn over `base`, both RGBA arrays of one size, alpha kept whole (pixel art)."""
    out = base.copy()
    m = top[:, :, 3] > 0
    out[m] = top[m]
    return out


def last_row(a):
    return int(np.nonzero(a[:, :, 3].any(axis=1))[0][-1])


def placed(a, y0):
    """`a` with its row 0 on row `y0` of a cell, what falls outside the cell cut off."""
    out = np.zeros((CH, CW, 4), np.uint8)
    top, bottom = max(y0, 0), min(y0 + a.shape[0], CH)
    out[top:bottom] = a[top - y0:bottom - y0]
    return out


def column(body, tops, col):
    """Body column `col`, shortened when it sits with its back to us, and its neck row."""
    cell = body[:, BW * col:BW * col + BW]
    if col in BEHIND:
        cell = squat(cell, tops[col])
    return cell, tops[col]


def hanging(cell, waist):
    """What hangs below a body's waist besides its legs (a bag, an apron, a coat's skirts), with the outline round it, else clear."""
    top = last_row(cell * np.any([(cell[:, :, :3] == t).all(axis=2) for t in SWEATER], axis=0)[:, :, None])
    ramps = SHOES.union(TROUSERS, SKIN, () if top - waist >= SKIRTS else SWEATER)
    drawn, dark = cell[:, :, 3] > 0, cell[:, :, :3].sum(axis=2) <= 9
    own = np.array([[tuple(int(v) for v in p[:3]) not in ramps for p in row] for row in cell]) & drawn & ~dark
    own[:waist] = False
    near = np.pad(own, 1)
    near = np.any([np.roll(near, (y, x), (0, 1)) for y in (-1, 0, 1) for x in (-1, 0, 1)], axis=0)[1:-1, 1:-1]
    near[:waist] = False
    out = cell.copy()
    out[~(own | near & drawn & dark)] = 0
    return out


def on_chair(body, col):
    """Body column `col` seated on a chair toward us: its upper body over the chair's legs, what hangs from it over them."""
    cell, legs = body[:, BW * col:BW * col + BW], body[:, BW * LEGS:BW * LEGS + BW]
    out = np.concatenate([cell[:WAIST[col]], legs[:last_row(legs) + 1]])
    hung = hanging(cell, WAIST[col])[:out.shape[0]]
    out[:hung.shape[0]] = over(out[:hung.shape[0]], hung)
    return out


def carried(body, tops, col, paper):
    """Walk column `col` of `body` (in any kind of top) holding the paper (see CARRY): `paper` holds its cells toward us and to the
    left, and the sweater's body, whose pixels say where the swung arm is."""
    cell = body[:, BW * col:BW * col + BW].copy()
    if col not in LEFT_WALK:
        held, (top, end), (left, right) = body[:, BW:2 * BW], ARMS, PAPER_X
        cell[top:end, :left] = held[top + HELD:end + HELD, :left]
        cell[top:end, right:] = held[top + HELD:end + HELD, right:]
        return over(cell, paper['front'])
    stand, dy = body[:, BW * STAND:BW * STAND + BW], tops[col] - tops[STAND]
    if col != STAND:
        swung = np.zeros(cell.shape[:2], bool)
        swung[SWING[0]:SWING[1], :FORE] = paper['base'][SWING[0]:SWING[1], BW * col:BW * col + FORE, 3] > 0
        (r0, r1), (c0, c1) = NEAR_ARM
        sleeve = {colour(p) for p in stand[r0:r1, c0:c1].reshape(-1, 4) if p[3]}
        drawn, dark = cell[:, :, 3] > 0, cell[:, :, :3].astype(int).sum(axis=2) <= 9
        own = np.array([[colour(p) not in sleeve and colour(p) not in RAMPS for p in row] for row in cell]) & drawn & ~dark
        own = pieces(own & swung, 6)
        cell[swung & ~(own | grown(own) & dark & drawn)] = 0
        drawn = cell[:, :, 3] > 0
        cell[swung & ~drawn & grown(drawn & ~dark, diagonal=False)] = OUTLINE
    sheet = np.zeros_like(paper['side'])
    sheet[dy:] = paper['side'][:sheet.shape[0] - dy]
    cell = over(cell, sheet)
    (r0, r1), (c0, c1) = NEAR_HAND
    hand = stand[r0:r1, c0:c1]
    skin = np.array([[colour(p) in SKIN for p in row] for row in hand]) & (hand[:, :, 3] > 0)
    mine = skin | grown(skin) & (hand[:, :, 3] > 0) & (hand[:, :, :3].astype(int).sum(axis=2) <= 9)
    cell[r0 + dy:r1 + dy, c0:c1][mine] = hand[mine]
    return cell


def colour(p):
    return tuple(int(v) for v in p[:3])


def grown(m, diagonal=True):
    """`m` and every pixel touching it, on a side (and, with `diagonal`, a corner)."""
    n = np.pad(m, 1)
    steps = [(y, x) for y in (-1, 0, 1) for x in (-1, 0, 1) if diagonal or not (y and x)]
    return np.any([n[1 + y:n.shape[0] - 1 + y, 1 + x:n.shape[1] - 1 + x] for y, x in steps], axis=0)


def pieces(m, least):
    """`m`'s pieces (side to side) of at least `least` pixels."""
    out, left = np.zeros_like(m), m.copy()
    while left.any():
        piece = np.zeros_like(m)
        piece[tuple(np.argwhere(left)[0])] = True
        while True:
            more = grown(piece, diagonal=False) & m
            if (more == piece).all():
                break
            piece = more
        left &= ~piece
        if piece.sum() >= least:
            out |= piece
    return out


def frame(body, tops, col, chair, paper=None):
    """Body column `col` (with `chair`, seated on a chair toward us; with `paper`, walking with it) placed in its cell, the cell row its
    head's top goes on, and how many rows from the cell's top it draws over the head (0: none)."""
    cell, neck = column(body, tops, col)
    if chair:
        cell = on_chair(body, col)
    if paper:
        cell = carried(body, tops, col, paper)
    if col in BEHIND:
        y0 = NECK_BEHIND - neck
    else:
        y0 = FEET - last_row(column(body, tops, 2)[0] if col in WALK else cell)
    return placed(cell, y0), y0 + neck + SINK - HH, (y0 + neck + SINK if col == SIP else 0)


def worn(cell, hy, cover, head, face):
    """A frame as drawn: the body `cell`, head `face` of `head` with its top on row `hy`, then the body's first `cover` rows over it."""
    out = over(cell, placed(head[:, HW * face:HW * face + HW], hy))
    if cover:
        out[:cover] = over(out[:cover], cell[:cover])
    return out


def ramp(gen, colour):
    """`colour` shaded as `gen` is from its first, by brightness."""
    return [tuple(int(min(255, round(v * luma(g) / luma(gen[0])))) for v in colour) for g in gen]


def luma(c):
    return 0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2]


def skinned(colour):
    """A skin of colour `colour`, shaded as FACE is; its first two are the hands' SKIN."""
    return [tuple(int(round(v * s / l)) for v, s, l in zip(colour, shade, FACE[0])) for shade in FACE]


def skin_swaps(colour):
    """What the key colours become in skin `colour`, on a dark one the eyes and lines too, as figures.gen.ts writes it."""
    tones = skinned(colour)
    if luma(colour) >= DIM:
        return swaps(FACE, tones)
    tones[2] = tuple(int(v * DEEPER) for v in tones[2])
    return swaps([*FACE, *FEATURES], [*tones, *[INK] * len(FEATURES)])


def box(cell):
    """Where `cell` is drawn, as figures.gen.ts writes it: [top row, first column, column past the last]."""
    ys, xs = np.nonzero(cell[:, :, 3])
    return f'[{ys.min()}, {xs.min()}, {xs.max() + 1}]'


def swaps(body, theirs):
    """What each of the body's colours becomes, as figures.gen.ts writes it: [body's, theirs] pairs, those that stay as they are left out."""
    return '[' + ', '.join(f'[{hexed(a)}, {hexed(b)}]' for a, b in zip(body, theirs) if tuple(a) != tuple(b)) + ']'


def palette(name, gen, colours):
    """figures.gen.ts's `name`: what the body's ramp `gen` becomes in each of `colours`, by its name."""
    rows = [f"  {k}: {swaps(gen, gen if tuple(c) == gen[0] else ramp(gen, c))}," for k, c in colours.items()]
    return f'export const {name}: Record<string, Swaps> = {{\n' + '\n'.join(rows) + '\n};\n'


def hexed(c):
    return f'0x{c[0]:02x}{c[1]:02x}{c[2]:02x}'


def main():
    meta = json.load(open(os.path.join(HERE, 'people.json')))
    body = np.array(Image.open(os.path.join(HERE, 'body.png')).convert('RGBA'))
    heads = {k: np.array(Image.open(os.path.join(HERE, f'{k}-head.png')).convert('RGBA')) for k in meta['people']}
    out = os.path.join(WEB, 'public', 'town', 'agents')
    shutil.rmtree(out, ignore_errors=True)
    os.makedirs(os.path.join(out, 'body'))
    os.makedirs(os.path.join(out, 'heads'))
    os.makedirs(os.path.join(out, 'worn'))
    kinds = {k: np.array(Image.open(os.path.join(HERE, f'body-{k}.png')).convert('RGBA')) for k in meta['kinds']}
    for k in kinds:
        os.makedirs(os.path.join(out, 'body', k))
    for k in meta['order']:
        Image.fromarray(heads[k]).save(os.path.join(out, 'heads', f'{k}.png'), optimize=True)
    on_head = {k: np.array(Image.open(os.path.join(HERE, f'worn-{k}.png')).convert('RGBA')) for k in [*meta['worn'], *meta['hats']]}
    for k, layer in on_head.items():
        Image.fromarray(layer).save(os.path.join(out, 'worn', f'{k}.png'), optimize=True)
    sheets = np.array(Image.open(os.path.join(HERE, 'paper.png')).convert('RGBA'))
    paper = {'front': sheets[:, :BW], 'side': sheets[:, BW:2 * BW], 'base': body}
    placing, figures, kind_figures = [], {name: [] for name in SHEETS}, {name: [] for name in SHEETS}
    for name, (cells, right) in SHEETS.items():
        held = paper if name in CARRY else None
        frames = [(col, face, *frame(body, meta['tops'], col, chair=name == 'chair-front', paper=held)) for col, face in cells]
        sheet = np.concatenate([f[2][:, ::-1] if right else f[2] for f in frames], axis=1)
        Image.fromarray(sheet).save(os.path.join(out, 'body', f'{name}.png'), optimize=True)
        for k, worn_body in kinds.items():
            theirs = [frame(worn_body, meta['tops'], col, chair=name == 'chair-front', paper=held) for col, _ in cells]
            assert [t[1:] for t in theirs] == [f[3:] for f in frames], f'{k} is not placed as the sweater is in {name}'
            Image.fromarray(np.concatenate([t[0][:, ::-1] if right else t[0] for t in theirs], axis=1)).save(
                os.path.join(out, 'body', k, f'{name}.png'), optimize=True)
            first = over(theirs[0][0], placed(on_head[k][:, HW * cells[0][1]:HW * cells[0][1] + HW], theirs[0][1])) if k in on_head else theirs[0][0]
            kind_figures[name].append(f'{k}: {box(first[:, ::-1] if right else first)}')
        placing.append(f"  '{name}': {{ right: {'true' if right else 'false'}, frames: [{', '.join(f'[{face}, {hy}, {cover}]' for _, face, _, hy, cover in frames)}] }},")
        for k in meta['order']:
            _, face, cell, hy, cover = frames[0]
            first = worn(cell, hy, cover, heads[k], face)
            figures[name].append(box(first[:, ::-1] if right else first))
    hy = frame(body, meta['tops'], 2, chair=False)[1]
    boxes, people = [], []
    for k in meta['order']:
        ys, xs = np.nonzero(placed(heads[k][:, :HW], hy)[:, :, 3])
        boxes.append(f'[{xs.min()}, {ys.min()}, {xs.max() + 1}, {ys.max() + 1}]')
        who = meta['people'][k]
        people.append(f"  {{ head: '{k}', top: '{who['sweater']}', bottom: '{who['trousers']}', features: {swaps(FEATURES, who['features'])}, ownSkin: {skin_swaps(who['skin'])} }},")
    rows = '\n'.join(f"  '{name}': [{', '.join(f)}]," for name, f in figures.items())
    kind_rows = '\n'.join(f"  '{name}': {{ {', '.join(f)} }}," for name, f in kind_figures.items())
    worn_boxes = []
    for k, layer in on_head.items():
        ys, xs = np.nonzero(placed(layer[:, :HW], hy)[:, :, 3])
        worn_boxes.append(f"  {k}: {{ hat: {'true' if k in meta['hats'] else 'false'}, box: [{xs.min()}, {ys.min()}, {xs.max() + 1}, {ys.max() + 1}] }},")
    with open(os.path.join(CORE, 'src', 'figures.gen.ts'), 'w') as gen:
        gen.write(
            '// Made by tools/sprites/people.py from the people\'s layers: never edit by hand.\n'
            '/** What colours of the shared body become, as [the body\'s, theirs], 0xRRGGBB. */\n'
            'export type Swaps = readonly (readonly [number, number])[];\n'
            '/** The people, in look order: their head\'s sheet (public/town/agents/heads/<head>.png), the colours of their own sweater (of\n'
            ' *  TOPS) and trousers (of BOTTOMS), and what the key colours of a head and of the body\'s hands become on them: their `features`\n'
            ' *  (eyes, brows and mouth lines) in any skin that does not darken them itself, and their `ownSkin`. */\n'
            'export const PEOPLE: readonly { head: string; top: string; bottom: string; features: Swaps; ownSkin: Swaps }[] = [\n'
            + '\n'.join(people) + '\n];\n'
            '/** The colours a sweater can be, by name. */\n'
            + palette('TOPS', SWEATER, meta['sweaters'])
            + '/** The colours trousers can be, by name. */\n'
            + palette('BOTTOMS', TROUSERS, meta['trousers'])
            + '/** The skins a face and hands can have besides the person\'s own, by name. */\n'
            + 'export const SKINS: Record<string, Swaps> = {\n' + '\n'.join(f'  {k}: {skin_swaps(c)},' for k, c in meta['skins'].items()) + '\n};\n' +
            '/** The kinds of top a body can wear besides the sweater, each its own sheets (public/town/agents/body/<kind>/). */\n'
            'export const KINDS: readonly string[] = [' + ', '.join(f"'{k}'" for k in meta['kinds']) + '];\n' +
            '/** Each agents\' sheet, by name: whether it faces right (its heads mirrored), and per frame the head drawn (0 toward us, 1 away,\n'
            ' *  2 to the left), the cell row its top goes on, and how many rows from the cell\'s top the body draws over it again. */\n'
            'export const POSES: Record<string, { right: boolean; frames: readonly (readonly [number, number, number])[] }> = {\n'
            + '\n'.join(placing) + '\n};\n'
            '/** Each agents\' sheet, by name: for each person, its first frame\'s figure as [top row, first column, column past the last], in\n'
            ' *  sheet pixels. */\n'
            f'export const FIGURES: Record<string, readonly (readonly [number, number, number])[]> = {{\n{rows}\n}};\n'
            '/** The same for each kind of top alone, with what it carries and wears on the head. */\n'
            f'export const KIND_FIGURES: Record<string, Readonly<Record<string, readonly [number, number, number]>>> = {{\n{kind_rows}\n}};\n'
            '/** What a kind of top wears on the head (public/town/agents/worn/<kind>.png, in a head\'s three cells): whether it is a `hat`,\n'
            ' *  which hides the hair above it, and its box toward the viewer in walk-front\'s first frame, as HEADS gives a head\'s. */\n'
            'export const WORN: Record<string, { hat: boolean; box: readonly [number, number, number, number] }> = {\n'
            + '\n'.join(worn_boxes) + '\n};\n'
            '/** Each person\'s head alone, toward the viewer in walk-front\'s first frame, as [left, top, right, bottom] (right and bottom past\n'
            ' *  its last), in sheet pixels. */\n'
            f'export const HEADS: readonly (readonly [number, number, number, number])[] = [{", ".join(boxes)}];\n')


if __name__ == '__main__':
    main()
