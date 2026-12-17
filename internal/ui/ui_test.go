package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	terminu "github.com/vulcanshen/terminu-go"
	"github.com/vulcanshen/terminu-go/tdptest"

	"github.com/vulcanshen/tetru/internal/game"
	"github.com/vulcanshen/tetru/internal/keys"
	"github.com/vulcanshen/tetru/internal/scores"
	"github.com/vulcanshen/tetru/internal/state"
)

// newTetru is tetru keeping its scores in a directory of the test's own,
// every game the same.
func newTetru(t *testing.T) *Tetru {
	t.Helper()
	t.Setenv("TETRU__DATA", t.TempDir())
	t.Setenv("TETRU__CONFIG", t.TempDir())
	t.Setenv("TETRU__STATE", "")
	tt := NewTetru()
	tt.seed = func() uint64 { return 1 }
	return tt
}

// open is tetru on a w × h terminal.
func open(t *testing.T, w, h int) (*Tetru, *tdptest.Driver) {
	t.Helper()
	tt := newTetru(t)
	return tt, tdptest.Start(t, tt.App, w, h)
}

// play starts a game: Enter on PLAYGROUND.
func play(d *tdptest.Driver) { d.Press("Enter") }

// keepAs answers who played the game over: once the curtain is down, the
// name typed, Enter.
func keepAs(d *tdptest.Driver, name string) {
	d.Advance(game.Curtain)
	d.Type(name)
	d.Press("Enter")
}

// kept is what the scores' file holds.
func kept(t *testing.T) []scores.Score {
	t.Helper()
	all, misfits, err := scores.Read(scores.Path())
	if err != nil || misfits != nil {
		t.Fatal(misfits, err)
	}
	return all
}

// turnable drops pieces till the one falling is not the square, which
// has one turn.
func turnable(tt *Tetru, d *tdptest.Driver) {
	for tt.g.Cur == 1 {
		d.Press("Enter")
	}
}

// row is the screen's row i.
func row(d *tdptest.Driver, i int) string { return d.Screen()[i] }

// clearsAt is the screen row of the clears over the field, -1 for none.
func clearsAt(d *tdptest.Driver) int {
	for i, r := range d.Screen() {
		if strings.Contains(r, "┃ ▰▱▱▱ ") || strings.Contains(r, "┃▰▱▱▱ ") {
			return i
		}
	}
	return -1
}

// topOut drops pieces in the middle till the stack reaches the top.
func topOut(t *testing.T, tt *Tetru, d *tdptest.Driver) {
	t.Helper()
	for range 60 {
		if tt.g.Over {
			return
		}
		d.Press("Enter")
	}
	t.Fatal("the stack never reached the top")
}

// topOutBare fills the well but its left column and the piece falling, then
// drops the piece where it is: it falls no row, so no points, and the next
// has no room.
func topOutBare(t *testing.T, tt *Tetru, d *tdptest.Driver) {
	t.Helper()
	g := tt.g
	piece := map[[2]int]bool{}
	for _, b := range g.Blocks() {
		piece[b] = true
	}
	for y := range game.Rows {
		for x := 1; x < game.Cols; x++ {
			if !piece[[2]int{x, y}] {
				g.Put(x, y, 1)
			}
		}
	}
	d.Press("Enter")
	if !g.Over || g.Score != 0 {
		t.Fatalf("not over with no points: over %v, %d points", g.Over, g.Score)
	}
}

// widest is the most pixels on a row of the screen.
func widest(d *tdptest.Driver) int {
	most := 0
	for _, r := range d.Screen() {
		most = max(most, strings.Count(r, pixelGlyph))
	}
	return most
}

func TestTetruScreen(t *testing.T) {
	tdptest.EachIconWidth(t, func(t *testing.T) {
		_, d := open(t, 60, 32)
		if r := row(d, 0); !strings.Contains(r, "[T]ETRU") || !strings.Contains(r, "[R]ANK") || !strings.Contains(r, "[S]ETTINGS") {
			t.Fatalf("chips %q", r)
		}
		// PLAYGROUND, focused, and at its right the signs, a thin frame each
		// with no [N] (tdp panel.17).
		if r := row(d, 2); !strings.HasPrefix(r, "┏") || !strings.Contains(r, "[1] PLAYGROUND") || !strings.Contains(r, "┓┌") || !strings.Contains(r, "NEXT") || !strings.HasSuffix(r, "┐") {
			t.Fatalf("not PLAYGROUND with NEXT at its right: %q", r)
		}
		// One sign of the pieces to come, the next alone (user, 2026-11-16).
		if d.Has("NEXT 1") || d.Has("NEXT 2") || !d.Has("INFO") || !d.Has("KEYS") || d.Has("[2]") || d.Has("[3]") || d.Has("[4]") {
			t.Fatal("a sign for each piece to come, no INFO or KEYS, or a sign numbered")
		}
		// The clears on PLAYGROUND's first row, a cell in (user, 2026-12-17).
		if r := row(d, clearsAt(d)); !strings.HasPrefix(r, "┃ ▰▱▱▱ 0   ▰▰▱▱ 0   ▰▰▰▱ 0   ▰▰▰▰ 0 ") {
			t.Fatalf("the clears are not over the field: %q", r)
		}
		// The signs as wide however wide the screen (user, 2026-11-12).
		for _, w := range []int{60, 77, 150} {
			if r := screenLayout(w, 29); r[0].W != w-sideW || r[1].W != sideW || r[3].Y+r[3].H != 29 {
				t.Fatalf("%d wide: %v", w, r)
			}
		}
		if !d.Has("Enter:play") {
			t.Fatal("PLAYGROUND's hint has no Enter:play")
		}
	})
}

// The line at PLAYGROUND's right moves on its < and >, kept in the state
// file for that width, and back on = (tdp screen.9).
func TestTheLineIsKept(t *testing.T) {
	_, d := open(t, 80, 32)
	path := state.Path()
	col := func(r string) int { before, _, _ := strings.Cut(r, "┓"); return terminu.Width(before) }
	signsAt := func() int { return col(row(d, 2)) }
	at := signsAt()
	d.Press("<")
	if signsAt() != at-2 {
		t.Fatalf("< moved the line from %d to %d", at, signsAt())
	}
	if l, _, _, err := state.Read(path); err != nil || len(l["Tetru"].Widths[80]) != 1 {
		t.Fatalf("not kept: %v %v", l, err)
	}
	// At 60 columns PLAYGROUND and the signs are at their least.
	d.Resize(60, 32)
	d.Press(">")
	if !d.Has("NEXT is at its minimum width") {
		t.Fatal("> at 60 columns said nothing")
	}
	tt2 := NewTetru()
	d2 := tdptest.Start(t, tt2.App, 80, 32)
	if col(row(d2, 2)) != at-2 {
		t.Fatal("the line not where it was left at the next start")
	}
	d2.Press("=")
	if col(row(d2, 2)) != at {
		t.Fatal("= did not put the line back")
	}
	if l, _, _, _ := state.Read(path); l != nil {
		t.Fatalf("still kept after =: %v", l)
	}
}

// A state file that can't be read asks to be moved aside; lines tetru
// can't read are kept in a copy and taken out (tdp E3).
func TestBrokenState(t *testing.T) {
	t.Setenv("TETRU__DATA", t.TempDir())
	t.Setenv("TETRU__CONFIG", t.TempDir())
	dir := t.TempDir()
	t.Setenv("TETRU__STATE", dir)
	path := filepath.Join(dir, "state.yaml")
	os.WriteFile(path, []byte("lines: [\n"), 0o644)
	d := tdptest.Start(t, NewTetru().App, 80, 32)
	if !d.Has("MOVE ASIDE") || !d.Has("state.yaml.bak") {
		t.Fatal("a broken state file did not ask to move it aside")
	}
	d.Press("Enter")
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("not moved aside")
	}
	os.WriteFile(path, []byte("lines: wide\ntheme: dark\n"), 0o644)
	d = tdptest.Start(t, NewTetru().App, 120, 32)
	if d.Has("MOVE ASIDE") || !d.Has("1 entry in state.yaml did not fit") {
		t.Fatalf("no Warning toast:\n%s", strings.Join(d.Screen(), "\n"))
	}
	if b, _ := os.ReadFile(path); string(b) != "theme: dark\n" {
		t.Fatalf("written again:\n%s", b)
	}
	d.Press("!")
	if !d.Has("Not read: theme in ") {
		t.Fatal("the key not read not said")
	}
}

func TestTheSignsAreNeverFocused(t *testing.T) {
	_, d := open(t, 77, 32)
	if d.Has("Tab|1–4:panels") || d.Has("Tab:") {
		t.Fatal("the footer has keys to other panels")
	}
	for _, k := range []string{"Tab", "2", "3", "4"} {
		d.Press(k)
		if r := row(d, 2); !strings.HasPrefix(r, "┏") || !strings.Contains(r, "[1] PLAYGROUND") {
			t.Fatalf("%s took the focus off PLAYGROUND: %q", k, r)
		}
	}
}

