package daemon

import (
	"context"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/internal/runner"
)

func (d *Daemon) reportOwnGitHub() {
	if d.nodes == nil || d.ghLogins == nil {
		return
	}
	d.githubReportMu.Lock()
	defer d.githubReportMu.Unlock()
	connections, unread := github.Inventory(d.cfg.Home)
	beat := runner.Beat{Wire: runner.Wire, GitHubUnread: unread}
	for person, who := range connections {
		beat.GitHub = append(beat.GitHub, runner.BeatGitHub{Person: person, Who: who, Check: d.ghLogins.CheckOf(person, who)})
	}
	if err := d.nodes.ReportOwnGitHub(beat); err != nil {
		d.cfg.Log("github: local connection report failed: %v", err)
	}
}

func (d *Daemon) wakeGitHubCheck() {
	select {
	case d.githubCheckWake <- struct{}{}:
	default:
	}
}

func (d *Daemon) githubChecks() {
	defer d.wg.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-d.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	d.reportOwnGitHub()
	d.resumeGitHubAttempts()
	for {
		d.reportOwnGitHub()
		d.ghLogins.CheckAll(ctx)
		select {
		case <-d.stop:
			return
		case <-ticker.C:
		case <-d.githubCheckWake:
		}
	}
}

func (d *Daemon) resumeGitHubAttempts() {
	rows, err := githubconn.List(d.db)
	if err != nil {
		d.cfg.Log("github: cannot resume logins: %v", err)
		return
	}
	running, err := actions.Of(d.db, actions.KindGitHub, actions.Running)
	if err != nil {
		d.cfg.Log("github: cannot read running login actions: %v", err)
		return
	}
	for _, action := range running {
		id, _ := action.Facts["login_id"].(string)
		node, _ := action.Facts["machine"].(string)
		found := false
		for _, row := range rows {
			if id == "" || row.Person != action.Subject || row.Node != node {
				continue
			}
			if row.Conn == id {
				_, _ = actions.End(d.db, action.ID, actions.Done, "GitHub is connected.", time.Now().Unix())
				found = true
				break
			}
			if row.Attempt == id {
				found = true
				break
			}
		}
		if !found {
			_, _ = actions.End(d.db, action.ID, actions.Failed, "The GitHub login did not finish.", time.Now().Unix())
		}
	}
	for _, row := range rows {
		if row.Attempt == "" {
			continue
		}
		until := time.Unix(row.AttemptAt, 0).Add(ghlogin.MaxRun)
		if row.Node != d.ghLogins.Self && time.Now().Before(until) {
			if err := d.ghLogins.ResumeRemote(row.Person, row.Node, row.Attempt, until); err == nil {
				continue
			}
		}
		_, _ = githubconn.Apply(d.db, row.Person, row.Node, githubconn.Event{Kind: githubconn.Cancel, Attempt: row.Attempt})
		if action, ok, err := actions.RunningFor(d.db, actions.KindGitHub, row.Person); err == nil && ok {
			_, _ = actions.End(d.db, action.ID, actions.Failed, "The GitHub login did not finish.", time.Now().Unix())
		}
	}
}

// disconnectRemovedGitHub records every device's removal before asking it to drop its folder.
func (d *Daemon) disconnectRemovedGitHub(person string) {
	rows, err := githubconn.List(d.db)
	if err != nil {
		d.cfg.Log("github: cannot read removed person's connections: %v", err)
		return
	}
	for _, row := range rows {
		if row.Person != person || (row.State == githubconn.NotConnected && row.Attempt == "") || row.State == githubconn.Disconnecting {
			continue
		}
		result, err := githubconn.Apply(d.db, person, row.Node, githubconn.Event{Kind: githubconn.Disconnect})
		if err != nil {
			d.cfg.Log("github: cannot disconnect removed person on %s: %v", row.Node, err)
			continue
		}
		if row.Attempt != "" && d.ghLogins != nil {
			_, _ = d.ghLogins.CancelResult(row.Attempt)
		}
		if d.nodes != nil && result.Drop {
			d.nodes.DropGitHub(row.Node, person, result.Through)
		}
	}
}
