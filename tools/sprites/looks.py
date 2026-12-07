# The people: each one's skin tone, clothes and hair, drawn as layers over gen.py's bald base figure.
# Clothes recolour the base's own shirt, trousers and shoes (and turn bare arms into sleeves), so they move
# with every frame exactly; hair is drawn once per view on the base head and moves with it, hidden where
# something in front of the head (a hand, the mug) is drawn. Skin is a palette swap of the base skin.
import numpy as np
from PIL import Image
import gen as g
from gen import K, H_, W_, XX, YY, ring, shift

SKIN_BASE = [(252, 233, 216), (253, 208, 178), (249, 175, 137), (245, 170, 131), g.EAR, g.EAR_D]
COLLAR = (234, 233, 235)


def dark(c, k=0.72):
    return tuple(int(v * k) for v in c)


def light(c, k=0.3):
    return tuple(int(v + (255 - v) * k) for v in c)


# Each person: skin (its main tone), top (body colour, sleeve colour, short or long sleeves, a style), trousers,
# shoes (None: the base's white), and hair (a style and its colour; see HAIR).
LOOKS = [
    dict(skin=(254, 200, 167), top=dict(c=(66, 118, 62), long=True, style='plaid'), legs=(60, 103, 146),
         shoes=(118, 72, 48), hair=dict(style='beanie', c=(50, 77, 109), beard=(118, 72, 48))),
    dict(skin=(171, 111, 77), top=dict(c=(42, 132, 152), long=True, style='hoodie'), legs=(35, 60, 82),
         shoes=None, hair=dict(style='hood', c=(42, 132, 152), phones=(59, 65, 67))),
    dict(skin=(172, 110, 77), top=dict(c=(254, 222, 121), sleeve=(41, 41, 41), long=True, style='vest'),
         legs=(41, 41, 41), shoes=(41, 41, 41), hair=dict(style='afro', c=(52, 44, 38))),
    dict(skin=(254, 239, 223), top=dict(c=(176, 187, 191), long=True, style='open', hip=True), legs=(150, 160, 164),
         shoes=(96, 173, 121), hair=dict(style='bob', c=(201, 202, 206))),
    dict(skin=(254, 209, 162), top=dict(c=(233, 115, 59), long=True, style='open', inner=(52, 52, 52)),
         legs=(52, 52, 52), shoes=(52, 52, 52), hair=dict(style='cap', c=(84, 62, 48), cap=(44, 44, 44))),
    dict(skin=(254, 209, 164), top=dict(c=(237, 174, 50), long=True, style='open'), legs=(46, 75, 108),
         shoes=None, hair=dict(style='ponytail', c=(66, 47, 40))),
    dict(skin=(139, 83, 53), top=dict(c=(132, 15, 49), long=True, style='plain'), legs=(183, 167, 111),
         shoes=(116, 74, 44), hair=dict(style='short', c=(158, 158, 158), beard=(158, 158, 158), high=True)),
    dict(skin=(254, 209, 161), top=dict(c=(117, 174, 209), long=True, style='open'), legs=(55, 55, 55),
         shoes=None, hair=dict(style='spiky', c=(218, 89, 37))),
    dict(skin=(187, 124, 85), top=dict(c=(119, 167, 114), long=False, style='plain'), legs=(216, 191, 152),
         shoes=(84, 55, 35), hair=dict(style='buzz', c=(51, 51, 51))),
    dict(skin=(242, 196, 148), top=dict(c=(30, 46, 90), long=True, style='open'), legs=(150, 150, 150),
         shoes=(49, 49, 49), hair=dict(style='hijab', c=(211, 126, 132))),
    dict(skin=(254, 209, 162), top=dict(c=(243, 243, 243), long=True, style='stripes', stripe=(34, 60, 105)),
         legs=(56, 56, 56), shoes=None, hair=dict(style='bun', c=(255, 223, 142), glasses=True)),
    dict(skin=(254, 208, 162), top=dict(c=(149, 77, 217), long=True, style='zip'), legs=(55, 55, 55),
         shoes=(55, 55, 55), hair=dict(style='curls', c=(236, 235, 235))),
    dict(skin=(138, 80, 50), top=dict(c=(53, 53, 53), long=True, style='zip'), legs=(99, 108, 73),
         shoes=None, hair=dict(style='braids', c=(40, 38, 38))),
]


