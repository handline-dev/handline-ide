package procload

import "testing"

// The machine, each agent's memory and daemon.status's resources come from the latest sample, without the processes no agent owns.
func TestLatestReadsTheNewestSample(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, RSS: 3 << 20}, {PID: 200, PPID: 1, Start: 1, RSS: 9 << 20}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	if tr.LatestMachine() != nil || tr.Resources() != nil {
		t.Fatal("a read before the first sample")
	}
	sampleAt(t, tr, 1000)
	rows[0].RSS = 5 << 20
	sampleAt(t, tr, 1005)
	at, rss := tr.AgentsMemory()
	if at != 1005 || len(rss) != 1 || rss["a"] != 5<<20 {
		t.Errorf("at %d rss %v", at, rss)
	}
	r := tr.Resources()
	if a := r["agents"].(map[string]any); len(a) != 1 || a["a"].(map[string]any)["rss_bytes"] != int64(5<<20) || r["machine"] == nil {
		t.Errorf("%v", r)
	}
	if tr.LatestMachine() == nil {
		t.Error("no machine")
	}
}

// Busy is every process's CPU, the agents' part of it, over the machine's cores.
func TestBusyIsEveryProcessOverTheCores(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, CPUSecs: 0, Rusage: true}, {PID: 200, PPID: 1, Start: 1, CPUSecs: 0, Rusage: true}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	if _, _, ok := tr.Busy(); ok {
		t.Fatal("busy before the first sample")
	}
	sampleAt(t, tr, 1000)
	if _, _, ok := tr.Busy(); ok {
		t.Fatal("busy from one sample, with no interval")
	}
	rows[0].CPUSecs, rows[1].CPUSecs = 10, 30
	sampleAt(t, tr, 1010)
	cores := float64(tr.LatestMachine().Cores)
	all, agents, ok := tr.Busy()
	if !ok || all != 400/cores || agents != 100/cores {
		t.Errorf("busy %v, agents %v on %v cores", all, agents, cores)
	}
}
