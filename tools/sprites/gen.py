# Pixel character sprites: the base sheet's pieces (head, torso, shoes, hands, mug) and limbs drawn as pixel bars,
# posed by baked 3D clips and composited far to near by depth (the head on the torso, the hips over the legs' tops).
# What the arms do where a clip has no motion (typing, a mug) is data in POSES. README.md has usage and outputs.
import sys, os, json, math
import numpy as np
from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
SOURCE = os.path.join(HERE, '..', '..', 'apps', 'web', 'public', 'town', 'source')  # the art this draws from
# base sheets (BUILDS): 48x80 cells, front row 0, back row 1, side row 2
JOINTS = os.path.join(HERE, 'joints')  # <clip>-<view>.jsonl: one frame a line, each bone's head and tail in px
W_, H_ = 48, 80
K = (1, 1, 1); SHIRT = (255, 255, 255); SHIRT_D = (223, 222, 223); SKIN = (253, 208, 178); SKIN_D = (249, 175, 137)
PANTS = (40, 59, 100); PANTS_D = (27, 38, 64); SKIN_L = (252, 233, 216)
MUG_COLS = {(198, 137, 95), (106, 71, 46), (92, 54, 21), (146, 96, 58)}
# the ears' inside: a step off the mug's two browns, so a skin swap recolours the ears and not the mug
EAR, EAR_D = (198, 137, 96), (106, 71, 47)
YY, XX = np.mgrid[0:H_, 0:W_]

# A pose: which clip, how strongly its swing is shown (arms, legs), seated, and what the arms do instead of the clip.
POSES = {
    'walk': dict(clip='walk', amp={'front': (1.0, 1.3), 'side': (1.0, 1.3)},  # side arms: swing
                 swing={'side': dict(reach=25, elbow=0.3)}),
    'sit': dict(clip='sit', seated=True),
    'type': dict(clip='sit', seated=True, arms='type'),
    'drink': dict(clip='drink', arms='drink', views=('front', 'side')),
    # seated, a mug held at the belly: face on, the upper arm goes in 30 deg off plumb (1 px in per 2 down), the
    # forearm level across the body, each `n` such steps; the mug's centre `grip` px in from the hand; the arm's root
    # `out` px out, so it leaves the sleeve along its outer edge
    'sofa': dict(clip='sit', seated=True, arms='drink',
                 hold=dict(upper=((1, 2), 2), fore=((1, 0), 9), grip=(1, -1), out=1),
                 views=('front', 'side')),
}
VIEWS = ('front', 'side', 'back')  # the back is the front's motion mirrored, drawn with the back row's pieces
# swing: the upper arm swings `reach` degrees each way around its rest, as far back as forward, and the elbow
# keeps `elbow` of the clip's bend (the clip holds both forearms forward the whole cycle: a machine marching).
# Arms the clip does not give: px lengths and directions in the picture (x toward the body's middle in front).
TYPE_ARMS = {'front': dict(lens=(7, 4), fore=(1.0, 0.3)),  # upper arm hangs, forearm points at the desk
             'side': dict(lean=3, fore=(6.8, 0)),  # upper arm forward, forearm level to the keys
             # from behind only the upper arm shows, short as it reaches forward; the forearm and hand are hidden by
             # the body. The elbows tap a pixel up in turn.
             'back': dict(len=5)}
CUP = dict(hold=7, beside=4, below=4)  # front: hand held 7 px in across the chest; at the top, 4 px beside the
#                                        mouth and 4 below its line, so the mug's rim is on the lips
MOUTH = (23, 39)  # the front head's mouth in the base sheet
MUG_GRIP = {'side': (2, 0), 'front': (0, -1)}  # the mug's centre from the hand; in front it slides inward as it rises
DESK_REACH = 4  # front, at a desk: the forearm shows this many px over the desk's back edge
# Seated, face on: the thighs point at us, so they show only as a short lap, lit on top and rounded at the knees, and
# the shins hang in its shadow: `seat` in a build. px from the hip joint; the lap's lowest `lit` rows (the knees'
# front) stay unlit; `spread` moves each knee out from the hip joint. Lap and shin as wide as the hips' legs read as
# one straight leg down from the hips.
PANTS_L = (62, 86, 138)  # trousers catching the light: a lap's top, a leg's lit edge
# A body build: its base sheet, its people's pictures' folder, and where the gen draws from it, px in the 48x80 cell. Face on: the torso piece's rows
# and columns (its arms and the legs under the crotch are limbs), each limb's root, width and two lengths, the hanging
# hand piece and the shoe pieces. Side: the drawn torso, its waist row and first row under the top line, the
# limbs, and the shoe's length, width and how far it may tilt from its rest (degrees).
BUILDS = {
    'base': dict(sheet='base.png', people='people', torso=((43, 61), (11, 36)), arms_from=(49, 16, 31), crotch=59,
                 arm=(((14, 49), (33, 49)), 4, (2, 10)), leg=(((19, 59), (27, 59)), 5, (8, 7)),
                 hand=(58, (11, 30), 6), shoe=(74, ((15, 23), (24, 32)), (19, 27)),
                 side=dict(torso=((43, 62), (18, 27)), waist=55, shoulder=44, arm=((21, 46), 4, (6, 8)),
                           leg=((23, 59), 5, (8, 7)), shoe=(6, 3, 180)),
                 seat=dict(lap=5, shin=4, lap_w=5, shin_w=5, lit=3, spread=0)),
    # a sturdier body: torso with arms wider than the head and longer, legs about a fifth of the height
    'sturdy': dict(sheet='base-sturdy.png', people='people-sturdy', torso=((43, 67), (7, 40)), arms_from=(52, 13, 34), crotch=65,
                   arm=(((10, 52), (36, 52)), 5, (2, 10)), leg=(((19, 65), (27, 65)), 7, (4, 4)),
                   hand=(63, (7, 33), 7), shoe=(74, ((13, 23), (24, 34)), (19, 27)),
                   side=dict(torso=((43, 67), (16, 30)), waist=61, shoulder=44, arm=((22, 46), 5, (7, 8)),
                             leg=((23, 65), 7, (4, 4)), shoe=(7, 4, 45)),
                   seat=dict(lap=4, shin=3, lap_w=9, shin_w=5, lit=2, spread=1)),
}
B = BUILDS['base']  # the build drawn; main() sets it
FRONT_FORESHORTEN = {'arm': (3.5, 0.5), 'leg': (4.0, 0.35)}  # how fast a limb pointing at us shortens, and its floor
DIRS = [(0, 1), (1, 2), (1, 1), (2, 1), (1, 0), (2, -1), (1, -1), (1, -2), (0, -1), (-1, -2), (-1, -1), (-2, -1),
        (-1, 0), (-2, 1), (-1, 1), (-1, 2)]