func TestNarrowDrawsPlaygroundAlone(t *testing.T) {
	_, d := open(t, 50, 32)
	if d.Has("NEXT") || d.Has("INFO") || !d.Has("[1] PLAYGROUND") {
		t.Fatal("narrow, the signs are drawn")
	}
	// The clears, then the level, the rows and the score, over the field
	// (user, 2026-12-17: on a line, never hidden).
	at := -1
	for i, r := range d.Screen() {
		if strings.Contains(r, "┃ ▰▱▱▱ 0   ▰▰▱▱ 0   ▰▰▰▱ 0   ▰▰▰▰ 0 ") {
			at = i
		}
	}
	if at < 0 || !strings.Contains(row(d, at+1), "┃ Level: 1   Lines: 0    Score: 0 ") {
		t.Fatalf("narrow, the clears and the stats are not over the field:\n%s", strings.Join(d.Screen(), "\n"))
	}
	if got := widest(d); got != fieldW+boxW {
		t.Fatalf("narrow, PLAYGROUND draws %d pixels a row, not the field and the box", got)
	}
}

// The least size is 29 rows: the clears out of INFO, the well 22 rows
// (user, 2026-12-17: a MacBook's terminal 29 rows under tmux was too low).
func TestLeastSizeIsTheGameAlone(t *testing.T) {
	if minW != 42 || minH != 29 {
		t.Fatalf("the least size %d×%d, not 42×29", minW, minH)
	}
	_, d := open(t, minW, minH)
	if d.Has("needs a terminal") {
		t.Fatalf("%d×%d is under the least size", minW, minH)
	}
	if r := row(d, minH-2); !strings.HasPrefix(r, "┗") {
		t.Fatalf("PLAYGROUND's frame is not right over the footer: %q", r)
	}
	if got := strings.Count(strings.Join(d.Screen(), ""), pixelGlyph); got != fieldW*sceneH+boxW*boxH {
		t.Fatalf("narrow, at the least size, %d pixels, not all of the field and the box", got)
	}
	d.Resize(minW-1, minH)
	if !d.Has("needs a terminal of at least 42×29") {
		t.Fatal("no size message under the least size")
	}
	d.Resize(narrowBelow, minH)
	if !d.Has("Esc    pause") || !d.Has("Score: 0") || strings.Count(strings.Join(d.Screen(), ""), pixelGlyph) != fieldW*sceneH+boxW*boxH {
		t.Fatal("wide, at the least height, a sign or the field is cut")
	}
}

func TestPictureGrowsTwiceOnALargeTerminal(t *testing.T) {
	_, d := open(t, 150, 51)
	if r := screenLayout(150, 48); scale(r[0].W-2, r[0].H-2) != 2 || r[1].W != 2*2*boxW+2 || widest(d) != 2*(fieldW+boxW) {
		t.Fatalf("150×51: the signs %d wide, %d pixels a row", r[1].W, widest(d))
	}
	at := func(s string) int {
		for i, r := range d.Screen() {
			if strings.Contains(r, s) {
				return i
			}
		}
		return -1
	}
	if got := at("INFO") - at("NEXT"); got != 2*boxH+2 {
		t.Fatalf("NEXT is %d high, not twice", got)
	}
	d.Resize(150, 50)
	if strings.Count(strings.Join(d.Screen(), ""), pixelGlyph) != fieldW*sceneH+boxW*boxH {
		t.Fatal("150×50, too low for twice: the pixels not each drawn once")
	}
}

func TestStatsInInfo(t *testing.T) {
	tt, d := open(t, 60, 32)
	for _, s := range []string{"Level: 1", "Lines: 0", "Score: 0"} {
		if !d.Has(s) {
			t.Fatalf("INFO has no %q", s)
		}
	}
	for i, r := range d.Screen() {
		if strings.Contains(r, "Level") && i < 3 {
			t.Fatal("the level is still at the top")
		}
	}
	play(d)
	d.Press("Enter")
	if !d.Has("Score: " + comma(tt.g.Score)) {
		t.Fatal("INFO does not follow the score")
	}
	if comma(1234567) != "1,234,567" || comma(12) != "12" {
		t.Fatal("comma")
	}
}

// The clears are a row over the field, an icon and a count each; INFO has
// the level, the rows and the score, a line each, at 60 × 32 with KEYS
// whole under it (user, 2026-12-17: the clears out of INFO, ▰ and ▱ in
// place of Single, Double, Triple, Quad).
func TestTheClearsOverTheField(t *testing.T) {
	tt, d := open(t, 60, 32)
	want := []string{"│ Level: 1 ", "│ Lines: 0 ", "│ Score: 0 ", "└"}
	at := -1
	for i, r := range d.Screen() {
		if strings.Contains(r, want[0]) {
			at = i
		}
	}
	for i, s := range want {
		if at < 0 || !strings.Contains(row(d, at+i), s) {
			t.Fatalf("INFO's line %d is not %q", i+1, s)
		}
	}
	if d.Has("Single") || !d.Has("Esc    pause") || !d.Has("Space  menu") {
		t.Fatal("the clears' names still in INFO, or KEYS cut at 60 × 32")
	}
	play(d)
	clearOf(t, tt, 2)
	d.Advance(game.ClearTime(2))
	if !d.Has("Lines: 2") || !strings.HasPrefix(row(d, clearsAt(d)), "┃ ▰▱▱▱ 0   ▰▰▱▱ 1   ▰▰▰▱ 0   ▰▰▰▰ 0 ") {
		t.Fatalf("the clears not followed: %q", row(d, clearsAt(d)))
	}
	// The counts but the last a fixed width: an icon stays where it is as
	// the count before it grows (tdp L2).
	col := func(s string) int { r, _, _ := strings.Cut(row(d, clearsAt(d)), s); return terminu.Width(r) }
	before := col("▰▰▰▰")
	tt.g.Clears = [4]int{12, 3, 100, 4}
	d.Advance(frame)
	if !strings.HasPrefix(row(d, clearsAt(d)), "┃ ▰▱▱▱ 12  ▰▰▱▱ 3   ▰▰▰▱ 100 ▰▰▰▰ 4 ") || col("▰▰▰▰") != before {
		t.Fatalf("each clear's count not in its place: %q", row(d, clearsAt(d)))
	}
	// Three figures each fit at 60 columns, the cell before the first
	// given up.
	tt.g.Clears = [4]int{123, 456, 789, 100}
	d.Advance(frame)
	if r := row(d, clearsAt(d)); !strings.HasPrefix(r, "┃▰▱▱▱ 123 ▰▰▱▱ 456 ▰▰▰▱ 789 ▰▰▰▰ 100┃") {
		t.Fatalf("three figures each cut at 60 columns: %q", r)
	}
}

func TestPictureIsLockus(t *testing.T) {
	// One box, 6 wide, 4 high, the next piece alone in it (user,
	// 2026-11-16: one piece to come seen; 2026-11-11: 4 × 6).
	if boxW != 6 || boxH != 4 || game.Queue != 1 {
		t.Fatalf("the box is %d wide and %d high, %d pieces to come, not 6 and 4, one", boxW, boxH, game.Queue)
	}
	s := picture(nil, true)
	if s.px[0][0] != inkGround || s.px[sceneH-1][fieldW-1] != inkGround || s.px[0][fieldW] != inkNone {
		t.Fatal("the field is not the ground alone, unframed")
	}
	if s.px[0][queueX] != inkGround || s.px[boxH-1][sceneW-1] != inkGround || s.px[boxH][queueX] != inkNone {
		t.Fatal("the box is not the ground alone, unframed")
	}
	for _, seed := range []uint64{1, 2, 3, 4, 5, 6, 7} {
		g := game.New(seed, 10)
		s = picture(g, true)
		n := 0
		for y := range boxH {
			for x := queueX; x < sceneW; x++ {
				switch s.px[y][x] {
				case inkPiece + uint8(g.Next[0]):
					n++
				case inkGround:
				default:
					t.Fatalf("seed %d: the box has more than the next piece", seed)
				}
			}
		}
		if n != 4 {
			t.Fatalf("seed %d: the box shows %d blocks of the next piece, not its 4", seed, n)
		}
	}
	g := game.New(1, 10)
	s = picture(g, true)
	for _, b := range g.Blocks() {
		if s.px[b[1]][b[0]] != inkPiece+uint8(g.Cur) {
			t.Fatal("the falling piece is not drawn")
		}
	}
}

