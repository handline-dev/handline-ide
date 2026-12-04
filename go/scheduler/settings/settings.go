package settings

import (
	"errors"
	"fmt"
	"os"

	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// Never is a park_timeout_s of 0, global or per agent: the explicit "never close this window" override (a real answer, not an absent key).
const Never = 0

// ClearPastBackgroundKey lets a context clear go ahead once the turn has ended with only background work running. Off by default.
const ClearPastBackgroundKey = "context_clear_past_background"

// MoveBackgroundWaitKey is how long a usage move waits on the agent's background work before it goes past it, ending the work. Absent
// or 0, the default, it waits as long as the work runs.
const MoveBackgroundWaitKey = "move_background_wait_s"

// MoveBackgroundWaitS is MoveBackgroundWaitKey: the agent's own, 0 included, then config.yaml's; 0 is no limit.
func (s *Settings) MoveBackgroundWaitS(agent string) int64 {
	if n, ok := nonNegative(s.agentConfig(agent)[MoveBackgroundWaitKey]); ok {
		return n
	}
	n, _ := nonNegative(s.config()[MoveBackgroundWaitKey])
	return n
}

// CostAskTimesKey: when a task's spend first passes this many times its holder's usual task cost, the holder is asked once for one line on
// why. Global and per agent; 0, the default, asks nothing.
const CostAskTimesKey = "cost_ask_times"

// CostAskTimes is CostAskTimesKey: the agent's own, 0 included, then config.yaml's; 0 is off.
func (s *Settings) CostAskTimes(agent string) int64 {
	if n, ok := nonNegative(s.agentConfig(agent)[CostAskTimesKey]); ok {
		return n
	}
	n, _ := nonNegative(s.config()[CostAskTimesKey])
	return n
}

// CompactAtTaskEndKey: once the context passes the compact line, nothing more is typed into a running turn (it goes to the fresh
// session), and a task in progress closes before the compact runs. Global and per agent; off by default.
const CompactAtTaskEndKey = "compact_at_task_end"

// CompactNowStopsKey: a person's Compact now stops the turn under way instead of waiting for it to end. Global and per agent; off by
// default.
const CompactNowStopsKey = "compact_now_stops_turn"

// NoSilenceReminderKey: an agent's CLI does not remind it, after turns with no text, to say what it is doing; a session takes it at its
// next start. Global and per agent; off by default.
const NoSilenceReminderKey = "no_silence_reminder"

// RestartReclaimedKey: an agent the reclaim takes back from a machine gone offline, still holding a task or with requests waiting, is
// started again at once on a machine that can take it. Global and per agent; off by default.
const RestartReclaimedKey = "restart_reclaimed"

// FreshAfterTaskKey: before an agent's next task, when it is unrelated to the task the agent just closed, the agent writes its note and
// starts a new session, which the task goes to. Global and per agent; off by default.
const FreshAfterTaskKey = states.FreshAfterTaskKey

// LeanPromptKey: an agent's CLI leaves out of its fixed prompt the tools and skills no agent uses (the vendor names them); a session
// takes it at its next start, a resume included. Global and per agent; off by default.
const LeanPromptKey = "lean_prompt"

// ClusterNameKey is the cluster's name, kept on the board (meta): two random words given at the first start without one, changed by
// the owner.
const ClusterNameKey = "cluster_name"

// TranscriptRowsKey stores a running turn's replies, tool calls and results for chat (transcript.Record). Off by default.
const TranscriptRowsKey = "chat_transcript_rows"

// RefsNeedGrantKey refuses chat.send when a ref is outside what the agent may read (contract x-access). Off by default.
const RefsNeedGrantKey = "chat_refs_need_grant"

const (
	// BgGraceS: an agent still running background work when its idle window is over is told to finish or stop it, and is stopped this
	// long after that if it shows nothing more.
	BgGraceS = 300
	// BgCheckS is how often an agent with background work is asked which of it to stop.
	BgCheckS = 600
	// NoticeDigestS: notices to an agent are held this long after the first, then typed once as a digest at its prompt (supervisor.SweepDigests).
	NoticeDigestS = 300
)

// The blocker alarm: a queued task another open task has waited on this long tells its holder, and this long the task's opener. Off by default.
const (
	BlockerAlarmKey       = "blocker_alarm"
	BlockerAlarmHoldKey   = "blocker_alarm_s"
	BlockerAlarmHoldS     = 3600
	BlockerAlarmOpenerKey = "blocker_alarm_opener_s"
	BlockerAlarmOpenerS   = 4 * 3600
)

// ReviewFlowKey is team.ReviewFlowKey, kept here beside the other settings.
const ReviewFlowKey = team.ReviewFlowKey

// ReviewFlow is whether the review flow is on (team.ReviewFlow).
func (s *Settings) ReviewFlow() bool { return team.ReviewFlow(s.Home) }

// BlockerAlarm is whether the blocker alarm is on and its two thresholds.
func (s *Settings) BlockerAlarm() (on bool, holderS, openerS int64) {
	return s.Flag(BlockerAlarmKey, false), s.ConfigSeconds(BlockerAlarmHoldKey, BlockerAlarmHoldS), s.ConfigSeconds(BlockerAlarmOpenerKey, BlockerAlarmOpenerS)
}

// Settings is how long an idle agent's session may sit before it is closed, the background times and the cache-expiry switch: config.yaml's
// global values, and its row's own override for the one agent that should behave differently.
type Settings struct {
	Home   string
	Roster *team.Roster
}

func positive(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), n > 0
	case int64:
		return n, n > 0
	}
	return 0, false
}

