//go:build bench

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/benchaccount"
	_ "github.com/handline/handline/go/internal/benchnet"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/lock"
)

func init() {
	commands["bench-account-fault"] = benchAccountFault
	commands["bench-login-folder"] = benchLoginFolder
	commands["bench-offline-login"] = benchOfflineLogin
	commands["bench-door"] = benchDoor
	usages["bench-account-fault"] = [2]string{"hl bench-account-fault <account> <fault> [minutes]", "hl bench-account-fault fake-account logout"}
	usages["bench-login-folder"] = [2]string{"hl bench-login-folder <account> <machine>", "hl bench-login-folder fake-account mini"}
	usages["bench-offline-login"] = [2]string{"hl bench-offline-login <account>", "hl bench-offline-login fake-account"}
	usages["bench-door"] = [2]string{"hl bench-door [--dial]", "hl bench-door --dial"}
}

type benchDoorResult struct {
	Addr  string `json:"addr"`
	FP    string `json:"fp"`
	Error string `json:"error,omitempty"`
}

func inspectBenchDoor(home string, dial bool) (benchDoorResult, error) {
	master, ok := joined.Of(home)
	if !ok {
		return benchDoorResult{}, fmt.Errorf("no joined main computer")
	}
	result := benchDoorResult{Addr: strings.Join(master.Addrs, ","), FP: master.Fingerprint}
	if dial {
		conn, err := hlclient.DialAnyWithin(hlclient.DoorWait, master.Addrs, result.FP, master.Signer, "/rpc", nil)
		if err != nil {
			result.Error = err.Error()
		} else {
			_ = conn.Close()
		}
	}
	return result, nil
}

func benchDoor(client *hlclient.Client, args []string) (int, bool) {
	if len(args) > 1 || len(args) == 1 && args[0] != "--dial" {
		return 0, false
	}
	result, err := inspectBenchDoor(client.Home, len(args) == 1)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	return 0, true
}

func offlineLogin(home, lender, account string) error {
	hold := lock.TakeSingleton(home, "daemon")
	if hold == nil {
		return fmt.Errorf("the bench daemon is running")
	}
	defer hold.Release()
	return benchaccount.Apply(runner.LoginHome(home, lender), account, "login", 0)
}

func benchOfflineLogin(client *hlclient.Client, args []string) (int, bool) {
	if len(args) != 1 {
		return 0, false
	}
	if err := offlineLogin(client.Home, os.Getenv("HANDLINE_ACCOUNTS_HOME"), args[0]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	return 0, true
}

func benchLoginFolder(client *hlclient.Client, args []string) (int, bool) {
	if len(args) != 2 {
		return 0, false
	}
	result, err := client.Call("bench.login_folder", map[string]any{"account": args[0], "machine": args[1]})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	folder, ok := result["folder"].(string)
	if !ok || folder == "" {
		fmt.Fprintln(os.Stderr, "no login folder")
		return 1, true
	}
	fmt.Println(folder)
	return 0, true
}

func benchAccountFault(client *hlclient.Client, args []string) (int, bool) {
	if len(args) < 2 || len(args) > 3 {
		return 0, false
	}
	params := map[string]any{"account": args[0], "fault": args[1], "request_id": fmt.Sprintf("bench-%d", time.Now().UnixNano())}
	if len(args) == 3 {
		minutes, err := strconv.Atoi(args[2])
		if err != nil {
			return 0, false
		}
		params["reset_in_minutes"] = minutes
	}
	if _, err := client.Call("bench.account_fault", params); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	return 0, true
}