# ---------- pixel geometry ----------

def sheet_path():
    return os.path.join(SOURCE, B['sheet'])


def snapdir(dx, dy):
    """The nearest clean pixel direction; straight lines win small drifts, then 45."""
    a = math.atan2(dy, dx)
    bonus = lambda d: 0.14 if 0 in d else 0.05 if abs(d[0]) == abs(d[1]) else 0.0
    return min(DIRS, key=lambda d: abs(math.remainder(math.atan2(d[1], d[0]) - a, math.tau)) - bonus(d))


def step(x, y, d, L):
    """The lattice point about L pixels from (x, y) along a snapped direction."""
    n = max(0, round(L / math.hypot(*d)))
    return x + d[0] * n, y + d[1] * n


def band(A, B, wd, w2=None, ext0=0.0, ext1=0.0):
    """A bar from A to B, width wd at A tapering to w2 at B; ext runs an end on (a sharp mitred joint)."""
    w2 = wd if w2 is None else w2
    d = np.subtract(B, A); L = np.hypot(*d)
    if L < 1e-6:
        return (XX - A[0]) ** 2 + (YY - A[1]) ** 2 < (wd / 2) ** 2
    d = d / L; n = np.array([-d[1], d[0]])
    t = (XX - A[0]) * d[0] + (YY - A[1]) * d[1]; u = (XX - A[0]) * n[0] + (YY - A[1]) * n[1]
    wt = wd + (w2 - wd) * np.clip(t / L, 0, 1)
    return (t >= -ext0 - 0.01) & (t <= L + ext1 + 0.01) & (np.abs(u) < wt / 2)


def ring(mask):
    o = mask.copy()
    o[1:] |= mask[:-1]; o[:-1] |= mask[1:]; o[:, 1:] |= mask[:, :-1]; o[:, :-1] |= mask[:, 1:]
    return o & ~mask


def shift(a, dx, dy):
    out = np.zeros_like(a)
    ys, xs = np.nonzero(a[..., 3] if a.ndim == 3 else a)
    ok = (ys + dy >= 0) & (ys + dy < H_) & (xs + dx >= 0) & (xs + dx < W_)
    out[ys[ok] + dy, xs[ok] + dx] = a[ys[ok], xs[ok]]
    return out


def colour_is(img, c, tol=12):
    return (np.abs(img[..., :3].astype(int) - c).sum(-1) < tol) & (img[..., 3] > 0)


# ---------- pieces from the base sheet ----------

def cut(cell, rows, cols=(0, W_)):
    """A piece of a cell, with the outline pixels of the row under it that close its bottom edge."""
    pc = np.zeros_like(cell)
    pc[rows[0]:rows[1], cols[0]:cols[1]] = cell[rows[0]:rows[1], cols[0]:cols[1]]
    y = rows[1]
    if y < H_:
        above = (pc[y - 1, :, 3] > 0) & (pc[y - 1, :, :3].astype(int).sum(-1) > 10)
        k = (cell[y, :, :3].astype(int).sum(-1) < 10) & (cell[y, :, 3] > 0) & above
        pc[y, k] = cell[y, k]
    return pc


class Part:
    """One thing drawn: a limb (mask + colours, outlined here) or a piece (its own pixels, outline included)."""

    def __init__(self, name, depth, rgba, mask=None, seam=None, layer='body', hand=None):
        self.name, self.depth, self.rgba, self.mask, self.seam, self.layer = name, depth, rgba, mask, seam, layer
        self.hand = hand  # an arm's hand pixels: a sleeve stops there


