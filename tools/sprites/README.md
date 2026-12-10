# Character sprites

Every agent in the Town is one shared body with a person's own head and colours. `people.py` builds the pictures from the
layers in `apps/web/public/town/source/`:

    uv run -q --with pillow --with numpy python tools/sprites/people.py

It writes `apps/web/public/town/agents/body/<pose>-<view>.png` (the shared body, headless, one 48x80 cell a frame, left to
right), `apps/web/public/town/agents/heads/<name>.png` (each person's head) and `apps/web/src/town/figures.gen.ts` (where each
frame's head goes, each person's head and colours, where each person's figure is). Never edit those by hand. The app puts a
person together when it first draws them (`apps/web/src/town/dress.ts`).

- Sheets: `walk-front`, `walk-back`, `walk-side` (standing, left foot, standing, right foot), `type-front`, `type-back`,
  `sit-front`, `sit-back`, `sip-front` (the mug held, then lifted to the mouth three frames), `chair-front` (the same on a chair,
  the legs down its front), `sofa-front`, `sofa-side`.
  Side sheets face right: the art faces left and is mirrored, heads too.

## The layers

`people.json` holds `tops` (each body column's neck row), `order` (the people in look order) and, per person, the
colour of their `sweater` and, when not the body's grey, their `trousers`. Their hands take their face's skin.

- `body.png`: the headless body, 48x56 cells: 0 seated from behind, 1 seated with a mug, 2-4 walking toward the viewer
  (standing, left foot, right foot), 5-7 away, 8-10 to the left, 11 typing, 12 lifting the mug to the mouth, 13 seated to the
  left with a mug on the lap, 14 typing from behind, 15 the legs alone of one seated on a chair toward the viewer. Its sweater,
  trousers and hands are drawn in the fixed ramps `people.py` names (`SWEATER`, `TROUSERS`, `SKIN`), which each person's colours
  replace.
- `<name>-head.png`: a person's head, 48x56 cells: toward the viewer, away, to the left, each placed where the others are
  (the face's skin over the same pixels, the chin on row 43). A head goes on the neck, its chin 4 rows down over it; what
  hangs below the chin (a scarf, braids) draws over the body.

A new person: generate the three views of the head with an image model beside existing heads enlarged on the same grid,
snap the result to its pixel grid, cut each view into a 48x56 cell placed as above, and add the name and clothes to
`people.json`.
