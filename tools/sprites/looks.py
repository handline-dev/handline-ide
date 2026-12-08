# The people: per person, a picture an image model drew from the base figure (front, back and side, dressed and with
# hair), snapped to its own pixel grid: people/<n>.png. Its hair and clothes are taken onto the base figure, so they
# move with every frame: what is worn on the head as a layer moved with the head; the shirt's own pixels onto the base
# torso; the sleeves', trousers' and shoes' colours onto the limbs. Skin is a palette swap of the base skin.
import colorsys
import os
from collections import Counter
from functools import lru_cache
import numpy as np
from PIL import Image
import gen as g
from gen import K, H_, W_, shift

SKIN_BASE = [(252, 233, 216), (253, 208, 178), (249, 175, 137), (245, 170, 131), g.EAR, g.EAR_D]
COLLAR = (234, 233, 235)
VIEWS = ('front', 'back', 'side')  # left to right in a person's picture
HEAD_ROWS = 43  # the base head is the rows above this; the torso the rows from it
RISE, SIDE, BACK = 4, 2, 4  # how far a hat or hair may reach over the bare skull, beside it, and behind it
DRAPE = 4  # rows under the head that what is worn on it may hang (a hijab on the shoulders); a look may set its own
FACE = np.s_[34:38, 19:28]  # the front head's cheeks and nose, below the eyes: the picture's own skin
MOUTH_ROWS = np.s_[36:42, 17:31]  # where a front face's mouth is
CROWN = 28  # the front head's rows above the forehead: hair and what is worn there
CHIN = np.s_[38:44, 14:34]  # under the front face's mouth: a beard
EYES = 30  # from the eyes' row down a mark on the back of a head reads as a face
EYE = (2, 3)  # an eye's width and height, front and side
EYE_ROWS = (29, 40)  # where an eye's middle may be on a front face
BASE_EYE = (34, 19, 47)  # the base face's eyes: top row, the left one's left column, twice the face's middle column
# each person's skin tone, the base's main skin tone becomes this
LOOKS = [dict(skin=c) for c in (
    (254, 200, 167), (171, 111, 77), (172, 110, 77), (250, 222, 200), (254, 209, 162), (254, 209, 164),
    (139, 83, 53), (254, 209, 161), (187, 124, 85), (242, 196, 148), (254, 209, 162), (254, 208, 162),
    (138, 80, 50))]
LOOKS[0].update(drape=1)  # a beard ends at the collar
LOOKS[3].update(drape=0)  # a bob ends at the jaw; the jacket under it is its grey
LOOKS[11].update(drape=0)  # short curls end at the nape; the sweater's collar is the torso's
LOOKS[2].update(cap=(6, 3))  # an afro: the head with its hair a little rounder than a cap
LOOKS[10].update(glasses=True)  # drawn round the eyes: the picture's are uneven


def dark(c, k=0.72):
    return tuple(int(v * k) for v in c)


def light(c, k=0.3):
    return tuple(int(v + (255 - v) * k) for v in c)


def skin_tones():
    """Per person, the base skin colours (hex) and the tone each becomes: a swap Town makes on the base sheets."""
    hx = lambda c: '#%02x%02x%02x' % tuple(c)
    S = np.array(SKIN_BASE[1], float)
    out = []
    for look in LOOKS:
        r = np.array(look['skin'], float) / S
        out.append({hx(c): hx(np.clip(np.round(np.array(c) * r), 0, 255).astype(int)) for c in SKIN_BASE})
    return out


# ---------- reading a person's picture ----------

def near(a, cs, tol):
    return np.any([np.abs(a[..., :3].astype(int) - c).sum(-1) < tol for c in cs], 0) & (a[..., 3] > 0)


def is_dark(a):
    return (a[..., 3] > 0) & (a[..., :3].astype(int).sum(-1) < 60)


def figures(n):
    """The person's three figures, each cut to its box, background clear, with the box's corner in the picture."""
    S = np.array(Image.open(os.path.join(g.SOURCE, g.B['people'], f'{n}.png')).convert('RGBA'))
    s = S.astype(int)
    r, gg, b = s[..., 0], s[..., 1], s[..., 2]
    # the key, and its dark fringe snapped onto an outline's edge (purple cloth has far more blue than red)
    S[((r > 170) & (b > 170) & (gg < 110)) | ((r > 90) & (r > 2.5 * gg) & (b > 2.5 * gg) & (np.abs(r - b) < 30))] = 0
    cols = np.nonzero(S[..., 3].any(0))[0]
    runs = np.split(cols, np.nonzero(np.diff(cols) > 4)[0] + 1)
    runs = [r for r in runs if len(r) >= 8]
    assert len(runs) == 3, f'{n}.png: {len(runs)} figures, not front, back and side apart'
    out = []
    for r in sorted(runs, key=lambda r: r[0]):
        sub = S[:, r[0]:r[-1] + 1]
        rows = np.nonzero(sub[..., 3].any(1))[0]
        out.append((sub[rows[0]:rows[-1] + 1], (int(r[0]), int(rows[0]))))  # the figure, and where it is
    return out