func nonNegative(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), n >= 0
	case int64:
		return n, n >= 0
	}
	return 0, false
}

// config is config.yaml as the readers see it; one that cannot be read is empty.
func (s *Settings) config() map[string]any {
	b, err := os.ReadFile(paths.ConfigFile(s.Home))
	if err != nil {
		return map[string]any{}
	}
	v, err := yamlcompat.Parse(string(b))
	if err != nil {
		return map[string]any{}
	}
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// agentConfig is the agent's own config, {} for one that cannot be read: closing must not stall on a bad agent row.
func (s *Settings) agentConfig(agent string) map[string]any {
	if s.Roster == nil {
		return map[string]any{}
	}
	cfg, err := s.Roster.Read(agent)
	if err != nil || cfg == nil {
		return map[string]any{}
	}
	return cfg
}

// ConfigSeconds is a positive number of seconds from config.yaml, or def when it is absent, not an integer or not above zero.
func (s *Settings) ConfigSeconds(key string, def int64) int64 {
	if n, ok := positive(s.config()[key]); ok {
		return n
	}
	return def
}

// PercentOr is a whole percent from 0 to 100 from config.yaml, or def when it is absent or not one.
func (s *Settings) PercentOr(key string, def int) int {
	if n, ok := nonNegative(s.config()[key]); ok && n <= 100 {
		return int(n)
	}
	return def
}

// WholeUpTo is a whole number from 0 to max from config.yaml, or def when it is absent or not one.
func (s *Settings) WholeUpTo(key string, def, max int64) int64 {
	if n, ok := nonNegative(s.config()[key]); ok && n <= max {
		return n
	}
	return def
}

// Flag is a true/false setting from config.yaml, or def when it is absent or not one.
func (s *Settings) Flag(key string, def bool) bool {
	if b, ok := s.config()[key].(bool); ok {
		return b
	}
	return def
}

// SetFlag writes one global setting, keeping every other. A config.yaml that cannot be read as a map is not overwritten.
func (s *Settings) SetFlag(key string, value bool) error {
	path := paths.ConfigFile(s.Home)
	var pairs []yamlcompat.Pair
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("%s: %w", path, err)
	default:
		var ok bool
		pairs, ok, err = yamlcompat.ParsePairs(string(b))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !ok {
			if len(bytesTrim(b)) != 0 {
				return fmt.Errorf("%s is not a mapping; not overwriting it", path)
			}
			pairs = nil
		}
	}
	set := false
	for i := range pairs {
		if pairs[i].Key == key {
			pairs[i].Val, set = value, true
		}
	}
	if !set {
		pairs = append(pairs, yamlcompat.Pair{Key: key, Val: value})
	}
	text, err := yamlcompat.Dump(pairs)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, text)
}

