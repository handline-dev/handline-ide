package stream

import (
	"encoding/json"
	"time"

	"github.com/handline/handline/go/kit/actor"
)

const deviceAsksTopic = "device_asks"

// DeviceAskChanged asks the person's devices to read their pending approval again.
func (h *Hub) DeviceAskChanged(person string) {
	if actor.IsPerson(person) {
		h.publish(&Event{Topic: deviceAsksTopic, Type: "device.ask_changed", Agent: &person,
			At: time.Now().UTC().Format(time.RFC3339), Data: json.RawMessage("{}")})
	}
}

// Daemon reports whether name is a topic of stream_log. Device and device approval topics are live from memory.
func Daemon(name string) bool { return topics[name] && name != devicesTopic && name != deviceAsksTopic }