def base_cell(view):
    sheet = np.array(Image.open(g.sheet_path()).convert('RGBA'))
    r = VIEWS.index(view)
    return sheet[r * 80:r * 80 + 80, 0:W_]


def put(F, x0, y0):
    C = np.zeros((H_, W_, 4), np.uint8)
    h, w = F.shape[:2]
    sy, sx, ty, tx = max(0, -y0), max(0, -x0), max(0, y0), max(0, x0)
    hh, ww = min(h - sy, H_ - ty), min(w - sx, W_ - tx)
    if hh > 0 and ww > 0:
        C[ty:ty + hh, tx:tx + ww] = F[sy:sy + hh, sx:sx + ww]
    return C


def align(F, B, rows):
    """The figure moved to where it best matches the base cell in these rows: the same colours, the same lines."""
    ys, xs = np.nonzero(B[..., 3] > 0)
    gx, gy = int((xs.min() + xs.max()) / 2 - F.shape[1] / 2), int(ys.max()) + 1 - F.shape[0]  # feet on the feet
    m = np.zeros((H_, W_), bool)
    m[rows[0]:rows[1]] = True
    best, out = -1, None
    for dy in range(-4, 9):  # the picture's figure is often a little taller than the base
        for dx in range(-6, 7):
            C = put(F, gx + dx, gy + dy)
            same = (np.abs(C[..., :3].astype(int) - B[..., :3]).sum(-1) < 40) & (C[..., 3] > 0) & (B[..., 3] > 0)
            sc = (same & m).sum() + 2 * (is_dark(C) & is_dark(B) & m).sum()
            if sc > best:
                best, out = sc, (gx + dx, gy + dy)
    return out


def mode(a, m):
    px = [tuple(int(v) for v in p[:3]) for p in a[m]]
    return max(set(px), key=px.count) if px else None


def components(m, diag=True):
    """Each 8-connected (4-connected, without diag) group of a mask, as a list of masks."""
    seen = np.zeros_like(m)
    out = []
    for y, x in zip(*np.nonzero(m)):
        if seen[y, x]:
            continue
        comp = np.zeros_like(m)
        todo = [(y, x)]
        seen[y, x] = True
        while todo:
            cy, cx = todo.pop()
            comp[cy, cx] = True
            for dy in (-1, 0, 1):
                for dx in (-1, 0, 1):
                    if not diag and dx and dy:
                        continue
                    ny, nx = cy + dy, cx + dx
                    if 0 <= ny < H_ and 0 <= nx < W_ and m[ny, nx] and not seen[ny, nx]:
                        seen[ny, nx] = True
                        todo.append((ny, nx))
        out.append(comp)
    return out


def neighbours(m):
    o = m.copy()
    for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
        o |= shift(m, dx, dy)
    return o


def around(m):
    """The mask and its eight neighbours."""
    o = m.copy()
    for dx in (-1, 0, 1):
        for dy in (-1, 0, 1):
            o |= shift(m, dx, dy)
    return o


def ear_pixels(C, B, m):
    """The picture's ears, where the base head has an ear (2 px around it): up to 16 pixels in the base's ear colours
    (the model kept them), or a patch of 2 to 16 pixels of any colour that touches no other colour (one it drew in the
    person's skin)."""
    ear_cs = (g.EAR, g.EAR_D)
    base_ears = near(B, ear_cs, 4)
    base_ears[HEAD_ROWS:] = False
    box = np.zeros((H_, W_), bool)
    for comp in components(base_ears):
        ys, xs = np.nonzero(comp)
        box[max(0, ys.min() - 2):ys.max() + 3, max(0, xs.min() - 2):xs.max() + 3] = True
    out = np.zeros((H_, W_), bool)
    small = lambda comp: 2 <= comp.sum() <= 16
    for comp in components(m & near(C, ear_cs, 40) & box):
        if comp.sum() <= 16:
            out |= comp
    for comp in components(m & ~is_dark(C) & box & ~out):
        if small(comp) and not (neighbours(comp) & ~comp & m & ~is_dark(C) & ~out).any():
            out |= comp
    return out


