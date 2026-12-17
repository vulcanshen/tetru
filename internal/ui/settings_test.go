package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vulcanshen/terminu-go/tdptest"

	"github.com/vulcanshen/tetru/internal/keys"
)

// checkOn and checkOff are a checkbox ticked and not (tdp checkbox).
const checkOn, checkOff = "\U000f0132", "\U000f0131"

// radioOn and radioOff are a radio's option chosen and not (tdp radio.2).
const radioOn, radioOff = "\U000f043e", "\U000f043d"

// toHint goes to the hint's row of Settings: over the five lines a level,
// the last rows.
func toHint(d *tdptest.Driver) {
	d.Press("G")
	for range len(keys.PerLevels) {
		d.Press("k")
	}
}

func TestScreensSwitchOnTRS(t *testing.T) {
	_, d := open(t, 60, 32)
	d.Press("R")
	if r := row(d, 2); !strings.Contains(r, "[1] RANK") || !d.Has("No scores yet") || !d.Has("Press [T] to play") {
		t.Fatalf("R did not show the empty rank: %q", r)
	}
	if !d.Has("Space:menu ?:help !:log q:quit") {
		t.Fatal("a screen of one panel has the panels in its footer")
	}
	d.Press("S")
	if r := row(d, 2); !strings.Contains(r, "[1] SETTINGS") || !d.Has("ROTATE LEFT") {
		t.Fatalf("S did not show the settings: %q", r)
	}
	d.Press("T")
	if r := row(d, 2); !strings.Contains(r, "[1] PLAYGROUND") {
		t.Fatalf("T did not go back to the game: %q", r)
	}
}

func TestInfoShowsTheKeys(t *testing.T) {
	_, d := open(t, 60, 32)
	for _, s := range []string{"h      move left", "l      move right", "j      down a row", "d      rotate left", "k      rotate right", "Enter  drop", "Space  menu", "Esc    pause"} {
		if !d.Has(s) {
			t.Fatalf("INFO has no %q", s)
		}
	}
}

func TestSettingsSetAKey(t *testing.T) {
	tt, d := open(t, 60, 32)
	d.Press("S")
	for _, s := range []string{"KEYS", "MOVE LEFT", "h", "DROP", "Enter", "PLAY", "HINT", "Enter:edit"} {
		if !d.Has(s) {
			t.Fatalf("the settings have no %q", s)
		}
	}
	// One panel, two groups, no header (user, 2026-11-13; tdp panel.12).
	if d.Has("ACTION") || d.Has("[2]") || !strings.Contains(row(d, 3), "KEYS") || !strings.Contains(row(d, 4), "  MOVE LEFT") {
		t.Fatal("the settings are not one panel of groups, the keys first, with no header")
	}
	d.Press("j")
	d.Press("j")
	d.Press("j")
	d.Press("Enter")
	if !d.Has("KEY: Rotate left") {
		t.Fatal("Enter on Rotate left opened no select of keys")
	}
	d.Press("g")
	d.Press("g")
	d.Press("Enter")
	if tt.keys[keys.RotateLeft] != "a" || !strings.Contains(row(d, 7), "a") {
		t.Fatalf("rotate left is %q", tt.keys[keys.RotateLeft])
	}
	if s, err := settingsIn(tt.cfg); err != nil || s.Keys[keys.RotateLeft] != "a" {
		t.Fatalf("not kept in the settings: %v %v", s, err)
	}
	d.Press("!")
	if !d.Has("Rotate left is now [a]") {
		t.Fatal("no App Log entry")
	}
	d.Press("Esc")
	d.Press("T")
	if !d.Has("a      rotate left") {
		t.Fatal("INFO did not follow the new key")
	}
	play(d)
	turnable(tt, d)
	d.Press("d")
	if tt.g.At.Turn != 0 {
		t.Fatal("d still turns")
	}
	// No one chooses the arrows: PgDn keeps turning left (tdp #14).
	d.Press("PgDn")
	if tt.g.At.Turn != 3 {
		t.Fatal("PgDn did not turn left")
	}
	d.Press("a")
	if tt.g.At.Turn != 2 {
		t.Fatal("a did not turn left")
	}
	if !strings.HasPrefix(row(d, 31), "Space:menu ?:help a|k:rotate Enter:drop") {
		t.Fatalf("footer %q", row(d, 31))
	}
}