func TestPlay(t *testing.T) {
	tdptest.EachIconWidth(t, func(t *testing.T) {
		tt, d := open(t, 60, 32)
		play(d)
		turnable(tt, d)
		score := tt.g.Score
		if !tt.playing() || !strings.Contains(row(d, 2), "Gaming") {
			t.Fatal("not in the Gaming mode")
		}
		// 60 columns leave q:quit, a core key, out of the footer.
		if r := row(d, 31); !strings.HasPrefix(r, "Space:menu ?:help d|k:rotate Enter:drop r:restart Esc:pause") {
			t.Fatalf("footer %q", r)
		}
		// In the mode PLAYGROUND's border hints the mode's keys, not its own
		// Enter:play (tdp K11, panel.1).
		if r := row(d, 30); strings.Contains(r, "Enter:play") || !strings.Contains(r, "d|k:rotate Enter:drop r:restart") {
			t.Fatalf("PLAYGROUND's hint in the Gaming mode %q", r)
		}
		at := tt.g.At
		d.Press("h")
		d.Press("←")
		if tt.g.At.X != at.X-2 {
			t.Fatal("h and ← do not move left")
		}
		d.Press("l")
		d.Press("→")
		if tt.g.At.X != at.X {
			t.Fatal("l and → do not move right")
		}
		d.Press("j")
		d.Press("↓")
		if tt.g.At.Y != at.Y+2 || tt.g.Score != score+2 {
			t.Fatal("j and ↓ do not move down a row")
		}
		d.Press("e")
		if tt.g.At.Y != at.Y+2 || tt.g.At.Turn != at.Turn {
			t.Fatal("e did something")
		}
		d.Press("k")
		if tt.g.At.Turn != 1 {
			t.Fatal("k did not turn clockwise")
		}
		d.Press("d")
		if tt.g.At.Turn != 0 {
			t.Fatal("d did not turn back")
		}
		d.Press("PgDn")
		if tt.g.At.Turn != 3 || tt.g.At.Y != at.Y+2 {
			t.Fatal("PgDn did not turn left as d does (tdp K12)")
		}
		d.Press("↑")
		if tt.g.At.Turn != 0 || tt.g.At.Y != at.Y+2 {
			t.Fatal("↑ did not turn right as k does (tdp K12)")
		}
		before := tt.g.Score
		d.Press("i")
		if tt.g.Score != before || tt.g.At.Turn != 0 {
			t.Fatal("i did something")
		}
		d.Press("Enter")
		if tt.g.Score-before < 2*10 {
			t.Fatal("Enter did not drop the piece")
		}
	})
}

func TestTheGameFalls(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	y := tt.g.At.Y
	d.Advance(game.Interval(1) + frame)
	if tt.g.At.Y != y+1 {
		t.Fatalf("a second on, the piece is at %d, from %d", tt.g.At.Y, y)
	}
}

func TestTheGameStopsUnderAPopup(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("Space")
	for _, s := range []string{"GAMING MODE", "[r]estart", "[q]uit"} {
		if !d.Has(s) {
			t.Fatalf("the Gaming mode's Space menu has no %q", s)
		}
	}
	// INFO beside it has the keys, "move left" among them, in lower case.
	for _, s := range []string{"ITEM OPERATION", "Rotate left", "Rotate right", "[Enter]", "[Esc] Pause"} {
		if d.Has(s) {
			t.Fatalf("the Gaming mode's Space menu has %q, not Restart and Save alone", s)
		}
	}
	y := tt.g.At.Y
	d.Advance(3 * time.Second)
	if tt.g.At.Y != y {
		t.Fatal("the game went on under the Space menu")
	}
	d.Press("Esc")
	d.Advance(game.Interval(1) + frame)
	if tt.g.At.Y == y || !tt.playing() {
		t.Fatal("the game did not go on as the menu closed")
	}
	y = tt.g.At.Y
	d.Press("?")
	d.Advance(3 * time.Second)
	if tt.g.At.Y != y {
		t.Fatal("the game went on under the key reference")
	}
}

func TestTheGamingFooterHasTheTurnsAndTheDrop(t *testing.T) {
	_, d := open(t, 100, 32)
	play(d)
	// The moves are moving, not in it, as Drag's j|k; the drop is in it, as
	// Drag's Enter:drop (tdp screen.2); the two turns one pair (tdp M5).
	if r := row(d, 31); !strings.Contains(r, "d|k:rotate Enter:drop") || strings.Contains(r, "move") || !strings.HasSuffix(strings.TrimSpace(r), "Esc:pause") {
		t.Fatalf("the Gaming footer: %q", r)
	}
}

func TestSpaceMenuRunsRestartAndTheKeysAreInHelp(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("?")
	for _, s := range []string{"move left", "move right", "down a row", "d         rotate left", "k         rotate right", "drop", "restart", "quit"} {
		if !d.Has(s) {
			t.Fatalf("the Gaming mode's ? has no %q", s)
		}
	}
	d.Press("Esc")
	g := tt.g
	d.Press("Space")
	d.Press("Enter") // the first row: Restart
	if !d.Has("NEW GAME") {
		t.Fatal("the menu's Restart with no points did not ask first")
	}
	// Esc on it goes back to the game (user, 2026-11-13: that is as it
	// should be), the mode's menu closed as it ran Restart (tgo ModeKey).
	d.Press("Esc")
	if d.Has("NEW GAME") || d.Has("GAMING MODE") || tt.g != g || !tt.playing() {
		t.Fatal("Esc on Restart's confirm did not go back to the game")
	}
	d.Press("Space")
	d.Press("Enter")
	d.Press("Enter") // with no points, the confirm
	if tt.g == g || !tt.playing() {
		t.Fatal("the menu's Restart did not start over")
	}
}

func TestNewAndEndGameFromTheMenuCloseIt(t *testing.T) {
	// Run from the Space menu paused, New game and End game leave no menu
	// over what they did (user, 2026-11-13: it stayed, Resume in it, a new
	// game going under); Esc on what they ask goes back to the menu (tdp F4).
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("Esc")
	d.Press("Space")
	d.Press("n") // no points: the confirm
	if !d.Has("NEW GAME") || !d.Has("Start a new game?") {
		t.Fatal("the menu's New game with no points did not ask first")
	}
	d.Press("Esc")
	if d.Has("NEW GAME") || !d.Has("PANEL OPERATION") || !tt.paused() {
		t.Fatal("Esc on New game's confirm did not go back to the menu")
	}
	g := tt.g
	d.Press("n")
	d.Press("Enter")
	if tt.g == g || !tt.playing() || d.Has("PANEL OPERATION") || tt.App.Covered() {
		t.Fatal("the menu's New game, its confirm taken, left the menu open, or no new game")
	}

	d.Press("j") // a point: worth keeping, its name asked
	d.Press("Esc")
	d.Press("Space")
	d.Press("n")
	if !d.Has("who played?") {
		t.Fatal("the menu's New game with points did not ask who played")
	}
	d.Press("Esc")
	if !d.Has("PANEL OPERATION") {
		t.Fatal("Esc on the name did not go back to the menu")
	}
	g = tt.g
	d.Press("n")
	d.Press("Enter")
	if tt.g == g || !tt.playing() || d.Has("PANEL OPERATION") || tt.App.Covered() || len(kept(t)) != 1 {
		t.Fatal("the menu's New game, the name kept, left the menu open, or no new game")
	}

	d.Press("Esc")
	d.Press("Space")
	d.Press("e") // no points
	d.Press("Enter")
	if !tt.g.Over || d.Has("PANEL OPERATION") || tt.App.Covered() {
		t.Fatal("the menu's End game, its confirm taken, left the menu open, or did not end")
	}
}

func TestEscPausesEnterResumes(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	// Esc leaves the Gaming mode, that is all: paused, PLAYGROUND as it is
	// out of the mode, no popup (user, 2026-11-13).
	d.Press("Esc")
	if tt.playing() || !tt.paused() || strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("Esc did not pause")
	}
	if tt.App.Covered() || d.Has("RESUME") || d.Has("Go on with the game?") || !d.Has("Enter:resume") {
		t.Fatal("a popup over the pause, or no Enter:resume")
	}
	y := tt.g.At.Y
	d.Advance(3 * time.Second)
	if tt.g.At.Y != y {
		t.Fatal("the game went on paused")
	}
	d.Press("Space")
	if !d.Has("[Enter] Resume") || !d.Has("[n]ew game") || !d.Has("[e]nd game") {
		t.Fatal("the Space menu paused is not Resume, New game and End game")
	}
	d.Press("Esc")
	d.Press("Enter")
	if !tt.playing() {
		t.Fatal("Enter on PLAYGROUND did not resume")
	}
}

