package lifecycle

import "github.com/handline/handline/go/kit/hold"

// The reasons the tests hold a start with.
var (
	macOff     = hold.Reason{Kind: hold.DeviceOff, Name: "Mac mini", Cause: "it is set to Off"}
	airOffline = hold.Reason{Kind: hold.DeviceOffline, Name: "MacBook Air", Cause: "it is offline"}
	macBusy    = hold.Reason{Kind: hold.CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}
	pausedOpen = hold.Reason{Kind: hold.Paused}
	noDeviceOn = hold.Reason{Kind: hold.NoDeviceOn}
)

// loadHold is a hold the load puts on a start: the kind a person's message passes.
func loadHold() hold.List {
	return hold.List{{Kind: hold.CPULimit, Cause: "the machine load is high"}}
}

func one(r hold.Reason) hold.List { return hold.List{r} }
