// Package keys is the keys tetru is played with: the player chooses them
// (user, 2026-11-11: all but Space, which pauses and opens the Space
// menu; 2026-11-16: Space too, if the player chooses, the turns' or the
// drop's), and they are kept in tetru's settings (tdp E3), with the other
// settings: the hint's switch (user, 2026-11-13) and the rows a level
// (user, 2026-11-14).
package keys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	terminu "github.com/vulcanshen/terminu-go"
	"gopkg.in/yaml.v3"
)

// Action is a thing the player does to the falling piece.
type Action int

// The actions, in the order the settings list them.
const (
	Left Action = iota
	Right
	Down
	RotateLeft
	RotateRight
	Drop
)

// Actions are all of them, in that order.
var Actions = []Action{Left, Right, Down, RotateLeft, RotateRight, Drop}

var about = [...]struct{ id, label, desc string }{
	{"move_left", "Move left", "the falling piece a column left"},
	{"move_right", "Move right", "the falling piece a column right"},
	{"down", "Down a row", "the falling piece a row down"},
	{"rotate_left", "Rotate left", "the falling piece, counterclockwise"},
	{"rotate_right", "Rotate right", "the falling piece, clockwise"},
	{"drop", "Drop", "the falling piece to the bottom, set there"},
}

// ID is a's key in the settings file: move_left.
func (a Action) ID() string { return about[a].id }

// Label is a's name: Move left.
func (a Action) Label() string { return about[a].label }

// Desc says what a does.
func (a Action) Desc() string { return about[a].desc }

// Set is a key for each action.
type Set [len(about)]string

// Default is the keys the user asked for (2026-11-11): h left, l right, j a
// row down, d rotate left, k rotate right, Enter drop. d and k have no moving
// to do in the Gaming mode, a piece never going up nor a half page down: the
// mode may take them (tdp K12).
func Default() Set { return Set{"h", "l", "j", "d", "k", "Enter"} }

// arrows are the keys that move as a letter does: h|j|k|l are ←|↓|↑|→,
// u|d are PgUp|PgDn (tdp K12).
var arrows = map[string]string{"h": "←", "j": "↓", "k": "↑", "l": "→", "u": "PgUp", "d": "PgDn"}

// Keys are the keys that do a in s: its key, and the arrow of its default
// key when it has one: ← left, → right, ↓ a row down, ↑ rotate right as k
// does, PgDn rotate left as d does (tdp K12). The player chooses no arrow,
// so each keeps its default whatever letter the action is on (tdp #14,
// user 2026-11-13: Move left on a, ← still moves left).
func (s Set) Keys(a Action) []string {
	if arrow, ok := arrows[Default()[a]]; ok {
		return []string{s[a], arrow}
	}
	return []string{s[a]}
}

// Shown is how a's keys are written in its own row of the Gaming mode's ?:
// its key, and, once a is off its default letter, the arrow that keeps
// doing it after a | (Enter|PgDn). On its default letter the arrow goes
// unwritten, the same key as the letter (tdp K11, K12). For the turns, two
// rows tetru writes itself (tgo ModeKey.Ref); tgo writes the moves' arrows.
func (s Set) Shown(a Action) string {
	if arrow, ok := arrows[Default()[a]]; ok && s[a] != Default()[a] {
		return s[a] + "|" + arrow
	}
	return s[a]
}

// core are the keys the Gaming mode keeps for itself, and what each does
// there (tdp K11): the core keys, and Restart (user, 2026-11-11; Save, s,
// gone 2026-11-12: tetru saves as it quits).
// A key the player can't have, so not offered (Choices).
var core = map[string]string{"q": "it quits", "r": "it restarts"}