func TestTabInPlayDoesNothing(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	// PLAYGROUND is the screen's one panel: Tab and the digits do nothing
	// out of the mode, so nothing in it, and say nothing (tdp K11-5).
	for _, k := range []string{"Tab", "1", "2"} {
		d.Press(k)
		if !tt.playing() || d.Has("Press [Esc]") {
			t.Fatalf("%s in the Gaming mode left it, or said something", k)
		}
	}
}

func TestNameIsAskedAsTheGameEnds(t *testing.T) {
	tt, d := open(t, 60, 32)
	d.Press("Enter")
	if !tt.playing() || d.Has("NAME") {
		t.Fatal("Enter did not go straight into a game")
	}
	topOut(t, tt, d)
	if len(kept(t)) != 0 || d.Has("KEEP SCORE") {
		t.Fatal("kept, or asked, before the curtain came down")
	}
	// Still the game, in its mode, as the curtain comes down (user,
	// 2026-11-12); Restart does nothing till it is kept.
	if !strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("the game over left the Gaming mode at once")
	}
	g := tt.g
	d.Press("Enter")
	d.Press("n")
	d.Press("r")
	if tt.g != g || d.Has("Enter:play") {
		t.Fatal("a new game while the last waits to be kept")
	}
	d.Advance(game.Curtain)
	if !strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("the Gaming mode left before the end was answered")
	}
	if !d.Has("KEEP SCORE") || !d.Has("Game over, "+comma(g.Score)+" points: who played?") || !d.Has("ANON") || !d.Has("Enter:keep") || !d.Has("Esc:cancel") {
		t.Fatal("no name asked once the curtain is down")
	}
	// Kept as the game ends, for ANON; the name only goes on it (tdp #10).
	if all := kept(t); len(all) != 1 || all[0].Name != "ANON" || all[0].Score != g.Score {
		t.Fatalf("the score is not kept for ANON as the name is asked: %+v", all)
	}
	d.Press("Enter")
	if all := kept(t); len(all) != 1 || all[0].Name != "ANON" || all[0].Score != g.Score {
		t.Fatalf("Enter on the name offered kept %+v", all)
	}
	if !d.Has("Enter:play") || strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("Enter does not play once the game is kept, or the Gaming mode is not left")
	}
	d.Press("Enter")
	if !tt.playing() || tt.g == g {
		t.Fatal("Enter did not start the next game")
	}
}

func TestNameTypedIsKept(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	topOut(t, tt, d)
	keepAs(d, "  amy  ")
	if all := kept(t); len(all) != 1 || all[0].Name != "amy" {
		t.Fatalf("kept %+v, not the name trimmed", all)
	}
}

func TestEscOnTheNameKeepsAnon(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	topOut(t, tt, d)
	d.Advance(game.Curtain)
	d.Press("Esc")
	if all := kept(t); len(all) != 1 || all[0].Name != "ANON" {
		t.Fatalf("Esc on the name kept %+v", all)
	}
	// A layer at a time (tdp K4): the popup closed, still in the mode, its
	// keys to play disabled; a second Esc leaves it.
	if d.Has("KEEP SCORE") || !strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("Esc on the name did not just close it, still in the Gaming mode")
	}
	for _, k := range tt.play.Keys[:5] { // the moves, the turns, the drop
		if k.Disabled == nil || !k.Disabled() {
			t.Fatalf("%s works with the game over", k.Desc)
		}
	}
	d.Press("Esc")
	if strings.Contains(row(d, 2), "Gaming") || !d.Has("Enter:play") {
		t.Fatal("a second Esc did not leave the Gaming mode")
	}
}

func TestNameWithTrickyCharacters(t *testing.T) {
	for _, name := range tdptest.Tricky {
		if strings.TrimSpace(name) == "" || strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }) {
			continue // control characters are held back on Enter (tdp input.8)
		}
		_, d := open(t, 60, 32)
		d.Note("name " + name)
		play(d)
		d.Press("j")
		d.Press("Esc") // paused
		d.Press("e")
		d.Paste(name)
		d.Press("Enter")
		want := []rune(name) // a paste is cut at the most a name has
		if all := kept(t); len(all) != 1 || all[0].Name != strings.TrimSpace(string(want[:min(len(want), nameLen)])) {
			t.Fatalf("name %q kept as %+v", name, all)
		}
	}
}

func TestTopOutKeepsTheScore(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	topOut(t, tt, d)
	if tt.playing() {
		t.Fatal("still in the Gaming mode after the end")
	}
	if !d.Has("Score: " + comma(tt.g.Score)) {
		t.Fatal("PLAYGROUND lost the last game's score")
	}
	d.Advance(game.Curtain / 2)
	if tt.g.Ended() || d.Has("KEEP SCORE") {
		t.Fatal("the end was said before the curtain came down")
	}
	d.Advance(game.Curtain)
	if !tt.g.Ended() || !d.Has("KEEP SCORE") {
		t.Fatal("no popup once the curtain is down")
	}
	s := picture(tt.g, tt.hint)
	for y := range sceneH {
		for x := range fieldW {
			if p := s.px[y][x]; p != inkGround && p != inkFrame {
				t.Fatalf("pixel %d,%d is neither the ground nor the grey stack: the end is drawn in the game", x, y)
			}
		}
	}
	d.Type("vulcan")
	d.Press("Enter")
	all := kept(t)
	if len(all) != 1 || all[0].Name != "vulcan" || all[0].Score != tt.g.Score || all[0].Score == 0 {
		t.Fatalf("kept %+v", all)
	}
	if r, ok := tt.list.Current(); !ok || r.Cells[0] != "1" || r.Cells[1] != "vulcan" {
		t.Fatal("the cursor is not on the new score")
	}
}

func TestTopOutWithNoPoints(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	g := tt.g
	topOutBare(t, tt, d)
	d.Advance(game.Curtain / 2)
	if d.Has("Play again?") {
		t.Fatal("the end was said before the curtain came down")
	}
	d.Advance(game.Curtain)
	if !d.Has("PLAY") || !d.Has("Play again?") || !d.Has("Game over: no points, so nothing is kept.") || !d.Has("Enter:play") || d.Has("who played") {
		t.Fatal("no popup saying the game is over with nothing kept")
	}
	if !strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("the Gaming mode left before Play again? was answered")
	}
	d.Press("Esc")
	if d.Has("Play again?") || len(kept(t)) != 0 || !strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("Esc on the popup did more than close it (tdp K4: a layer at a time)")
	}
	d.Press("Esc")
	if !d.Has("Enter:play") || strings.Contains(row(d, 2), "Gaming") {
		t.Fatal("a second Esc did not leave the Gaming mode for PLAYGROUND to play from")
	}
	topOutAgain := func() {
		play(d)
		g = tt.g
		topOutBare(t, tt, d)
		d.Advance(game.Curtain)
	}
	topOutAgain()
	d.Press("Enter")
	if !tt.playing() || tt.g == g {
		t.Fatal("Enter on the popup did not start the next game")
	}
}

func TestScoresBestFirst(t *testing.T) {
	t.Setenv("TETRU__DATA", t.TempDir())
	t.Setenv("TETRU__CONFIG", t.TempDir())
	at := time.Date(2026, 11, 11, 9, 0, 0, 0, time.Local)
	scores.Save(scores.Path(), []scores.Score{
		{Time: at, Name: "amy", Score: 300},
		{Time: at.Add(time.Hour), Name: "bob", Score: 9800},
		{Time: at.Add(2 * time.Hour), Name: "cat", Score: 300},
	})
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 100, 32)
	d.Press("R")
	r := d.Screen()
	if !strings.Contains(r[2], "[1] RANK") || !strings.Contains(r[4], "bob") || !strings.Contains(r[4], "9,800") || !strings.Contains(r[5], "amy") || !strings.Contains(r[6], "cat") {
		t.Fatalf("not best first, the earlier of two the same first:\n%s", strings.Join(r[2:7], "\n"))
	}
	if !strings.Contains(r[3], "TIME") || !strings.Contains(r[4], "2026-11-11 10:00") {
		t.Fatal("no time column at 100 columns")
	}
}

func TestNoPointsNotKept(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("Esc") // paused
	// Asked every time, as a game worth keeping is (tdp F6).
	d.Press("e")
	if tt.g.Over || !d.Has("END GAME") || !d.Has("This game ends, not kept: no points.") || !d.Has("End this game?") || !d.Has("Enter:end") {
		t.Fatal("End game with no points did not ask first")
	}
	d.Press("Esc")
	if tt.g.Over || d.Has("END GAME") {
		t.Fatal("Esc on End game's confirm ended the game")
	}
	d.Press("e")
	d.Press("Enter")
	if !tt.g.Over || len(kept(t)) != 0 || d.Has("nothing is kept") {
		t.Fatal("a game with no points was kept, did not end, or said so after")
	}
	d.Advance(game.Curtain)
	if d.Has("KEEP SCORE") || !d.Has("Enter:play") {
		t.Fatal("a game with no points asked who played")
	}
	play(d)
	d.Press("q")
	if !d.Quit() || len(kept(t)) != 0 {
		t.Fatal("q with a game of no points going did not leave, or kept it in the rank")
	}
}

