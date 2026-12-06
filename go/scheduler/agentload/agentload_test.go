package agentload

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/session"
	"github.com/handline/handline/go/scheduler/sysres"
)

// bash keeps a Bash call that ran for ran as the hook path does: its shape (session.HeavyShape) when it counts.
func bash(t *testing.T, q *sql.DB, agent, command string, ran time.Duration, at int64) {
	t.Helper()
	if shape := session.HeavyShape(command, ran); shape != "" {
		if _, err := q.Exec("INSERT INTO heavy_runs(agent, ended, seconds, shape) VALUES(?, ?, ?, ?)", agent, at, int64(ran/time.Second), shape); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAnAgentThatBootedASimulatorReadsItsMemory(t *testing.T) {
	q, now := storetest.Open(t), time.Now().Unix()
	bash(t, q, "taro", "xcrun simctl boot 'iPhone 16'", 3*time.Second, now-120)
	const gb = 1 << 30
	rows := []procload.Raw{
		{PID: 10, PPID: 1, Start: now - 3600, RSS: gb / 2, Cmd: "claude"},
		{PID: 50, PPID: 1, Start: now - 110, RSS: gb / 4, Cmd: "/Library/Developer/PrivateFrameworks/CoreSimulator.framework/Resources/bin/launchd_sim /Users/x/Library/Developer/CoreSimulator/Devices/U/data/var/run/launchd_bootstrap.plist"},
		{PID: 51, PPID: 50, Start: now - 100, RSS: 2 * gb, Cmd: "/Library/Developer/CoreSimulator/Volumes/iOS/SpringBoard"},
		{PID: 60, PPID: 1, Start: now - 100, RSS: gb, Cmd: "/usr/sbin/somethingelse"},
	}
	tr := &procload.Tracker{
		Table:       func() ([]procload.Raw, error) { return rows, nil },
		AgentOf:     func(int) (string, bool) { return "", true },
		Panes:       func() map[string]int { return map[string]int{"taro": 10} },
		Machine:     func() (sysres.Machine, error) { return sysres.Machine{}, nil },
		Disk:        func(string) (int64, int64, error) { return 0, 0, nil },
		Home:        t.TempDir(),
		DB:          q,
		SimulatorOf: func(start int64) string { a, _ := SimulatorOf(q, start); return a },
	}
	minute := now - now%60
	tr.Sample(minute)
	tr.Sample(minute + 60) // the first minute is written
	var peak int64
	if err := q.QueryRow("SELECT MAX(rss_max) FROM load_minutes WHERE agent = 'taro'").Scan(&peak); err != nil {
		t.Fatal(err)
	}
	if want := int64(gb/2 + gb/4 + 2*gb); peak != want {
		t.Errorf("peak %d, want %d", peak, want)
	}
	if a, _ := SimulatorOf(q, now+3600); a != "" {
		t.Errorf("a simulator begun an hour after the last simulator command is %s's", a)
	}
}