// TestEnterAndTheMovesAreThePlayers: in an app's own mode Enter and the
// moves are the player's to set too (tdp v1.2.7 K11, K12, K11-25; tdp #14).
// Moved off, a move still moves and ← with it; a letter so freed and Enter
// can go to another action, a single g too; the turns and the drop stay in
// the footer at 60 columns (tdp K11-20).
func TestEnterAndTheMovesAreThePlayers(t *testing.T) {
	tt, d := open(t, 60, 32)
	d.Press("S")
	set := func(row int, key string) {
		t.Helper()
		d.Press("g")
		d.Press("g")
		for range row {
			d.Press("j")
		}
		d.Press("Enter")
		d.Press("g")
		d.Press("g")
		for _, c := range keys.Choices(keys.Actions[row]) {
			if c == key {
				break
			}
			d.Press("j")
		}
		d.Press("Enter")
	}
	set(5, "s") // Drop off Enter
	set(0, "a") // Move left off h
	set(4, "h") // Rotate right on the h so freed
	set(3, "Enter")
	set(2, "g") // Down a row on a single g: Gaming has no chord starting with g
	want := keys.Set{"a", "l", "g", "Enter", "h", "s"}
	if tt.keys != want {
		t.Fatalf("keys %v, not %v", tt.keys, want)
	}
	if s, err := settingsIn(tt.cfg); err != nil || s.Keys != want {
		t.Fatalf("not kept in the settings: %v %v", s, err)
	}
	d.Press("T")
	play(d)
	for tt.g.Cur == 1 { // an O does not turn
		d.Press("s")
	}
	if r := row(d, 31); !strings.HasPrefix(r, "Space:menu ?:help Enter|h:rotate s:drop") {
		t.Fatalf("footer %q", r)
	}
	// The arrows of the actions off their letters are written after the keys
	// in ?; the one on its letter is not (tdp K11, K11-25). The turns are two
	// rows there, | one way only (tdp M5).
	d.Press("?")
	if !d.Has("a|←") || !d.Has("g|↓") || d.Has("l|→") {
		t.Fatal("? does not write the arrow after a move off its letter, or writes one on it")
	}
	rowWith := func(key string) string {
		for _, r := range d.Screen() {
			if strings.Contains(r, " "+key+" ") {
				return r
			}
		}
		return ""
	}
	if r := rowWith("Enter|PgDn"); !strings.Contains(r, "rotate left") {
		t.Fatalf("? has no row Enter|PgDn rotate left: %q", r)
	}
	if r := rowWith("h|↑"); !strings.Contains(r, "rotate right") {
		t.Fatalf("? has no row h|↑ rotate right: %q", r)
	}
	d.Press("Esc")
	at := tt.g.At
	d.Press("a")
	d.Press("←")
	if tt.g.At.X != at.X-2 {
		t.Fatal("a and ← do not move left")
	}
	d.Press("g")
	d.Press("↓")
	if tt.g.At.Y != at.Y+2 {
		t.Fatal("g and ↓ do not move down a row")
	}
	d.Press("Enter")
	if tt.g.At.Turn != 3 {
		t.Fatal("Enter did not turn left")
	}
	d.Press("h")
	d.Press("↑")
	if tt.g.At.Turn != 1 {
		t.Fatal("h and ↑ did not turn right")
	}
	before := tt.g.Score
	d.Press("s")
	if tt.g.Score <= before {
		t.Fatal("s did not drop")
	}
}

func TestSettingsSwitchTheHint(t *testing.T) {
	tt, d := open(t, 60, 32)
	if !tt.hint {
		t.Fatal("the hint is off at first")
	}
	d.Press("S")
	if !d.Has("PLAY") || !d.Has("HINT") || !d.Has("where a drop lands") || !d.Has(checkOn) {
		t.Fatal("the settings have no hint switched on under the keys")
	}
	toHint(d)
	if !d.Has("Enter:toggle") {
		t.Fatal("the hint's switch has no Enter:toggle")
	}
	d.Press("Enter")
	if tt.hint || !d.Has(checkOff) {
		t.Fatal("Enter did not switch the hint off")
	}
	if s, err := settingsIn(tt.cfg); err != nil || s.Hint {
		t.Fatalf("the hint off is not kept in the settings: %v %v", s.Hint, err)
	}
	if again := NewTetru(); again.hint || again.hintF.Checked[0] {
		t.Fatal("the next start has the hint on")
	}
	d.Press("!")
	if !d.Has("The hint is now off") {
		t.Fatal("no App Log entry")
	}
	d.Press("Esc")
	d.Press("Enter")
	if s, err := settingsIn(tt.cfg); !tt.hint || err != nil || !s.Hint {
		t.Fatal("Enter did not switch the hint back on")
	}
	if s, err := settingsIn(tt.cfg); err != nil || s.Keys != keys.Default() {
		t.Fatalf("the keys are not as they were: %v %v", s, err)
	}
}