func TestEndGameAsksAndKeeps(t *testing.T) {
	tt, d := open(t, 60, 32)
	if a := tt.gameP.Actions[2]; a.Key != "e" || !a.Disabled() {
		t.Fatal("End game is not disabled with no game")
	}
	play(d)
	d.Press("j")
	d.Press("Esc") // paused
	d.Press("e")
	if !d.Has("END GAME") || !d.Has("1 points: who played?") || !d.Has("Enter:end") {
		t.Fatal("End game did not ask who played, saying the points")
	}
	d.Press("Esc")
	if tt.g.Over || len(kept(t)) != 0 {
		t.Fatal("Esc on the name ended the game")
	}
	d.Press("e")
	d.Type("amy")
	d.Press("Enter")
	if all := kept(t); !tt.g.Over || len(all) != 1 || all[0].Name != "amy" {
		t.Fatalf("End game kept %+v", all)
	}
	d.Advance(game.Curtain)
	if d.Has("KEEP SCORE") {
		t.Fatal("asked again as the curtain came down")
	}
}

func TestNewGameAsksWhoPlayed(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("j")
	d.Press("Esc") // paused
	d.Press("n")
	if !d.Has("NEW GAME") || !d.Has("Enter:start") {
		t.Fatal("New game did not ask who played the game going")
	}
	d.Press("Enter")
	if all := kept(t); len(all) != 1 || all[0].Name != "ANON" {
		t.Fatalf("New game kept %+v", all)
	}
	if !tt.playing() || tt.g.Score != 0 {
		t.Fatal("no new game")
	}
}

// stashed is whether there is a game saved in the data directory.
func stashed() bool {
	_, err := os.Stat(filepath.Join(os.Getenv("TETRU__DATA"), "game.yaml"))
	return err == nil
}

func TestQuitKeepsTheGameGoing(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("j")
	d.Press("q")
	// Nobody asked, nothing in the rank: the game goes on next time (user,
	// 2026-11-12).
	if !d.Quit() || len(kept(t)) != 0 || !stashed() || d.Has("Quit tetru?") {
		t.Fatal("q with a game going did not leave at once, keeping the game and no score")
	}
	if !tt.saved {
		t.Fatal("the game kept going would be kept in the rank too")
	}
}

func TestQuitUnderAPopupAsksFirst(t *testing.T) {
	_, d := open(t, 60, 32)
	play(d)
	d.Press("j")
	d.Press("Esc") // paused
	d.Press("Space")
	d.Press("q")
	if d.Quit() || !d.Has("Quit tetru?") || stashed() {
		t.Fatal("q under a popup did not ask first (tdp K9), or saved before the answer")
	}
	d.Press("Esc")
	if d.Quit() || stashed() || !d.Has("PANEL OPERATION") {
		t.Fatal("Esc on Quit tetru? did not go back, or saved the game all the same")
	}
	d.Press("q")
	d.Press("Enter")
	if !d.Quit() || !stashed() || len(kept(t)) != 0 {
		t.Fatal("Enter on Quit tetru? did not leave keeping the game")
	}
}

func TestQuitFromTheGamingMenu(t *testing.T) {
	_, d := open(t, 60, 32)
	play(d)
	d.Press("Space")
	d.Press("j") // Restart, then Quit
	d.Press("Enter")
	if !d.Quit() || !stashed() {
		t.Fatal("Quit in the Gaming mode's Space menu did not leave keeping the game")
	}
}

