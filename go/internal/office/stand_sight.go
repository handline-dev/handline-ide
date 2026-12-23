package office

import "encoding/json"

// At Town's 57° camera pitch and 1.5 height lift (view.ts), a metre up
// offsets about a metre toward the front. Ignore the gentle perspective.
const standLift = 0.974 // 1.5 / tan(57°)

type standSilhouette struct {
	x0, x1     float64
	front      float64
	minY, maxY float64
	face       bool
}

// The panels' height ranges and distance behind the footprint's front edge,
// from the drawings in hang.ts and desks.ts. Thin posts are outside the panel.
var standPanels = map[string]struct{ low, high, inset float64 }{
	"screen":    {0.55, 0.92, 0.02},
	"easel":     {0.39, 0.85, 0.03},
	"board":     {0.40, 0.90, 0},
	"teamBoard": {0.40, 0.90, 0.01},
}

// Heights of furniture drawn in furniture.ts, furnish.ts and desks.ts.
var furnitureTops = map[string]float64{
	"desk": 0.678, "founderDesk": 0.678, "sofa": 0.42, "armchair": 0.42,
	"table": 0.42, "bookcase": 0.88, "cabinet": 0.45, "lowShelf": 0.60,
	"fridge": 0.95, "counter": 0.60, "cooler": 0.72, "printer": 0.46,
}

func silhouetteOf(piece Piece) standSilhouette {
	bounds := piece.boundsNow()
	if panel, ok := standPanels[piece.Kind]; ok {
		z := bounds.Z1 - panel.inset
		return standSilhouette{bounds.X0, bounds.X1, z, z - standLift*panel.high, z - standLift*panel.low, true}
	}
	tall := furnitureTops[piece.Kind]
	var base float64
	if piece.Kind == "kit" || piece.Kind == "kitBookcase" {
		var args struct{ Y, Tall float64 }
		if json.Unmarshal(piece.Args, &args) == nil {
			base, tall = args.Y, args.Tall
		}
	}
	// A television or a coffee machine on its side table (0.4 high, as kit.ts draws it).
	if piece.Kind == "kitTable" {
		var args struct{ Tall float64 }
		if json.Unmarshal(piece.Args, &args) == nil {
			tall = 0.4 + args.Tall
		}
	}
	if tall <= 0 {
		return standSilhouette{}
	}
	return standSilhouette{bounds.X0, bounds.X1, bounds.Z1, bounds.Z0 - standLift*(base+tall), bounds.Z1 - standLift*base, false}
}

type standSight []standSilhouette

func (l *Layout) standSight() standSight {
	sight := make(standSight, 0, len(l.Pieces))
	for _, piece := range l.Pieces {
		if view := silhouetteOf(piece); view.x0 < view.x1 {
			sight = append(sight, view)
		}
	}
	return sight
}

func (sight standSight) coversFace(candidate Piece) bool {
	stand := silhouetteOf(candidate)
	for _, other := range sight {
		if stand.x0 < other.x1 && other.x0 < stand.x1 &&
			stand.minY < other.maxY && other.minY < stand.maxY &&
			(other.front > stand.front || (other.face && stand.front > other.front)) {
			return true
		}
	}
	return false
}