func TestSettingsHaveNoPauseRow(t *testing.T) {
	_, d := open(t, 60, 32)
	d.Press("S")
	if d.Has("PAUSE") {
		t.Fatal("a Pause row: Esc pauses, Space opens the menu")
	}
	toHint(d)
	d.Press("k") // Drop, the last key
	d.Press("Enter")
	if !d.Has("KEY: Drop") {
		t.Fatal("Drop is not the last row, or opened no select")
	}
}

func TestSettingsThatCantBeKept(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory can't be made read-only on Windows")
	}
	t.Setenv("TETRU__DATA", t.TempDir())
	dir := t.TempDir()
	os.Chmod(dir, 0o555) // read, but nothing written in it
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	t.Setenv("TETRU__CONFIG", dir)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	d.Press("S")
	d.Press("Enter")
	d.Press("g")
	d.Press("g")
	d.Press("Enter")
	if !d.Has("FAILED") || tt.keys[keys.Left] != "h" {
		t.Fatalf("a key that could not be kept: %q, no error", tt.keys[keys.Left])
	}
	d.Press("Esc")
	d.Press("Esc")
	toHint(d)
	d.Press("Enter")
	if !d.Has("SAVE THE HINT") || !tt.hint || !tt.hintF.Checked[0] {
		t.Fatal("a hint that could not be kept: switched off, or no error")
	}
	d.Press("Esc")
	d.Press("G") // every 25 lines
	d.Press("Enter")
	if !d.Has("SAVE THE LINES A LEVEL") || tt.per != 10 || tt.perF.Selected != 1 {
		t.Fatal("lines a level that could not be kept: chosen, or no error")
	}
}

func TestSettingsSetTheLinesALevel(t *testing.T) {
	// The lines to clear for the next level, ten at first, the player's
	// to set (user, 2026-11-14), five offered, drawn in place (tdp radio).
	tt, d := open(t, 60, 32)
	if tt.per != 10 {
		t.Fatalf("%d lines a level at first", tt.per)
	}
	play(d)
	d.Press("Esc") // paused, a game going
	d.Press("S")
	for _, n := range []string{"5", "15", "20", "25"} {
		if !d.Has(radioOff + " every " + n + " lines") {
			t.Fatalf("no every %s lines to choose", n)
		}
	}
	if !d.Has("LEVEL UP") || !d.Has(radioOn+" every 10 lines") {
		t.Fatal("the settings have no lines a level, ten chosen")
	}
	d.Press("G") // the last row: every 25 lines
	d.Press("Enter")
	if tt.per != 25 || !d.Has(radioOn+" every 25 lines") || !d.Has(radioOff+" every 10 lines") {
		t.Fatal("Enter did not choose 25 lines a level")
	}
	if s, err := settingsIn(tt.cfg); err != nil || s.PerLevel != 25 {
		t.Fatalf("25 lines a level not kept in the settings: %d %v", s.PerLevel, err)
	}
	if again := NewTetru(); again.per != 25 || again.perF.Selected != 4 {
		t.Fatal("the next start is not at 25 lines a level")
	}
	d.Press("!")
	if !d.Has("A level is now 25 lines, from the") {
		t.Fatal("no App Log entry")
	}
	d.Press("Esc")
	// The game going keeps the ten it began with; the next one has 25.
	if tt.g.PerLevel != 10 {
		t.Fatalf("the game going changed to %d lines a level", tt.g.PerLevel)
	}
	d.Press("T")
	d.Press("n")
	d.Press("Enter") // start: no points, nothing kept
	if !tt.playing() || tt.g.PerLevel != 25 {
		t.Fatalf("the new game goes up every %d lines", tt.g.PerLevel)
	}
}

// settingsIn is what the settings file at path holds; an error when it
// can't be read or has a value that does not fit.
func settingsIn(path string) (keys.Settings, error) {
	s, misfits, _, err := keys.Read(path)
	if err == nil && len(misfits) > 0 {
		err = fmt.Errorf("did not fit: %v", misfits)
	}
	return s, err
}