func TestQuitThatCantSaveSaysSo(t *testing.T) {
	tt, d := open(t, 60, 32)
	// game.yaml a directory: the game can't be written there.
	if err := os.Mkdir(filepath.Join(os.Getenv("TETRU__DATA"), "game.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	play(d)
	d.Press("j")
	d.Press("q")
	if d.Quit() || !d.Has("CAN'T SAVE THE GAME") || !d.Has("[Ctrl-C] twice quits all the same") {
		t.Fatal("a game that could not be saved quit, or nothing said so")
	}
	tt.Finish() // Ctrl-C twice: what can't go on next time keeps its score
	if all := kept(t); len(all) != 1 || all[0].Name != "ANON" || all[0].Score != 1 {
		t.Fatalf("Finish with no game saved kept %+v", all)
	}
}

func TestQuitWithNoGameLeaves(t *testing.T) {
	_, d := open(t, 60, 32)
	d.Press("q")
	if !d.Quit() {
		t.Fatal("q with no game going did not leave")
	}
}

func TestFinishKeepsTheGameGoing(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	d.Press("Enter")
	tt.Finish() // what main does after Run: Ctrl-C twice, the terminal closed
	tt.Finish()
	if len(kept(t)) != 0 || !stashed() {
		t.Fatalf("Finish did not keep the game going for the next start: kept %+v", kept(t))
	}
}

func TestOneRowFlashesFadesThenTheStackComesDown(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	g := tt.g
	// The foot full but where the piece coming in falls.
	foot := -1
	for _, b := range g.Blocks() {
		foot = max(foot, b[1])
	}
	lo, hi := game.Cols, -1
	for _, b := range g.Blocks() {
		if b[1] == foot {
			lo, hi = min(lo, b[0]), max(hi, b[0])
		}
	}
	for x := range game.Cols {
		if x < lo || x > hi {
			g.Put(x, game.Rows-1, 1)
		}
	}
	g.Put(0, game.Rows-2, 1) // a block over the row: it comes down after
	next := g.Next[0]
	d.Press("Enter")
	if len(g.Going) != 1 || g.Lines != 1 || !d.Has("Lines: 1") {
		t.Fatalf("rows going %v, %d lines", g.Going, g.Lines)
	}
	if g.Cur != next {
		t.Fatal("the next piece is not in at the top")
	}
	at := g.At
	for _, k := range []string{"h", "l", "j", "d", "k", "Enter"} {
		d.Press(k)
	}
	if g.At != at || !tt.playing() {
		t.Fatal("the piece was played while the row goes")
	}
	// At 60 × 32 PLAYGROUND's body is 35 × 27, the field 24 columns in its
	// middle: at column 5 of the body, screen column 6; row y of it, under
	// the clears and a line, both a line under the body's top, on screen
	// row 6 + y.
	y := game.Rows - 1
	first := func() int {
		r := []rune(row(d, 6+y))
		for i, c := range r {
			if string(c) == pixelGlyph {
				return terminu.Width(string(r[:i]))
			}
		}
		return -1
	}
	if first() != 6 {
		t.Fatalf("the row going starts at column %d, not in place", first())
	}
	// has says whether the row going is drawn in one of colours.
	has := func(colours ...string) bool {
		r := tt.gameP.Body.Draw(35, 24, true)[2+y]
		for _, c := range colours {
			if strings.Contains(r, c) {
				return true
			}
		}
		return false
	}
	white := "255;255;255"
	fading := []string{"204;204;208", "152;153;162", "101;101;115"} // white to the ground
	// A frame at a time, wherever the frames fall: white in place, then
	// fading where it is, then gone with the stack not down yet,
	// then the stack down (user, 2026-11-12: a flash, gone, down).
	stage := 0
	for range (game.ClearTime(1) + 100*time.Millisecond) / clearFrame {
		d.Advance(clearFrame)
		c, down := first(), g.Cell(0, game.Rows-2) == 0
		switch {
		case stage == 0 && c == 6 && has(white) && !down:
			stage = 1
		case stage == 1 && c == 6 && !has(white) && has(fading...) && !down:
			stage = 2
		case stage == 2 && c == 6 && !has(white) && !has(fading...) && !down:
			stage = 3
		case stage == 3 && down:
			stage = 4
		}
	}
	if stage != 4 {
		t.Fatalf("the clear got to %d of: white in place, fading there, gone with the stack up, the stack down", stage)
	}
	if len(g.Going) != 0 || !g.Live() || g.Cell(0, game.Rows-1) == 0 {
		t.Fatal("the stack did not come down after the row")
	}
	if g.At != at {
		t.Fatal("the piece came down with the stack")
	}
}

func TestRestartFromThePlayModesSpaceMenu(t *testing.T) {
	tt, d := open(t, 80, 32)
	play(d)
	d.Press("j")
	g := tt.g
	d.Press("Space")
	d.Press("r")
	if !d.Has("NEW GAME") || !d.Has("1 points: who played?") {
		t.Fatal("Restart did not ask who played the game going")
	}
	d.Press("Enter")
	if all := kept(t); len(all) != 1 || tt.g == g || !tt.playing() {
		t.Fatalf("Restart kept %+v, or no new game going", all)
	}
	// No points: a confirm first (user, 2026-11-13: r pressed by mistake
	// started over), every time (tdp F6).
	g = tt.g
	for range 2 {
		d.Press("r")
		if tt.g != g || !d.Has("NEW GAME") || !d.Has("This game ends, not kept: no points.") || !d.Has("Start a new game?") || !d.Has("Enter:start") {
			t.Fatal("r in the Gaming mode with no points did not ask first")
		}
		d.Press("Esc")
		if tt.g != g || !tt.playing() || d.Has("NEW GAME") {
			t.Fatal("Esc on the confirm did not go back to the game")
		}
	}
	d.Press("r")
	d.Press("Enter")
	if tt.g == g || tt.g.Score != 0 || !tt.playing() {
		t.Fatal("Enter on the confirm did not start over")
	}
}

func TestRByMistakeStopsTheGame(t *testing.T) {
	tt, d := open(t, 80, 32)
	play(d)
	g, at := tt.g, tt.g.At
	d.Press("r")
	d.Advance(3 * time.Second)
	if tt.g != g || g.At != at || len(kept(t)) != 0 {
		t.Fatal("the game went on, or over, under the confirm")
	}
	d.Press("Esc")
	d.Advance(game.Interval(1) + frame)
	if tt.g != g || g.At == at || !tt.playing() {
		t.Fatal("the game did not go on after Esc")
	}
}

func TestQuitKeepsTheGameAndTheNextStartGoesOn(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	t.Setenv("TETRU__CONFIG", filepath.Dir(cfg))
	if err := keys.SavePerLevel(cfg, 15); err != nil {
		t.Fatal(err)
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 80, 32)
	play(d)
	if tt.g.PerLevel != 15 {
		t.Fatalf("a game begun with 15 lines a level in Settings goes up every %d", tt.g.PerLevel)
	}
	d.Press("j")
	tt.g.Put(0, game.Rows-1, 3)
	tt.g.Put(1, game.Rows-1, 4)
	tt.g.Clears = [4]int{3, 1, 0, 0}
	level, lines, score := tt.g.Level, tt.g.Lines, tt.g.Score
	d.Press("q")
	if !d.Quit() {
		t.Fatal("q did not quit")
	}
	tt.Finish()
	if len(kept(t)) != 0 {
		t.Fatal("a game kept going was kept in the rank")
	}
	path := filepath.Join(dir, "game.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Fatal("no game saved")
	}

	// Settings changed since: the game saved keeps the 15 it began with.
	if err := keys.SavePerLevel(cfg, 25); err != nil {
		t.Fatal(err)
	}
	tt = NewTetru()
	d = tdptest.Start(t, tt.App, 80, 32)
	g := tt.g
	if g == nil || g.PerLevel != 15 || g.Level != level || g.Lines != lines || g.Score != score || !tt.paused() || !d.Has("Enter:resume") || !d.Has("Score: 1") {
		t.Fatal("the next start did not take the game saved up, paused, with its own lines a level")
	}
	if g.Cell(0, game.Rows-1) != 4 || g.Cell(1, game.Rows-1) != 5 || g.Cell(2, game.Rows-1) != 0 {
		t.Fatal("the stack saved is not back, each block its piece's")
	}
	if !g.Counted || g.Clears != [4]int{3, 1, 0, 0} || !d.Has("▰▱▱▱ 3   ▰▰▱▱ 1   ▰▰▰▱ 0   ▰▰▰▰ 0") {
		t.Fatalf("the clears saved are not back: %v, counted %v", g.Clears, g.Counted)
	}
	// The colours back as they were (user, 2026-11-13).
	if p := picture(g, true); p.px[game.Rows-1][0] != inkPiece+3 || p.px[game.Rows-1][1] != inkPiece+4 {
		t.Fatal("the blocks of the game saved are not in their pieces' colours")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the game saved was not removed once taken up")
	}
	d.Press("Enter")
	if !tt.playing() {
		t.Fatal("Enter did not go on with it")
	}
	d.Press("Esc") // paused
	d.Press("e")
	d.Type("amy")
	d.Press("Enter")
	if all := kept(t); len(all) != 1 || all[0].Score != score {
		t.Fatalf("the game taken up and ended kept %+v", all)
	} else if all[0].Lines == nil || *all[0].Lines != lines || all[0].Clears == nil || *all[0].Clears != [4]int{3, 1, 0, 0} {
		t.Fatalf("the game taken up and ended kept the rows %v and the clears %v", all[0].Lines, all[0].Clears)
	}
}

// A game saved by v0.3.1, which kept no clears, is taken up with them not
// known: - in INFO and on Rank once it ends, its rows kept all the same.
func TestAGameSavedWithNoClearsHasThemNotKnown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	body := "lines_per_level: 10\nlevel: 3\nlines: 25\nscore: 900\nstack:\n" + strings.Repeat("  - \"............\"\n", game.Rows)
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	if tt.g == nil || tt.g.Counted || !d.Has("Lines: 25") || !d.Has("▰▱▱▱ -   ▰▰▱▱ -   ▰▰▰▱ -   ▰▰▰▰ -") {
		t.Fatal("a game saved with no clears is not taken up with them not known")
	}
	d.Press("e")
	d.Type("old")
	d.Press("Enter")
	all := kept(t)
	if len(all) != 1 || all[0].Lines == nil || *all[0].Lines != 25 || all[0].Clears != nil {
		t.Fatalf("kept %+v", all)
	}
	d.Press("R")
	if !regexp.MustCompile(`old\s+900\s+25\s+-\s+-\s+-\s+-`).MatchString(row(d, 4)) {
		t.Fatalf("on Rank: %q", row(d, 4))
	}
}

// Rank has each score's rows and clears, as PLAYGROUND has them, headed by
// the same icons (user, 2026-12-17); a score kept
// before they were (v0.3.1 or before) has - for them. At 60 columns all
// but the time fit; wider, the time is back (user, 2026-11-16).
func TestRankHasTheRowsAndTheClears(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	lines := 212
	all := []scores.Score{
		{Time: time.Date(2026, 11, 15, 21, 4, 0, 0, time.UTC), Name: "VULCAN", Score: 123456, Lines: &lines, Clears: &[4]int{61, 28, 11, 15}},
		{Time: time.Date(2026, 11, 13, 9, 30, 0, 0, time.UTC), Name: "A Very Long Name", Score: 7300},
	}
	if err := scores.Save(scores.Path(), all); err != nil {
		t.Fatal(err)
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	d.Press("R")
	head := regexp.MustCompile(`#\s+NAME\s+SCORE\s+LINES\s+▰▱▱▱\s+▰▰▱▱\s+▰▰▰▱\s+▰▰▰▰\s`)
	if r := row(d, 3); !head.MatchString(r) || strings.Contains(r, "TIME") {
		t.Fatalf("at 60 columns the header is %q", r)
	}
	if r := row(d, 4); !regexp.MustCompile(`1\s+VULCAN\s+123,456\s+212\s+61\s+28\s+11\s+15\D`).MatchString(r) {
		t.Fatalf("the first is %q", r)
	}
	if r := row(d, 5); !regexp.MustCompile(`2\s+A Ve[^…]*…\s+7,300\s+-\s+-\s+-\s+-\s`).MatchString(r) {
		t.Fatalf("the second, kept before the rows and the clears, is %q", r)
	}
	d.Resize(100, 32)
	if r := row(d, 3); !head.MatchString(r) || !strings.Contains(r, "TIME") || !strings.Contains(row(d, 5), "A Very Long Name") {
		t.Fatalf("at 100 columns the header is %q", r)
	}
	// Narrower still, the clears go, the most common first, the rows last.
	d.Resize(48, 32)
	if r := row(d, 3); !strings.Contains(r, "LINES") || strings.Contains(r, "▰▱▱▱") || !strings.Contains(r, "▰▰▰▰") {
		t.Fatalf("at 48 columns the header is %q", r)
	}
}

// A game kept in the rank keeps its rows and clears with its score.
func TestTheScoreKeepsTheRowsAndTheClears(t *testing.T) {
	tt, d := open(t, 60, 32)
	play(d)
	clearOf(t, tt, 3)
	d.Advance(game.ClearTime(3))
	d.Press("Esc")
	d.Press("e")
	d.Type("amy")
	d.Press("Enter")
	all := kept(t)
	if len(all) != 1 || all[0].Lines == nil || *all[0].Lines != 3 || all[0].Clears == nil || *all[0].Clears != [4]int{0, 0, 1, 0} {
		t.Fatalf("kept %+v", all)
	}
}

func TestNoSaveToPress(t *testing.T) {
	tt, d := open(t, 80, 32)
	for _, a := range tt.gameP.Actions {
		if a.Label == "Save" || a.Key == "s" {
			t.Fatal("PLAYGROUND has a Save")
		}
	}
	play(d)
	d.Press("j")
	// A stray s mid-game does nothing (user, 2026-11-12: it quit before).
	d.Press("s")
	if d.Quit() || stashed() || !tt.playing() {
		t.Fatal("s mid-game saved or quit")
	}
}

func TestBrokenSaveAsksToMoveAside(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	path := filepath.Join(dir, "game.yaml")
	os.WriteFile(path, []byte("level: [nope"), 0o644)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	if !d.Has("MOVE ASIDE") || !d.Has("game.yaml.bak") || tt.g != nil {
		t.Fatal("a broken game saved did not ask to move it aside")
	}
	d.Press("Enter")
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("the broken file was not moved aside")
	}
	play(d)
	if !tt.playing() {
		t.Fatal("no game after starting fresh")
	}
}

func TestBrokenScoresAskToMoveAside(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	path := filepath.Join(dir, "scores.yaml")
	os.WriteFile(path, []byte("scores: [nope"), 0o644)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	if !d.Has("can't be read") {
		t.Fatal("a broken scores file did not ask to move it aside")
	}
	d.Press("Enter")
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("the broken file was not moved aside")
	}
	play(d)
	topOut(t, tt, d)
	keepAs(d, "vulcan")
	if len(kept(t)) != 1 {
		t.Fatal("no score kept after starting fresh")
	}
}