@lru_cache(None)
def person(n):
    """What person n wears, read from their picture: per view the hair layer and the torso, and the limb colours."""
    figs = figures(n)
    out = {}
    # where each figure goes in the cell: by its head and by its body. A head seen from behind is all hair, nothing
    # to match: it keeps the front head's place on its body, as the picture drew the views alike.
    at = {}
    for view, (F, (cx, cy)) in zip(VIEWS, figs):
        B = base_cell(view)
        (hx, hy), (bx, by) = align(F, B, (0, HEAD_ROWS)), align(F, B, (HEAD_ROWS, H_))
        hx = min(max(hx, bx - 1), bx + 1)  # hair over the ears leaves the head's sideways place loose: the body's, near
        at[view] = dict(head=(hx - cx, hy - cy), body=(bx - cx, by - cy))
    f = at['front']
    at['back']['head'] = tuple(np.add(at['back']['body'], np.subtract(f['head'], f['body'])))
    place_ = lambda view, k: put(figs[VIEWS.index(view)][0], *np.add(at[view][k], figs[VIEWS.index(view)][1]))
    r = np.array(LOOKS[n]['skin'], float) / np.array(SKIN_BASE[1], float)
    tone = {c: tuple(int(v) for v in np.clip(np.round(np.array(c) * r), 0, 255)) for c in SKIN_BASE}
    face = place_('front', 'head')[FACE]
    # the picture's own skin tones: what is near a base skin tone there (not a beard or a moustache) and warm, red well
    # over blue (grey or white hair is near a pale skin tone, but neutral)
    warm = face[..., 0].astype(int) - face[..., 2].astype(int) >= 25
    skin = SKIN_BASE[:4] + [tuple(int(v) for v in p[:3]) for p in face[near(face, SKIN_BASE[:4], 150) & warm]]
    # the clothes' colours, counted over all three views' bodies
    body_n = Counter(tuple(int(v) for v in p[:3]) for v in VIEWS for b in [place_(v, 'body')[HEAD_ROWS + 2:]]
                     for p in b[b[..., 3] > 0])
    for view in VIEWS:
        B = base_cell(view)
        Bd = place_(view, 'body')
        out[view] = dict(hair=head_layer(place_(view, 'head'), B, skin, tone, body_n, view, LOOKS[n].get('drape', DRAPE),
                                         LOOKS[n].get('cap', (RISE, SIDE))),
                         torso=torso_layer(Bd, B, skin), body=Bd)
    out['back']['hair'] = back_head(out['back']['hair'], out['front']['hair'], base_cell('back'), tone)
    out['front']['hair'], eye = front_eyes(out['front']['hair'], tone, LOOKS[n].get('glasses', False))
    out['side']['hair'] = side_eye(out['side']['hair'], tone, eye, LOOKS[n].get('glasses', False))
    Bf, Cf = base_cell('front'), out['front']['body']
    arm = np.zeros((H_, W_), bool)
    (roots, aw, _), r0 = g.B['arm'], g.B['shoe'][0]
    for i, (x, y) in enumerate(roots):  # the base's upper arms under the sleeves, front, less the column by the body
        c0 = x - aw // 2 + i
        arm[y + 1:y + 8, c0:c0 + aw - 1] = True
    arm &= ~is_dark(Cf)
    bare = near(Cf, skin, 40)
    px = [tuple(int(v) for v in p[:3]) for p in Cf[arm & ~bare]]
    common = [c for c in set(px) if px.count(c) >= len(px) / 4]
    sleeve = max(common, key=px.count) if common else None  # a pattern (stripes, checks): its main colour
    long_ = sleeve is not None and (arm & ~bare).sum() > arm.sum() / 2
    legs_m = near(Bf, (g.PANTS, g.PANTS_D), 12) & (np.arange(H_)[:, None] >= g.B['crotch'] + 3) & (np.arange(H_)[:, None] < r0 - 1)
    legs_m &= ~is_dark(Cf)
    legs = mode(Cf, legs_m) or g.PANTS
    feet = np.nonzero(Cf[..., 3].any(1))[0].max()  # the shoes: the picture's own lowest rows, wherever its feet are
    low_m = (np.arange(H_)[:, None] > feet - 4) & (Cf[..., 3] > 0) & ~near(Cf, (legs,), 40) & ~near(Cf, skin, 40)
    # black shoes are as dark as a line: then the darkest that is not the outline's own black
    shoes = mode(Cf, low_m & ~is_dark(Cf)) or mode(Cf, low_m & (Cf[..., :3].astype(int).sum(-1) > 10))
    chest = out['front']['torso'][:g.B['side']['waist'] - 4, 17:31]  # between the sleeves
    out.update(sleeve=sleeve if long_ else None, legs=legs, shoes=shoes, top=mode(chest, chest[..., 3] > 0))
    return out


