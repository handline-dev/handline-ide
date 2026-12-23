package runner

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

const promotionLoginsName = "promotion-logins"

type promotionLogins struct {
	Home string            `json:"home"`
	Dirs map[string]string `json:"dirs"`
}

func (r *Runner) keepPromotionLogins(raw any) {
	if raw == nil {
		return
	}
	dirs := make(map[string]string)
	got, _ := raw.(map[string]any)
	for folder, rawPath := range got {
		rel, _ := rawPath.(string)
		rel = filepath.Clean(rel)
		if filepath.IsLocal(folder) && folder != "." && filepath.Base(folder) == folder &&
			filepath.IsLocal(rel) && strings.HasPrefix(rel, "accounts"+string(filepath.Separator)) {
			dirs[folder] = rel
		}
	}
	data, _ := json.Marshal(promotionLogins{Home: r.cfg.AccountsHome, Dirs: dirs})
	store := protected.New(r.cfg.Home)
	if old, ok := store.Get(sessiontoken.RelayNS, promotionLoginsName); ok && old == string(data) {
		return
	}
	if err := store.Ensure(sessiontoken.RelayNS); err != nil {
		r.cfg.Log("runner: the account folders for a promotion were not kept: %v", err)
		return
	}
	if err := store.Put(sessiontoken.RelayNS, promotionLoginsName, string(data)); err != nil {
		r.cfg.Log("runner: the account folders for a promotion were not kept: %v", err)
	}
}

func (r *Runner) bindPromotionLogins() error {
	raw, ok := protected.New(r.cfg.Home).Get(sessiontoken.RelayNS, promotionLoginsName)
	var logins promotionLogins
	if !ok || json.Unmarshal([]byte(raw), &logins) != nil || logins.Home != r.cfg.AccountsHome ||
		logins.Home != LoginHome(r.cfg.Home, r.cfg.AccountsHome) || len(logins.Dirs) == 0 {
		return nil
	}
	board, err := sql.Open("sqlite", sqltext.FileDSN(r.cfg.DBFile, "mode=ro"))
	if err != nil {
		return err
	}
	defer board.Close()
	for folder, rel := range logins.Dirs {
		if paths.AccountOfFolderIn(board, folder) == "" {
			continue
		}
		config := filepath.Join(logins.Home, rel)
		if info, err := os.Stat(config); err == nil && info.IsDir() {
			if err := team.KeepPromotedLogin(r.cfg.Home, folder, config); err != nil {
				return fmt.Errorf("preserving a login on promotion: %w", err)
			}
		}
	}
	return nil
}