def skin_tones():
    """Per person, the base skin colours (hex) and the tone each becomes: a swap Town makes on the base sheets."""
    hx = lambda c: '#%02x%02x%02x' % tuple(c)
    S = np.array(SKIN_BASE[1], float)
    out = []
    for look in LOOKS:
        r = np.array(look['skin'], float) / S
        out.append({hx(c): hx(np.clip(np.round(np.array(c) * r), 0, 255).astype(int)) for c in SKIN_BASE})
    return out


# ---------- clothes ----------

def clothes(look, view, fr, layer):
    """The clothes over one frame of a base sheet: its shirt, sleeves, trousers and shoes in this person's colours."""
    img, who = fr.layers[layer]
    nx, ny = fr.at
    w = who.astype(str)
    rgb = img[..., :3].astype(int)
    on = img[..., 3] > 0
    is_ = lambda *cs: on & np.any([np.abs(rgb - c).sum(-1) < 12 for c in cs], 0)
    hand = np.char.endswith(w, ':hand')
    arm = np.char.startswith(w, 'arm') & ~hand
    torso = w == 'torso'
    leg = np.char.startswith(w, 'leg') & ~np.char.endswith(w, ':shoe')
    shoe = np.char.endswith(w, ':shoe')
    lit = is_(g.SHIRT, COLLAR, g.SKIN)
    top_px = (torso | arm) & is_(g.SHIRT, g.SHIRT_D, COLLAR)
    t = look['top']
    if t['long']:
        top_px |= arm & is_(g.SKIN, g.SKIN_D)
    pants = is_(g.PANTS, g.PANTS_D, g.PANTS_L)
    if t.get('hip'):
        top_px |= torso & pants
    out = np.zeros((H_, W_, 4), np.uint8)
    paint = lambda m, c: out.__setitem__(m, (*c, 255))
    u, v = XX - nx, YY - ny  # the base torso's own place
    body = t['c']
    sleeve = t.get('sleeve', body)
    sleeve_px = top_px & (arm | (torso & ((u <= 16) | (u >= 30)) & (v <= 47))) if view != 'side' else top_px & arm
    for m, c in ((top_px & ~sleeve_px, body), (sleeve_px, sleeve)):
        paint(m & lit, c)
        paint(m & ~lit, dark(c, 0.8))
    front = view == 'front'
    style = t['style']
    if style == 'plaid':
        a, b = (u % 3 == 0), (v % 3 == 0)
        paint(top_px & (a ^ b), dark(body, 0.85))
        paint(top_px & a & b, dark(body, 0.6))
        paint(top_px & ~a & ~b & lit, light(body, 0.25))
    if style == 'stripes':
        paint(top_px & (v % 3 == 0), t['stripe'])
        paint(top_px & (v % 3 == 0) & ~lit, dark(t['stripe'], 0.8))
    if front and style == 'open':  # the shirt under it shows down the middle
        inner = torso & top_px & (np.abs(u - 23) <= 1) & (v >= 44) & (v <= 54)
        out[inner] = 0
        if t.get('inner'):
            paint(inner & lit, t['inner'])
            paint(inner & ~lit, dark(t['inner'], 0.8))
        paint(torso & top_px & (np.abs(u - 23) == 2) & (v >= 45) & (v <= 54), dark(body, 0.7))
    if front and style == 'zip':
        paint(torso & top_px & (u == 23) & (v >= 45), dark(body, 0.55))
    if front and style == 'hoodie':
        paint(torso & top_px & ((u == 21) | (u == 25)) & (v >= 45) & (v <= 47), light(body, 0.6))
        pocket = torso & top_px & (((v == 51) & (u >= 20) & (u <= 26)) | (((u == 19) | (u == 27)) & (v >= 52)))
        paint(pocket, dark(body, 0.6))
    leg_px = (leg | (torso & ~top_px)) & pants
    paint(leg_px & is_(g.PANTS), look['legs'])
    paint(leg_px & is_(g.PANTS_D), dark(look['legs'], 0.68))
    paint(leg_px & is_(g.PANTS_L), light(look['legs'], 0.2))
    if look['shoes']:
        paint(shoe & is_(g.SHIRT, COLLAR), look['shoes'])
        paint(shoe & is_(g.SHIRT_D), dark(look['shoes'], 0.7))
    return out


