package hold

import "testing"

func TestTheWordsOfEachReasonEndWithTheStepThatClearsIt(t *testing.T) {
	for _, c := range []struct {
		r    Reason
		want string
	}{
		{Reason{Kind: NoDeviceOn}, "Waiting: every device is Off. It starts when a device is switched On."},
		{Reason{Kind: Paused}, "Waiting: new work is paused. It starts when new work is resumed."},
		{Reason{Kind: DeviceOff, Name: "Mac mini", Cause: "it is set to Off"}, "Waiting: Mac mini is set to Off. It starts when its machine can take it."},
		{Reason{Kind: DeviceOffline, Name: "MacBook Air", Cause: "it is offline"}, "Waiting: MacBook Air is offline. It starts when its machine can take it."},
		{Reason{Kind: NotLoggedIn, Name: "MacBook Air", Cause: "no Claude login"}, "Waiting: MacBook Air: no Claude login. It starts when an account can take it."},
		{Reason{Kind: WorkspaceMoving, Cause: "harbor is moving to MacBook Air"}, "Waiting: harbor is moving to MacBook Air. It starts when its machine can take it."},
		{Reason{Kind: CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}, "Waiting: Mac mini is at its CPU limit. It starts by itself when it calms down."},
	} {
		if got := c.r.Text(); got != c.want {
			t.Errorf("%s: %q, want %q", c.r.Kind, got, c.want)
		}
	}
	if (Reason{}).Text() != "" || !(Reason{}).None() {
		t.Fatal("the zero reason holds")
	}
}

func TestOnlyAMachineThatCannotRunTheAgentHoldsAPersonsMessage(t *testing.T) {
	passes := []Kind{Paused, CPULimit, UsageWall, BlockedBy}
	holds := []Kind{NoDeviceOn, WorkspaceMoving, DeviceOff, DeviceOffline, DeviceUnfit, ToolMissing, NotLoggedIn, NoAccount}
	for _, k := range passes {
		if (Reason{Kind: k}).HoldsAll() {
			t.Errorf("%s holds a person's message", k)
		}
	}
	for _, k := range holds {
		if !(Reason{Kind: k}).HoldsAll() {
			t.Errorf("%s lets a person's message pass", k)
		}
	}
	if (Reason{Kind: BlockedBy}).Starts() || !(Reason{Kind: UsageWall}).Starts() {
		t.Fatal("a blocking task holds the task, not the session; a wall holds the start")
	}
}

func TestAListIsReadInOrderAndNoSourceKeepsAWait(t *testing.T) {
	off := true
	sources := []Source{
		func(string) List {
			if off {
				return List{{Kind: DeviceOffline, Name: "Mac"}}
			}
			return nil
		},
		func(string) List { return List{{Kind: NotLoggedIn, Name: "Mac"}} },
	}
	got := of("amy", sources...)
	if len(got) != 2 || got.First().Kind != DeviceOffline || !got.Has(NotLoggedIn) {
		t.Fatalf("%+v", got)
	}
	off = false
	if got := of("amy", sources...); len(got) != 1 || got.First().Kind != NotLoggedIn {
		t.Fatalf("the offline device still holds: %+v", got)
	}
	if got := of("amy", sources[1]).Without(NotLoggedIn); len(got) != 0 || got.First().Text() != "" {
		t.Fatalf("%+v", got)
	}
}

func TestTheWordsOfAWaitAreToldFromAFailureOnTheLaunchAnswer(t *testing.T) {
	off := Reason{Kind: DeviceOff, Name: "Mac mini", Cause: "it is set to Off"}.Text()
	busy := Reason{Kind: CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}.Text()
	if !Waiting(off) || !Waiting(busy) || !Waiting(Reason{Kind: NoDeviceOn}.Text()) || Waiting("tmux: no server running") {
		t.Fatal("a refusal for the CPU limit or a device is a wait; any other is a failure")
	}
	if !WaitingOnDevice(off) || WaitingOnDevice(busy) {
		t.Fatal("the CPU limit is what a person's message passes")
	}
	if BusyCause(busy) != "Mac mini is at its CPU limit" || BusyCause(off) != "" {
		t.Fatalf("%q", BusyCause(busy))
	}
}

func of(agent string, sources ...Source) List {
	var all List
	for _, s := range sources {
		all = append(all, s(agent)...)
	}
	return all
}
