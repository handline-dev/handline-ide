# The people: per person, a picture an image model drew from the base figure (front, back and side, dressed and with
# hair), snapped to its own pixel grid: people/<n>.png. Its hair and clothes are taken onto the base figure, so they
# move with every frame: what is worn on the head as a layer moved with the head; the shirt's own pixels onto the base
# torso; the sleeves', trousers' and shoes' colours onto the limbs. Skin is a palette swap of the base skin.
import os
from collections import Counter
from functools import lru_cache
import numpy as np
from PIL import Image
import gen as g
from gen import K, H_, W_, shift

PEOPLE = os.path.join(g.SOURCE, 'people')
SKIN_BASE = [(252, 233, 216), (253, 208, 178), (249, 175, 137), (245, 170, 131), g.EAR, g.EAR_D]
COLLAR = (234, 233, 235)
VIEWS = ('front', 'back', 'side')  # left to right in a person's picture
HEAD_ROWS = 43  # the base head is the rows above this; the torso the rows from it
DRAPE = 4  # rows under the head that what is worn on it may hang (a hijab on the shoulders)
WAIST = 55  # the base's line between shirt and trousers
FACE = np.s_[34:38, 19:28]  # the front head's cheeks and nose, below the eyes: the picture's own skin
# each person's skin tone, the base's main skin tone becomes this
LOOKS = [dict(skin=c) for c in (
    (254, 200, 167), (171, 111, 77), (172, 110, 77), (254, 239, 223), (254, 209, 162), (254, 209, 164),
    (139, 83, 53), (254, 209, 161), (187, 124, 85), (242, 196, 148), (254, 209, 162), (254, 208, 162),
    (138, 80, 50))]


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
    S = np.array(Image.open(os.path.join(PEOPLE, f'{n}.png')).convert('RGBA'))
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
    sheet = np.array(Image.open(g.BASE).convert('RGBA'))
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


def components(m):
    """Each 8-connected group of a mask, as a list of masks."""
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
        at[view] = dict(head=(hx - cx, hy - cy), body=(bx - cx, by - cy))
    f = at['front']
    at['back']['head'] = tuple(np.add(at['back']['body'], np.subtract(f['head'], f['body'])))
    place_ = lambda view, k: put(figs[VIEWS.index(view)][0], *np.add(at[view][k], figs[VIEWS.index(view)][1]))
    r = np.array(LOOKS[n]['skin'], float) / np.array(SKIN_BASE[1], float)
    tone = {c: tuple(int(v) for v in np.clip(np.round(np.array(c) * r), 0, 255)) for c in SKIN_BASE}
    face = place_('front', 'head')[FACE]
    skin = SKIN_BASE[:4] + [tuple(int(v) for v in p[:3]) for p in face[(face[..., 3] > 0) & ~is_dark(face)]]
    # the clothes' colours, counted over all three views' bodies
    body_n = Counter(tuple(int(v) for v in p[:3]) for v in VIEWS for b in [place_(v, 'body')[HEAD_ROWS + 2:]]
                     for p in b[b[..., 3] > 0])
    for view in VIEWS:
        B = base_cell(view)
        Bd = place_(view, 'body')
        out[view] = dict(hair=head_layer(place_(view, 'head'), B, skin, tone, body_n), torso=torso_layer(Bd, B, skin),
                         body=Bd)
    Bf, Cf = base_cell('front'), out['front']['body']
    arm = np.zeros((H_, W_), bool)
    arm[50:57, 12:15] = arm[50:57, 32:35] = True  # the base's upper arms under the sleeves, front
    arm &= ~is_dark(Cf)
    px = [tuple(int(v) for v in p[:3]) for p in Cf[arm]]
    common = [c for c in set(px) if px.count(c) >= len(px) / 4]
    sleeve = max(common, key=sum) if common else None  # a pattern (stripes, checks): its lightest colour
    bare = near(Cf, skin, 40)
    long_ = sleeve is not None and (arm & ~bare).sum() > arm.sum() / 2
    legs_m = near(Bf, (g.PANTS, g.PANTS_D), 12) & (np.arange(H_)[:, None] >= 62) & (np.arange(H_)[:, None] < 73)
    legs_m &= ~is_dark(Cf)
    legs = mode(Cf, legs_m) or g.PANTS
    shoe_m = near(Bf, (g.SHIRT, g.SHIRT_D, COLLAR), 12) & (np.arange(H_)[:, None] >= 72)
    shoe_m = neighbours(shoe_m) & ~is_dark(Cf) & ~near(Cf, (legs,), 40)
    shoes = mode(Cf, shoe_m)
    chest = out['front']['torso'][:WAIST - 4, 17:31]  # between the sleeves
    out.update(sleeve=sleeve if long_ else None, legs=legs, shoes=shoes, top=mode(chest, chest[..., 3] > 0))
    return out


