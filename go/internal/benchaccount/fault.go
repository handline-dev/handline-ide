//go:build bench

// Package benchaccount controls only fake account state in an isolated bench home.
package benchaccount

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

func RegisterLookup(server *rpc.Server, database *sql.DB) {
	server.Register("bench.login_folder", rpc.Method{Role: "owner", Read: true, Handler: func(_ *rpc.Conn, params map[string]any) (any, error) {
		account, _ := params["account"].(string)
		machine, _ := params["machine"].(string)
		if account == "" || machine == "" {
			return nil, rpc.BadParam("account and machine are required", "account")
		}
		folder, err := team.LoginFolder(database, machine, account)
		if err != nil || folder == "" {
			return nil, rpc.Refused("no login folder for that account and machine", "account", "")
		}
		return map[string]any{"folder": folder}, nil
	}})
}

func Register(server *rpc.Server, home string) {
	server.Register("bench.account_fault", rpc.Method{Role: "owner", Write: true, Unkept: true, Handler: func(_ *rpc.Conn, params map[string]any) (any, error) {
		account, _ := params["account"].(string)
		fault, _ := params["fault"].(string)
		if fault == "login" {
			return nil, rpc.BadParam("login uses account.login", "fault")
		}
		minutes, _ := rpc.AsInt(params["reset_in_minutes"])
		if err := Apply(home, account, fault, minutes); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}})
}

// Apply writes only fake account markers; login is used only while the daemon lock is held by the caller.
func Apply(home, account, fault string, minutes int64) error {
	if account == "" || strings.Contains(account, "/") || strings.HasPrefix(account, ".") {
		return rpc.BadParam("account is a name", "account")
	}
	if team.AccountVendor(home, account) != "fake" {
		return rpc.Refused("only fake accounts accept bench faults", "account", "")
	}
	config, err := team.AccountConfigDir(home, account)
	if err != nil {
		return rpc.Refused("fake account is unavailable", "account", "")
	}
	config, err = filepath.EvalSymlinks(config)
	if err != nil {
		return rpc.Refused("fake account is unavailable", "account", "")
	}
	switch fault {
	case "logout":
		err = os.WriteFile(filepath.Join(config, "logged-out"), nil, 0600)
	case "login":
		err = os.WriteFile(filepath.Join(config, "credential"), nil, 0600)
		if err == nil {
			err = os.Remove(filepath.Join(config, "logged-out"))
			if os.IsNotExist(err) {
				err = nil
			}
		}
	case "wall":
		if minutes <= 0 {
			return rpc.BadParam("reset_in_minutes is positive", "reset_in_minutes")
		}
		data, _ := json.Marshal(map[string]any{"usedPercent": 100, "resetInMinutes": minutes})
		err = os.WriteFile(filepath.Join(config, "limits.json"), data, 0600)
	case "clear":
		err = os.Remove(filepath.Join(config, "limits.json"))
		if os.IsNotExist(err) {
			err = nil
		}
	default:
		return rpc.BadParam("unknown bench fault", "fault")
	}
	if err != nil {
		return rpc.Refused("fake account fault could not be applied", "account", "")
	}
	return nil
}