// What tetru can't use in the scores is not the file broken (tdp E3-28): a
// copy kept, the file written again without it (E3-29), a Warning toast and
// a WARN each (E3-30).
func TestScoresThatDoNotFit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	path := filepath.Join(dir, "scores.yaml")
	body := "scores:\n  - name: ann\n    score: lots\n  - name: bob\n    score: 70\n    lines: -1\n"
	os.WriteFile(path, []byte(body), 0o644)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 120, 32)
	if d.Has("can't be read") || !d.Has("1 value and 1 entry in scores.yaml did not fit") || !d.Has("scores.yaml.bak") {
		t.Fatalf("no Warning toast:\n%s", strings.Join(d.Screen(), "\n"))
	}
	if b, _ := os.ReadFile(path + ".bak"); string(b) != body {
		t.Fatalf("the copy is not the file as it was:\n%s", b)
	}
	if all := kept(t); len(all) != 1 || all[0].Name != "bob" || all[0].Score != 70 || all[0].Lines != nil {
		t.Fatalf("written again %+v", all)
	}
	d.Press("R")
	if !d.Has("bob") || d.Has("ann") {
		t.Fatalf("Rank:\n%s", strings.Join(d.Screen(), "\n"))
	}
	d.Press("!")
	for _, w := range []string{`scores.yaml: score 1 (score "lots") did not fit; taken out`, `scores.yaml: score 2 lines "-1" did not fit; using "not known"`} {
		if !d.Has(w) {
			t.Fatalf("the App Log has no %q:\n%s", w, strings.Join(d.Screen(), "\n"))
		}
	}
}

// A value of the game saved that tetru can't use is its default (tdp
// E3-28): a copy kept, a Warning toast and a WARN; the game goes on with it.
func TestSavedGameThatDoesNotFit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	path := filepath.Join(dir, "game.yaml")
	body := "level: 16\nlines: 35\nscore: 900\nstack:\n" + strings.Repeat("  - \"............\"\n", game.Rows)
	os.WriteFile(path, []byte(body), 0o644)
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 120, 32)
	if d.Has("MOVE ASIDE") || !d.Has("1 value in game.yaml did not fit") || !d.Has("game.yaml.bak") {
		t.Fatalf("no Warning toast:\n%s", strings.Join(d.Screen(), "\n"))
	}
	if tt.g == nil || tt.g.Level != 1 || tt.g.Score != 900 || tt.g.Lines != 35 {
		t.Fatalf("not taken up with level 1: %+v", tt.g)
	}
	if b, _ := os.ReadFile(path + ".bak"); string(b) != body {
		t.Fatalf("the copy is not the file as it was:\n%s", b)
	}
	if stashed() {
		t.Fatal("the game saved not removed once taken up")
	}
	d.Press("!")
	if w := `game.yaml: level "16" did not fit; using "1"`; !d.Has(w) {
		t.Fatalf("the App Log has no %q", w)
	}
}

func TestSplashIsTheIcon(t *testing.T) {
	docs, err := os.ReadFile("../../docs/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	if string(docs) != string(icon) {
		t.Fatal("internal/ui/icon.svg is not docs/icon.svg")
	}
	_, d := open(t, 60, 40)
	d.Press("V")
	d.Advance(5 * time.Second)
	if !d.Has("tetru") || !d.Has("A falling-block game for the terminal") || !d.Has("developed by") {
		t.Fatal("V did not open the splash")
	}
}

func TestPopupsOverTheGameAtEveryWidth(t *testing.T) {
	tdptest.EachIconWidth(t, func(t *testing.T) {
		for _, size := range [][2]int{{60, 32}, {minW, minH}, {120, 50}, {200, 60}} {
			tt, d := open(t, size[0], size[1])
			play(d)
			d.Press("j") // a point: the game is worth asking about
			d.Press("Space")
			d.Press("Esc")
			d.Press("?")
			d.Press("q") // over ?: Quit tetru? first (tdp K9)
			d.Press("Esc")
			d.Press("Esc")
			d.Press("Esc") // pauses: the popup
			d.Press("Esc")
			d.Press("e")
			d.Press("Esc")
			d.Press("n")
			d.Press("Esc")
			d.Press("Enter")
			topOut(t, tt, d)
			keepAs(d, "vulcan")
			play(d)
			topOutBare(t, tt, d)
			d.Advance(game.Curtain) // game over with no points: the popup
			d.Press("Enter")
		}
	})
}

func TestRankKeepsTheBestTwentyWithTheirPlaces(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	var all []scores.Score
	for i := range scores.Most + 1 { // one past the twenty, from before
		all = append(all, scores.Score{Time: time.Date(2026, 11, 1, 0, i, 0, 0, time.UTC), Name: "p" + strconv.Itoa(i), Score: 100 * (i + 1)})
	}
	if err := scores.Save(scores.Path(), all); err != nil {
		t.Fatal(err)
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 80, 32)
	d.Press("R")
	place := func(n int, name, score string) bool {
		return regexp.MustCompile(`\s` + strconv.Itoa(n) + `\s+` + name + `\s+` + score + `\s`).MatchString(row(d, 3+n))
	}
	if !d.Has("#") || !place(1, "p20", "2,100") || !place(20, "p1", "200") || d.Has("p0 ") || len(tt.all) != scores.Most {
		t.Fatalf("not the best twenty, each with its place: %q, %q", row(d, 4), row(d, 23))
	}

	d.Press("T")
	play(d)
	tt.g.Score = 150 // under the twentieth
	d.Press("Esc")   // paused
	d.Press("e")
	if tt.g.Over || !d.Has("END GAME") || !d.Has("This game ends, not kept: 150 points, not in the best 20.") || d.Has("who played") {
		t.Fatal("End game with a game not in the best twenty did not ask first, saying why it is not kept")
	}
	d.Press("Enter")
	if !tt.g.Over || d.Has("so nothing is kept") {
		t.Fatal("End game not in the best twenty did not end, or said so after")
	}
	if all := kept(t); len(all) != scores.Most+1 {
		t.Fatalf("the file was written: %d", len(all))
	}

	d.Advance(5 * time.Second) // the toast goes
	d.Press("Enter")           // a new game
	tt.g.Score = 5000
	d.Press("Esc")
	d.Press("Esc")
	d.Press("e")
	d.Press("Enter") // ANON
	all = kept(t)
	if len(all) != scores.Most || all[len(all)-1].Score != 5000 || all[0].Name != "p2" {
		t.Fatalf("kept %d, the new one %+v, the first %+v", len(all), all[len(all)-1], all[0])
	}
	if r, ok := tt.list.Current(); !ok || r.Cells[0] != "1" || r.Cells[1] != anon {
		t.Fatal("the new best is not first, the cursor on it")
	}
}

