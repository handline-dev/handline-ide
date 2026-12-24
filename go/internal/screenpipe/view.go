package screenpipe

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/handline/handline/go/protocol/rpc"
)

// View is the size of the holder's screen in CSS px and whether it is a touch device: the page a holder holds is laid out at it while
// they hold it.
type View struct {
	Width, Height int
	Touch         bool
}

// The smallest and largest side of a view, in CSS px.
const (
	smallestView = 100
	largestView  = 8000
)

// ViewOf is screen.take's width, height and touch: nil when it says no size, a refusal when it says half of one or one out of bounds.
func ViewOf(params map[string]any) (*View, error) {
	_, saidW := params["width"]
	_, saidH := params["height"]
	if !saidW && !saidH {
		return nil, nil
	}
	w, hasW := wholeNumber(params["width"])
	ht, hasH := wholeNumber(params["height"])
	if !hasW || !hasH || w < smallestView || w > largestView || ht < smallestView || ht > largestView {
		return nil, rpc.BadParam(fmt.Sprintf("width and height are both whole CSS px, %d to %d", smallestView, largestView), "width")
	}
	touch, _ := params["touch"].(bool)
	return &View{Width: int(w), Height: int(ht), Touch: touch}, nil
}

// wholeNumber is v as a number when it is a whole one.
func wholeNumber(v any) (float64, bool) {
	var f float64
	switch n := v.(type) {
	case json.Number:
		var err error
		if f, err = n.Float64(); err != nil {
			return 0, false
		}
	case float64:
		f = n
	case int:
		f = float64(n)
	default:
		return 0, false
	}
	return f, f == math.Trunc(f)
}
