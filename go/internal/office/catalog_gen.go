// Code generated from contract/spec/ by contract/generate.py; DO NOT EDIT.

package office

// Square is a floor square's side in metres.
const Square = 0.367

// Kinds is what can be put in an office (contract x-office-catalog), by id.
var Kinds = map[string]Kind{
	"desk":          {Piece: "desk", Label: "Desk", Group: "Desks", Args: "{\"x\":0,\"z\":0.73,\"seat\":0}", Solid: []Rect{{0, 0.34, 0.734, 0.73}, {0.225, 0.76, 0.51, 1.01}}, Bounds: Rect{0, 0.34, 0.734, 1.04}, Seat: true},
	"sofa":          {Piece: "sofa", Label: "Sofa", Group: "Lounge", Args: "{\"x\":0,\"z\":0.8}", Solid: []Rect{{0, 0.39, 0.98, 0.8}}, Bounds: Rect{0, 0.39, 0.98, 0.8}, Turns: true},
	"armchair":      {Piece: "armchair", Label: "Armchair", Group: "Lounge", Args: "{\"x\":0,\"z\":0.8,\"colour\":[104,160,150]}", Solid: []Rect{{0, 0.38, 0.5, 0.8}}, Bounds: Rect{0, 0.38, 0.5, 0.8}, Turns: true},
	"coffeeTable":   {Piece: "coffeeTable", Label: "Coffee table", Group: "Lounge", Args: "{\"x\":0,\"z\":0.6}", Solid: []Rect{{0, 0.2, 0.66, 0.6}}, Bounds: Rect{0, 0.2, 0.66, 0.6}, Turns: true},
	"rug":           {Piece: "rug", Label: "Rug", Group: "Lounge", Args: "{\"x\":0,\"z\":1}", Solid: []Rect{}, Bounds: Rect{0, 0.08, 1.57, 1}, Turns: true},
	"lamp":          {Piece: "kit", Label: "Floor lamp", Group: "Lounge", Args: "{\"name\":\"lampRoundFloor\",\"x\":0,\"z\":0,\"size\":[1,1],\"tall\":1.1}", Solid: []Rect{{0.0863, 0.0709, 0.2807, 0.2961}, {0.0863, 0.0709, 0.2807, 0.2961}}, Bounds: Rect{0.0863, 0.0709, 0.2807, 0.2961}},
	"television":    {Piece: "kitTable", Label: "Television", Group: "Lounge", Args: "{\"name\":\"televisionModern\",\"x\":0,\"z\":0,\"size\":[2,1],\"tall\":0.5,\"back\":true}", Solid: []Rect{{0.0889, 0.06, 0.6451, 0.2892}, {0.0889, 0.06, 0.6451, 0.2892}}, Bounds: Rect{0.0889, 0.06, 0.6451, 0.2892}, Turns: true},
	"table":         {Piece: "table", Label: "Table", Group: "Lounge", Args: "{\"x\":0,\"z\":0.6,\"len\":1.468,\"deep\":0.55,\"per\":2}", Solid: []Rect{{0.237, -0.13, 0.497, 0.11}, {0.971, -0.13, 1.231, 0.11}, {0, 0.05, 1.468, 0.6}, {0.237, 0.56, 0.497, 0.8}, {0.971, 0.56, 1.231, 0.8}}, Bounds: Rect{0, -0.13, 1.468, 0.8}},
	"bookcase":      {Piece: "bookcase", Label: "Bookcase", Group: "Storage", Args: "{\"x\":0.05,\"z\":0.32}", Solid: []Rect{{0.05, 0.07, 0.45, 0.32}}, Bounds: Rect{0.05, 0.07, 0.45, 0.32}, Turns: true},
	"cabinet":       {Piece: "cabinet", Label: "Cabinet", Group: "Storage", Args: "{\"x\":0,\"z\":0.47}", Solid: []Rect{{0, 0.02, 0.43, 0.45}}, Bounds: Rect{-0.01, 0.01, 0.44, 0.485}, Turns: true},
	"lowShelf":      {Piece: "lowShelf", Label: "Low shelf", Group: "Storage", Args: "{\"x\":0,\"z\":0.27}", Solid: []Rect{{0, 0.01, 0.7, 0.27}}, Bounds: Rect{0, 0.01, 0.7, 0.27}, Turns: true},
	"sideTable":     {Piece: "kit", Label: "Side table", Group: "Storage", Args: "{\"name\":\"sideTable\",\"x\":0,\"z\":0,\"size\":[2,1],\"tall\":0.4,\"back\":true}", Solid: []Rect{{0.0889, 0.06, 0.6451, 0.2892}, {0.0889, 0.06, 0.6451, 0.2892}}, Bounds: Rect{0.0889, 0.06, 0.6451, 0.2892}, Turns: true},
	"lowBookcase":   {Piece: "kitBookcase", Label: "Low bookcase", Group: "Storage", Args: "{\"name\":\"bookcaseOpenLow\",\"x\":0,\"z\":0,\"size\":[2,1],\"tall\":0.55,\"back\":true}", Solid: []Rect{{0.1694, 0.06, 0.5646, 0.307}}, Bounds: Rect{0.1694, 0.06, 0.5646, 0.307}, Turns: true},
	"fridge":        {Piece: "fridge", Label: "Fridge", Group: "Kitchen", Args: "{\"x\":0,\"z\":0.6}", Solid: []Rect{{0, 0.2, 0.42, 0.6}}, Bounds: Rect{0, 0.2, 0.42, 0.62}, Turns: true},
	"cooler":        {Piece: "cooler", Label: "Water cooler", Group: "Kitchen", Args: "{\"x\":0.08,\"z\":0.3}", Solid: []Rect{{0.08, 0.1, 0.28, 0.3}}, Bounds: Rect{0.08, 0.1, 0.28, 0.3}},
	"coffeeMachine": {Piece: "kitTable", Label: "Coffee machine", Group: "Kitchen", Args: "{\"name\":\"kitchenCoffeeMachine\",\"x\":0,\"z\":0,\"size\":[2,1],\"tall\":0.3,\"back\":true}", Solid: []Rect{{0.0889, 0.06, 0.6451, 0.2892}, {0.0889, 0.06, 0.6451, 0.2892}}, Bounds: Rect{0.0889, 0.06, 0.6451, 0.2892}, Turns: true},
	"printer":       {Piece: "printer", Label: "Printer", Group: "Kitchen", Args: "{\"x\":0,\"z\":0.5}", Solid: []Rect{{0, 0.2, 0.45, 0.5}}, Bounds: Rect{0, 0.2, 0.45, 0.54}, Turns: true},
	"plant":         {Piece: "kit", Label: "Plant", Group: "Plants", Args: "{\"name\":\"pottedPlant\",\"x\":0,\"z\":0,\"size\":[1,1],\"tall\":0.9}", Solid: []Rect{{0.0753, 0.06, 0.2917, 0.307}, {0.0753, 0.06, 0.2917, 0.307}, {0.0753, 0.06, 0.2917, 0.307}}, Bounds: Rect{0.0753, 0.06, 0.2917, 0.307}},
	"smallPlant":    {Piece: "kit", Label: "Small plant", Group: "Plants", Args: "{\"name\":\"plantSmall2\",\"x\":0,\"z\":0,\"size\":[1,1],\"tall\":0.55}", Solid: []Rect{{0.06, 0.06, 0.307, 0.307}, {0.06, 0.06, 0.307, 0.307}}, Bounds: Rect{0.06, 0.06, 0.307, 0.307}},
	"coatRack":      {Piece: "kit", Label: "Coat rack", Group: "Plants", Args: "{\"name\":\"coatRackStanding\",\"x\":0,\"z\":0,\"size\":[1,1],\"tall\":1.1}", Solid: []Rect{{0.06, 0.06, 0.307, 0.307}}, Bounds: Rect{0.06, 0.06, 0.307, 0.307}},
	"bin":           {Piece: "kit", Label: "Bin", Group: "Plants", Args: "{\"name\":\"trashcan\",\"x\":0,\"z\":0,\"size\":[1,1],\"tall\":0.3}", Solid: []Rect{{0.1106, 0.1015, 0.2564, 0.2655}, {0.1106, 0.1015, 0.2564, 0.2655}}, Bounds: Rect{0.1106, 0.1015, 0.2564, 0.2655}},
	"board":         {Piece: "board", Label: "Board", Group: "Hang things", Args: "{\"x\":0.05,\"z\":0.2}", Solid: []Rect{{0.05, 0.17, 0.09, 0.23}, {0.51, 0.17, 0.55, 0.23}}, Bounds: Rect{0.05, 0.17, 0.55, 0.24}, Holds: []string{"file", "picture", "link", "page"}},
	"easel":         {Piece: "easel", Label: "Easel", Group: "Hang things", Args: "{\"x\":0.05,\"z\":0.25}", Solid: []Rect{{0.07, 0.23, 0.1, 0.26}, {0.35, 0.23, 0.38, 0.26}, {0.21, 0.05, 0.24, 0.08}}, Bounds: Rect{0.05, 0.05, 0.41, 0.31}, Holds: []string{"picture"}},
	"screen":        {Piece: "screen", Label: "Screen", Group: "Hang things", Args: "{\"x\":0.05,\"z\":0.2}", Solid: []Rect{{0.2, 0.05, 0.5, 0.25}}, Bounds: Rect{0.05, 0.05, 0.65, 0.25}, Holds: []string{"page", "link"}},
}
