package keys

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	terminu "github.com/vulcanshen/terminu-go"
)

func TestDefaultIsTheUsersKeys(t *testing.T) {
	d := Default()
	if d[Left] != "h" || d[Right] != "l" || d[Down] != "j" || d[RotateLeft] != "d" || d[RotateRight] != "k" || d[Drop] != "Enter" {
		t.Fatalf("default %v", d)
	}
	for _, a := range Actions {
		if !slices.Contains(Choices(a), d[a]) || d.shared(a) {
			t.Fatalf("%s: the default %q can't be its key, or is another's", a.ID(), d[a])
		}
	}
}

func TestArrowsKeepTheirDefault(t *testing.T) {
	d := Default()
	for a, want := range map[Action][]string{Left: {"h", "←"}, Right: {"l", "→"}, Down: {"j", "↓"}, RotateLeft: {"d", "PgDn"}, RotateRight: {"k", "↑"}, Drop: {"Enter"}} {
		if got := d.Keys(a); !slices.Equal(got, want) {
			t.Fatalf("%s: %v", a.ID(), got)
		}
	}
	// Move left on a, Rotate right on the h so freed: ← still moves left, ↑
	// still turns right (tdp #14).
	d[Left], d[RotateRight] = "a", "h"
	if !slices.Equal(d.Keys(Left), []string{"a", "←"}) || !slices.Equal(d.Keys(RotateRight), []string{"h", "↑"}) {
		t.Fatalf("the arrows follow the letters: %v %v", d.Keys(Left), d.Keys(RotateRight))
	}
	// Off its default letter the arrow is written after the key; on it, not.
	for a, want := range map[Action]string{Left: "a|←", Right: "l", RotateRight: "h|↑", Drop: "Enter"} {
		if got := d.Shown(a); got != want {
			t.Fatalf("%s shown as %q, not %q", a.ID(), got, want)
		}
	}
}

func TestUsedBySaysWhoHasAKey(t *testing.T) {
	d := Default()
	for k, want := range map[string]string{
		"k":     "it is Rotate right's key",
		"↑":     "it is Rotate right's key",
		"d":     "it is Rotate left's key",
		"PgDn":  "it is Rotate left's key",
		"i":     "",
		"Space": "", // no action's by default: the menu's, the player's to give
		"q":     "it quits",
		"r":     "it restarts",
		"s":     "", // Save is no key: tetru saves as it quits
		"a":     "",
		"Enter": "", // its own key
	} {
		if got := d.UsedBy(Drop, k); got != want {
			t.Fatalf("%q: %q", k, got)
		}
	}
	// Space on the drop, the turn left wants it: refused, one key one thing
	// (tdp K11-14, K11-27).
	d[Drop] = "Space"
	if got := d.UsedBy(RotateLeft, "Space"); got != "it is Drop's key" {
		t.Fatalf("Space taken: %q", got)
	}
	for _, a := range Actions {
		c := Choices(a)
		if !slices.Contains(c, "a") || !slices.Contains(c, "k") || !slices.Contains(c, "Enter") || !slices.Contains(c, "s") || slices.Contains(c, "Tab") {
			t.Fatalf("%s: choices %v", a.ID(), c)
		}
		for _, k := range []string{"q", "r"} {
			if slices.Contains(c, k) {
				t.Fatalf("%s, a key the player can't have, is offered", k)
			}
		}
		// Space for the turns and the drop (user, 2026-11-16), not the moves:
		// with Space:move right first the footer at 60 columns has no room for
		// Restart (tdp K11-27).
		if want := a == RotateLeft || a == RotateRight || a == Drop; slices.Contains(c, "Space") != want {
			t.Fatalf("%s: Space offered %v", a.ID(), !want)
		}
	}
}

func TestPathIsInTheConfigDirectory(t *testing.T) {
	t.Setenv("TETRU__CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if p := Path(); p != filepath.Join("/x", "tetru", "config.yaml") {
		t.Fatal(p)
	}
	t.Setenv("TETRU__CONFIG", "/y")
	if p := Path(); p != filepath.Join("/y", "config.yaml") {
		t.Fatal(p)
	}
}

// put puts body in the settings file at path.
func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fits reads the settings file at path, which has nothing that does not fit
// and nothing tetru does not read.
func fits(t *testing.T, path string) Settings {
	t.Helper()
	s, misfits, notRead, err := Read(path)
	if err != nil || len(misfits) > 0 || len(notRead) > 0 {
		t.Fatalf("%v %v %v", misfits, notRead, err)
	}
	return s
}

func TestSaveThenReadKeepsOtherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tetru", "config.yaml")
	if s := fits(t, path); s != (Settings{Default(), true, DefaultPerLevel}) {
		t.Fatalf("no file: %v", s)
	}
	put(t, path, "theme: dark\nkeys:\n  rotate_left: a\n  pause: p\n")
	s, misfits, notRead, err := Read(path)
	if err != nil || len(misfits) > 0 || s.Keys[RotateLeft] != "a" || s.Keys[Left] != "h" {
		t.Fatalf("partial file: %v %v %v", s, misfits, err)
	}
	// A key tetru never read is left as it is, named (tdp E3-38).
	if !slices.Equal(notRead, []string{"keys.pause", "theme"}) {
		t.Fatalf("not read %v", notRead)
	}
	s.Keys[Drop] = "f"
	if err := Save(path, s.Keys); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "theme: dark") || !strings.Contains(string(b), "pause: p") {
		t.Fatalf("a key tetru does not read was lost:\n%s", b)
	}
	if got, _, _, err := Read(path); err != nil || got.Keys != s.Keys {
		t.Fatalf("saved %v, read %v %v", s.Keys, got.Keys, err)
	}
	// Windows has no Unix modes: a file there is always rw-rw-rw-.
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestAFileThatCantBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	put(t, path, "keys: [\n")
	if s, _, _, err := Read(path); err == nil || s != (Settings{Default(), true, DefaultPerLevel}) {
		t.Fatalf("read as good: %v %v", s, err)
	}
}