def composite(parts, layer):
    """The layer's picture, and which part each pixel is ('line:<part>' for its outline, 'line' for the figure's
    closing line, '<part>:hand' for a hand)."""
    img = np.zeros((H_, W_, 4), np.uint8)
    who = np.full((H_, W_), '', object)
    for p in sorted([p for p in parts if p.layer == layer], key=lambda p: -p.depth):
        if p.mask is not None:  # a limb: its outline, except along its seam, then its colours
            ln = ring(p.mask)
            if p.seam is not None:
                ln &= ~p.seam(img)
            img[ln] = (*K, 255)
            who[ln] = 'line:' + p.name
        a = p.rgba[..., 3] > 0
        img[a] = p.rgba[a]
        who[a] = p.name
        if p.hand is not None:
            who[a & p.hand] = p.name.split(':')[0] + ':hand'
    # the figure is always closed: a coloured pixel left at its edge (a piece open toward a limb that moved away) gets its line
    if layer != 'body':
        return img, who
    filled = img[..., 3] > 0
    colour = filled & (img[..., :3].astype(int).sum(-1) > 10)
    close = ring(colour) & ~filled
    img[close] = (*K, 255)
    who[close] = 'line'
    single_lines(img, who, [p.name for p in sorted(parts, key=lambda p: p.depth) if p.layer == layer])
    return img, who


def single_lines(img, who, names):
    """Where a part's line runs right along another part's line (an arm on the body's edge, a limb behind), the two
    read as one thick line: the nearer part's colour runs on to the other line instead. Nearest part first, so one
    of the two stays; a line on the figure's edge is kept. Then a line stub of one or two pixels left inside the body
    (a limb's line cut short by its seam), loose or a spur off another line, takes its part's colour."""
    H, W = who.shape
    inside = lambda y, x: 0 <= y < H and 0 <= x < W
    owner = lambda y, x: who[y, x].split('line:')[-1]
    for name in names:
        before = img.copy()  # each part reads the lines as they were when its turn came
        dark = lambda y, x: inside(y, x) and before[y, x, 3] > 0 and int(before[y, x, :3].sum()) < 10
        fills = []
        for y, x in zip(*np.nonzero((who == name) | (who == 'line:' + name))):
            if not dark(y, x) or any(not inside(y + a, x + b) or before[y + a, x + b, 3] == 0
                                     for a, b in ((0, 1), (0, -1), (1, 0), (-1, 0))):
                continue
            for dy, dx in ((0, 1), (0, -1), (1, 0), (-1, 0)):
                qy, qx, by, bx = y + dy, x + dx, y - dy, x - dx
                along = lambda y_, x_: dark(y_ + dx, x_ + dy) or dark(y_ - dx, x_ - dy)
                if dark(qy, qx) and owner(qy, qx) != name and along(y, x) and along(qy, qx) \
                        and owner(by, bx) == name and not dark(by, bx):
                    fills.append(((y, x), (by, bx)))
                    break
        for p, q in fills:
            img[p], who[p] = img[q], who[q]
    dark = lambda y, x: inside(y, x) and img[y, x, 3] > 0 and int(img[y, x, :3].sum()) < 10
    for line in sorted({w for w in who.ravel() if w.startswith('line:')}):  # sorted: the same output every run
        mine = who == line
        for y, x in zip(*np.nonzero(mine)):
            near = [(y + a, x + b) for a in (-1, 0, 1) for b in (-1, 0, 1) if a or b]
            run = [(y, x)] + [q for q in near if inside(*q) and mine[q]]
            if len(run) > 2 or any(inside(*q) and mine[q] and sum(inside(y2, x2) and mine[y2, x2] for y2, x2 in
                                   [(q[0] + a, q[1] + b) for a in (-1, 0, 1) for b in (-1, 0, 1)]) > 2 for q in run[1:]):
                continue  # longer than a stub
            ring_ = {(q[0] + a, q[1] + b) for q in run for a in (-1, 0, 1) for b in (-1, 0, 1)} - set(run)
            if any(not inside(*q) or img[q][3] == 0 for q in ring_) or sum(dark(*q) for q in ring_) > 2:
                continue
            own = [q for q in ring_ if who[q] == line[5:] and not dark(*q)]
            if own:
                img[y, x], who[y, x] = img[own[0]], who[own[0]]


def visible(parts, layer):
    """How many of each limb's own colour pixels survive the parts in front of it."""
    owner = np.full((H_, W_), -1)
    order = sorted([p for p in parts if p.layer == layer], key=lambda p: -p.depth)
    for i, p in enumerate(order):
        a = (p.rgba[..., 3] > 0) & (p.rgba[..., :3].astype(int).sum(-1) > 10)
        owner[a] = i
        if p.mask is not None:
            owner[ring(p.mask) & (owner != i)] = -2  # its outline covers what is under it
    return {p.name: int((owner == i).sum()) for i, p in enumerate(order)}


# ---------- one view of one pose ----------

