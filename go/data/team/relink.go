package team

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/handline/handline/go/kit/paths"
)

// sharedItems is what an account of the vendor links from shared/ (handline/vendors shared_items). Nothing credential-shaped is here.
func sharedItems(vendor string) []string {
	if vendor == DefaultVendor {
		return []string{"settings.json", "CLAUDE.md", "skills", "agents", "commands", "plugins"}
	}
	if vendor == "codex" {
		return []string{"hooks.json", "skills", "AGENTS.md", "prompts"}
	}
	return nil // opencode's config is under XDG_DATA_HOME, which every account already shares
}

// sharedTarget is what an account of the vendor links item to. Codex reads skills of the same SKILL.md form from CODEX_HOME/skills, and
// its custom prompts, Markdown files like Claude Code's commands, from CODEX_HOME/prompts, so its accounts link the one skills folder
// and the one commands folder every Claude account links: an agent keeps them whichever tool it runs on.
func sharedTarget(home, vendor, item string) string {
	if vendor == "codex" && item == "skills" {
		vendor = DefaultVendor
	}
	if vendor == "codex" && item == "prompts" {
		vendor, item = DefaultVendor, "commands"
	}
	target := filepath.Join(home, "shared", ConfigDirName(vendor), item)
	if fallback := sharedInstructionFallback(home, vendor, item); fallback != "" {
		if _, err := os.Stat(target); os.IsNotExist(err) {
			return fallback
		}
	}
	return target
}

func sharedInstructionFallback(home, vendor, item string) string {
	switch {
	case vendor == "codex" && item == "AGENTS.md":
		return filepath.Join(home, "shared", ".claude", "CLAUDE.md")
	case vendor == DefaultVendor && item == "CLAUDE.md":
		return filepath.Join(home, "shared", ".codex", "AGENTS.md")
	default:
		return ""
	}
}

// RelinkAll links every registered account to the shared items that gained a target since the account was registered, and returns what it
// linked, by account. Only a managed instructions link can switch to a new target automatically.
// An account that errors is reported to log and skipped, so the rest are caught up.
func RelinkAll(home string, log func(string)) map[string][]string {
	done := map[string][]string{}
	for _, acct := range paths.ListAccounts(home) {
		vendor := AccountVendor(home, acct)
		if err := CheckVendor(vendor); err != nil {
			log("  relink: " + acct + ": " + err.Error())
			continue
		}
		cdir, _ := AccountConfigDir(home, acct)
		if st, err := os.Stat(cdir); err != nil || !st.IsDir() {
			continue // not an account register ran on
		}
		var linked []string
		var failed error
		for _, item := range sharedItems(vendor) {
			var changed bool
			changed, failed = relinkShared(home, cdir, vendor, item)
			if failed != nil {
				break
			}
			if changed {
				linked = append(linked, item)
			}
		}
		if failed != nil {
			log("  relink: " + acct + ": " + failed.Error())
			continue
		}
		if len(linked) > 0 {
			done[acct] = linked
		}
	}
	return done
}

// LinkSharedInstructions gives a runner's local account the shared rules the
// master has synced, while preserving the account's own file or link.
func LinkSharedInstructions(home, dir, vendor string) error {
	item := "CLAUDE.md"
	switch vendor {
	case "codex":
		item = "AGENTS.md"
	case DefaultVendor:
	default:
		return nil
	}
	_, err := relinkShared(home, dir, vendor, item)
	return err
}

func relinkShared(home, dir, vendor, item string) (bool, error) {
	target, link := sharedTarget(home, vendor, item), filepath.Join(dir, item)
	if _, err := os.Stat(target); err != nil {
		return false, nil
	}
	if _, err := os.Lstat(link); os.IsNotExist(err) {
		return true, os.Symlink(target, link)
	} else if err != nil {
		return false, err
	}
	fallback := sharedInstructionFallback(home, vendor, item)
	native := filepath.Join(home, "shared", ConfigDirName(vendor), item)
	current, err := os.Readlink(link)
	if fallback == "" || err != nil || current == target || (current != native && current != fallback) {
		return false, nil
	}
	return true, replaceSharedLink(target, link)
}

func replaceSharedLink(target, link string) error {
	dir, err := os.MkdirTemp(filepath.Dir(link), ".relink-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	pending := filepath.Join(dir, filepath.Base(link))
	if err := os.Symlink(target, pending); err != nil {
		return err
	}
	return os.Rename(pending, link)
}

// LinkAccountConfig adds the shared files used by a new config directory.
func LinkAccountConfig(home, dir, vendor string) error {
	for _, item := range sharedItems(vendor) {
		if _, err := relinkShared(home, dir, vendor, item); err != nil {
			return fmt.Errorf("linking %s: %w", item, err)
		}
	}
	return nil
}
