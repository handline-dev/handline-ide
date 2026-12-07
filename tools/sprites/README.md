# Character sprites

`gen.py` draws the Town character's pose sheets (walk, sit, type, drink; front, side and back, drink without a
back) from the base sheet's pieces and the joint motion of 3D clips. The back moves as the front, mirrored.

    uv run -q --with pillow --with numpy python tools/sprites/gen.py OUTDIR [POSE ...]

It writes `OUTDIR/<pose>-<view>.png`: one 48x80 cell a frame, left to right. `type-front-over.png` is a layer
drawn over the desk top (the typing hands): draw the body, then the desk, then this layer.

The people (`looks.py`, `LOOKS`: 13, numbered from 0) are layers over those sheets, the same 48x80 cells and frames:

- `clothes-<n>-<pose>-<view>.png`: the shirt, sleeves, trousers and shoes in person n's colours, and
  `clothes-<n>-type-front-over.png` for the sleeves on the typing hands layer (absent where nothing changes there).
- `hair-<n>-<pose>-<view>.png`: hair and what is worn on the head (beanie, cap, hood, headphones, hijab, glasses, beard).
- `skin.json`: a list, one entry per person: base skin colour (hex) -> that person's tone. Swap these on the base sheets
  (and `type-front-over.png`) before drawing the layers.

Draw order: base sheet (skin swapped), clothes, hair; at a desk then the desk, the base `-over` layer (skin swapped), and
its clothes `-over` layer.

- `base.png`: the hand-made base sheet the head, torso, shoes, hands and mug are cut from.
- `joints/<clip>-<view>.jsonl`: each frame's bone heads and tails in sprite pixels, baked once in Blender
  from the Universal Animation Library clips by Quaternius (CC0). `straight` is the rest stance the others are
  measured against.
- Pose data (how far limbs swing, what the arms do when typing or holding the mug) is in `POSES` and the
  tables under it at the top of `gen.py`.
