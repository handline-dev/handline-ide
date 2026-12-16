// Package macask follows the macOS permission windows (TCC) that a program of an agent raises on this machine: who asked, for what, and
// how each was answered, read from tccd's log as it is written and from the window list. macOS alone answers such a window; Handline only
// says which agent's command raised it.
package macask

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
)

// Asked is tccd putting up a window: the ask's id in tccd's log, the service (kTCCService...), and the process macOS asks about.
type Asked struct {
	Msg     string
	Service string
	Pid     int
	Ident   string // the bundle id the window names
	Binary  string // the asking process's executable
	Owner   string // the executable of the app responsible for it
}

// Settled is tccd's answer to an ask: authValue 0 denied, 2 allowed, any other not decided.
type Settled struct {
	Msg   string
	Value int
}

// Predicate is the log stream's: tccd's line for a window put up, and its answers but those a policy gave with no person (authReason 4,
// 5 and 11: set by the system, by the service's policy, by an entitlement), which are most of its lines.
const Predicate = `process == "tccd" AND (eventMessage BEGINSWITH "AUTHREQ_PROMPTING:" OR (eventMessage BEGINSWITH "AUTHREQ_RESULT:" ` +
	`AND NOT eventMessage CONTAINS "authReason=4," AND NOT eventMessage CONTAINS "authReason=5," AND NOT eventMessage CONTAINS "authReason=11,"))`

// ParseLine reads one ndjson line of the log stream: an Asked, a Settled, or neither (nil, nil).
func ParseLine(line []byte) (*Asked, *Settled) {
	var e struct {
		Message string `json:"eventMessage"`
	}
	if json.Unmarshal(line, &e) != nil {
		return nil, nil
	}
	return ParseMessage(e.Message)
}

// ParseMessage reads tccd's message text.
func ParseMessage(m string) (*Asked, *Settled) {
	switch {
	case strings.HasPrefix(m, "AUTHREQ_PROMPTING:"):
		a := &Asked{Msg: field(m, "msgID="), Service: field(m, "service=")}
		_, subject, _ := strings.Cut(m, "subject=Sub:{")
		a.Ident, _, _ = strings.Cut(subject, "}")
		_, resp, _ := strings.Cut(subject, "Resp:{")
		a.Pid, _ = strconv.Atoi(field(resp, "pid="))
		a.Binary, a.Owner = field(resp, "binary_path="), field(resp, "responsible_path=")
		if a.Msg == "" || a.Service == "" || a.Pid <= 0 {
			return nil, nil
		}
		return a, nil
	case strings.HasPrefix(m, "AUTHREQ_RESULT:"):
		v, err := strconv.Atoi(field(m, "authValue="))
		s := &Settled{Msg: field(m, "msgID="), Value: v}
		if err != nil || s.Msg == "" {
			return nil, nil
		}
		return nil, s
	}
	return nil, nil
}

// field is the value after key in a tccd message, up to the next comma or closing brace.
func field(m, key string) string {
	i := strings.Index(m, key)
	if i < 0 || (i > 0 && m[i-1] != ' ' && m[i-1] != '{' && m[i-1] != ',') {
		return ""
	}
	v := m[i+len(key):]
	if j := strings.IndexAny(v, ",}"); j >= 0 {
		v = v[:j]
	}
	return strings.TrimSpace(v)
}

// names are the words a person reads for the services a window asks about, as System Settings > Privacy & Security names them.
var names = map[string]string{
	"SystemPolicyDesktopFolder":    "Desktop folder",
	"SystemPolicyDocumentsFolder":  "Documents folder",
	"SystemPolicyDownloadsFolder":  "Downloads folder",
	"SystemPolicyNetworkVolumes":   "Network volumes",
	"SystemPolicyRemovableVolumes": "Removable volumes",
	"SystemPolicyAllFiles":         "Full Disk Access",
	"SystemPolicyAppBundles":       "App Management",
	"SystemPolicyAppData":          "Other apps' data",
	"FileProviderDomain":           "Files in cloud storage",
	"ScreenCapture":                "Screen Recording",
	"Accessibility":                "Accessibility",
	"PostEvent":                    "Accessibility",
	"ListenEvent":                  "Input Monitoring",
	"AppleEvents":                  "Automation",
	"Camera":                       "Camera",
	"Microphone":                   "Microphone",
	"Photos":                       "Photos",
	"PhotosAdd":                    "Photos",
	"AddressBook":                  "Contacts",
	"Calendar":                     "Calendars",
	"Reminders":                    "Reminders",
	"MediaLibrary":                 "Media & Apple Music",
	"BluetoothAlways":              "Bluetooth",
	"SpeechRecognition":            "Speech Recognition",
	"Location":                     "Location Services",
	"Willow":                       "Home",
	"UserAvailability":             "Focus",
	"FocusStatus":                  "Focus",
}

// Name is what a person reads for service: its name in System Settings, else its own words split from the identifier.
func Name(service string) string {
	s := strings.TrimPrefix(service, "kTCCService")
	if n, ok := names[s]; ok {
		return n
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}
