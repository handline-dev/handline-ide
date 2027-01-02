package main

import (
	"testing"
)

// hl device list is a row a device, naming an agent the daemon records on another device than its session's on both, and telling two
// workspaces' agents of one name apart.
func TestDeviceListShowsEachDeviceAndWhereTheRecordDiffers(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{
		"node.status": `{"nodes":[{"id":"mini","name":"Mac mini","master":true,"online":true,"last_seen":null},
			{"id":"air","name":"MacBook Air","master":false,"online":false,"last_seen":"2020-01-01T00:00:00Z"}]}`,
		"agents.list": `{"agents":[{"key":"a1","name":"lead","workspace":"w1","session_on":"mini","recorded_on":null},
			{"key":"a2","name":"lander","workspace":"w1","session_on":"mini","recorded_on":"air"},
			{"key":"a3","name":"lead","workspace":"w2","session_on":null,"recorded_on":"air"},
			{"key":"a4","name":"idle","workspace":"w1","session_on":null,"recorded_on":null}]}`,
		"workspaces.list": `{"workspaces":[{"key":"w1","name":"shop"},{"key":"w2","name":"site"}]}`,
	})
	out, errs, code := r.run(asAgent, "device", "list")
	want := "Mac mini     main  connected                        shop/lead, lander (recorded on MacBook Air)\n" +
		"MacBook Air        not connected  last "
	tail := " ago  lander (recorded here, session on Mac mini), site/lead (recorded here, no session open)\n"
	if code != 0 || errs != "" || len(out) < len(want) || out[:len(want)] != want || out[len(out)-len(tail):] != tail {
		t.Errorf("%d %q\n%s", code, errs, out)
	}
}