def head_layer(C, B, skin, tone, body_n, view, drape, cap):
    """The picture's whole head (face, ears, hair and what is worn on it) as one piece over the base head, its skin in
    the person's tone. Taken whole, not as a difference from the base head, so its lines and its face stay its own."""
    yy = np.arange(H_)[:, None] + np.zeros((1, W_), int)
    on = C[..., 3] > 0
    top = on & (yy < HEAD_ROWS - 2) & ~is_dark(C) & ~near(C, skin, 30)
    pal = {tuple(int(v) for v in p[:3]) for p in C[top]}
    low = (near(C, list(pal), 20) if pal else np.zeros_like(on)) & (yy < HEAD_ROWS + drape)
    low |= is_dark(C) & neighbours(low) & (yy < HEAD_ROWS + drape)
    m = on & ((yy < HEAD_ROWS) | low)
    chin = on & is_dark(C) & (yy == HEAD_ROWS) & shift(m & (yy < HEAD_ROWS), 0, 1)
    m |= chin
    for comp in components(m):  # what only shares a colour with the hair (boots, a belt)
        if not comp[:HEAD_ROWS].any():
            m &= ~comp
    # the head's outline is one pixel round its colours: line outside that (the model kept the reference's ears'
    # outline beside a hijab) goes, from the outside in
    for _ in range(3):
        colour = m & ~is_dark(C)
        extra = m & is_dark(C) & ~neighbours(colour) & neighbours(~m)
        if not extra.any():
            break
        m &= ~extra
    out = np.zeros((H_, W_, 4), np.uint8)
    out[m] = C[m]
    bare = m & near(C, skin, 30)
    ears = ear_pixels(C, B, m)
    bare &= ~ears
    for comp in components(bare):  # skin is the face's: a skin-like patch apart from it is a light in the hair
        if not comp[30:].any():
            bare &= ~comp
    base_tones = np.array(SKIN_BASE[:4], int)
    # skin: the face's main colour is the base's skin tone (a model may draw the whole face in its lit tone); the other
    # skin colours the base tone nearest their step from it; then the person's
    main = np.array(mode(C, bare) or g.SKIN, int)
    for y, x in zip(*np.nonzero(bare)):
        k = int(np.abs(base_tones - (C[y, x, :3].astype(int) - main + g.SKIN)).sum(-1).argmin())
        out[y, x, :3] = tone[SKIN_BASE[k]]
    # the mouth: below the eyes, darker than the face; where the person's tone makes it nearly the face's own colour
    # (a dark skin), it takes a lip tone that reads
    if view == 'front':
        lips = np.zeros_like(bare)
        lips[MOUTH_ROWS] = True
        lips &= bare & (C[..., :3].astype(int).sum(-1) < main.sum() - 30)
        face_c = np.array(tone[g.SKIN], int)
        if lips.any() and np.abs(out[lips][:, :3].astype(int) - face_c).sum(-1).mean() < 60:
            out[lips, :3] = dark(tuple(face_c), 0.65)
    # ears in the face's own tone, the inner column of their middle rows in its shade (the model drew them darker)
    for comp in components(ears):
        ys = np.nonzero(comp.any(1))[0]
        for y in ys:
            xs = np.nonzero(comp[y])[0]
            inner = xs[np.abs(xs - W_ / 2).argmin()]
            for x in xs:
                shade = x == inner and len(xs) > 1 and ys[0] < y < ys[-1]
                out[y, x, :3] = tone[g.SKIN_D if shade else g.SKIN]
    # a few pixels of the clothes' colours in the head: snapping put a mouth, a braid's sheen or the scalp between
    # braids on the nearest colour of the shirt or trousers. Such a colour, rare in the head and common in the body
    # (or one or two pixels of any colour), takes its neighbours' colour
    count = lambda mask: Counter(tuple(int(v) for v in p[:3]) for p in C[mask])
    head_n = count(m)
    stray = lambda c: head_n[c] <= 2 or (head_n[c] < 30 and 4 * head_n[c] < body_n[c])
    for y, x in zip(*np.nonzero(m & ~is_dark(C))):
        if stray(tuple(int(v) for v in C[y, x, :3])):
            win = out[max(0, y - 1):y + 2, max(0, x - 1):x + 2].copy()
            src = C[max(0, y - 1):y + 2, max(0, x - 1):x + 2]
            ok = (win[..., 3] > 0) & ~is_dark(win) & ~np.array([[stray(tuple(int(v) for v in q[:3])) for q in r] for r in src])
            c = mode(win, ok)
            if c:
                out[y, x] = (*c, 255)
            elif y >= HEAD_ROWS - 4:  # the collar under the head, with nothing of the head round it
                out[y, x] = 0
    # black inside the hair, away from the face: the model's darkest hair shade or strand tips, which read as lines
    # (a band round the neck, ticks over the collar). It takes the hair colour beside it.
    # Only a black area two pixels thick or more: a one-pixel line in the hair (a cap's edge, a bun) is drawn there.
    sk = around(bare | ears)
    dk = m & is_dark(out) & ~sk & ~neighbours(~m | (out[..., 3] == 0))
    sq = dk & shift(dk, 1, 0) & shift(dk, 0, 1) & shift(dk, 1, 1)  # each 2x2 block's lower right corner
    thick = sq | shift(sq, -1, 0) | shift(sq, 0, -1) | shift(sq, -1, -1)
    for _ in range(8):
        col = m & ~is_dark(out)
        inner = thick & is_dark(out) & neighbours(col)
        if not inner.any():
            break
        for y, x in zip(*np.nonzero(inner)):
            win = out[max(0, y - 1):y + 2, max(0, x - 1):x + 2]
            ok = (win[..., 3] > 0) & ~is_dark(win)
            c = mode(win, ok)
            if c:
                out[y, x] = (*c, 255)
    # strand tips on the hair's lower edge, hair and line or collar in turn: the hair runs on, with one line under it
    hair = lambda: (m & near(out, list(pal), 20)) if pal else np.zeros_like(m)
    filled = np.zeros_like(m)
    for _ in range(4):
        h = hair()
        nh = m & ~h & ~sk
        dk = nh & is_dark(out)  # a line between strands may be two pixels wide, anything else one
        left, right = shift(h, 1, 0) | shift(dk, 1, 0) & shift(h, 2, 0), shift(h, -1, 0) | shift(dk, -1, 0) & shift(h, -2, 0)
        gap = nh & left & right & (shift(h, 1, 0) | shift(h, -1, 0) & dk) & (yy >= HEAD_ROWS - 4)
        teeth = gap & (~is_dark(out) | ~shift(m, 0, -1) | shift(h, 0, 1))
        if not teeth.any():
            break
        for y, x in zip(*np.nonzero(teeth)):
            out[y, x] = out[y, x - 1] if h[y, x - 1] else out[y, x + 1] if h[y, x + 1] else out[y, x - 2]
        filled |= teeth
    h = hair()
    for y in np.nonzero(filled.any(1))[0]:
        xs = np.nonzero(filled[y])[0]
        for x in range(max(0, xs.min() - 1), min(W_, xs.max() + 2)):
            if y + 1 < H_ and h[y, x] and not m[y + 1, x]:
                out[y + 1, x] = (*K, 255)
                m[y + 1, x] = True
    out = within_head(out, B, view, *cap)
    low = np.arange(H_)[:, None] >= HEAD_ROWS - 4
    for _ in range(3):  # lines low on the head left bordering nothing of it (a collar's, taken away above)
        lone = low & is_dark(out) & ~neighbours((out[..., 3] > 0) & ~is_dark(out))
        if not lone.any():
            break
        out[lone] = 0
    return out