func TestBrokenSettingsAskToMoveAside(t *testing.T) {
	t.Setenv("TETRU__DATA", t.TempDir())
	dir := t.TempDir()
	t.Setenv("TETRU__CONFIG", dir)
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte("hint: true\nkeys: [\n"), 0o644)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	if !d.Has("MOVE ASIDE") || !d.Has("config.yaml.bak") {
		t.Fatal("broken settings did not ask to move them aside")
	}
	d.Press("Enter")
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("the broken file was not moved aside")
	}
	if tt.keys != keys.Default() || !tt.hint || tt.per != keys.DefaultPerLevel {
		t.Fatal("not the defaults after starting fresh")
	}
}

// A value tetru can't use is not the file broken (tdp E3-28): a copy kept,
// the value written again as its default (E3-29), a Warning toast and a
// WARN each (E3-30); a key tetru does not read stays, an INFO at every
// start (E3-38).
func TestSettingsThatDoNotFit(t *testing.T) {
	t.Setenv("TETRU__DATA", t.TempDir())
	dir := t.TempDir()
	t.Setenv("TETRU__CONFIG", dir)
	path := filepath.Join(dir, "config.yaml")
	body := "theme: dark\nkeys:\n  rotate_left: q\n  drop: f\nhint: maybe\nlines_per_level: 12\n"
	os.WriteFile(path, []byte(body), 0o644)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 120, 32)
	if d.Has("MOVE ASIDE") || !d.Has("3 values in config.yaml did not fit") || !d.Has("config.yaml.bak") {
		t.Fatalf("no Warning toast:\n%s", strings.Join(d.Screen(), "\n"))
	}
	if tt.keys[keys.RotateLeft] != "d" || tt.keys[keys.Drop] != "f" || !tt.hint || tt.per != keys.DefaultPerLevel {
		t.Fatalf("not the defaults for what did not fit: %v %v %d", tt.keys, tt.hint, tt.per)
	}
	if b, _ := os.ReadFile(path + ".bak"); string(b) != body {
		t.Fatalf("the copy is not the file as it was:\n%s", b)
	}
	if s, misfits, notRead, err := keys.Read(path); err != nil || len(misfits) > 0 || !slices.Equal(notRead, []string{"theme"}) || s.Keys[keys.Drop] != "f" {
		t.Fatalf("written again: %v %v %v %v", s, misfits, notRead, err)
	}
	d.Press("!")
	for _, w := range []string{`config.yaml: keys.rotate_left "q" did not fit; using "d"`, `config.yaml: hint "maybe" did not fit; using "true"`,
		`config.yaml: lines_per_level "12" did not fit; using "10"`, "Not read: theme in "} {
		if !d.Has(w) {
			t.Fatalf("the App Log has no %q:\n%s", w, strings.Join(d.Screen(), "\n"))
		}
	}
	// The next start: nothing more that does not fit; the key not read,
	// again.
	tt = NewTetru()
	d = tdptest.Start(t, tt.App, 120, 32)
	if d.Has("did not fit") {
		t.Fatal("said again at the next start")
	}
	d.Press("!")
	if !d.Has("Not read: theme in ") {
		t.Fatal("the key not read not said at the next start")
	}
}

// When the copy can't be made the file is left as it is, the defaults used
// this once: an Error toast, the WARNs logged (tdp E3-32).
func TestSettingsThatDoNotFitWithNoCopy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no Unix modes to keep the copy from being made")
	}
	t.Setenv("TETRU__DATA", t.TempDir())
	dir := t.TempDir()
	t.Setenv("TETRU__CONFIG", dir)
	path := filepath.Join(dir, "config.yaml")
	body := "hint: maybe\n"
	os.WriteFile(path, []byte(body), 0o644)
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		f.Close()
		t.Skip("the directory is still writable (run as root?)")
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 120, 32)
	if !d.Has("config.yaml.bak could not be made") || d.Has("defaults used") || !tt.hint {
		t.Fatalf("no Error toast:\n%s", strings.Join(d.Screen(), "\n"))
	}
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatalf("the file was written:\n%s", b)
	}
	d.Press("!")
	if !d.Has(`config.yaml: hint "maybe" did not fit; using "true"`) {
		t.Fatal("no WARN")
	}
}

func TestAKeyInUseIsRefused(t *testing.T) {
	tt, d := open(t, 60, 32)
	d.Press("S")
	d.Press("j")
	d.Press("j")
	d.Press("j") // Rotate left
	for _, c := range []struct{ key, why string }{
		{"k", "Rotate right's"}, // key wraps to the next line at 60 columns
	} {
		d.Press("Enter")
		d.Press("/")
		d.Type(c.key)
		d.Press("Enter")
		d.Press("Enter")
		if !d.Has("Can't use ["+c.key+"] for Rotate left") || !d.Has(c.why) || tt.keys[keys.RotateLeft] != "d" {
			t.Fatalf("%s for Rotate left: kept %q, no Warning", c.key, tt.keys[keys.RotateLeft])
		}
		if s, err := settingsIn(tt.cfg); err != nil || s.Keys[keys.RotateLeft] != "d" {
			t.Fatalf("a refused key was written: %v %v", s, err)
		}
		d.Advance(5 * time.Second) // the toast goes
	}
}

