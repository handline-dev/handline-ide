// Package secrets keeps the values the founder puts in through the app for agents' sessions: an API key a tool reads from the
// environment. Each is a file in the protected store's secrets folder, private to the user, which every session is kept from reading
// (lifecycle's Confinement); the daemon reads a value only to give it to a session's environment at launch. A secret kept for runs only
// reaches no session: only the command of a run proposal that names it, which reads it from its file once the founder approves (RunFiles),
// and the daemon reads it only to mask it in what the agent is told of the run (Masked). Nothing here returns a value but Values.
package secrets

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/handline/handline/go/kit/protected"
)

// NS is the protected store's folder of secrets.
const NS = "secrets"

// The scopes a secret is kept at, as the settings name them; the narrowest wins.
const (
	Cluster   = "cluster"
	Workspace = "workspace"
	Agent     = "agent"
)

// ErrBadName is a name or scope no secret can have.
var ErrBadName = errors.New("not a secret's name")

// ErrNotKept is a secret asked of a scope and target that keep none of that name.
var ErrNotKept = errors.New("no such secret")

// Entry is a secret without its value: its name, where it is kept, whether it is kept for runs only and when it was set (unix seconds).
type Entry struct {
	Name, Scope, Target string
	Runs                bool
	SetAt               int64
}

// What a secret is kept for, as Set, Remove and the reads take it: the agents' sessions, or runs only.
const (
	ForSessions = false
	ForRuns     = true
)

// runsPrefix starts the file name of a secret kept for runs only, which a daemon that does not know it reads as no secret.
const runsPrefix = "run."

// Store is the secrets kept for one home.
type Store struct{ P *protected.Store }

// New is the store for home.
func New(home string) Store { return Store{P: protected.New(home)} }

// Folder is the folder a session must not read.
func (s Store) Folder() string { return filepath.Join(s.P.Root, NS) }

// file is the entry's file name: <scope>.<target>.<NAME>, the cluster's without a target, after runsPrefix for one kept for runs only.
func file(scope, target, name string, runs bool) (string, error) {
	f, err := sessionFile(scope, target, name)
	if err == nil && runs {
		f = runsPrefix + f
	}
	return f, err
}

func sessionFile(scope, target, name string) (string, error) {
	if !nameOK(name) {
		return "", fmt.Errorf("%w: %q is a variable name: letters, digits and _, not starting with a digit, and not HANDLINE_*", ErrBadName, name)
	}
	switch scope {
	case Cluster:
		return Cluster + "." + name, nil
	case Workspace, Agent:
		if target == "" || strings.Contains(target, ".") {
			return "", fmt.Errorf("%w: a %s secret names its %s", ErrBadName, scope, scope)
		}
		return scope + "." + target + "." + name, nil
	}
	return "", fmt.Errorf("%w: %s is not a scope (cluster, workspace or agent)", ErrBadName, scope)
}

// CheckName is ErrBadName for a name no secret can have, nil for one it can.
func CheckName(name string) error {
	_, err := sessionFile(Cluster, "", name)
	return err
}

