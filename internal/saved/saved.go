// Package saved keeps the one game saved to go on with later (user,
// 2026-11-11: Save keeps the score and the blocks on the ground, and
// quits): its rows a level, its level, rows and score, its clears (user,
// 2026-11-16: how many times one, two, three, four rows at once) and its
// stack, each block's piece too (user, 2026-11-13: the colours back as
// they were), in
// the data directory (tdp E3: ~/.tetru/game.yaml, TETRU__DATA to move it). It
// is read back as tetru starts, and then removed.
package saved

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	terminu "github.com/vulcanshen/terminu-go"
	"gopkg.in/yaml.v3"

	"github.com/vulcanshen/tetru/internal/game"
	"github.com/vulcanshen/tetru/internal/scores"
)

// Game is a game saved: the rows a level it began with (game.PerLevel), its
// clears as game.Clears has them, nil when they are not known (a game
// saved by v0.3.1 or before, or one taken up from it), its stack's blocks
// as game.Stack gives them.
type Game struct {
	PerLevel, Level, Lines, Score int
	Clears                        *[4]int
	Stack                         [game.Rows][game.Cols]uint8
}

// OldPerLevel are the rows a level of a game saved before a game kept its
// own (v0.2.0 and before, whose files do not say): v0.2.0's twenty.
const OldPerLevel = 20

// OldRows are the rows of the stack of a game saved while the well was 24
// rows high (v0.3.2 and before): the top ones are cut, a misfit for each
// that had a block.
const OldRows = 24

// file is a game saved as written: the stack a row a line, top first, a
// block its piece's letter (game.Letters: I O T S Z J L), # a block whose
// piece is not known (game.Kept: saved by v0.1.0, which kept no colours),
// and . none.
type file struct {
	PerLevel *int     `yaml:"lines_per_level"`
	Level    int      `yaml:"level"`
	Lines    int      `yaml:"lines"`
	Score    int      `yaml:"score"`
	Clears   *[4]int  `yaml:"clears,flow,omitempty"`
	Stack    []string `yaml:"stack"`
}

// Path is the game saved: game.yaml beside the scores.
func Path() string { return filepath.Join(filepath.Dir(scores.Path()), "game.yaml") }

// Read reads the game saved; nil when there is none. A file that can't be
// read is an error (tdp E3). A value tetru can't use is not (tdp E3, a value
// that does not fit): its default is used, a misfit saying which: OldPerLevel
// rows a level, level 1, no rows, no points, the clears not known, a stack
// row empty, the stack empty when it has not game.Rows rows (OldRows: the
// top ones cut). What the file
// does not say is its default too, a misfit for none. Save writes the game
// so read.
func Read(path string) (*Game, []terminu.Misfit, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var f struct {
		PerLevel                           yaml.Node `yaml:"lines_per_level"`
		Level, Lines, Score, Clears, Stack yaml.Node
	}
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, nil, err
	}
	g := &Game{PerLevel: OldPerLevel, Level: 1}
	var misfits []terminu.Misfit
	for _, v := range []struct {
		key  string
		n    *yaml.Node
		into *int
		ok   func(int) bool
	}{
		{"lines_per_level", &f.PerLevel, &g.PerLevel, func(n int) bool { return n >= 1 }},
		{"level", &f.Level, &g.Level, func(n int) bool { return n >= 1 && n <= game.MaxLevel }},
		{"lines", &f.Lines, &g.Lines, func(n int) bool { return n >= 0 }},
		{"score", &f.Score, &g.Score, func(n int) bool { return n >= 0 }},
	} {
		var n int
		switch {
		case v.n.IsZero():
		case v.n.Decode(&n) == nil && v.ok(n):
			*v.into = n
		default:
			misfits = append(misfits, terminu.Misfit{Key: v.key, Was: scores.Text(v.n), Now: strconv.Itoa(*v.into)})
		}
	}
	if !f.Clears.IsZero() {
		var ok bool
		if g.Clears, ok = scores.ReadClears(&f.Clears); !ok {
			misfits = append(misfits, terminu.Misfit{Key: "clears", Was: scores.Text(&f.Clears), Now: "not known"})
		}
	}
	empty := strings.Repeat(string(mark(0)), game.Cols)
	var rows []string
	err = f.Stack.Decode(&rows)
	if err == nil && len(rows) == OldRows {
		for y, row := range rows[:OldRows-game.Rows] {
			if strings.Trim(row, string(mark(0))) != "" {
				misfits = append(misfits, terminu.Misfit{Key: "stack row " + strconv.Itoa(y+1), Was: row})
			}
		}
		rows = rows[OldRows-game.Rows:]
	}
	if err != nil || len(rows) != game.Rows {
		was := scores.Text(&f.Stack)
		if err == nil {
			was = strconv.Itoa(len(rows)) + " rows"
		}
		return g, append(misfits, terminu.Misfit{Key: "stack", Was: was, Now: "empty"}), nil
	}
	for y, row := range rows {
		if len(row) != game.Cols || strings.Trim(row, marks) != "" {
			misfits = append(misfits, terminu.Misfit{Key: "stack row " + strconv.Itoa(y+1), Was: row, Now: empty})
			continue
		}
		for x, c := range row {
			g.Stack[y][x] = cell(c)
		}
	}
	return g, misfits, nil
}

// Save writes g, the file replaced whole so a failed write leaves the old
// one as it was.
func Save(path string, g Game) error {
	f := file{PerLevel: &g.PerLevel, Level: g.Level, Lines: g.Lines, Score: g.Score, Clears: g.Clears}
	for _, row := range g.Stack {
		var b strings.Builder
		for _, c := range row {
			b.WriteByte(mark(c))
		}
		f.Stack = append(f.Stack, b.String())
	}
	data, err := yaml.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".game-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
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

// marks are what a block of the stack is written as: none, the pieces'
// letters, a block whose piece is not known.
const marks = "." + game.Letters + "#"

// mark is how block c (game.Cell's) is written.
func mark(c uint8) byte {
	switch {
	case c == 0:
		return '.'
	case int(c) <= game.Pieces:
		return game.Letters[c-1]
	}
	return '#'
}

// cell is block m as game.Cell has it.
func cell(m rune) uint8 {
	switch i := strings.IndexRune(game.Letters, m); {
	case m == '.':
		return 0
	case i >= 0:
		return uint8(1 + i)
	}
	return game.Kept
}

// Remove removes the game saved, once taken up again; none there is no
// error.
func Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