class View:
    def __init__(self, view, pose):
        self.view, self.pose = view, pose
        sheet = np.array(Image.open(sheet_path()).convert('RGBA'))
        r = {'front': 0, 'back': 1, 'side': 2}[view]
        self.face_on = view != 'side'  # front or back: the same layout, left and right as the picture shows them
        self.cell = sheet[r * 80:r * 80 + 80, 0:48].copy()
        self.drink_cell = sheet[160:240, 288:336].copy()
        src = 'front' if view == 'back' else view
        flip = (lambda J: {k: [-v[0], v[1], -v[2]] for k, v in J.items()}) if view == 'back' else (lambda J: J)
        self.rest = flip(json.loads(open(f'{JOINTS}/straight-{src}.jsonl').readline()))
        self.frames = [flip(json.loads(l)) for l in open(f"{JOINTS}/{pose['clip']}-{src}.jsonl")]
        amp = pose.get('amp', {}).get(src, (1.0, 1.0))
        self.amp = {'arm': amp[0], 'leg': amp[1]}
        self.arms = pose.get('arms')
        self.seated = pose.get('seated', False)
        self.swing = pose.get('swing', {}).get(view)
        ang = lambda J, b: math.atan2(*self.vec(J, b)[1::-1])
        self.arm_range = {s: (min(a), max(a)) for s in 'lr' for a in [[ang(J, 'upperarm_' + s) for J in self.frames]]}
        self.head = cut(self.cell, (0, 43))
        for c, e in (((198, 137, 95), EAR), ((106, 71, 46), EAR_D)):
            self.head[colour_is(self.head, c, 1)] = (*e, 255)
        if self.face_on:
            # name, chain [(bone, px)], root, width, colour, side its shade is on (-1 left, 1 right)
            a, b = ('r', 'l') if view == 'front' else ('l', 'r')  # the limbs on the picture's left, then right
            (ar, aw, (au, al)), (lr, lw, (lt, lc)) = B['arm'], B['leg']
            self.limbs = [('arm_' + a, [('upperarm_' + a, au), ('lowerarm_' + a, al)], ar[0], aw, SKIN, 1),
                          ('arm_' + b, [('upperarm_' + b, au), ('lowerarm_' + b, al)], ar[1], aw, SKIN, -1),
                          ('leg_' + a, [('thigh_' + a, lt), ('calf_' + a, lc)], lr[0], lw, PANTS, -1),
                          ('leg_' + b, [('thigh_' + b, lt), ('calf_' + b, lc)], lr[1], lw, PANTS, 1)]
            self.on_left = {self.limbs[0][0], self.limbs[2][0]}
            rows, cols = B['torso']
            t = cut(self.cell, rows, cols)
            y0, x0, x1 = B['arms_from']; cy = B['crotch']
            t[y0:rows[1], :x0] = 0; t[y0:rows[1], x1:] = 0  # the arms are limbs
            t[cy:rows[1], x0:x1][t[cy:rows[1], x0:x1, :3].astype(int).sum(-1) > 20] = 0  # so are the legs below the crotch
            if self.seated:
                t[cy:] = 0  # seated, the lap is the hips' lower part
            self.torso = t
        else:
            S = B['side']; (ar, aw, (au, al)), (lr, lw, (lt, lc)) = S['arm'], S['leg']
            self.limbs = [('arm_l', [('upperarm_l', au), ('lowerarm_l', al)], ar, aw, SKIN, -1),
                          ('arm_r', [('upperarm_r', au), ('lowerarm_r', al)], ar, aw, SKIN, -1),
                          ('leg_l', [('thigh_l', lt), ('calf_l', lc)], lr, lw, PANTS, -1),
                          ('leg_r', [('thigh_r', lt), ('calf_r', lc)], lr, lw, PANTS, -1)]
            self.on_left = {'arm_r', 'leg_r'}  # as in front: which arm turns inward which way, and taps first
            self.torso = self.side_torso()
        if self.arms == 'drink':  # the arm the clip raises holds the mug; how far up it is, per frame
            ys = {n: [J['hand_' + n[-1] + '.h'][1] for J in self.frames] for n in ('arm_l', 'arm_r')}
            self.cup_arm = min(ys, key=lambda n: min(ys[n]))
            r0 = self.rest['hand_' + self.cup_arm[-1] + '.h'][1]
            top = min(ys[self.cup_arm])
            self.raise_ = [min(1, max(0, (r0 - y) / max(1e-6, r0 - top))) for y in ys[self.cup_arm]]
            self.hold = pose.get('hold')
            if self.hold:  # the mug only held, in front of the belly
                self.cup_arm, self.raise_ = 'arm_r', [0.0] * len(self.frames)
            mug = np.zeros_like(self.drink_cell)
            box = self.drink_cell[48:54, 23:30]
            keep = np.zeros((H_, W_), bool)
            keep[48:54, 23:30] = np.array([[tuple(int(v) for v in px[:3]) in MUG_COLS for px in row] for row in box])
            mug[keep] = self.drink_cell[keep]
            mug[ring(keep)] = (*K, 255)
            self.mug = mug  # the base sheet's mug, its left side (under the hand there) outlined too

    def side_torso(self):
        t = np.zeros((H_, W_, 4), np.uint8)
        (r0, r1), (c0, c1) = B['side']['torso']; w = B['side']['waist']
        for y in range(r0, r1):
            for x in range(c0, c1):
                edge = x in (c0, c1 - 1) or y == r0  # open at the bottom: the legs continue the hips
                c = K if edge or y == w else (SHIRT_D if x == c0 + 1 and y < w else SHIRT) if y < w else (PANTS_D if x == c0 + 1 else PANTS)
                t[y, x] = (*c, 255)
        return t

    def offset(self, J, bone, i):
        """A body offset in whole pixels; a drift under a pixel over the clip rounds to its mean, so it cannot flicker."""
        vs = [F[bone][i] for F in self.frames]
        v = J[bone][i] if J is self.rest or max(vs) - min(vs) >= 1 else sum(vs) / len(vs)
        return round(v - self.rest[bone][i])

    def vec(self, J, b):
        a, t = J[b + '.h'], J[b + '.t']
        return t[0] - a[0], t[1] - a[1], (a[2] + t[2]) / 2

    # ----- limbs -----

    def reaching(self, name):
        """An arm reaching forward to the keys, seen from behind."""
        return self.view == 'back' and self.arms == 'type' and name.startswith('arm')

    def chain_dirs(self, J, fi, name, chain, start):
        """Directions and lengths of a limb's two segments: from the clip, or from what the pose makes the arm do."""
        kind, front = name[:3], self.face_on
        sd = 1 if name in self.on_left else -1  # toward the body's middle, in the picture
        vs = [self.vec(J, b) for b, _ in chain]
        rv = [self.vec(self.rest, b) for b, _ in chain]
        lens = [L for _, L in chain]
        goal = None
        if kind == 'leg' and front and self.seated:  # lap then hanging shin, both plumb
            x, y = start
            lap, shin = (x, y + B['seat']['lap']), (x, y + B['seat']['lap'] + B['seat']['shin'])
            return [(lap, (0, 1)), (shin, (0, 1))]
        if kind == 'arm' and self.arms == 'type':  # the clip has no typing: upper arm hangs, forearm to the keys
            if self.reaching(name):
                ta = TYPE_ARMS['back']
                n = ta['len'] - (fi + (name in self.on_left)) % 2
                lens = [n // 2, n - n // 2]
                vs = [(0, 1, rv[0][2])] * 2
                goal = 'reach'
            elif front:
                ta = TYPE_ARMS['front']
                lens = list(ta['lens']); vs = [rv[0], (sd * ta['fore'][0], ta['fore'][1], rv[0][2])]
            else:
                ta = TYPE_ARMS['side']
                vs = [(rv[0][0] + ta['lean'], rv[0][1], rv[0][2]), (*ta['fore'], rv[0][2])]
        if kind == 'arm' and self.arms == 'drink' and front and name == self.cup_arm:
            vs = [rv[0], (sd, 0, rv[0][2])]  # bent at the elbow; where the hand goes is set below
            goal = 'cup'
        swing = self.swing if kind == 'arm' and not self.arms else None
        if swing is not None:
            ang = lambda v: math.atan2(v[1], v[0])
            lo, hi = self.arm_range[name[-1]]
            k = 0.0 if hi - lo < 1e-6 else 2 * (ang(vs[0]) - lo) / (hi - lo) - 1  # where in its swing, -1 .. 1
            a0 = ang(rv[0]) + k * math.radians(swing['reach'])
            a1 = a0 + swing['elbow'] * math.remainder(ang(vs[1]) - ang(vs[0]), math.tau)
            vs = [(math.cos(a0), math.sin(a0), vs[0][2]), (math.cos(a1), math.sin(a1), vs[1][2])]
        bend = abs(math.remainder(math.atan2(vs[1][1], vs[1][0]) - math.atan2(vs[0][1], vs[0][0]), math.tau))
        straight = bend < math.radians(25 if front else 10)
        out, (x, y) = [], start
        for ci in range(2):
            dx, dy = vs[ci][:2]; rx, ry = rv[ci][:2]
            L = lens[ci]
            if front and goal != 'reach':  # a limb pointing at the viewer shortens
                k, floor = FRONT_FORESHORTEN[kind]
                r = math.hypot(dx, dy) / max(1e-6, math.hypot(rx, ry))
                L = L * min(1.0, max(floor, 1 - k * (1 - r)))
            if straight:
                dx, dy = vs[0][0] + vs[1][0], vs[0][1] + vs[1][1]
                rx, ry = rv[0][0] + rv[1][0], rv[0][1] + rv[1][1]
            a, ar = math.atan2(dy, dx), math.atan2(ry, rx)
            if swing is None:
                a = ar + self.amp[kind] * math.remainder(a - ar, math.tau)
            d = snapdir(math.cos(a), math.sin(a))
            if front and straight and kind == 'arm' and goal != 'reach':
                d = (0, 1)  # hanging arms are plumb
            if goal == 'cup' and self.hold:  # the mug only held: each segment a set pixel step, inward
                (hx, hy), n = self.hold[('upper', 'fore')[ci]]
                d = (sd * hx, hy); L = n * math.hypot(*d)
            elif ci == 1 and goal == 'cup':  # the hand goes to where the mug must be: chest, then beside the mouth
                f = self.raise_[fi]
                t0 = (x + sd * CUP['hold'], y)
                t1 = (MOUTH[0] + self.nx - sd * CUP['beside'], MOUTH[1] + self.ny + CUP['below'])
                tx, ty = t0[0] + f * (t1[0] - t0[0]), t0[1] + f * (t1[1] - t0[1])
                d = snapdir(tx - x, ty - y); L = math.hypot(tx - x, ty - y)
            x, y = step(x, y, d, L)
            out.append(((x, y), d))
        return out

    def hand_mask(self, end, d, lift):
        """An open mitten past the forearm end: narrower than the wrist, a thumb step on its upper edge."""
        ux, uy = d[0] / math.hypot(*d), d[1] / math.hypot(*d)
        cx, cy = end[0] - 0.5, end[1] - 0.5
        nx, ny = -uy, ux
        if ny < 0 or (ny == 0 and nx < 0):
            nx, ny = -nx, -ny
        t = (XX - cx) * ux + (YY - cy) * uy; u = (XX - cx) * nx + (YY - cy) * ny
        hm = (t > -1.2) & (t < 1.2) & (u > -1.6) & (u < 1.4)
        hm |= (t > -0.8) & (t < 0.2) & (u > -2.4) & (u < -1.6)
        if lift:  # typing: the hand rises a pixel, its lower edge stays on the forearm's line
            hm |= shift(hm, 0, -1)
        return hm, u > 0.9

    def limb(self, J, fi, name, chain, root, wd, col, side, far):
        kind, front = name[:3], self.face_on
        off = (self.nx, self.ny) if kind == 'arm' else (self.px, self.py)
        o = (wd - 1) / 2 - wd // 2  # brush centre: even widths sit between pixels
        x0, y0 = root[0] + off[0], root[1] + off[1]
        if kind == 'leg' and front and self.seated:
            x0 -= (1 if name in self.on_left else -1) * B['seat']['spread']
        hold = self.hold if kind == 'arm' and self.arms == 'drink' and front and name == self.cup_arm else None
        if hold:  # the held arm comes out of its sleeve's outer edge, then turns in
            x0 -= (1 if name in self.on_left else -1) * hold.get('out', 0)
        segs = self.chain_dirs(J, fi, name, chain, (x0, y0))
        PT = [(x0 + o, y0 + o)] + [(p[0] + o, p[1] + o) for p, _ in segs]
        (ex, ey), d = segs[-1]
        bent = np.hypot(*np.subtract(PT[2], PT[0])) < np.hypot(*np.subtract(PT[1], PT[0])) + np.hypot(*np.subtract(PT[2], PT[1])) - 0.5
        taper = kind == 'leg' and not (front and bent)  # trousers narrow toward the ankle
        w0, w1, w2 = (wd + 1, wd, wd - 1) if taper else (wd, wd, wd)
        e = wd / 2 if bent else 0
        lap = kind == 'leg' and front and self.seated
        if lap:
            w0 = w1 = B['seat']['lap_w']; w2 = B['seat']['shin_w']; e = 0
            lm = band(PT[0], PT[1], w0)
            ky = int(np.nonzero(lm.any(1))[0].max()); xs = np.nonzero(lm[ky])[0]
            lm[ky, xs.min()] = lm[ky, xs.max()] = False  # round knees
            m = lm | band(PT[1], PT[2], w2)
        else:
            m = band(PT[0], PT[1], w0, w1, 0, e) | band(PT[1], PT[2], w1, w2, e, 0)
        fill = (SKIN_D if kind == 'arm' else PANTS_D) if far else col
        rgba = np.zeros((H_, W_, 4), np.uint8)
        piece = None
        if kind == 'arm' and not self.reaching(name):
            down = d[1] > abs(d[0])
            if front and down:  # the base sheet's own hanging hand, a row longer
                m &= YY < ey - 1
                hy, hx, hw = B['hand']
                x0h = hx[0] if name in self.on_left else hx[1]
                pc = np.concatenate([self.cell[hy:hy + 1, x0h:x0h + hw], self.cell[hy:hy + 3, x0h:x0h + hw]])
                piece = np.zeros_like(rgba)
                piece[:4, :hw] = pc
                piece = shift(piece, ex - hw // 2, ey - 2)
            else:
                tap = self.arms == 'type' and (fi + (name not in self.on_left)) % 2 == 1
                hm, low = self.hand_mask((ex, ey), d, tap)
        rgba[m] = (*fill, 255)
        if not far:  # the shaded long edge of each segment: the one facing away from the light, as the limb turns
            segs_m = [band(PT[0], PT[1], w0, w1, 0, e) & m, band(PT[1], PT[2], w1, w2, e, 0) & m]
            dk = self.shade(m, PT, segs_m, side)
            rgba[dk] = (*(SKIN_D if kind == 'arm' else PANTS_D), 255)
            if min(w0, w1, w2) >= 4:  # three tones: the edge facing the light lit
                rgba[self.shade(m, PT, segs_m, -side, -0.5) & ~dk] = (*(SKIN_L if kind == 'arm' else PANTS_L), 255)
        if lap and self.view == 'front':
            rgba[m & ~lm] = (*PANTS_D, 255)
            rgba[lm & (YY <= ky - B['seat']['lit'])] = (*PANTS_L, 255)
        if kind == 'arm' and piece is None and not self.reaching(name):  # the hand: skin, its lower edge darker
            m = m | hm
            rgba[hm] = (*(SKIN_D if far else SKIN), 255)
            rgba[hm & low] = (*SKIN_D, 255)
        seam = None
        if kind == 'arm' and not front:  # the sleeve: the shirt's own cloth on the upper arm, open at the shoulder
            d0 = np.subtract(PT[1], PT[0]); n0 = np.hypot(*d0)
            u = d0 / max(n0, 1e-6)
            # it starts at the shoulder's line, so its edge is one line from there down to its hem
            sh = B['side']['shoulder']
            up = min(3.0, max(0.0, (PT[0][1] - (sh + self.ny)) / u[1])) if u[1] > 0.3 else 0.0
            S0 = tuple(np.subtract(PT[0], u * up))
            sl = band(S0, tuple(np.add(PT[0], u * min(4, n0))), wd + 1) & (YY >= sh + self.ny)
            m = m | sl
            rgba[sl] = (*SHIRT, 255)
            rgba[ring(sl) & m & ~sl] = (*K, 255)  # its hem
            cap = (XX - S0[0]) * u[0] + (YY - S0[1]) * u[1] < -0.5
            ringsl = ring(sl) | sl
            seam = lambda img: (colour_is(img, SHIRT) | colour_is(img, SHIRT_D)) & ringsl & cap
        if kind == 'leg' and not front:  # trousers are one cloth from the side: no line where they meet trousers
            seam = lambda img: colour_is(img, PANTS, 30) | colour_is(img, PANTS_D, 30)
        if kind == 'leg':
            self.leg_ends.append(ey)
            shoe = self.shoe(J, name, (ex, ey))
        depth = sum(self.vec(J, b)[2] for b, _ in chain) / 2
        if front and kind == 'leg' or self.reaching(name):
            depth = 1e6  # front legs always behind the hip block; a typing arm seen from behind, behind the back
        if kind == 'arm' and self.arms == 'drink' and self.hold and name == self.cup_arm:
            depth = min(depth, J['spine_03.h'][2] - 1e-3)  # the arm holding the mug is in front of the belly
        parts = [Part(name, depth, rgba, m, seam, hand=hm if kind == 'arm' and piece is None and not self.reaching(name) else None)]
        if piece is not None:
            parts.append(Part(name + ':hand', depth - 1e-6, piece))
        if kind == 'leg':
            shoe_rgba, shoe_mask = shoe
            parts.append(Part(name + ':shoe', depth - 1e-6, shoe_rgba, shoe_mask))
        if kind == 'arm':
            self.hands[name] = ((ex, ey), d, depth)
        return parts

    @staticmethod
    def shade(m, PT, segs_m, side, down=0.5):
        S = (side, down)  # toward the shadow: the side given, and a little down
        out = np.zeros_like(m)
        for (A, B), sm in zip(zip(PT, PT[1:]), segs_m):
            d = np.subtract(B, A)
            if np.hypot(*d) < 1e-6:
                continue
            n = (-d[1], d[0])
            if n[0] * S[0] + n[1] * S[1] < 0:
                n = (-n[0], -n[1])
            ax, ay = abs(n[0]), abs(n[1])
            steps = [(int(np.sign(n[0])), 0)] * int(ax >= ay * 0.9) + [(0, int(np.sign(n[1])))] * int(ay >= ax * 0.9)
            for sx, sy in steps:  # a pixel of the segment whose neighbour on the shadow side is outside the limb
                out |= sm & ~shift(m, -sx, -sy)
        return out

    def shoe(self, J, name, end):
        if self.face_on:
            right = name not in self.on_left
            r0, cols, lxs = B['shoe']
            (c0, c1), lx = cols[right], lxs[right]
            pc = np.zeros((H_, W_, 4), np.uint8)
            pc[r0:r0 + 4, c0:c1] = self.cell[r0:r0 + 4, c0:c1]
            return shift(pc, end[0] - lx, end[1] - (r0 - 1)), None
        sd = name[-1]  # side: a white shoe turned with the foot
        rel = lambda K_: (K_['ball_' + sd + '.h'][0] - K_['foot_' + sd + '.h'][0], K_['ball_' + sd + '.h'][1] - K_['foot_' + sd + '.h'][1])
        (fx, fy), (rx, ry) = rel(J), rel(self.rest)
        L, w, tilt = B['side']['shoe']
        fa = math.remainder(math.atan2(fy, fx) - math.atan2(ry, rx), math.tau)
        fa = max(-math.radians(tilt), min(math.radians(tilt), fa))
        d = snapdir(math.cos(fa), math.sin(fa)); n = np.hypot(*d)
        A = (end[0] - 1.5, end[1] + 2)
        sh = band(A, (A[0] + d[0] / n * L, A[1] + d[1] / n * L), w) | ((XX - A[0]) ** 2 + (YY - A[1]) ** 2 < (w / 2) ** 2)
        rgba = np.zeros((H_, W_, 4), np.uint8)
        rgba[sh] = (*SHIRT, 255)
        rgba[sh & ~shift(sh, 0, -1)] = (*SHIRT_D, 255)
        return rgba, sh

    # ----- a frame -----

    def frame(self, J, fi, gy):
        self.nx = self.offset(J, 'neck_01.h', 0); self.ny = self.offset(J, 'neck_01.h', 1) + gy
        self.px = self.offset(J, 'pelvis.h', 0); self.py = self.offset(J, 'pelvis.h', 1) + gy
        self.hands, self.leg_ends = {}, []
        parts = []
        far = {}
        if self.view == 'side':  # the far arm and leg are the darker ones
            for kind in ('arm', 'leg'):
                pair = [l for l in self.limbs if l[0].startswith(kind)]
                far[max(pair, key=lambda l: sum(self.vec(J, b)[2] for b, _ in l[1]))[0]] = True
        torso = shift(self.torso, self.nx, self.ny)
        for name, chain, root, wd, col, side in self.limbs:
            parts += self.limb(J, fi, name, chain, root, wd, col, side, far.get(name, False))
        neck_z = J['neck_01.h'][2]
        parts.append(Part('torso', J['spine_03.h'][2], torso))
        parts.append(Part('head', min(neck_z, J['spine_03.h'][2]) - 1e-3, shift(self.head, self.nx, self.ny)))  # on the torso
        if self.arms == 'drink':
            (ex, ey), _, dz = self.hands[self.cup_arm]
            f = self.raise_[fi]; sd = 1 if self.cup_arm in self.on_left else -1
            gx, gy_ = MUG_GRIP[self.view]
            if self.view == 'front' and self.hold:  # held: the hand on the mug's outer side
                gx, gy_ = sd * self.hold['grip'][0], self.hold['grip'][1]
            elif self.view == 'front':
                gx, gy_ = gx + f * sd * CUP['beside'], gy_ - f
            at = (round(ex + gx) - 26, round(ey + gy_) - 51)  # 26, 51: the mug's centre in the drink cell
            parts.append(Part('mug', -1e6, shift(self.mug, *at)))  # what is held is always seen
        if self.arms == 'type' and self.view == 'front':
            parts += self.desk_hands(fi)
        # a limb that only peeks out as an outline behind a nearer one doubles that one's line: leave it out
        seen = visible(parts, 'body')
        gone = {p.name for p in parts if p.mask is not None and p.layer == 'body' and seen.get(p.name, 0) < 3}
        parts = [p for p in parts if p.name.split(':')[0] not in gone]  # its hand and shoe go with it
        head = next(p for p in parts if p.name == 'head')
        # the sheets are drawn without the head: each person's own head is a layer over them (looks.py), and the
        # base head under it would show wherever theirs is smaller (an ear beside a hijab)
        layers = {l: composite([p for p in parts if p is not head], l) for l in ('body', 'over')}
        # what is drawn in front of the head (a hand, the mug) also hides the head layer; face on, only over the
        # base head's place: an arm swinging by a hijab's drape stays under it, or the drape would flicker
        who = composite(parts, 'body')[1].astype(str)
        near = [p.name for p in parts if p.layer == 'body' and p.depth < head.depth]
        hidden = np.isin(who, near + ['line:' + n for n in near]) | np.char.endswith(who, ':hand') & np.isin(
            np.char.partition(who, ':')[..., 0], near)
        if self.face_on:
            hidden &= ring(head.rgba[..., 3] > 0) | (head.rgba[..., 3] > 0)
        return Frame(layers, (self.nx, self.ny), hidden), max(self.leg_ends)

    def desk_hands(self, fi):
        """Seen from the front at a desk: forearms come over its back edge into flat hands on the top, drawn as
        their own layer over the desk."""
        hy = max(h[0][1] for h in self.hands.values())
        out = []
        for name, _, root, wd, _, _ in self.limbs:
            if not name.startswith('arm'):
                continue
            x0 = root[0] - wd // 2  # right under the arm
            up = (fi + (name not in self.on_left)) % 2 == 1  # the hands tap in turn
            a0 = x0 + self.nx; h0 = a0 if name in self.on_left else a0 - 1  # the hand is a pixel wider, inward
            m = np.zeros((H_, W_), bool)
            m[hy - DESK_REACH:hy + 1 - up, a0:a0 + wd] = True
            m[hy - 1 - up:hy + 1 - up, h0:h0 + 5] = True
            rgba = np.zeros((H_, W_, 4), np.uint8)
            rgba[m] = (*SKIN, 255)
            rgba[hy - up, h0:h0 + 5][m[hy - up, h0:h0 + 5]] = (*SKIN_D, 255)
            top = hy - DESK_REACH - 1
            hand = np.zeros_like(m)
            hand[hy - 1 - up:hy + 1 - up, h0:h0 + 5] = True
            out.append(Part(name + ':desk', 0, rgba, m, lambda img, top=top: YY == top, layer='over', hand=hand))
        return out

    def run(self):
        """Each frame of the pose, its lowest foot on the ground."""
        seated, self.seated = self.seated, False  # the ground is where the feet are standing
        _, rest_feet = self.frame(self.rest, 0, 0)
        self.seated = seated
        out = []
        for fi, J in enumerate(self.frames):
            _, feet = self.frame(J, fi, 0)
            out.append(self.frame(J, fi, rest_feet - feet)[0])
        return out


class Frame:
    """A drawn frame: per layer its picture and who owns each pixel, where the head is, and what hides the head."""

    def __init__(self, layers, at, hidden):
        self.layers, self.at, self.hidden = layers, at, hidden


def main():
    global B
    args, opt = [], {'--build': 'base', '--look': None}
    it = iter(sys.argv[1:])
    for a in it:
        if a in opt:
            opt[a] = next(it, None)
        else:
            args.append(a)
    if not args or not set(args[1:]) <= set(POSES) or opt['--build'] not in BUILDS:
        sys.exit(f'usage: gen.py [--build {"|".join(BUILDS)}] [--look N] OUTDIR [POSE ...]   poses: {" ".join(POSES)}')
    B = BUILDS[opt['--build']]
    sys.modules['gen'] = sys.modules[__name__]  # looks.py reads this module's build, not a second copy
    import looks  # the people's clothes and hair, drawn on this module's figure
    outdir = args[0]
    drawn = [n for n in range(len(looks.LOOKS)) if os.path.exists(os.path.join(SOURCE, B['people'], f'{n}.png'))]
    people = drawn if opt['--look'] is None else [int(opt['--look'])] if opt['--look'] in map(str, drawn) else \
        sys.exit(f'--look: one of {" ".join(map(str, drawn))}')
    os.makedirs(outdir, exist_ok=True)
    for pose in args[1:] or list(POSES):
        for view in POSES[pose].get('views', VIEWS):
            frames = View(view, POSES[pose]).run()
            sheet = lambda f: np.concatenate([f(fr) for fr in frames], 1)
            save = lambda img, name: Image.fromarray(img).save(f'{outdir}/{name}.png')
            for layer, sfx in (('body', ''), ('over', '-over')):
                body = sheet(lambda fr: fr.layers[layer][0])
                if not body[..., 3].any():
                    continue
                save(body, f'{pose}-{view}{sfx}')
                # every sheet has each person's clothes layer, empty where they change nothing, so Town need not ask
                for n in people:
                    save(sheet(lambda fr: looks.clothes(n, view, fr, layer)), f'clothes-{n}-{pose}-{view}{sfx}')
            for n in people:
                hair = looks.hair(n, view)
                save(sheet(lambda fr: looks.place(hair, fr)), f'hair-{n}-{pose}-{view}')
    with open(f'{outdir}/skin.json', 'w') as f:
        json.dump(looks.skin_tones(), f, indent=1)


if __name__ == '__main__':
    main()
