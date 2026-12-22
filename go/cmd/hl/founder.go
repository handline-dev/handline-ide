package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/sysres"
)

func line(v any) string { return textsafe.Oneline(fmt.Sprint(v)) }

// The founder's own verbs left in hl, each for what no app can do yet.

// device is `hl device pair`: the code that pairs a first device when no paired app can make one, and its link, on the address the
// daemon picks. The daemon refuses it to an agent session. `hl device update` updates a machine of the cluster, an agent's
// too. `hl device rename` gives a device a new name. Listing and revoking devices are the app's.
func device(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 1 && args[0] == "app-account" {
		return appAccount(c.Home, os.Stdin, os.Stdout), true
	}
	if len(args) >= 2 && args[0] == "join" {
		p, ok := parse(args[2:], []string{"--name", "--code", "--code-verifier"}, []string{"--sign-in-only", "--non-interactive"}, nil)
		if !ok || len(p.pos) != 0 {
			return 0, false
		}
		name, _ := p.opt("--name")
		in, err := hlclient.ReadInvite(args[1])
		if p.flags["--sign-in-only"] && (err != nil || name != "") { // a sign-in alone is an invite's, and names no one
			return 0, false
		}
		if err == nil {
			code, _ := p.opt("--code")
			verifier, _ := p.opt("--code-verifier")
			s := hlclient.SignIn{Code: code, Verifier: verifier, Show: showDeviceCode}
			if p.flags["--non-interactive"] {
				s.Show = nil
			}
			if p.flags["--sign-in-only"] {
				return signInInvite(c.Home, in, s), true
			}
			return joinInvite(c.Home, in, name, s), true
		}
		return join(c.Home, args[1]), true
	}
	if len(args) == 2 && args[0] == "update" {
		return updateDevice(c, args[1]), true
	}
	if len(args) == 3 && args[0] == "rename" {
		return renameDevice(c, args[1], args[2]), true
	}
	if len(args) == 1 && args[0] == "leave" {
		return leaveMembership(c.Home), true
	}
	if len(args) == 1 && args[0] == "logout-local-accounts" {
		if err := team.LogOutLocalAccounts(c.Home, team.RunLogout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		return 0, true
	}
	if len(args) == 0 || args[0] != "pair" {
		return 0, false
	}
	p, ok := parse(args[1:], []string{"--name"}, nil, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params := map[string]any{}
	if name, _ := p.opt("--name"); name != "" {
		params["name"] = name
	}
	ok, said, got := c.Written("device.pair", params)
	if !ok {
		fmt.Fprintln(os.Stderr, said)
		return 1, true
	}
	fmt.Printf("code: %s   (one time, expires %s)\n", line(got["code"]), line(got["expires_at"]))
	fmt.Printf("link: %s\n", line(got["web_link"]))
	return 0, true
}

// join is `hl device join <link>`, run in a machine's own terminal: it redeems the link's code at the master as this machine (a mac,
// or a server for anything else), the device of the person who made the code, On. The daemon here sets its board aside at its
// next start.
func join(home, link string) int {
	node, err := joined.NodeID(home, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	kind := "server"
	if runtime.GOOS == "darwin" {
		kind = "mac"
	}
	name := sysres.MachineName()
	m, err := hlclient.Join(home, link, name, kind, node, sysres.MachineID())
	if err != nil {
		fmt.Fprintln(os.Stderr, "join refused:", err)
		return 1
	}
	if m.Fingerprint == "" {
		fmt.Println("encryption: none (the link names no certificate; plain HTTP)")
	}
	fmt.Printf("joined %s as %s (%s, device %s), On: its person can switch it Off in Cluster\n", line(m.Addr), line(name), kind, line(m.Device))
	fmt.Println("restart the daemon here: its own board is set aside, unchanged, and a new one opens")
	return 0
}

// joinInvite is `hl device join <invite link> --name <name>`: this machine signs in with the invite, with s's code (a browser sign-in's
// one-time code, --code, and its PKCE verifier, --code-verifier) or else a device code it prints, and joins the invited cluster over the relay as that person, named name on their
// first device. The daemon here sets its board aside at its next start, as a join does.
func joinInvite(home string, in hlclient.Invite, name string, s hlclient.SignIn) int {
	node, err := joined.NodeID(home, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	kind := "server"
	if runtime.GOOS == "darwin" {
		kind = "mac"
	}
	device := sysres.MachineName()
	m, handle, err := hlclient.JoinInvite(home, in, s,
		hlclient.Joining{Name: name, DeviceName: device, Kind: kind, Node: node, Machine: sysres.MachineID()})
	if err != nil {
		fmt.Fprintln(os.Stderr, "join refused:", err)
		return 1
	}
	fmt.Printf("joined %s as @%s (%s, device %s), On: you can switch it Off in Cluster\n", line(orEmpty(in.Cluster)), line(handle), line(device), line(m.Device))
	fmt.Println("restart the daemon here: its own board is set aside, unchanged, and a new one opens")
	return 0
}

// leaveMembership is `hl device leave`: the app's Leave of a cluster this home joined by an invite ends the person's membership at the
// account server from here, which the cluster's main computer may not be on to do.
func leaveMembership(home string) int {
	had, err := hlclient.LeaveMembership(home, time.Minute)
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, "leave refused:", err)
		return 1
	case had:
		fmt.Println("left the cluster at the account server")
	default:
		fmt.Println("no membership to end: this home did not join by an invite")
	}
	return 0
}

// signInInvite is `hl device join <invite link> --sign-in-only`: joinInvite's sign-in alone, which prints the account's email for the
// name step (`signed in as <email>`); a later `hl device join <invite link> --name <name>` joins with that sign-in.
func signInInvite(home string, in hlclient.Invite, s hlclient.SignIn) int {
	kind := "server"
	if runtime.GOOS == "darwin" {
		kind = "mac"
	}
	email, err := hlclient.SignInInvite(home, in, s, kind)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sign-in refused:", err)
		return 1
	}
	fmt.Printf("signed in as %s\n", line(email))
	return 0
}

// nodeCmd is `hl node promote`, "Make this Mac the master", run on one of the owner's machines that joined: with the master reached it
// hands over and nothing is lost; without it this machine takes over from its copy of the board.
func nodeCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) != 1 || args[0] != "promote" {
		return 0, false
	}
	got, err := c.Call("node.promote", map[string]any{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "not made the main computer:", err)
		return 1, true
	}
	n, _ := got["number"].(float64)
	if handed, _ := got["handed_over"].(bool); handed {
		fmt.Printf("this machine is the main computer now (number %.0f): the old main computer handed over and joins it as a runner\n", n)
	} else {
		fmt.Printf("this machine is the main computer now (number %.0f), from its copy of the board: the old main computer was not reached, and joins it as a runner once it is\n", n)
	}
	return 0, true
}

func orEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

func showDeviceCode(dc accountsrv.DeviceCode) {
	fmt.Printf("sign in: open %s and enter %s\n", line(dc.VerifyURI), line(dc.UserCode))
}
