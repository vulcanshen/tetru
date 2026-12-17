package ui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	terminu "github.com/vulcanshen/terminu-go"

	"github.com/vulcanshen/tetru/internal/keys"
)

// The signs at PLAYGROUND's right (user, 2026-11-11: at the right, never
// focused; tdp panel.17): NEXT the piece to come; INFO the level, the rows
// and the score (user, 2026-11-11: beside the field, not over it; the
// clears over the field since 2026-12-17); KEYS the keys the player has set
// and what they do, a key a row, the keys in Blue as a hint's (tdp M5).
// Lit, as the boxes they were: the piece in its colour, the values the
// game's (tdp panel.17: lit or dim, the app's).

const (
	// infoKeyW is the key column: Enter, Space.
	infoKeyW = 5
	// infoW is the widest row of the signs and a cell's margin each side:
	// the key, two columns (tdp components.2), "rotate right".
	infoW = 1 + infoKeyW + 2 + len("rotate right") + 1
	// statRows are INFO's rows: the level, the rows, the score.
	statRows = 3
	// keyLines are KEYS' rows: eight keys.
	keyLines = 8
)

// sign is a sign's body: what draw draws, nothing more (tdp panel.17: no
// keys, no cursor, no scrolling).
type sign struct{ draw func(w, h int) []string }

func (s sign) Draw(w, h int, focused bool) []string   { return s.draw(w, h) }
func (s sign) Key(string, tea.KeyMsg) (bool, tea.Cmd) { return false, nil }
func (s sign) HasItem() bool                          { return false }
func (s sign) Scroll() string                         { return "" }
func (s sign) MoveKeys() []terminu.KeyRow             { return nil }

// next is NEXT's inside, w × h: the box of the piece to come in the middle,
// at the field's scale where it has the room.
func (t *Tetru) next(w, h int) []string {
	sc := picture(t.g, t.hint)
	k := t.k
	if 2*boxW*k > w || boxH*k > h {
		k = 1
	}
	return middle(pixels(&sc, queueX, sceneW, 0, boxH, k), 2*boxW*k, w, h)
}

// info is INFO's inside, w × h, a cell from the frame.
func (t *Tetru) info(w, h int) []string {
	var rows []string
	for _, s := range t.stats() {
		rows = append(rows, " "+s)
	}
	return fill(rows, w, h)
}

// keyRows are the keys and what they do: Space the menu, unless the player
// gave it a turn or the drop, the Gaming mode then having no Space menu
// (tdp v1.2.11 K11).
func (t *Tetru) keyRows() [][2]string {
	k := t.keys
	rows := [][2]string{
		{k[keys.Left], "move left"},
		{k[keys.Right], "move right"},
		{k[keys.Down], "down a row"},
		{k[keys.RotateLeft], "rotate left"},
		{k[keys.RotateRight], "rotate right"},
		{k[keys.Drop], "drop"},
	}
	if !slices.Contains(k[:], "Space") {
		rows = append(rows, [2]string{"Space", "menu"}) // it holds the game as any popup (user, 2026-11-12)
	}
	return append(rows, [2]string{"Esc", "pause"})
}

// keysSign is KEYS' inside, w × h, a cell from the frame.
func (t *Tetru) keysSign(w, h int) []string {
	var rows []string
	key := terminu.Fg(terminu.Blue)
	for _, r := range t.keyRows() {
		rows = append(rows, " "+key.Render(terminu.Pad(r[0], infoKeyW))+"  "+r[1])
	}
	return fill(rows, w, h)
}

// fill is rows from the top of w × h cells, blank under them.
func fill(rows []string, w, h int) []string {
	out := make([]string, h)
	for i := range out {
		out[i] = strings.Repeat(" ", w)
		if i < len(rows) {
			out[i] = terminu.Pad(rows[i], w)
		}
	}
	return out
}