def within_head(out, B, view, rise=RISE, side=SIDE):
    """What is worn on the head kept close to it: at most RISE px over the bare skull and SIDE px beside it (BACK
    behind it, seen from the side, where a hat slouches); the ears and what hangs under the head stay. Where that
    cuts, a line closes the edge."""
    skull = (B[..., 3] > 0) & ~near(B, (g.EAR, g.EAR_D), 4)
    skull[HEAD_ROWS:] = False
    ys, xs = np.nonzero(skull)
    keep = np.zeros((H_, W_), bool)
    # round over the skull: each skull pixel keeps an ellipse SIDE (BACK) wide and RISE tall round it, so a cut
    # follows the head's curve; under its widest row the sides run straight down
    left = BACK if view == 'side' else side
    for dy in range(-rise, 1):
        for dx in range(-left, side + 1):
            if (dx / (left if dx < 0 else side)) ** 2 + (dy / rise) ** 2 <= 1.0001:
                keep |= shift(skull, dx, dy)
    widest = int(ys[np.argmax([skull[y].sum() for y in ys])])
    for y in range(widest, HEAD_ROWS):
        keep[y] |= keep[widest]
    keep[HEAD_ROWS:] = True
    keep |= around(around(near(B, (g.EAR, g.EAR_D), 4)))
    cut = (out[..., 3] > 0) & ~keep
    if cut.any():
        out = out.copy()
        out[cut] = 0
        for comp in components(out[..., 3] > 0):  # a strand tip the cut left apart from the head
            if comp.sum() <= 4:
                out[comp] = 0
                cut |= comp
        edge = (out[..., 3] > 0) & ~is_dark(out) & neighbours(cut)
        out[edge] = (*K, 255)
    return out


def kin(c, u):
    """Two colours of one family: both grey, or of nearly one hue."""
    (h1, s1, _), (h2, s2, _) = (colorsys.rgb_to_hsv(*(v / 255 for v in x)) for x in (c, u))
    if s1 < 0.15 or s2 < 0.15:
        return s1 < 0.15 and s2 < 0.15
    return min(abs(h1 - h2), 1 - abs(h1 - h2)) < 0.06


