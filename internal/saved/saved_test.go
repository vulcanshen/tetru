package saved

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	terminu "github.com/vulcanshen/terminu-go"

	"github.com/vulcanshen/tetru/internal/game"
)

func TestPathIsBesideTheScores(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TETRU__DATA", dir)
	if Path() != filepath.Join(dir, "game.yaml") {
		t.Fatalf("path %s", Path())
	}
}

func TestSaveReadRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "game.yaml")
	if g, misfits, err := Read(path); g != nil || misfits != nil || err != nil {
		t.Fatalf("no file: %v, %v", g, err)
	}
	var g Game
	g.PerLevel, g.Level, g.Lines, g.Score = 15, 3, 35, 12340
	g.Clears = &[4]int{9, 4, 2, 3} // user, 2026-11-16
	// Each block its piece's (user, 2026-11-13: the colours back).
	for i := range game.Pieces {
		g.Stack[game.Rows-1][i] = uint8(1 + i)
	}
	g.Stack[game.Rows-1][game.Cols-1] = game.Kept
	g.Stack[game.Rows-2][game.Cols-1] = 1 + game.I
	if err := Save(path, g); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "IOTSZJL....#") || !strings.Contains(string(data), "...........I") {
		t.Fatalf("not a row a line of the pieces' letters, # and .:\n%s", data)
	}
	if !strings.Contains(string(data), "lines_per_level: 15\n") {
		t.Fatalf("the rows a level not kept:\n%s", data)
	}
	if !strings.Contains(string(data), "clears: [9, 4, 2, 3]\n") {
		t.Fatalf("the clears not kept:\n%s", data)
	}
	// Windows has no Unix modes: a file there is always rw-rw-rw-.
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
	back, misfits, err := Read(path)
	if err != nil || misfits != nil || back.Clears == nil || *back.Clears != *g.Clears {
		t.Fatalf("read back %+v, %v", back, err)
	}
	if back.Clears = g.Clears; *back != g {
		t.Fatalf("read back %+v", back)
	}
	// A game whose clears are not known (taken up from one saved by v0.3.1)
	// is saved with none, and read back so.
	g.Clears = nil
	if err := Save(path, g); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "clears") {
		t.Fatalf("clears not known written:\n%s", data)
	}
	if back, misfits, err := Read(path); err != nil || misfits != nil || back.Clears != nil {
		t.Fatalf("read back %+v, %v", back, err)
	}
	if err := Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
	if err := Remove(path); err != nil {
		t.Fatal("removing none is an error")
	}
}

func TestReadAGameOfV010(t *testing.T) {
	// v0.1.0 kept where the blocks were, no colours: # each.
	path := filepath.Join(t.TempDir(), "game.yaml")
	body := "level: 2\nlines: 25\nscore: 900\nstack:\n" + strings.Repeat("  - \"............\"\n", OldRows-1) + "  - \"##.........#\"\n"
	os.WriteFile(path, []byte(body), 0o644)
	g, misfits, err := Read(path)
	if err != nil || misfits != nil || g.Stack[game.Rows-1][0] != game.Kept || g.Stack[game.Rows-1][2] != 0 || g.Stack[game.Rows-1][game.Cols-1] != game.Kept {
		t.Fatalf("a game of v0.1.0: %+v, %v", g, err)
	}
	// Nor did it, or v0.2.0, keep the rows a level: v0.2.0's twenty.
	if g.PerLevel != OldPerLevel || OldPerLevel != 20 {
		t.Fatalf("a game saved without its rows a level goes on at %d", g.PerLevel)
	}
	// Nor, till v0.3.1, the clears: not known.
	if g.Clears != nil {
		t.Fatalf("a game saved without its clears has %v", *g.Clears)
	}
}

// A game saved while the well was 24 rows high (v0.3.2 and before) goes on
// in the 22 rows, its top two cut; a block in them is a misfit, its row gone
// (user, 2026-12-17).
func TestReadAGameOfTheTallWell(t *testing.T) {
	if game.Rows != 22 || OldRows != 24 {
		t.Fatalf("the well %d rows, the old %d", game.Rows, OldRows)
	}
	path := filepath.Join(t.TempDir(), "game.yaml")
	body := "level: 2\nlines: 25\nscore: 900\nclears: [5, 3, 2, 1]\nlines_per_level: 10\nstack:\n  - \".....T......\"\n" +
		strings.Repeat("  - \"............\"\n", OldRows-3) + "  - \"L...........\"\n  - \"IIIIOO.SSZZJ\"\n"
	os.WriteFile(path, []byte(body), 0o644)
	g, misfits, err := Read(path)
	if err != nil || !slices.Equal(misfits, []terminu.Misfit{{Key: "stack row 1", Was: ".....T......"}}) {
		t.Fatalf("%v, %v", misfits, err)
	}
	if g.Stack[game.Rows-2][0] != cell('L') || g.Stack[game.Rows-1][6] != 0 || g.Stack[0][5] != 0 || g.Level != 2 {
		t.Fatalf("the stack not the bottom 22 rows: %v", g.Stack)
	}
	// Written again, 22 rows.
	if err := Save(path, *g); err != nil {
		t.Fatal(err)
	}
	if g2, misfits, err := Read(path); err != nil || misfits != nil || g2.Stack != g.Stack {
		t.Fatalf("read back %v %v", misfits, err)
	}
}

func TestReadBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.yaml")
	os.WriteFile(path, []byte("level: [\n"), 0o644)
	if g, _, err := Read(path); err == nil {
		t.Fatalf("read %+v", g)
	}
}

// A value tetru can't use is its default, a misfit saying what the file
// had and what is used now (tdp E3-28, E3-30); the rest is the game saved.
func TestValuesThatDoNotFit(t *testing.T) {
	rows := func(r string, n int) string {
		return strings.Repeat("  - \""+r+"\"\n", n)
	}
	const head = "lines_per_level: 15\nlevel: 3\nlines: 35\nscore: 900\nclears: [1, 2, 3, 4]\n"
	stack := "stack:\n" + rows("............", game.Rows-1) + rows("IOTSZJL....#", 1)
	for name, c := range map[string]struct {
		body  string
		want  terminu.Misfit
		check func(*Game) bool
	}{
		"per level": {strings.Replace(head, "15", "0", 1) + stack, terminu.Misfit{Key: "lines_per_level", Was: "0", Now: "20"},
			func(g *Game) bool { return g.PerLevel == OldPerLevel }},
		"level": {strings.Replace(head, "level: 3", "level: 16", 1) + stack, terminu.Misfit{Key: "level", Was: "16", Now: "1"},
			func(g *Game) bool { return g.Level == 1 }},
		"lines": {strings.Replace(head, "35", "many", 1) + stack, terminu.Misfit{Key: "lines", Was: "many", Now: "0"},
			func(g *Game) bool { return g.Lines == 0 }},
		"score": {strings.Replace(head, "900", "-1", 1) + stack, terminu.Misfit{Key: "score", Was: "-1", Now: "0"},
			func(g *Game) bool { return g.Score == 0 }},
		"clears": {strings.Replace(head, "3, 4]", "-3, 4]", 1) + stack, terminu.Misfit{Key: "clears", Was: "[1, 2, -3, 4]", Now: "not known"},
			func(g *Game) bool { return g.Clears == nil }},
		"3 clears": {strings.Replace(head, ", 4]", "]", 1) + stack, terminu.Misfit{Key: "clears", Was: "[1, 2, 3]", Now: "not known"},
			func(g *Game) bool { return g.Clears == nil }},
		"rows": {head + "stack:\n" + rows("IIII........", 3), terminu.Misfit{Key: "stack", Was: "3 rows", Now: "empty"},
			func(g *Game) bool { return g.Stack == [game.Rows][game.Cols]uint8{} }},
		"width": {head + "stack:\n" + rows("....", 1) + rows("............", game.Rows-2) + rows("IOTSZJL....#", 1),
			terminu.Misfit{Key: "stack row 1", Was: "....", Now: "............"}, func(g *Game) bool { return true }},
		"character": {head + "stack:\n" + rows("....x.......", 1) + rows("............", game.Rows-2) + rows("IOTSZJL....#", 1),
			terminu.Misfit{Key: "stack row 1", Was: "....x.......", Now: "............"}, func(g *Game) bool { return true }},
	} {
		path := filepath.Join(t.TempDir(), "game.yaml")
		os.WriteFile(path, []byte(c.body), 0o644)
		g, misfits, err := Read(path)
		if err != nil || len(misfits) != 1 || misfits[0] != c.want || !c.check(g) {
			t.Fatalf("%s: %+v %+v %v", name, g, misfits, err)
		}
		// What fits is the game saved.
		if name != "rows" && (g.Stack[game.Rows-1][0] != 1+game.I || g.Stack[game.Rows-1][game.Cols-1] != game.Kept || g.Stack[0] != [game.Cols]uint8{}) {
			t.Fatalf("%s: the stack %v", name, g.Stack)
		}
		if name != "level" && g.Level != 3 || name != "score" && g.Score != 900 {
			t.Fatalf("%s: level %d, score %d", name, g.Level, g.Score)
		}
	}
}
