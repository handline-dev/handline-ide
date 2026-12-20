package team

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// secretWords are the parts of a variable, header or flag name that say its value is a key: GITHUB_TOKEN, X-Api-Key, --api-key.
var secretWords = []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "AUTH", "BEARER", "COOKIE"}

// notSecretWords hold one of secretWords without being about a key.
var notSecretWords = []string{"AUTHOR", "KEYBOARD", "MONKEY", "KEYWORD"}

// tokenPrefixes start the keys of the services an MCP server is most often given one for.
var tokenPrefixes = []string{"sk-", "sk_", "pk_", "rk_", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-", "xoxb-", "xoxp-",
	"xoxa-", "AKIA", "AIza", "ya29.", "eyJ", "lin_api_", "ntn_", "secret_"}

var (
	onlyRef     = regexp.MustCompile(`^(?:\$\{[A-Za-z_][A-Za-z0-9_]*(?::-[^}]*)?\}|\$[A-Za-z_][A-Za-z0-9_]*)$`)
	refPattern  = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-[^}]*)?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
	tokenChars  = regexp.MustCompile(`^[A-Za-z0-9_\-.+=]+$`)
	notEnvChars = regexp.MustCompile(`[^A-Z0-9]+`)
	envVarName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// The places a key sits inside a longer value, each with the key as its last group: an address's password, a NAME=value or a
	// query's key=value, an auth scheme's credential, a "Header: value", and a long word that looks like a key by itself.
	urlPassword = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://[^\s"'/@:]*:)([^\s"'/@]+)@`)
	assignment  = regexp.MustCompile(`(^|[\s"'&?;,(\[])(-{0,2}[A-Za-z_][A-Za-z0-9_\-]*)=([^\s"'&;,)\]]+)`)
	authScheme  = regexp.MustCompile(`((?:^|[\s"':])(?i:bearer|basic|token)\s+)([^\s"',;]+)`)
	headerValue = regexp.MustCompile(`(^|[\s"'])([A-Za-z][A-Za-z0-9\-]*):\s*([^\s"',;]+)`)
	longWord    = regexp.MustCompile(`[A-Za-z0-9_\-.+=]{12,}`)
	authWord    = regexp.MustCompile(`^(?i:bearer|basic|token)$`)
)

// secretName is whether a variable, header or flag name says its value is a key.
func secretName(name string) bool {
	up := strings.ToUpper(name)
	for _, w := range notSecretWords {
		up = strings.ReplaceAll(up, w, "")
	}
	for _, w := range secretWords {
		if strings.Contains(up, w) {
			return true
		}
	}
	for _, part := range notEnvChars.Split(up, -1) {
		if part == "PAT" {
			return true
		}
	}
	return false
}

// tokenLike is whether a word looks like a key by itself: a known prefix, or a long run of mixed letters and digits.
func tokenLike(v string) bool {
	if !tokenChars.MatchString(v) {
		return false
	}
	if len(v) >= 12 {
		for _, p := range tokenPrefixes {
			if strings.HasPrefix(v, p) {
				return true
			}
		}
	}
	return len(v) >= 24 && strings.ContainsAny(v, "0123456789") && strings.IndexFunc(v, isLetter) >= 0 && entropy(v) >= 3.5
}

func isLetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

// entropy is the bits per character of s.
func entropy(s string) float64 {
	n := map[rune]float64{}
	for _, r := range s {
		n[r]++
	}
	var h float64
	for _, c := range n {
		p := c / float64(len(s))
		h -= p * math.Log2(p)
	}
	return h
}

// keyStripper takes the literal keys out of one MCP server's config (or one hook's command), putting a ${VAR} reference in each one's
// place, and collects the variables it then reads: those references and the secret-named ones it already had.
type keyStripper struct {
	server string
	keys   []string
}

func (k *keyStripper) add(name string) {
	if !contains(k.keys, name) {
		k.keys = append(k.keys, name)
	}
}

// newVar is a new variable for a key held as text: under itself when it is a variable's name in capitals (an env key, NAME=value),
// else one made from the server's name and under (a lowercase hint: key, token, password, or a flag's name); never one of Handline's own (HANDLINE_*) nor one already used for another key.
func (k *keyStripper) newVar(under string) string {
	name := under
	if !envVarName.MatchString(name) || strings.ToUpper(name) != name || strings.HasPrefix(name, "HANDLINE_") || len(name) < 4 {
		name = strings.Trim(notEnvChars.ReplaceAllString(strings.ToUpper(k.server+"_"+strings.TrimLeft(under, "-")), "_"), "_")
		if name == "" || name[0] >= '0' && name[0] <= '9' || strings.HasPrefix(name, "HANDLINE_") {
			name = "MCP_" + name
		}
	}
	base := name
	for n := 2; contains(k.keys, name); n++ {
		name = base + "_" + strconv.Itoa(n)
	}
	k.add(name)
	return "${" + name + "}"
}