def back_head(out, front, B, tone):
    """The back of a head shows no face. The image model often draws the front's onto it: eyes and a mouth as small
    dark marks low in the hair or hood, a beard under a hat. A beard (the front chin's colours, none of them on the
    front head's top nor of its family, nor skin) becomes the base's bare nape; a small mark much darker than the
    head's main colour, low on the head (or one or two pixels anywhere), takes the colour round it. Lines that are the
    drawing's own (the outline, a brim, a parting high on the head, a broad shade, an edge between two things) stay."""
    out = out.copy()
    yy = np.arange(H_)[:, None] + np.zeros((1, W_), int)
    px = lambda a, m: Counter(tuple(int(v) for v in p[:3]) for p in a[m])
    fon = (front[..., 3] > 0) & ~is_dark(front)
    top = px(front, fon & (yy < CROWN))
    chin = np.zeros_like(fon)
    chin[CHIN] = True
    skin_t = [tone[c] for c in SKIN_BASE[:4]]  # not the ears' dark tone, near a beard's brown
    swatch = lambda c: np.array([[(*c, 255)]], np.uint8)
    beard = [c for c, k in px(front, fon & chin).items()
             if k >= 3 and not any(kin(c, u) for u in top) and not near(swatch(c), skin_t, 40)[0, 0]]
    on = out[..., 3] > 0
    if beard:
        cand = on & ~is_dark(out) & ~near(out, skin_t, 40) & ~near(out, list(top), 30) & (yy >= EYES)
        whisker = np.zeros_like(on)
        for y, x in zip(*np.nonzero(cand)):
            whisker[y, x] = any(kin(tuple(int(v) for v in out[y, x, :3]), c) for c in beard)
        # with the beard, its own lines: those beside nothing of the head but beard
        whisker |= on & is_dark(out) & (yy >= EYES) & neighbours(whisker) & ~neighbours(on & ~is_dark(out) & ~whisker)
        for y, x in zip(*np.nonzero(whisker)):
            out[y, x] = 0
            if B[y, x, 3]:
                c = tuple(int(v) for v in B[y, x, :3])
                if near(B[y:y + 1, x:x + 1], SKIN_BASE, 30)[0, 0]:
                    c = tone[min(SKIN_BASE, key=lambda s: sum(abs(a - b) for a, b in zip(s, c)))]
                out[y, x] = (*c, 255)
        on = out[..., 3] > 0
    inside = on & ~around(~on)
    lum = out[..., :3].astype(int).sum(-1)
    main = mode(out, on & ~is_dark(out))
    mark = inside & (lum < 0.75 * sum(main)) if main else np.zeros_like(on)
    outline = on & is_dark(out) & ~inside
    comps = [comp for c in px(out, mark) for comp in components(mark & near(out, [c], 1))]  # each colour apart
    # a line of the drawing reaches the outline, by itself or through other short dark lines (a brim through its
    # shade); an eye's dot does not count, though it touch one
    joined, grew = outline.copy(), True
    while grew:
        grew = False
        for comp in comps:
            dim = lum[comp].max() < 0.6 * sum(main)  # a line or deep shade, not a mid tone of the hair
            if dim and comp.sum() <= 16 and not (comp & joined).any() and (around(comp) & joined).any():
                joined |= comp
                grew = True
    for comp in comps:
        ys = np.nonzero(comp)[0]
        side = list(px(out, around(comp) & on & ~mark & ~is_dark(out)))
        edge = any(not kin(a, b) for a in side for b in side)  # between two things (a hat and the nape)
        if comp.sum() > 16 or (ys.mean() < EYES and comp.sum() > 2) or edge or ((comp & joined).any() and comp.sum() >= 6):
            mark &= ~comp
    for _ in range(8):
        todo = mark & neighbours(on & ~mark)
        if not todo.any():
            break
        for y, x in zip(*np.nonzero(todo)):
            win, ok = out[y - 1:y + 2, x - 1:x + 2], (on & ~mark)[y - 1:y + 2, x - 1:x + 2] & ~is_dark(out[y - 1:y + 2, x - 1:x + 2])
            c = mode(win, ok)
            if c:
                out[y, x] = (*c, 255)
                mark[y, x] = False
    for _ in range(3):  # the beard's outline, left bordering nothing of the head
        lone = (yy >= EYES) & is_dark(out) & ~neighbours(on & ~is_dark(out))
        if not lone.any():
            break
        out[lone] = 0
        on = out[..., 3] > 0
    return out


def skin_fill(out, m, S):
    """The pixels of m in the face colour most common round them, from the skin inward."""
    S = S & ~m
    for _ in range(6):
        todo = m & neighbours(S)
        if not todo.any():
            break
        for y, x in zip(*np.nonzero(todo)):
            c = mode(out[y - 1:y + 2, x - 1:x + 2], S[y - 1:y + 2, x - 1:x + 2])
            out[y, x] = (*c, 255)
        S |= todo
        m &= ~todo


def front_eyes(out, tone, glasses=False):
    """A face seen from the front has two eyes of one shape, EYE wide and tall, the right the left's mirror, on the
    same rows: the image model draws them uneven (a notch, a tail, one a pixel wider). The picture's own eyes (small
    marks closed in by skin, as high and as far apart as eyes) give where they go and their colour. A look with
    `glasses` has its eyes where the base's are, and the glasses drawn round them."""
    out = out.copy()
    on = out[..., 3] > 0
    S = on & near(out, sorted(set(tone.values())), 2)
    marks = []
    for comp in components(on & ~S, diag=False):  # an eye may touch a strand of hair at a corner
        ys, xs = np.nonzero(comp)
        if EYE_ROWS[0] <= ys.mean() <= EYE_ROWS[1] and np.ptp(ys) >= 1 and np.ptp(xs) <= 3 and comp.sum() <= 16 \
                and not (neighbours(comp) & ~comp & ~S).any():
            marks.append((comp, ys.mean(), xs.mean()))
    pairs = [(a, b) for a in marks for b in marks if 5 <= b[2] - a[2] <= 12 and abs(a[1] - b[1]) <= 1.5]
    w, h = EYE
    if not (pairs or glasses):
        raise SystemExit('no two eyes on a front face: a look in glasses sets glasses, else redraw its picture')
    if not glasses:
        a, b = max(pairs, key=lambda p: p[0][0].sum() + p[1][0].sum())
        axis2 = int(round(a[2] + b[2]))  # twice the face's middle column
        left = int(round((axis2 - (b[2] - a[2]) - (w - 1)) / 2))
        top = int(round((a[1] + b[1]) / 2 - (h - 1) / 2))
        colour = mode(out, a[0])
        skin_fill(out, a[0] | b[0], S)
    else:
        top, left, axis2, colour = *BASE_EYE, K
        top -= 1  # a row of skin under the eye inside the lens, and the lens's rim still clear of the mouth
    right = axis2 - left - w + 1
    eye = np.zeros((H_, W_), bool)
    eye[top:top + h, left:left + w] = True
    eye[top:top + h, right:right + w] = True
    if glasses:
        # the picture's glasses and eyes go; each lens a ring round its eye, a pixel of skin beside it, a bridge
        # between them and a temple out to the hair or the face's edge, all on the eyes' top row
        band = np.zeros((H_, W_), bool)
        band[top - 2:top + h + 2, left - 3:right + w + 3] = True
        skin_fill(out, band & on & ~S & is_dark(out) & ~neighbours(~on), S)
        S = on & near(out, sorted(set(tone.values())), 2)
        frame = lens(top, left - 2, left + w + 1) | lens(top, right - 2, right + w + 1)
        frame[top, left + w + 2:right - 2] = True
        for x, step in ((left - 3, -1), (right + w + 2, 1)):
            frame |= temple(S, top, x, step)
        out[frame] = (*K, 255)
    out[eye] = (*colour, 255)
    return out, dict(top=top, colour=colour)