func nameOK(name string) bool {
	if name == "" || name[0] >= '0' && name[0] <= '9' || strings.HasPrefix(strings.ToUpper(name), "HANDLINE_") {
		return false
	}
	for _, r := range name {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// Set keeps value, replacing one there; runs keeps it for runs only. A name is one secret at a scope and target: the same name kept in
// the other mode there goes in the same write. Only the founder's process writes: one in an agent's session is refused.
func (s Store) Set(scope, target, name, value string, runs bool) error {
	_, err := s.SetAll(scope, target, map[string]string{name: value}, runs)
	return err
}

// SetAll keeps every value at one scope and target, or none, each removing the same name kept in the other mode there (as Set): names
// and values are all checked before the first write, and a write that fails puts back what the ones before it changed. undo puts every
// one back as it was, for a caller whose next step fails.
func (s Store) SetAll(scope, target string, values map[string]string, runs bool) (undo func() error, err error) {
	files, others := make(map[string]string, len(values)), make(map[string]string, len(values))
	for name, value := range values {
		f, err := file(scope, target, name, runs)
		if err != nil {
			return nil, err
		}
		others[name], _ = file(scope, target, name, !runs) // the same name and scope, checked just above
		if value == "" || strings.ContainsRune(value, 0) {
			return nil, errors.New("a secret has a value, with no NUL in it")
		}
		files[name] = f
	}
	type was struct {
		file, value string
		had         bool
	}
	var done []was
	undo = func() error {
		var errs []error
		for _, w := range slices.Backward(done) {
			if w.had {
				errs = append(errs, s.P.Put(NS, w.file, w.value))
			} else {
				errs = append(errs, s.P.Delete(NS, w.file))
			}
		}
		return errors.Join(errs...)
	}
	for name, f := range files {
		for _, g := range []string{f, others[name]} {
			old, had := s.P.Get(NS, g)
			if _, serr := os.Lstat(filepath.Join(s.Folder(), g)); !had && serr == nil {
				return nil, errors.Join(fmt.Errorf("the secret kept as %s cannot be read, so it is not replaced", g), undo())
			}
			done = append(done, was{g, old, had})
		}
		err := s.P.Put(NS, f, values[name])
		if err == nil {
			err = s.P.Delete(NS, others[name])
		}
		if err != nil {
			return nil, errors.Join(err, undo())
		}
	}
	return undo, nil
}

// SetMode keeps the secret of that name at that scope and target for runs only, or for the agents' sessions, moving its value from the
// other mode in one Set; already so, and kept in that mode alone, is no change. A name kept in both modes (as before a name was one secret
// per owner) keeps the value of the mode asked for. ErrNotKept when none of the name is kept there. The value goes from file to file only.
func (s Store) SetMode(scope, target, name string, runs bool) error {
	want, err := file(scope, target, name, runs)
	if err != nil {
		return err
	}
	other, _ := file(scope, target, name, !runs) // the same name and scope, checked just above
	value, had := s.P.Get(NS, want)
	_, also := s.P.Get(NS, other)
	switch {
	case had && !also:
		return nil
	case !had:
		if value, had = s.P.Get(NS, other); !had {
			if _, serr := os.Lstat(filepath.Join(s.Folder(), other)); serr == nil {
				return fmt.Errorf("the secret kept as %s cannot be read, so its mode is not changed", other)
			}
			return fmt.Errorf("%w: %s is not kept there", ErrNotKept, name)
		}
	}
	return s.Set(scope, target, name, value, runs)
}

// Change makes one answer's changes at one scope and target, all or none: set keeps each value for runs only or for the sessions (runs),
// remove deletes each name in both modes, and mode keeps each name's kept value in the mode it gives (true for runs only). A name is in
// one of them only. Every file is read before the first write, and a write that fails puts back what the ones before it changed; undo
// puts all back, for a caller whose next step fails. ErrNotKept for a mode of a name not kept there. A value goes from file to file only.
func (s Store) Change(scope, target string, set map[string]string, runs bool, remove []string, mode map[string]bool) (undo func() error, err error) {
	final := map[string]*string{} // by file; nil deletes it
	seen := map[string]bool{}
	both := func(name string) (this, other string, err error) {
		if seen[name] {
			return "", "", fmt.Errorf("%w: %s is changed twice", ErrBadName, name)
		}
		seen[name] = true
		if this, err = file(scope, target, name, ForSessions); err != nil {
			return "", "", err
		}
		other, _ = file(scope, target, name, ForRuns)
		return this, other, nil
	}
	for name, value := range set {
		env, run, err := both(name)
		if err != nil {
			return nil, err
		}
		if value == "" || strings.ContainsRune(value, 0) {
			return nil, errors.New("a secret has a value, with no NUL in it")
		}
		final[env], final[run] = &value, nil
		if runs {
			final[env], final[run] = nil, &value
		}
	}
	for _, name := range remove {
		env, run, err := both(name)
		if err != nil {
			return nil, err
		}
		final[env], final[run] = nil, nil
	}
	for name, toRuns := range mode {
		env, run, err := both(name)
		if err != nil {
			return nil, err
		}
		want, from := env, run
		if toRuns {
			want, from = run, env
		}
		value, had := s.P.Get(NS, want)
		if !had {
			if value, had = s.P.Get(NS, from); !had {
				for _, f := range []string{want, from} {
					if _, serr := os.Lstat(filepath.Join(s.Folder(), f)); serr == nil {
						return nil, fmt.Errorf("the secret kept as %s cannot be read, so its mode is not changed", f)
					}
				}
				return nil, fmt.Errorf("%w: %s is not kept there", ErrNotKept, name)
			}
		}
		final[want], final[from] = &value, nil
	}
	type was struct {
		value string
		had   bool
	}
	before := make(map[string]was, len(final))
	for f := range final {
		old, had := s.P.Get(NS, f)
		if _, serr := os.Lstat(filepath.Join(s.Folder(), f)); !had && serr == nil {
			return nil, fmt.Errorf("the secret kept as %s cannot be read, so it is not changed", f)
		}
		before[f] = was{old, had}
	}
	var done []string
	undo = func() error {
		var errs []error
		for _, f := range slices.Backward(done) {
			if w := before[f]; w.had {
				errs = append(errs, s.P.Put(NS, f, w.value))
			} else {
				errs = append(errs, s.P.Delete(NS, f))
			}
		}
		return errors.Join(errs...)
	}
	for _, f := range slices.Sorted(maps.Keys(final)) {
		var err error
		if v := final[f]; v != nil {
			err = s.P.Put(NS, f, *v)
		} else {
			err = s.P.Delete(NS, f)
		}
		done = append(done, f)
		if err != nil {
			return nil, errors.Join(err, undo())
		}
	}
	return undo, nil
}

// Remove deletes it; none is no error.
func (s Store) Remove(scope, target, name string, runs bool) error {
	f, err := file(scope, target, name, runs)
	if err != nil {
		return err
	}
	return s.P.Delete(NS, f)
}

// List is every secret kept, without values, by scope, target and name (the file names' order).
func (s Store) List() ([]Entry, error) {
	des, err := os.ReadDir(s.Folder())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		e, ok := parse(de.Name())
		if !ok || !de.Type().IsRegular() {
			continue
		}
		if info, err := de.Info(); err == nil {
			e.SetAt = info.ModTime().Unix()
		}
		out = append(out, e)
	}
	return out, nil
}

func parse(f string) (Entry, bool) {
	if rest, runs := strings.CutPrefix(f, runsPrefix); runs {
		e, ok := parse(rest)
		e.Runs = true
		return e, ok && !strings.HasPrefix(rest, runsPrefix)
	}
	parts := strings.Split(f, ".")
	switch {
	case len(parts) == 2 && parts[0] == Cluster && nameOK(parts[1]):
		return Entry{Scope: Cluster, Name: parts[1]}, true
	case len(parts) == 3 && (parts[0] == Workspace || parts[0] == Agent) && parts[1] != "" && nameOK(parts[2]):
		return Entry{Scope: parts[0], Target: parts[1], Name: parts[2]}, true
	}
	return Entry{}, false
}

// For is the secrets in force for an agent's sessions (its key) in workspace ws ("" for none), each at the narrowest scope that keeps it.
func (s Store) For(agent, ws string) ([]Entry, error) { return s.inForce(agent, ws, ForSessions) }

// RunsFor is For of the secrets kept for runs only: those a run proposal of the agent may name.
func (s Store) RunsFor(agent, ws string) ([]Entry, error) { return s.inForce(agent, ws, ForRuns) }

func (s Store) inForce(agent, ws string, runs bool) ([]Entry, error) {
	all, err := s.List()
	if err != nil {
		return nil, err
	}
	rank := func(e Entry) int {
		switch {
		case e.Runs != runs:
			return 0
		case e.Scope == Agent && e.Target == agent:
			return 3
		case e.Scope == Workspace && ws != "" && e.Target == ws:
			return 2
		case e.Scope == Cluster:
			return 1
		}
		return 0
	}
	best := map[string]Entry{}
	for _, e := range all {
		if r := rank(e); r > 0 && r > rank(best[e.Name]) {
			best[e.Name] = e
		}
	}
	out := make([]Entry, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Values is the secrets in force for an agent as its session's environment: the one read of a value, at launch.
func (s Store) Values(agent, ws string) (map[string]string, error) {
	es, err := s.For(agent, ws)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(es))
	for _, e := range es {
		f, _ := file(e.Scope, e.Target, e.Name, ForSessions)
		if v, ok := s.P.Get(NS, f); ok {
			out[e.Name] = v
		}
	}
	return out, nil
}

// RunFiles is the file of each secret named that is kept for the agent's runs only, at the narrowest scope, and the names not kept so,
// sorted; a name no secret can have is ErrBadName. The run's command reads each file, outside every session's sandbox, so the value is on no command line.
func (s Store) RunFiles(agent, ws string, names []string) (files map[string]string, notKept []string, err error) {
	if len(names) == 0 {
		return nil, nil, nil
	}
	es, err := s.RunsFor(agent, ws)
	if err != nil {
		return nil, nil, err
	}
	kept := map[string]Entry{}
	for _, e := range es {
		kept[e.Name] = e
	}
	files = make(map[string]string, len(names))
	for _, n := range names {
		if !nameOK(n) {
			return nil, nil, fmt.Errorf("%w: %q is a variable name: letters, digits and _, not starting with a digit, and not HANDLINE_*", ErrBadName, n)
		}
		e, ok := kept[n]
		if !ok {
			notKept = append(notKept, n)
			continue
		}
		f, _ := file(e.Scope, e.Target, e.Name, ForRuns)
		files[n] = filepath.Join(s.Folder(), f)
	}
	sort.Strings(notKept)
	return files, notKept, nil
}
