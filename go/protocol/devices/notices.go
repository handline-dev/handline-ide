package devices

import (
	"encoding/json"
	"math"
	"slices"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// registerNotices adds device.notices: a phone's own call that sets its notices.
func registerNotices(s *rpc.Server, m *Manager, emit Emit) {
	s.Register("device.notices", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, _ := c.Caller.Info["device"].(string)
		if id == "" {
			return nil, rpc.Refused("device.notices is a paired device's own call: this connection is no device", "device", "")
		}
		patch, err := noticePatch(p)
		if err != nil {
			return nil, err
		}
		if m == nil {
			return nil, rpc.Refused("the network listener is off", "network", "")
		}
		held, err := m.SetNotices(id, patch, c.Caller.ActorInfo(), emit)
		if err != nil {
			return nil, err
		}
		held["accepted"] = true
		return held, nil
	}})
}

// noticePatch is what a call asks to change; an empty call is refused.
func noticePatch(p map[string]any) (NoticePatch, error) {
	var out NoticePatch
	bad := func(msg, name string) (NoticePatch, error) {
		return NoticePatch{}, rpc.BadRequestError(msg, name, rpc.InvalidParams)
	}
	given := 0
	for _, k := range []string{"waiting", "replies", "level", "kinds", "every", "quiet_days", "quiet_hours", "tz"} {
		v, has := p[k]
		if !has {
			continue
		}
		given++
		switch k {
		case "waiting", "replies":
			on, ok := v.(bool)
			if !ok {
				return bad(k+" is true or false", k)
			}
			if k == "replies" {
				out.Replies = &on
			} else if _, level := p["level"]; !level {
				// The old switch of a phone app that does not send a level: off is nothing, on is needs me.
				l := LevelNeedsMe
				if !on {
					l = LevelNothing
				}
				out.Level = &l
			}
		case "level":
			l, _ := v.(string)
			if !slices.Contains([]string{LevelEverything, LevelNeedsMe, LevelNothing, LevelCustom}, l) {
				return bad("level is everything, needs_me, nothing or custom", k)
			}
			out.Level = &l
		case "kinds":
			kinds, ok := stringList(v)
			if !ok || slices.ContainsFunc(kinds, func(k string) bool { return !slices.Contains(NoticeKinds, k) }) {
				return bad("kinds are some of allow, decide, review, by_hand and done", k)
			}
			out.Kinds = &kinds
		case "every":
			n, ok := wholeNumber(v)
			if !ok || !slices.Contains(EveryChoices, n) {
				return bad("every is 0, 30, 45, 60, 120 or 180 minutes", k)
			}
			out.Every = &n
		case "quiet_days":
			days, ok := intList(v)
			if !ok || slices.ContainsFunc(days, func(d int) bool { return d < 0 || d > 6 }) {
				return bad("quiet_days are weekdays 0 to 6, Sunday 0", k)
			}
			out.QuietDays = &days
		case "quiet_hours":
			q, ok := v.(map[string]any)
			on, _ := q["on"].(bool)
			from, _ := q["from"].(string)
			to, _ := q["to"].(string)
			if !ok || !ValidClock(from) || !ValidClock(to) {
				return bad("quiet_hours is {on, from, to} with from and to as HH:MM", k)
			}
			out.QuietHours = &QuietHours{On: on, From: from, To: to}
		case "tz":
			z, _ := v.(string)
			if _, err := time.LoadLocation(z); err != nil || z == "" || z == "Local" {
				return bad("tz is an IANA time zone name", k)
			}
			out.TZ = &z
		}
	}
	if given == 0 {
		return bad("give level, kinds, every, quiet_days, quiet_hours, tz or replies", "level")
	}
	return out, nil
}

func stringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		if s, is := v.([]string); is {
			return slices.Clone(s), true
		}
		return nil, false
	}
	out := []string{}
	for _, e := range list {
		s, ok := e.(string)
		if !ok {
			return nil, false
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, true
}

func intList(v any) ([]int, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []int{}
	for _, e := range list {
		n, ok := wholeNumber(e)
		if !ok {
			return nil, false
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out, true
}

// wholeNumber is v as an int when it is a JSON number with no fraction.
func wholeNumber(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case float64:
		return int(x), x == math.Trunc(x) && math.Abs(x) < 1e6
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	}
	return 0, false
}