# ---------- hair ----------

def grow(m, r):
    """The mask widened by a disc of radius r."""
    out = m.copy()
    R = int(np.ceil(r))
    for dy in range(-R, R + 1):
        for dx in range(-R, R + 1):
            if dx * dx + dy * dy <= r * r + 0.5:
                out |= shift(m, dx, dy)
    return out


class Head:
    """The base head of a view: its silhouette, the skull without the ears, and where the light comes from."""

    def __init__(self, view):
        sheet = np.array(Image.open(g.BASE).convert('RGBA'))
        r = {'front': 0, 'back': 1, 'side': 2}[view]
        cell = sheet[r * 80:r * 80 + 80, 0:48]
        self.view, self.face_on = view, view != 'side'
        self.sil = (cell[..., 3] > 0) & (YY < 43)
        self.skull = self.sil & (XX >= 13) & (XX <= 34) if self.face_on else self.sil
        self.lx = 1 if view == 'side' else -1  # the highlight's side


def shade(m, c, head, rows=None, top=22):
    """Hair colours: main, a dark rim on the shadow side and underneath, a short highlight arc on the light side."""
    out = np.zeros((H_, W_, 4), np.uint8)
    out[m] = (*c, 255)
    lx = head.lx
    rim = m & (~shift(m, lx, 0) | ~shift(m, 0, -1))  # its neighbour away from the light (or below) is not hair
    out[rim] = (*dark(c), 255)
    hl = m & shift(m, -lx, 1) & ~shift(m, -2 * lx, 2) & (YY < top + 6) & ~rim
    out[hl] = (*light(c, 0.45), 255)
    if rows is not None:
        out[m & rows & ~rim] = (*dark(c, 0.8), 255)
    return out


def outline(rgba, m, soft=None):
    """A one-pixel line round the hair; where `soft`, the hair's own dark tone instead (a beard on the face)."""
    ln = ring(m)
    rgba[ln] = (*K, 255)
    if soft is not None:
        rgba[ln & soft] = 0
    return rgba


def cap(head, out=1, fringe=27, temple=33, nape=40, behind=19):
    """Short hair: the skull widened by `out`, above the fringe in front, down the temples to `temple` and to the
    nape behind; from the side, behind the ear (`behind`) down to the nape."""
    G = grow(head.skull, out)
    if head.view == 'front':
        return G & ((YY < fringe) | ((YY < temple) & ((XX < 16) | (XX > 31))))
    if head.view == 'back':
        return G & (YY < nape)
    return G & ((YY < fringe) | ((XX < 25) & (YY < temple)) | ((XX < behind) & (YY < nape)))


def ellipse(cx, cy, rx, ry):
    return ((XX - cx) / rx) ** 2 + ((YY - cy) / ry) ** 2 <= 1


def face(head, grow_=0):
    """The face left open by a hood or a hijab."""
    if head.view == 'front':
        return ellipse(23.5, 35.5, 7.6 + grow_, 8.2 + grow_)
    if head.view == 'side':
        return ellipse(30, 35.5, 6.5 + grow_, 8.2 + grow_) & (XX >= 23)
    return np.zeros((H_, W_), bool)