// Choices are the keys offered to the player for action a: the small
// letters and Enter (tdp K11: which keys the player may choose is the
// app's), none of the core ones (user, 2026-11-12: a key that can't be
// used is not in the list). One another action has is refused (UsedBy).
// Enter and the moves are the player's too in an app's own mode, a letter
// so freed having nothing to move; a single g as well, Gaming having no
// chord starting with g (tdp v1.2.7 K11, K12; tdp #14). Space for a turn
// or the drop, never by default (user, 2026-11-16: the player's choice;
// tdp v1.2.11 K11): the mode then has no Space menu, the footer at 60
// columns holding every key but the moves, whatever keys the others are
// on. Not for a move: Space:move right first, Restart no longer fits.
func Choices(a Action) []string {
	var out []string
	for c := 'a'; c <= 'z'; c++ {
		if core[string(c)] == "" {
			out = append(out, string(c))
		}
	}
	out = append(out, "Enter")
	if a == RotateLeft || a == RotateRight || a == Drop {
		out = append(out, "Space")
	}
	return out
}

// UsedBy says what already has key k in the Gaming mode, other than action a:
// another action or a core key (tdp K11); "" when nothing has it.
func (s Set) UsedBy(a Action, k string) string {
	if why, ok := core[k]; ok {
		return why
	}
	for _, b := range Actions {
		if b != a && slices.Contains(s.Keys(b), k) {
			return "it is " + b.Label() + "'s key"
		}
	}
	return ""
}

// Path is the settings file: config.yaml in TETRU__CONFIG, else in tetru
// under $XDG_CONFIG_HOME, else under ~/.config (tdp E2, E3).
func Path() string {
	dir := os.Getenv("TETRU__CONFIG")
	if dir == "" {
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				home = "."
			}
			base = filepath.Join(home, ".config")
		}
		dir = filepath.Join(base, "tetru")
	}
	return filepath.Join(dir, "config.yaml")
}

// Settings are what the settings file holds: the keys, the hint's switch
// and the rows a level.
type Settings struct {
	Keys     Set
	Hint     bool
	PerLevel int
}

// known are the settings file's keys tetru reads; under keys, the actions'
// IDs.
var known = map[string]bool{"keys": true, "hint": true, "lines_per_level": true}

// Read reads the settings file at path: the default for what it does not
// say, all of it when there is no file (the hint on, user 2026-11-13: on at
// first). A file that can't be read is an error (tdp E3). A value tetru
// can't use is not (tdp E3, a value that does not fit): its default is used,
// and a misfit says which, what the file had and what is used now; Fix
// writes them. A key tetru does not read stays as it is, named in notRead
// (keys.<name> under keys).
func Read(path string) (s Settings, misfits []terminu.Misfit, notRead []string, err error) {
	s = Settings{Keys: Default(), Hint: true, PerLevel: DefaultPerLevel}
	m, err := read(path)
	if err != nil {
		return s, nil, nil, err
	}
	for k := range m {
		if !known[k] {
			notRead = append(notRead, k)
		}
	}
	if raw, ok := m["keys"]; ok {
		if set, ok := raw.(map[string]any); ok {
			var mis []terminu.Misfit
			var unread []string
			s.Keys, mis, unread = readKeys(set)
			misfits, notRead = append(misfits, mis...), append(notRead, unread...)
		} else {
			misfits = append(misfits, terminu.Misfit{Key: "keys", Was: fmt.Sprint(raw), Now: Default().String()})
		}
	}
	if v, ok := m["hint"]; ok {
		if on, ok := v.(bool); ok {
			s.Hint = on
		} else {
			misfits = append(misfits, terminu.Misfit{Key: "hint", Was: fmt.Sprint(v), Now: "true"})
		}
	}
	if v, ok := m["lines_per_level"]; ok {
		if n, ok := v.(int); ok && slices.Contains(PerLevels, n) {
			s.PerLevel = n
		} else {
			misfits = append(misfits, terminu.Misfit{Key: "lines_per_level", Was: fmt.Sprint(v), Now: strconv.Itoa(DefaultPerLevel)})
		}
	}
	slices.Sort(notRead)
	return s, misfits, notRead, nil
}