def lens(top, x0, x1):
    """A lens of glasses round an eye whose top row is top: a one-line ring from column x0 to x1, a pixel of skin
    over the eye and one under it, so the eye stands inside the lens, its corners cut so it reads round."""
    h = EYE[1]
    ring = np.zeros((H_, W_), bool)
    ring[top - 2:top + h + 2, x0:x1 + 1] = True
    ring &= ~(shift(ring, 1, 0) & shift(ring, -1, 0) & shift(ring, 0, 1) & shift(ring, 0, -1))
    for y in (top - 2, top + h + 1):
        ring[y, x0] = ring[y, x1] = False
    return ring


def temple(S, y, x, step):
    """A temple of glasses from column x along row y, over the skin, to the hair or the face's edge."""
    m = np.zeros((H_, W_), bool)
    while 0 <= x < W_ and S[y, x]:
        m[y, x] = True
        x += step
    return m


def side_eye(out, tone, eye, glasses=False):
    """A face seen from the side has one eye of the front's shape, on its rows, a pixel of skin behind the face's
    front line; what the picture drew there (an eye of another shape, glasses) takes the skin's colour. Glasses are
    a lens round the eye closed by the face's line, and a temple back to the hair."""
    out = out.copy()
    on = out[..., 3] > 0
    S = on & near(out, sorted(set(tone.values())), 2)
    w, h = EYE
    top = eye['top']
    front = min(int(np.nonzero(on[y])[0].max()) for y in range(top, top + h))
    lum = out[..., :3].astype(int).sum(-1)
    skin_lum = sum(mode(out, S))
    box = np.zeros((H_, W_), bool)
    if glasses:
        box[top - 2:top + h + 2, front - w - 5:front] = True
    else:
        box[top:top + h + 1, front - w - 4:front] = True
    rim = on & neighbours(~on | on & ~S & ~is_dark(out))  # the face's own line: by the background, hair or a hood
    marks = box & on & ~S & ~rim & (lum < 0.6 * skin_lum)
    skin_fill(out, marks, S | marks)
    S = on & near(out, sorted(set(tone.values())), 2)

    # the side view's face may sit a little lower than the front's, and hair may hang at its front: the eye goes
    # down onto skin, or back behind the strand, with skin in front of it
    def at(t, k):
        f = min(int(np.nonzero(on[y])[0].max()) for y in range(t, t + h))
        r = np.zeros((H_, W_), bool)
        r[t:t + h, f - w - 1 - k:f - k] = True  # the eye and the skin pixel in front of it
        return r
    tries = [at(t, k) for k in range(4) for t in range(top, top + 3)]
    r = next((r for r in tries if not (r & ~S).any()), at(top, 0))
    m = r & shift(r, -1, 0)  # less the skin in front
    # the eye stands apart: by hair or a beard of its own colour it is black
    near_eye = around(around(r)) & on & ~S & ~is_dark(out)
    colour = K if any(kin(tuple(int(v) for v in p[:3]), eye['colour']) for p in out[near_eye]) else eye['colour']
    if glasses:
        xs = np.nonzero(m.any(0))[0]
        t = int(np.nonzero(m.any(1))[0][0])
        # a lens seen edge on, its front the face's line: the rims run out to it over the skin and a strand of hair;
        # a temple back to the hair
        ring = temple(on & ~is_dark(out), t - 2, xs[0] - 1, 1) | temple(on & ~is_dark(out), t + h + 1, xs[0] - 1, 1)
        ring[t - 1:t + h + 1, xs[0] - 2] = True
        out[ring | temple(S, t + 1, xs[0] - 3, -1)] = (*K, 255)  # on the line the picture drew it, by the ear
    out[m] = (*colour, 255)
    return out


def torso_layer(C, B, skin):
    """The base torso's cloth in the picture's colours and details; the base's own lines stay. Skin in the picture
    where the base has cloth is an arm the picture drew there: the cloth around it goes on under it."""
    cloth = (B[..., 3] > 0) & ~is_dark(B) & ~near(B, SKIN_BASE, 30)  # the base's bare neck stays its own (swapped)
    out = np.zeros((H_, W_, 4), np.uint8)
    baseK = neighbours(is_dark(B))
    bare = near(C, skin + SKIN_BASE, 60) & (C[..., 0].astype(int) - C[..., 2].astype(int) >= 25)  # skin is warm; white cloth is not
    C = C.copy()
    C[bare] = 0
    for y, x in zip(*np.nonzero(cloth)):
        c = C[y, x]
        if c[3] == 0 or (is_dark(C[y:y + 1, x:x + 1])[0, 0] and baseK[y, x]):
            # a line of the picture's own beside the base's line, or no picture there: the nearest cloth colour
            best = None
            for r in (1, 2, 3):
                win = C[max(0, y - r):y + r + 1, max(0, x - r):x + r + 1]
                ok = (win[..., 3] > 0) & ~is_dark(win)
                if ok.any():
                    best = mode(win, ok)
                    break
            if best is None:
                continue
            out[y, x] = (*best, 255)
        else:
            out[y, x] = c
    return out