def head_layer(C, B, skin, tone, body_n):
    """The picture's whole head (face, ears, hair and what is worn on it) as one piece over the base head, its skin in
    the person's tone. Taken whole, not as a difference from the base head, so its lines and its face stay its own."""
    yy = np.arange(H_)[:, None] + np.zeros((1, W_), int)
    on = C[..., 3] > 0
    top = on & (yy < HEAD_ROWS - 2) & ~is_dark(C) & ~near(C, skin, 30)
    pal = {tuple(int(v) for v in p[:3]) for p in C[top]}
    low = (near(C, list(pal), 20) if pal else np.zeros_like(on)) & (yy < HEAD_ROWS + DRAPE)
    low |= is_dark(C) & neighbours(low) & (yy < HEAD_ROWS + DRAPE)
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
    base_tones = np.array(SKIN_BASE[:4], int)
    for y, x in zip(*np.nonzero(bare)):  # skin: the base tone it is nearest, then the person's
        k = int(np.abs(base_tones - C[y, x, :3].astype(int)).sum(-1).argmin())
        out[y, x, :3] = tone[SKIN_BASE[k]]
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
    return out


def torso_layer(C, B, skin):
    """The base torso's cloth in the picture's colours and details; the base's own lines stay. Skin in the picture
    where the base has cloth is an arm the picture drew there: the cloth around it goes on under it."""
    cloth = (B[..., 3] > 0) & ~is_dark(B) & ~near(B, SKIN_BASE, 30)  # the base's bare neck stays its own (swapped)
    out = np.zeros((H_, W_, 4), np.uint8)
    baseK = neighbours(is_dark(B))
    bare = near(C, skin + SKIN_BASE, 60)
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
            ft = P['front']['torso'][:WAIST - 4]  # the chest: the picture's shirt may end above the base's waist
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
    sleeve = P['sleeve']
    shirt_arm = arm & is_(g.SHIRT, g.SHIRT_D, COLLAR)
    if sleeve:
        sl = arm & (is_(g.SKIN, g.SKIN_D) | shirt_arm)
    else:  # short sleeves: only the side view's sleeve cloth, in the torso's colour
        sl = shirt_arm
        sleeve = P['top']
    if sleeve:
        paint(sl & lit, sleeve)
        paint(sl & ~lit, dark(sleeve, 0.8))
    pants = is_(g.PANTS, g.PANTS_D, g.PANTS_L)
    leg_px = (leg | torso) & pants & ~(out[..., 3] > 0)
    paint(leg_px & is_(g.PANTS), P['legs'])
    paint(leg_px & is_(g.PANTS_D), dark(P['legs'], 0.68))
    paint(leg_px & is_(g.PANTS_L), light(P['legs'], 0.2))
    if P['shoes']:
        paint(shoe & is_(g.SHIRT, COLLAR), P['shoes'])
        paint(shoe & is_(g.SHIRT_D), dark(P['shoes'], 0.7))
    return out


def hair(n, view):
    return person(n)[view]['hair']


def place(rgba, fr):
    """The hair moved with the head in a frame, and hidden where something is in front of the head."""
    out = shift(rgba, *fr.at)
    out[fr.hidden] = 0
    return out