// readKeys are the keys a settings file's keys: set, an action's default
// where set does not say: a key its action can't have (Choices) is its
// default, a misfit; where two actions have one key, each of them off its
// default goes back to it, a misfit, till no two share one (the defaults
// are all different). The names in set that are no action's are notRead.
func readKeys(set map[string]any) (s Set, misfits []terminu.Misfit, notRead []string) {
	s = Default()
	for id := range set {
		if _, ok := byID(id); !ok {
			notRead = append(notRead, "keys."+id)
		}
	}
	for _, a := range Actions {
		v, ok := set[a.ID()]
		if !ok {
			continue
		}
		if k, ok := v.(string); ok && slices.Contains(Choices(a), k) {
			s[a] = k
		} else {
			misfits = append(misfits, terminu.Misfit{Key: "keys." + a.ID(), Was: fmt.Sprint(v), Now: Default()[a]})
		}
	}
	for {
		var back []Action
		for _, a := range Actions {
			if s[a] != Default()[a] && s.shared(a) {
				back = append(back, a)
			}
		}
		if len(back) == 0 {
			return s, misfits, notRead
		}
		for _, a := range back {
			misfits = append(misfits, terminu.Misfit{Key: "keys." + a.ID(), Was: s[a], Now: Default()[a]})
			s[a] = Default()[a]
		}
	}
}

// shared says whether another action has a's key in s.
func (s Set) shared(a Action) bool {
	for _, b := range Actions {
		if b != a && s[b] == s[a] {
			return true
		}
	}
	return false
}

// byID is the action whose ID is id.
func byID(id string) (Action, bool) {
	for _, a := range Actions {
		if a.ID() == id {
			return a, true
		}
	}
	return 0, false
}

// String is s as the settings file has it: move_left: h, move_right: l…
func (s Set) String() string {
	var out []string
	for _, a := range Actions {
		out = append(out, a.ID()+": "+s[a])
	}
	return strings.Join(out, ", ")
}

// Fix writes the settings file at path again with s's value for each key
// misfits name (tdp E3: a value that does not fit is written as its
// default), the rest as it is.
func Fix(path string, s Settings, misfits []terminu.Misfit) error {
	m, err := read(path)
	if err != nil {
		return err
	}
	for _, f := range misfits {
		switch {
		case f.Key == "hint":
			m["hint"] = s.Hint
		case f.Key == "lines_per_level":
			m["lines_per_level"] = s.PerLevel
		case f.Key == "keys":
			m["keys"] = keyMap(nil, s.Keys)
		case strings.HasPrefix(f.Key, "keys."):
			a, _ := byID(strings.TrimPrefix(f.Key, "keys."))
			set, _ := m["keys"].(map[string]any) // a mapping, for one of its keys to misfit
			set[a.ID()] = s.Keys[a]
		}
	}
	return write(path, m)
}

// keyMap is the settings file's keys: set with s in it, a name of set's that
// is no action's left as it is (tdp E3: a key tetru does not read stays);
// a new one when set is nil.
func keyMap(set map[string]any, s Set) map[string]any {
	if set == nil {
		set = map[string]any{}
	}
	for _, a := range Actions {
		set[a.ID()] = s[a]
	}
	return set
}

// read is the settings file as a map; empty when there is none.
func read(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// SaveHint writes on as the hint's switch into the settings file at path,
// the rest as it is.
func SaveHint(path string, on bool) error {
	m, err := read(path)
	if err != nil {
		return err
	}
	m["hint"] = on
	return write(path, m)
}

// PerLevels are the rows a level the player chooses from (user, 2026-11-14:
// in Settings; five, so drawn in place, tdp radio.1), and DefaultPerLevel
// the one at first (user: ten).
var PerLevels = []int{5, 10, 15, 20, 25}

const DefaultPerLevel = 10

// SavePerLevel writes n as the rows a level into the settings file at path,
// the rest as it is.
func SavePerLevel(path string, n int) error {
	m, err := read(path)
	if err != nil {
		return err
	}
	m["lines_per_level"] = n
	return write(path, m)
}

// Save writes s into the settings file at path, leaving whatever else it
// holds as it is (tdp E3: a key tetru does not read stays).
func Save(path string, s Set) error {
	m, err := read(path)
	if err != nil {
		return err
	}
	set, _ := m["keys"].(map[string]any)
	m["keys"] = keyMap(set, s)
	return write(path, m)
}

// write writes m as the settings file at path: to a file beside it first,
// then in its place, so that a failure leaves the old one.
func write(path string, m map[string]any) error {
	b, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