# ---------- the layers ----------

def clothes(n, view, fr, layer):
    """The clothes over one frame of a base sheet: the person's own shirt on the torso, their sleeves, trousers and
    shoes on the limbs."""
    P = person(n)
    img, who = fr.layers[layer]
    w = who.astype(str)
    on = img[..., 3] > 0
    is_ = lambda *cs: near(img, cs, 12)
    hand = np.char.endswith(w, ':hand')
    arm = np.char.startswith(w, 'arm') & ~hand
    torso = w == 'torso'
    leg = np.char.startswith(w, 'leg') & ~np.char.endswith(w, ':shoe')
    shoe = np.char.endswith(w, ':shoe')
    out = np.zeros((H_, W_, 4), np.uint8)
    paint = lambda m, c: out.__setitem__(m, (*c, 255))
    if layer == 'body':
        T = shift(P[view]['torso'], *fr.at)
        if view == 'side':  # the picture's side torso is narrow and partly arm: keep only the front's own colours
            ft = P['front']['torso'][:g.B['side']['waist'] - 4]  # the chest: the picture's shirt may end above the base's waist
            px = [tuple(int(v) for v in p[:3]) for p in ft[ft[..., 3] > 0]]
            pal = [c for c in set(px) if px.count(c) >= 3]
            T[~near(T, pal, 12)] = 0
        m = torso & on & ~is_dark(img) & (T[..., 3] > 0)
        out[m] = T[m]
        rest = torso & on & ~is_dark(img) & (T[..., 3] == 0) & ~is_(g.PANTS, g.PANTS_D, g.PANTS_L)
        top = P['top']
        if top:  # the torso pixels the picture has none for (the side torso is drawn, not cut): its main colour
            paint(rest & is_(g.SHIRT, COLLAR), top)
            paint(rest & ~is_(g.SHIRT, COLLAR), dark(top, 0.8))
    lit = is_(g.SHIRT, COLLAR, g.SKIN)
    lit2 = is_(g.SKIN_L)  # the limb's edge facing the light
    sleeve = P['sleeve']
    shirt_arm = arm & is_(g.SHIRT, g.SHIRT_D, COLLAR)
    if sleeve:
        sl = arm & (is_(g.SKIN, g.SKIN_D, g.SKIN_L) | shirt_arm)
    else:  # short sleeves: only the side view's sleeve cloth, in the torso's colour
        sl = shirt_arm
        sleeve = P['top']
    if sleeve:
        paint(sl & lit, sleeve)
        paint(sl & lit2, light(sleeve, 0.25))
        paint(sl & ~lit & ~lit2, dark(sleeve, 0.8))
    pants = is_(g.PANTS, g.PANTS_D, g.PANTS_L)
    leg_px = (leg | torso) & pants & ~(out[..., 3] > 0)
    paint(leg_px & is_(g.PANTS), P['legs'])
    paint(leg_px & is_(g.PANTS_D), dark(P['legs'], 0.68))
    paint(leg_px & is_(g.PANTS_L), light(P['legs'], 0.2))
    if P['shoes']:
        paint(shoe & is_(g.SHIRT, COLLAR), P['shoes'])
        paint(shoe & is_(g.SHIRT_D), dark(P['shoes'], 0.7))
    if layer == 'body':
        inner_lines(img, out)
    return out


def inner_lines(img, out):
    """Lines inside the figure (sleeve to body, the waist, between the legs, a hem) in the dark tone of the cloth
    beside them; black stays only on the figure's outside edge and beside skin."""
    top = img.copy()
    on = out[..., 3] > 0
    top[on] = out[on]
    opaque = img[..., 3] > 0
    inside = opaque.copy()
    for dx in (-1, 0, 1):
        for dy in (-1, 0, 1):
            inside &= shift(opaque, dx, dy)
    cloth = (top[..., 3] > 0) & ~is_dark(top) & ~near(top, SKIN_BASE + list(g.MUG_COLS), 30)
    for y, x in zip(*np.nonzero(inside & is_dark(top))):
        win, ok = top[y - 1:y + 2, x - 1:x + 2], cloth[y - 1:y + 2, x - 1:x + 2]
        if (~is_dark(win) & ~ok).any():  # skin or the mug beside it: its line stays
            continue
        c = mode(win, ok)
        if c:
            out[y, x] = (*dark(c, 0.6), 255)


def hair(n, view):
    return person(n)[view]['hair']


def place(rgba, fr):
    """The hair moved with the head in a frame, and hidden where something is in front of the head."""
    out = shift(rgba, *fr.at)
    out[fr.hidden] = 0
    return out
