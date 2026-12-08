# Character sprites

`gen.py` draws the Town character's pose sheets (walk, sit, type, drink, and sofa: seated with a mug held; front,
side and back, drink and sofa without a back) from a base sheet's pieces and the joint motion of 3D clips. The back
moves as the front, mirrored.

    uv run -q --with pillow --with numpy python tools/sprites/gen.py [--build base|sturdy] [--look N] OUTDIR [POSE ...]

`--build` picks the body (`BUILDS` in `gen.py`): `base`, or `sturdy` (torso with arms wider than the head, legs about a
fifth of the height), each with its own base sheet and people's pictures. `--look` draws one person only.

Town's sheets are `apps/web/public/town/agents/`: regenerate them with that as OUTDIR, never edit them by hand.

It writes `OUTDIR/<pose>-<view>.png`: one 48x80 cell a frame, left to right, the figure without its head (each
person's head is their `hair-` layer). `type-front-over.png` is a layer drawn over the desk top (the typing hands):
draw the body, then the desk, then this layer.

The people (`looks.py`, `LOOKS`: 13, numbered from 0) are layers over those sheets, the same 48x80 cells and frames.
Each person's look comes from `apps/web/public/town/source/people/<n>.png` (`people-sturdy/` for the sturdy build): the base figure's stand cells (front, back, side) dressed by an image
model and snapped to its own pixel grid (Pixel Snapper, with its own 64 colours plus every colour of `base.png`, so a
small feature such as a mouth keeps a colour of its own). `looks.py` aligns each view on the base head and body and
takes from it:

- `hair-<n>-<pose>-<view>.png`: the person's whole head from the picture (face, ears, hair and what is worn on it),
  its skin already in their tone (the face's main colour is the base skin tone), covering the base head; moved with the
  head and hidden behind a hand or mug. What is worn on the head stays within a rounded cap 4 px over the bare skull
  and 2 px beside it (4 behind it, seen from the side); a look's `cap` may set its own (an afro). Seen from behind
  a head has no face: a beard (the front chin's own colours) becomes the bare nape, and small dark marks low on the
  head that join no line of the drawing take the colour round them. A face has eyes of one shape (`EYE`, 2x3): from
  the front two, the right the left's mirror, where the picture's eyes are (the base's, for a look in `glasses`,
  which are drawn round them); from the side one, on skin a pixel behind the face's front line.
- Limbs have three tones (lit edge, middle, shaded edge), kept by the clothes' colours; a line inside the figure takes
  the dark tone of the cloth beside it, so black is only the figure's outside edge.
- `clothes-<n>-<pose>-<view>.png`: the picture's shirt on the base torso, its sleeve, trouser and shoe colours on the
  limbs, and `clothes-<n>-type-front-over.png` for the sleeves on the typing hands layer (empty where nothing changes there).
- `skin.json`: a list, one entry per person: base skin colour (hex) -> that person's tone. Swap these on the base sheets
  (and `type-front-over.png`) before drawing the layers.

A new person: dress the base's three stand cells (8x, on #FF00FF) with the image model, snap the result into
that folder as `<n>.png`, and add their skin tone to `LOOKS`. Ask in the prompt for hair and headwear close over the
skull (the cap cuts what reaches past it), and give the old look as a second reference. Resample the result on a grid
that makes the figure the base's size (front about 56 px tall bare-headed), not the model's own grid: the model may
draw the figure larger than given.

- `apps/web/public/town/source/base-sturdy.png`: the sturdy build's sheet; its stand cells are the generator's own
  rest figure, so a dressing reference and the alignment see what is drawn.

Draw order: base sheet (skin swapped), clothes, hair; at a desk then the desk, the base `-over` layer (skin swapped), and
its clothes `-over` layer.

- `apps/web/public/town/source/base.png`: the hand-made base sheet the head, torso, shoes, hands and mug are cut from.
- `joints/<clip>-<view>.jsonl`: each frame's bone heads and tails in sprite pixels, baked once in Blender
  from the Universal Animation Library clips by Quaternius (CC0). `straight` is the rest stance the others are
  measured against.
- Pose data (how far limbs swing, what the arms do when typing or holding the mug) is in `POSES` and the
  tables under it at the top of `gen.py`.