// refs collects the secret-named variables a value already reads.
func (k *keyStripper) refs(v string) {
	for _, m := range refPattern.FindAllStringSubmatch(v, -1) {
		if name := m[1] + m[2]; secretName(name) {
			k.add(name)
		}
	}
}

// literal is whether a found key is text, not already a reference.
func literal(v string) bool { return v != "" && !onlyRef.MatchString(v) && !strings.HasPrefix(v, "${") }

// scrub is v with every key found inside it replaced by a reference, the rest kept as written: under names the key when nothing in v
// does.
func (k *keyStripper) scrub(v, under string) string {
	k.refs(v)
	v = urlPassword.ReplaceAllStringFunc(v, func(m string) string {
		g := urlPassword.FindStringSubmatch(m)
		if !literal(g[2]) {
			return m
		}
		return g[1] + k.newVar("password") + "@"
	})
	v = assignment.ReplaceAllStringFunc(v, func(m string) string {
		g := assignment.FindStringSubmatch(m)
		if !literal(g[3]) || !secretName(g[2]) && !tokenLike(g[3]) {
			return m
		}
		return g[1] + g[2] + "=" + k.newVar(g[2])
	})
	v = authScheme.ReplaceAllStringFunc(v, func(m string) string {
		g := authScheme.FindStringSubmatch(m)
		if !literal(g[2]) || len(g[2]) < 8 {
			return m
		}
		return g[1] + k.newVar("token")
	})
	v = headerValue.ReplaceAllStringFunc(v, func(m string) string {
		g := headerValue.FindStringSubmatch(m)
		if !literal(g[3]) || !secretName(g[2]) || strings.Contains(g[3], "//") || authWord.MatchString(g[3]) {
			return m
		}
		return g[1] + g[2] + ": " + k.newVar(g[2])
	})
	return longWord.ReplaceAllStringFunc(v, func(m string) string {
		if !tokenLike(m) {
			return m
		}
		return k.newVar(under)
	})
}

// whole is v, or a reference in its place when it is text under a name that says it is a key; else what scrub leaves of it.
func (k *keyStripper) whole(v, name, under string) string {
	if secretName(name) && literal(v) {
		if s := k.scrub(v, under); s != v {
			return s // a scheme or a NAME= in front is kept
		}
		return k.newVar(under)
	}
	return k.scrub(v, under)
}

func (k *keyStripper) env(env *jobj) {
	for _, name := range env.keys {
		if s, ok := env.vals[name].(string); ok {
			env.vals[name] = k.whole(s, name, name)
		}
	}
}

func (k *keyStripper) headers(h *jobj) {
	for _, name := range h.keys {
		if s, ok := h.vals[name].(string); ok {
			under := name
			if strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Proxy-Authorization") {
				under = "token"
			}
			h.vals[name] = k.whole(s, name, under)
		}
	}
}

// args scrubs each argument; the one after a flag named as a key (--token X) is taken whole.
func (k *keyStripper) args(args []any) {
	for i, a := range args {
		s, ok := a.(string)
		if !ok {
			continue
		}
		if i > 0 {
			if prev, ok := args[i-1].(string); ok && strings.HasPrefix(prev, "-") && !strings.Contains(prev, "=") && secretName(prev) {
				args[i] = k.whole(s, prev, prev)
				continue
			}
		}
		args[i] = k.scrub(s, "key")
	}
}

// strip takes every literal key out of a server's config (Claude Code's shape), in place, and answers the variables it then reads.
func (k *keyStripper) strip(cfg *jobj) []string {
	if env, ok := cfg.vals["env"].(*jobj); ok {
		k.env(env)
	}
	if h, ok := cfg.vals["headers"].(*jobj); ok {
		k.headers(h)
	}
	if args, ok := cfg.vals["args"].([]any); ok {
		k.args(args)
	}
	for _, field := range []string{"url", "command"} {
		if s, ok := cfg.vals[field].(string); ok {
			cfg.vals[field] = k.scrub(s, "key")
		}
	}
	return k.keys
}

// stripKeys takes a server's literal keys out of its config, in place, and answers the variables it then reads, put in through
// secret.set.
func stripKeys(server string, cfg *jobj) []string {
	k := &keyStripper{server: server}
	return k.strip(cfg)
}

// hasKey is whether text holds a key as text; for what is never brought with a key in it (a rule, a marketplace).
func hasKey(text string) bool {
	k := &keyStripper{server: "x"}
	return k.scrub(text, "key") != text
}