func bytesTrim(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\n' || b[i] == '\t' || b[i] == '\r') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\n' || b[j-1] == '\t' || b[j-1] == '\r') {
		j--
	}
	return b[i:j]
}

// DefaultCloseTimeoutS is the park timeout every agent without its own override follows.
func (s *Settings) DefaultCloseTimeoutS() int64 {
	if n, ok := nonNegative(s.config()["park_timeout_s"]); ok {
		return n
	}
	return states.IdleCloseS
}

// CloseTimeoutS is the seconds this agent may sit idle before the daemon closes it; Never (0) means it never does. The agent's own
// park_timeout_s wins when it is set, then config.yaml's global one, then the measured default.
func (s *Settings) CloseTimeoutS(agent string) int64 {
	if n, ok := nonNegative(s.agentConfig(agent)["park_timeout_s"]); ok {
		return n
	}
	return s.DefaultCloseTimeoutS()
}

// Never is Never, for a port that cannot name the constant.
func (s *Settings) Never() int64 { return Never }

// SecondsSetting is a positive number of seconds: the agent's own column wins, then config.yaml's, then def.
func (s *Settings) SecondsSetting(agent, key string, def int64) int64 {
	if n, ok := positive(s.agentConfig(agent)[key]); ok {
		return n
	}
	if n, ok := positive(s.config()[key]); ok {
		return n
	}
	return def
}

// AgentFlag is a true/false setting: the agent's own column wins, then config.yaml's, then def.
func (s *Settings) AgentFlag(agent, key string, def bool) bool {
	if b, ok := s.agentConfig(agent)[key].(bool); ok {
		return b
	}
	return s.Flag(key, def)
}

// TextSetting is a text setting: the agent's own when it sets one that is not empty, then config.yaml's, "" for neither.
func (s *Settings) TextSetting(agent, key string) string {
	if t, ok := s.agentConfig(agent)[key].(string); ok && t != "" {
		return t
	}
	t, _ := s.config()[key].(string)
	return t
}

// BgNoticeS is how long an agent with background work may show nothing before it is told to finish or stop it: its idle-close window
// unless bg_notice_s says otherwise.
func (s *Settings) BgNoticeS(agent string) int64 {
	return s.SecondsSetting(agent, "bg_notice_s", s.CloseTimeoutS(agent))
}

// BgGraceS is how long after that notice its work is stopped if it still shows nothing.
func (s *Settings) BgGraceS(agent string) int64 {
	return s.SecondsSetting(agent, "bg_grace_s", BgGraceS)
}

// BgCheckS is how long a background job runs before its agent is asked whether to stop it.
func (s *Settings) BgCheckS(agent string) int64 {
	return s.SecondsSetting(agent, "bg_check_s", BgCheckS)
}

// NoticeDigestS is how long after its first waiting notice the agent is typed one digest, at its prompt.
func (s *Settings) NoticeDigestS(agent string) int64 {
	return s.SecondsSetting(agent, "notice_digest_s", NoticeDigestS)
}

// IgnoreCacheExpiry is whether this agent's resume may reuse its session past the prompt cache's expiry instead of starting fresh: its
// own ignore_cache_expiry wins when set, then config.yaml's global one, off otherwise.
func (s *Settings) IgnoreCacheExpiry(agent string) bool {
	return CacheExpiryIgnored(s.agentConfig(agent), s.config())
}

// CacheExpiryIgnored is IgnoreCacheExpiry from an agent's config and config.yaml's (Global), for a caller that reads them once.
func CacheExpiryIgnored(agent, global map[string]any) bool {
	if b, ok := agent["ignore_cache_expiry"].(bool); ok {
		return b
	}
	return global["ignore_cache_expiry"] == true
}

// Global is config.yaml, {} when it cannot be read.
func (s *Settings) Global() map[string]any { return s.config() }