// A value tetru can't use is its default, a misfit saying what the file
// had and what is used now (tdp E3-28, E3-30); Fix writes those again, the
// rest as it was (tdp E3-29).
func TestValuesThatDoNotFit(t *testing.T) {
	dir := t.TempDir()
	for name, c := range map[string]struct {
		body string
		want []terminu.Misfit
		keys Set
	}{
		"core":         {"keys:\n  rotate_left: q\n", []terminu.Misfit{{Key: "keys.rotate_left", Was: "q", Now: "d"}}, Default()},
		"not a key":    {"keys:\n  rotate_left: 3\n", []terminu.Misfit{{Key: "keys.rotate_left", Was: "3", Now: "d"}}, Default()},
		"space a move": {"keys:\n  down: Space\n", []terminu.Misfit{{Key: "keys.down", Was: "Space", Now: "j"}}, Default()},
		"not keys": {"keys: 3\n", []terminu.Misfit{{Key: "keys", Was: "3",
			Now: "move_left: h, move_right: l, down: j, rotate_left: d, rotate_right: k, drop: Enter"}}, Default()},
		// Two on one key: the one off its default goes back to it.
		"twice": {"keys:\n  rotate_left: k\n", []terminu.Misfit{{Key: "keys.rotate_left", Was: "k", Now: "d"}}, Default()},
		// Both off their defaults: both go back.
		"space twice": {"keys:\n  drop: Space\n  rotate_left: Space\n  down: x\n",
			[]terminu.Misfit{{Key: "keys.rotate_left", Was: "Space", Now: "d"}, {Key: "keys.drop", Was: "Space", Now: "Enter"}},
			Set{"h", "l", "x", "d", "k", "Enter"}},
		// A default given back meets a key the player gave: that one goes back too.
		"in turn": {"keys:\n  move_left: k\n  move_right: k\n  rotate_right: h\n",
			[]terminu.Misfit{{Key: "keys.move_left", Was: "k", Now: "h"}, {Key: "keys.move_right", Was: "k", Now: "l"},
				{Key: "keys.rotate_right", Was: "h", Now: "k"}}, Default()},
		"hint":     {"hint: maybe\n", []terminu.Misfit{{Key: "hint", Was: "maybe", Now: "true"}}, Default()},
		"level 12": {"lines_per_level: 12\n", []terminu.Misfit{{Key: "lines_per_level", Was: "12", Now: "10"}}, Default()},
		"level 10": {"lines_per_level: ten\n", []terminu.Misfit{{Key: "lines_per_level", Was: "ten", Now: "10"}}, Default()},
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".yaml")
		put(t, path, "theme: dark\n"+c.body)
		s, misfits, _, err := Read(path)
		if err != nil || !slices.Equal(misfits, c.want) || s.Keys != c.keys || !s.Hint || s.PerLevel != DefaultPerLevel {
			t.Fatalf("%s: %v %+v %v", name, s, misfits, err)
		}
		if err := Fix(path, s, misfits); err != nil {
			t.Fatal(err)
		}
		if got := fitsBut(t, path, "theme"); got != s {
			t.Fatalf("%s: written again %v, not %v", name, got, s)
		}
	}
	// Space on the drop, Enter on the turn left: the player's, read back.
	path := filepath.Join(dir, "space.yaml")
	put(t, path, "keys:\n  drop: Space\n  rotate_left: Enter\n")
	if s := fits(t, path); s.Keys[Drop] != "Space" || s.Keys[RotateLeft] != "Enter" {
		t.Fatalf("Space on the drop: %v", s)
	}
}

// fitsBut reads the settings file at path, which has nothing that does not
// fit, and of what tetru does not read only notRead.
func fitsBut(t *testing.T, path string, notRead ...string) Settings {
	t.Helper()
	s, misfits, unread, err := Read(path)
	if err != nil || len(misfits) > 0 || !slices.Equal(unread, notRead) {
		t.Fatalf("%v %v %v", misfits, unread, err)
	}
	return s
}

func TestTheHintIsOnTillSwitchedOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tetru", "config.yaml")
	if s := fits(t, path); !s.Hint {
		t.Fatal("no file: the hint off")
	}
	if err := Save(path, Default()); err != nil {
		t.Fatal(err)
	}
	if s := fits(t, path); !s.Hint {
		t.Fatal("a file with no hint: off")
	}
	if err := SaveHint(path, false); err != nil {
		t.Fatal(err)
	}
	if s := fits(t, path); s.Hint || s.Keys != Default() {
		t.Fatalf("switched off, read %v", s)
	}
}

func TestALevelIsTenRowsTillChosen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tetru", "config.yaml")
	if s := fits(t, path); s.PerLevel != 10 || DefaultPerLevel != 10 {
		t.Fatalf("no file: %d rows a level", s.PerLevel)
	}
	if err := SaveHint(path, false); err != nil {
		t.Fatal(err)
	}
	if s := fits(t, path); s.PerLevel != 10 {
		t.Fatalf("a file that does not say: %d", s.PerLevel)
	}
	if err := SavePerLevel(path, 25); err != nil {
		t.Fatal(err)
	}
	if s := fits(t, path); s.PerLevel != 25 || s.Hint {
		t.Fatalf("chose 25, read %v", s)
	}
}