func TestSpaceIsATurnOrTheDropIfThePlayerChooses(t *testing.T) {
	// The player may put the drop, or a turn, on Space; by default Space
	// opens the menu (user, 2026-11-16; tdp v1.2.11 K11, K11-27). Chosen, a
	// Warning says what Space does now and that the menu is Esc first; the
	// Gaming mode has no Space menu then, Space:<the action> first in the
	// footer, where Space:menu was, Restart and Quit in it as ever.
	tt, d := open(t, 60, 32)
	d.Press("S")
	choose := func(row int, key string) {
		t.Helper()
		d.Press("g")
		d.Press("g")
		for range row {
			d.Press("j")
		}
		d.Press("Enter")
		d.Press("/")
		d.Type(key)
		d.Press("Enter")
		d.Press("Enter")
	}
	choose(5, "Space")
	if tt.keys[keys.Drop] != "Space" || !d.Has("[Space] is now Drop while you play") || !d.Has("For the menu, press [Esc] first") {
		t.Fatalf("Space for Drop: %q, or no Warning", tt.keys[keys.Drop])
	}
	if s, err := settingsIn(tt.cfg); err != nil || s.Keys[keys.Drop] != "Space" {
		t.Fatalf("not kept in the settings: %v %v", s, err)
	}
	d.Advance(5 * time.Second)
	// One key one thing: Space taken, a turn is refused it (tdp K11-14).
	choose(3, "Space")
	if tt.keys[keys.RotateLeft] != "d" || !d.Has("Can't use [Space] for Rotate left") {
		t.Fatalf("Space taken, given to Rotate left too: %q", tt.keys[keys.RotateLeft])
	}
	d.Advance(5 * time.Second)

	d.Press("T")
	if !d.Has("Space  drop") || d.Has("Space  menu") {
		t.Fatal("KEYS does not say Space drops, or still has the menu")
	}
	play(d)
	if r := strings.TrimSpace(row(d, 31)); r != "Space:drop ?:help d|k:rotate r:restart q:quit Esc:pause" {
		t.Fatalf("footer %q", r)
	}
	before := tt.g.Score
	d.Press("Space")
	if tt.g.Score-before < 2*10 || d.Has("GAMING MODE") {
		t.Fatal("Space did not drop the piece, or opened the menu")
	}
	d.Press("?")
	spaceRow := ""
	for _, r := range d.Screen() {
		if strings.Contains(r, "Space ") {
			spaceRow += r
		}
	}
	if !strings.Contains(spaceRow, "drop") || strings.Contains(spaceRow, "what you can do here") {
		t.Fatalf("? does not list Space among the mode's keys: %q", spaceRow)
	}
	d.Press("Esc") // ? closes
	d.Press("Esc") // the game pauses, out of the mode
	d.Press("Space")
	if !d.Has("[Enter] Resume") || !d.Has("[e]nd game") {
		t.Fatal("paused, Space did not open PLAYGROUND's Space menu")
	}
	d.Press("Esc")

	// A turn on Space, the drop on a letter and the other turn on Enter, the
	// widest the footer gets: at 60 columns it still holds every key but
	// the moves (tdp K11-27). The turns stay one pair (tdp M5).
	d.Press("S")
	choose(5, "x")
	choose(3, "Enter")
	choose(4, "Space")
	if tt.keys != (keys.Set{"h", "l", "j", "Enter", "Space", "x"}) || !d.Has("[Space] is now Rotate right while you play") {
		t.Fatalf("keys %v, or no Warning", tt.keys)
	}
	d.Advance(5 * time.Second)
	d.Press("T")
	d.Press("Enter") // resume
	if r := strings.TrimSpace(row(d, 31)); r != "Enter|Space:rotate ?:help x:drop r:restart q:quit Esc:pause" {
		t.Fatalf("footer %q", r)
	}
	for tt.g.Cur == 1 { // an O does not turn
		d.Press("x")
	}
	turn := tt.g.At.Turn
	d.Press("Space")
	if tt.g.At.Turn == turn || d.Has("GAMING MODE") {
		t.Fatal("Space did not turn the piece, or opened the menu")
	}
}