def hair(look, view):
    """This person's hair (and what is worn on the head) for a view, unshifted: place() moves it with the head."""
    h = look['hair']
    head = Head(view)
    c = h['c']
    style = h['style']
    front, back, side = view == 'front', view == 'back', view == 'side'
    rgba = np.zeros((H_, W_, 4), np.uint8)
    over = []  # drawn after the hair: beard, glasses, headphones

    if style == 'beanie':
        m = grow(head.skull, 1) & (YY < (30 if not back else 38))
        band = m & (YY >= (27 if not back else 35))
        rgba = outline(shade(m, c, head, rows=band & (XX % 2 == 0)), m)
    elif style == 'hood':
        m = grow(head.sil, 2) & (YY < 46) & ~face(head)
        if front:
            m &= ~((YY > 42) & (np.abs(XX - 23.5) < 4))  # the neck
        rgba = outline(shade(m, c, head), m)
        hole = face(head) & grow(m, 1) & ~m & head.sil
        rgba[hole & ~m] = (*dark(c, 0.5), 255)  # the hood's inside round the face
        over.append(phones(head, h['phones']))
    elif style == 'afro':
        m = cap(head, out=4, fringe=27, temple=35, nape=42, behind=22)
        rgba = outline(shade(m, c, head), m)
    elif style == 'bob':
        G = grow(head.skull, 2)
        if front:
            m = G & ((YY < 30) | (XX < 16) | (XX > 31)) | ((YY >= 30) & (YY <= 42) & ((XX >= 10) & (XX < 16) | (XX > 31) & (XX <= 37)))
        elif back:
            m = G & (YY < 43) | ((YY >= 30) & (YY <= 42) & (XX >= 10) & (XX <= 37))
        else:
            m = G & ((YY < 29) | (XX < 25)) | ((YY >= 29) & (YY <= 42) & (XX >= 12) & (XX < 25))
        rgba = outline(shade(m, c, head, rows=m & (YY >= 36) & (XX % 3 == 0)), m)
    elif style == 'cap':
        hairm = cap(head, out=0, fringe=28, temple=34, nape=40)
        rgba = outline(shade(hairm, c, head), hairm)
        dome = grow(head.skull, 1) & (YY < 28)
        cc = h['cap']
        if back:  # the brim, turned to us, under the dome
            brim = ellipse(23.5, 28, 10.5, 3) & (YY >= 27)
            dome |= brim
        if side:  # the brim sticks out behind
            dome |= (YY >= 26) & (YY <= 27) & (XX >= 8) & (XX < 16)
        capm = outline(shade(dome, cc, head), dome)
        if front:  # the strap's opening over the forehead
            capm[(YY >= 25) & (YY <= 27) & (np.abs(XX - 23.5) < 3)] = (*c, 255)
        over.append(capm)
    elif style == 'ponytail':
        G = grow(head.skull, 1)
        if front:
            fringe = YY < 27 + (XX - 14) * 0.4  # swept to one side
            m = G & (fringe | (XX < 16) | (XX > 31)) & (YY < 34) | ((YY >= 30) & (YY <= 45) & ((XX >= 10) & (XX < 16) | (XX > 31) & (XX <= 37)))
        elif back:
            m = G & (YY < 41) | g.band((23.5, 38), (23.5, 52), 5, 3)
        else:
            m = cap(head, 1, 27, 33, 41, 20) | g.band((15, 32), (12, 50), 5, 3)
        rgba = outline(shade(m, c, head, rows=m & (YY > 38) & (XX % 2 == 0)), m)
    elif style in ('short', 'buzz'):
        out_ = 1 if style == 'short' else 0
        m = cap(head, out=out_, fringe=26 if h.get('high') else 27, temple=33, nape=39)
        rgba = outline(shade(m, c, head), m)
    elif style == 'spiky':
        m = cap(head, out=2, fringe=28, temple=33, nape=40)
        tufts = np.zeros_like(m)
        xs = range(15, 34, 4) if not side else range(14, 30, 4)
        for x in xs:  # pointed tufts on top, 1:1 sides
            tufts |= (YY >= 18) & (YY < 22) & (np.abs(XX - x) <= (YY - 18))
        m |= tufts & grow(m, 3)
        if front:  # a jagged fringe
            m |= grow(head.skull, 0) & (YY < 30) & ((XX // 2) % 2 == 0) & (XX > 16) & (XX < 31)
        rgba = outline(shade(m, c, head), m)
    elif style == 'hijab':
        m = grow(head.sil, 1) & ~face(head, -0.3)
        drape = (YY >= 40) & (YY <= 48) & (np.abs(XX - 23.5) <= 9 + (YY - 40) * 0.5) if not side else \
            (YY >= 40) & (YY <= 48) & (XX >= 14) & (XX <= 30)
        m = (m & (YY < 43)) | drape
        if front:
            m &= ~face(head, -0.3)
        rgba = outline(shade(m, c, head, rows=m & (YY >= 43) & (XX % 4 == 0)), m)
    elif style == 'bun':
        m = cap(head, out=1, fringe=27, temple=33, nape=39)
        rgba = outline(shade(m, c, head), m)
        bun = ellipse(23.5 if not side else 17.5, 18.5, 3.2, 2.7)
        over.append(outline(shade(bun, c, head, top=15), bun))
        if h.get('glasses') and not back:
            over.append(glasses(head))
    elif style == 'curls':
        m = cap(head, out=2, fringe=28, temple=38, nape=41, behind=21)
        rgba = outline(shade(m, c, head), m)
    elif style == 'braids':
        m = cap(head, out=1, fringe=27, temple=33, nape=40)
        rows = m & ((XX % 3 == 0) if not side else (YY % 3 == 0))
        if back or side:
            tail = g.band((23.5, 38), (23.5, 48), 5, 4) if back else g.band((16, 36), (14, 48), 4, 3)
            m |= tail
            rows |= tail & (XX % 2 == 0)
        rgba = outline(shade(m, c, head, rows=rows), m)
    if h.get('beard') and not back:
        over.append(beard(head, h['beard']))
    for o in over:
        a = o[..., 3] > 0
        rgba[a] = o[a]
    return rgba


def beard(head, c):
    """Round the jaw from the ears, the mouth left open; its edge on the face is soft."""
    if head.view == 'front':
        m = head.skull & ~ring(~head.skull) & (((YY >= 37) & ~((YY == 39) & (XX >= 21) & (XX <= 25))) | (((XX <= 15) | (XX >= 32)) & (YY >= 34)))
        m &= ~((YY == 38) & (XX >= 22) & (XX <= 24))
    else:
        m = head.skull & ~ring(~head.skull) & (XX >= 20) & (YY >= 38) & ~((YY == 39) & (XX >= 29))
    rgba = shade(m, c, head)
    return outline(rgba, m, soft=head.skull)


def glasses(head, c=(78, 74, 86)):
    """Thin frames a shade lighter than the outline, so the eyes still read inside them."""
    rgba = np.zeros((H_, W_, 4), np.uint8)
    if head.view == 'front':
        for x0 in (17, 25):
            fr = (XX >= x0) & (XX <= x0 + 5) & (YY >= 33) & (YY <= 37)
            fr &= ~((XX >= x0 + 1) & (XX <= x0 + 4) & (YY >= 34) & (YY <= 36))
            fr &= ~(((XX == x0) | (XX == x0 + 5)) & ((YY == 33) | (YY == 37)))  # round corners
            rgba[fr] = (*c, 255)
        rgba[(YY == 34) & (XX >= 23) & (XX <= 24)] = (*c, 255)
        rgba[(YY == 34) & ((XX == 14) | (XX == 15) | (XX == 16) | (XX == 31) | (XX == 32) | (XX == 33))] = (*c, 255)
    else:
        fr = (XX >= 29) & (XX <= 32) & (YY >= 33) & (YY <= 37)
        fr &= ~((XX >= 30) & (XX <= 31) & (YY >= 34) & (YY <= 36))
        rgba[fr] = (*c, 255)
        rgba[(YY == 34) & (XX >= 22) & (XX <= 28)] = (*c, 255)
    return rgba


def phones(head, c):
    """Headphones over the hood: a band over the top and a cup on each ear."""
    G = grow(head.sil, 2)
    rgba = np.zeros((H_, W_, 4), np.uint8)
    if head.view == 'side':
        cup = ellipse(19.5, 35, 3, 4)
        band = ring(G) & (np.abs(XX - 20) <= 1) & (YY < 32)
    else:
        cup = ellipse(10.5, 35, 2.6, 4) | ellipse(36.5, 35, 2.6, 4)
        band = ring(G) & (YY < 32)
        band |= shift(band, 0, 1) & G & ~grow(head.sil, 1)
    m = cup | band
    rgba[m] = (*c, 255)
    rgba[cup & ~shift(cup, 0, 1)] = (*dark(c, 0.6), 255)
    rgba[ring(m)] = (*K, 255)
    return rgba


def place(rgba, fr):
    """The hair moved with the head in a frame, and hidden where something is in front of the head."""
    out = shift(rgba, *fr.at)
    out[fr.hidden] = 0
    return out