func TestRankColoursTheFirstThree(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	var all []scores.Score
	for i, n := range []int{5200, 3100, 8800, 1200} {
		all = append(all, scores.Score{Time: time.Date(2026, 11, 12, 10, i, 0, 0, time.UTC), Name: "p" + strconv.Itoa(i), Score: n})
	}
	if err := scores.Save(scores.Path(), all); err != nil {
		t.Fatal(err)
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 60, 32)
	d.Press("R")
	for n, rgb := range []string{"249;226;175", "166;227;161", "137;220;235"} {
		if r := tt.rankP.Body.Draw(58, 27, true)[1+n]; !strings.Contains(r, "48;2;"+rgb) {
			t.Fatalf("the cursor on place %d is not in its colour: %q", n+1, r)
		}
		d.Press("j")
	}
	d.Press("G") // the cursor off the first three
	rows := tt.rankP.Body.Draw(58, 27, true)
	for n, rgb := range []string{"249;226;175", "166;227;161", "137;220;235"} {
		if !strings.Contains(rows[1+n], rgb) {
			t.Fatalf("place %d is not in its colour: %q", n+1, rows[1+n])
		}
	}
	for _, rgb := range []string{"249;226;175", "166;227;161", "137;220;235"} {
		if strings.Contains(rows[4], rgb) {
			t.Fatalf("the fourth, the cursor on it, is in a place's colour: %q", rows[4])
		}
	}
}

// clearOf puts in tt a game with n rows just gone full, the long piece
// dropped upright in the last column, a block over them.
func clearOf(t *testing.T, tt *Tetru, n int) *game.Game {
	t.Helper()
	var stack [game.Rows][game.Cols]uint8
	for y := game.Rows - 4; y < game.Rows; y++ {
		for x := 1; x < game.Cols-1; x++ {
			stack[y][x] = game.Kept
		}
		if y >= game.Rows-n {
			stack[y][0] = game.Kept
		}
	}
	stack[game.Rows-5][0] = game.Kept
	var g *game.Game
	for seed := uint64(1); ; seed++ {
		if g = game.Resume(seed, 10, 1, 0, 0, &[4]int{}, stack); g.Cur == 0 {
			break
		}
	}
	g.Rotate(1)
	for g.Move(1) {
	}
	g.Drop()
	if len(g.Going) != n {
		t.Fatalf("%d rows going, not %d", len(g.Going), n)
	}
	tt.g = g
	return g
}

// fieldAt is where the field is in PLAYGROUND's body w × h, drawn once: from
// column x0 to x1, in the body fw wide.
func fieldAt(w, h int) (x0, x1, fw int) {
	x0 = (w - 2*fieldW) / 2
	return x0, x0 + 2*fieldW, w
}

func TestClearsByHowManyRows(t *testing.T) {
	tt, _ := open(t, 80, 32)
	// At 80 × 32 PLAYGROUND's body is 55 × 27, the field under the clears
	// and a line.
	x0, x1, fw := fieldAt(55, 24)
	bottom := func() string { return tt.gameP.Body.Draw(55, 24, true)[2+game.Rows-1] }
	plain := regexp.MustCompile("\x1b\\[[0-9;]*m")
	const white, ground = "255;255;255", "49;50;68"

	// glyphs is the glyphs in r from column a to column b, the blanks left
	// out.
	glyphs := func(r string, a, b int) string {
		rs := []rune(plain.ReplaceAllString(r, ""))
		at := ""
		for i, c := range rs {
			if col := terminu.Width(string(rs[:i])); col >= a && col < b && c != ' ' {
				at += string(c)
			}
		}
		return at
	}
	// goesRight says whether anything is right of the field, before KEYS.
	goesRight := func(r string) bool { return glyphs(r, x1, fw) != "" }
	// pieceColoured says whether the field (KEYS beside it has Blue keys)
	// has a piece's colour.
	pieceColoured := func(r string) bool {
		field, _, _ := strings.Cut(r, "│")
		for _, c := range inks[inkPiece : inkPiece+7] {
			if strings.Contains(field, fmt.Sprintf("%d;%d;%d", c.R(), c.G(), c.B())) {
				return true
			}
		}
		return false
	}

	g := clearOf(t, tt, 2)
	if r := bottom(); !strings.Contains(r, white) {
		t.Fatal("two rows do not go white first")
	}
	g.Advance(game.Flash + (game.ClearTime(2)-game.Flash)/2)
	if r := bottom(); !strings.Contains(r, white) || !strings.Contains(r, ground) || pieceColoured(r) {
		t.Fatalf("two rows do not burst in white alone, the middle gone: %q", r)
	}

	g = clearOf(t, tt, 3)
	if !strings.Contains(bottom(), white) {
		t.Fatal("three rows do not go white first")
	}
	// breaks says whether a block in r is breaking: split, grains or dust
	// (user, 2026-11-12).
	breaks := func(r string) bool {
		for _, b := range broken {
			if strings.Contains(r, b) {
				return true
			}
		}
		return false
	}
	g.Advance(game.Flash + (game.ClearTime(3)-game.Flash)/2)
	if r := bottom(); !strings.Contains(r, white) || !strings.Contains(r, ground) || !breaks(r) {
		t.Fatalf("three rows half way do not crumble, some blocks white, some breaking, some gone: %q", r)
	}

	g = clearOf(t, tt, 4)
	if !strings.Contains(bottom(), white) {
		t.Fatal("four rows do not go white first")
	}
	// All four at once break to grains where they are, every block, then
	// all to dust, then the halves go out (user, 2026-11-12).
	span := game.ClearTime(4) - game.Settle - game.Flash
	g.Advance(game.Flash + span/4)
	for _, y := range []int{game.Rows - 1, game.Rows - 4} {
		if r := tt.gameP.Body.Draw(55, 24, true)[2+y]; glyphs(r, x0, x1) != strings.Repeat(broken[0], game.Cols) || !strings.Contains(r, white) {
			t.Fatalf("four rows do not all break to grains at once, in white: %q", r)
		}
	}
	g.Advance(span / 4)
	for _, y := range []int{game.Rows - 1, game.Rows - 4} {
		if r := tt.gameP.Body.Draw(55, 24, true)[2+y]; glyphs(r, x0, x1) != strings.Repeat(broken[1], game.Cols) || goesRight(r) {
			t.Fatalf("four rows do not all go to dust next, where they are: %q", r)
		}
	}
	g.Advance(span * 7 / 20)
	if r := bottom(); !strings.Contains(r, white) || strings.Contains(r, broken[1]) || !strings.Contains(r, windblown) || !goesRight(r) || pieceColoured(r) {
		t.Fatalf("the dust of four rows does not go out blown, half to the right: %q", r)
	}
}

func TestTheHintIsALighterGreyAtEveryLevelWhileOn(t *testing.T) {
	tt, d := open(t, 80, 32)
	play(d)
	tok := regexp.MustCompile("\x1b\\[[0-9;]*m|.")
	x0, x1, _ := fieldAt(55, 24)
	// hinted says whether row y of the field has a block in the hint's
	// grey, in the field of PLAYGROUND's body (the boxes beside it have
	// titles in that grey).
	hinted := func(y int) bool {
		fg, col := "", 0
		for _, m := range tok.FindAllString(tt.gameP.Body.Draw(55, 24, true)[2+y], -1) {
			if m[0] == 0x1b {
				if strings.Contains(m, "38;2;") {
					fg = m
				}
				continue
			}
			if col >= x0 && col < x1 && m != " " && strings.Contains(fg, "38;2;108;112;134") {
				return true
			}
			col += terminu.Width(m)
		}
		return false
	}
	if !hinted(game.Rows-1) || hinted(0) {
		t.Fatal("at level 1 the bottom has no hint, or the top has one")
	}
	// Every level, not the first five (user, 2026-11-13: a switch in
	// Settings, on at first).
	tt.g.Level = game.MaxLevel
	if !hinted(game.Rows - 1) {
		t.Fatal("no hint at the last level")
	}
	tt.setHint(false)
	for y := range game.Rows {
		if hinted(y) {
			t.Fatalf("a hint switched off, row %d", y)
		}
	}
}

func TestRestartNotInTheRankAsksFirstSaysNothingAfter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	t.Setenv("TETRU__CONFIG", t.TempDir())
	var all []scores.Score
	for i := range scores.Most {
		all = append(all, scores.Score{Time: time.Date(2026, 11, 1, 0, i, 0, 0, time.UTC), Name: "p" + strconv.Itoa(i), Score: 100 * (i + 1)})
	}
	if err := scores.Save(scores.Path(), all); err != nil {
		t.Fatal(err)
	}
	tt := NewTetru()
	d := tdptest.Start(t, tt.App, 80, 32)
	play(d)
	g := tt.g
	g.Score = 50 // under the twentieth
	d.Press("r")
	if tt.g != g || !d.Has("NEW GAME") || !d.Has("This game ends, not kept: 50 points, not in the best 20.") {
		t.Fatal("restart with a game not in the best twenty did not ask first, saying why it is not kept")
	}
	d.Press("Enter")
	if tt.g == g || !tt.playing() || d.Has("NEW GAME") || d.Has("not in the best") {
		t.Fatal("restart with a game not in the best twenty said so after, or did not start over")
	}
	if len(kept(t)) != scores.Most {
		t.Fatal("the scores were written")
	}
}
