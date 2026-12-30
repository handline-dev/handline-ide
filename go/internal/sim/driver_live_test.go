package sim

import (
	"log"
	"os"
	"testing"
	"time"
)

// TestMain serves as the driver's own process too: a boot starts this binary as `hl sim _serve <device> <xctestrun>`.
func TestMain(m *testing.M) {
	if len(os.Args) == 5 && os.Args[1] == "sim" && os.Args[2] == "_serve" {
		if err := Serve(os.Getenv("HANDLINE_HOME"), os.Args[3], os.Args[4], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	os.Exit(m.Run())
}

// TestLiveARefusedTypeLeavesTheDriverRunning types with no field focused, then focuses one and types again, on a Simulator it boots
// and shuts down itself. HANDLINE_SIM_HOME is a scratch home and HANDLINE_SIM_DEVICE a Simulator that is off. Opt in with
// HANDLINE_LIVE=1.
func TestLiveARefusedTypeLeavesTheDriverRunning(t *testing.T) {
	home, device := os.Getenv("HANDLINE_SIM_HOME"), os.Getenv("HANDLINE_SIM_DEVICE")
	if os.Getenv("HANDLINE_LIVE") == "" || home == "" || device == "" {
		t.Skip("a live check: set HANDLINE_LIVE=1, HANDLINE_SIM_HOME and HANDLINE_SIM_DEVICE")
	}
	e := &Env{Home: home}
	b, err := e.backend("ios").boot(Device{Platform: "ios", ID: device, Name: device}, "live")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = e.Shutdown(b) }()
	i := &ios{e: e}
	if err := i.launch(b, "com.apple.Preferences"); err != nil {
		t.Fatal(err)
	}
	b.App = "com.apple.Preferences"
	time.Sleep(3 * time.Second)
	err = i.typeText(b, "nowhere")
	t.Logf("typing with no field focused: %v", err)
	if err == nil {
		t.Fatal("it was not refused")
	}
	root, err := i.tree(b)
	if err != nil {
		t.Fatalf("the driver ended: %v", err)
	}
	field := searchField(root)
	if field == nil {
		t.Fatal("no search field on the screen")
	}
	x, y := field.Frame.Center()
	if err := i.tap(b, x, y); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	if err := i.typeText(b, "general"); err != nil {
		t.Fatalf("typing into the field: %v", err)
	}
	time.Sleep(time.Second)
	if root, err = i.tree(b); err != nil {
		t.Fatal(err)
	}
	if field = searchField(root); field == nil || field.Value != "general" {
		t.Fatalf("the field reads %+v", field)
	}
	t.Logf("the field reads %q", field.Value)
}

func searchField(n *Node) *Node {
	if n.Type == "searchField" || n.Type == "textField" {
		return n
	}
	for _, kid := range n.Children {
		if f := searchField(kid); f != nil {
			return f
		}
	}
	return nil
}
