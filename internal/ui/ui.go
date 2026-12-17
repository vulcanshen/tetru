// Package ui is tetru's terminal UI on terminu-go: three screens (user,
// 2026-11-11), Tetru with the PLAYGROUND panel and the signs NEXT, INFO
// and KEYS, Rank with the scores kept, Settings with the keys to play with;
// the Gaming mode the game runs in.
package ui

import (
	_ "embed"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	terminu "github.com/vulcanshen/terminu-go"

	"github.com/vulcanshen/tetru/internal/game"
	"github.com/vulcanshen/tetru/internal/keys"
	"github.com/vulcanshen/tetru/internal/saved"
	"github.com/vulcanshen/tetru/internal/scores"
	"github.com/vulcanshen/tetru/internal/state"
	"github.com/vulcanshen/tetru/internal/version"
)

// icon is tetru's family mark (tdp S5), drawn by the splash: a copy of
// docs/icon.svg, which go:embed can't reach from here (a test holds the two
// the same).
//
//go:embed icon.svg
var icon []byte

const (
	// minW, minH are tetru's least size (tdp L1, lower than 60 × 32): wide
	// enough for PLAYGROUND alone (narrow), the field and the box, 38
	// columns, a cell's margin each side and its frame; high enough for the
	// chip row, its rule and the footer, PLAYGROUND's frame and in it the
	// clears and a line (narrow, the level, the rows and the score) over the
	// field (user, 2026-12-17: the clears over the field, so tetru is a row
	// lower, for a MacBook's terminal). The signs at the right fit under that.
	minW, minH = 2*sceneW + 2 + 2, 3 + 2 + headH + sceneH
	// narrowBelow is the width under which PLAYGROUND is drawn alone (tdp
	// screen.5's most).
	narrowBelow = 60
	// sideW is how wide the signs at PLAYGROUND's right are, the piece in
	// NEXT drawn once: KEYS' rows and its frame.
	sideW = infoW + 2
	// playMinW is the least PLAYGROUND can be made, moving the line at its
	// right (tdp screen.9): the clears with their counts of a figure, a
	// cell's margin each side, its frame.
	playMinW = 1 + 3*(4+1+3+1) + 4 + 1 + 1 + 1 + 2
	// frame is a step of the game, as locku's; clearFrame is one while rows
	// clear, a frame of a screen at 60 Hz, so the rows slide out a pixel or
	// two a frame (user, 2026-11-11: the clear not smooth).
	frame      = 40 * time.Millisecond
	clearFrame = 16 * time.Millisecond
	// nameLen is the most characters a name has.
	nameLen = 16
)

// Tetru is the app and the game in it.
type Tetru struct {
	App *terminu.App

	path     string           // the scores' file
	all      []scores.Score   // the records, as kept
	loadErr  error            // why the file could not be read, at start
	cfg      string           // the settings file
	keys     keys.Set         // the keys to play with
	hint     bool             // the hint shows (Settings)
	hintF    *terminu.Field   // the hint's switch, a row of Settings
	per      int              // the rows a level of the next game (Settings)
	perF     *terminu.Field   // its radio, Settings' last row
	cfgErr   error            // why the settings could not be read, at start
	stash    string           // the game saved to go on with
	stashErr error            // why it could not be read, at start
	rmErr    error            // why it could not be removed once taken up, at start
	state    string           // the state file: where the player moved the line at PLAYGROUND's right
	stateErr error            // why it could not be read, at start
	notices  []terminu.Notice // what the start says of values that did not fit, once the files that can't be read are dealt with

	list  *terminu.List
	rankP *terminu.Panel
	gameP *terminu.Panel
	play  *terminu.Mode

	g      *game.Game // the game, nil before the first
	saved  bool       // its score is kept (or it was not worth keeping, or it is saved to go on with)
	topped bool       // it ended reaching the top: a popup says so once the curtain is down
	lv     banner     // its level at the field's sides
	k      int        // the field's scale as PLAYGROUND last drew it, for NEXT

	ticking bool          // a frame is on its way
	done    bool          // the program is ending: no more frames
	seed    func() uint64 // the next game's seed
}

// New is tetru, all but Run.
func New() *terminu.App { return NewTetru().App }

// NewTetru is tetru with its game, for main to keep the score of a game
// still going when the program ends (Finish).
func NewTetru() *Tetru {
	t := &Tetru{App: terminu.New("tetru"), path: scores.Path(), cfg: keys.Path(), stash: saved.Path(), seed: rand.Uint64}
	var misfits []terminu.Misfit
	t.all, misfits, t.loadErr = scores.Read(t.path)
	t.fit(t.path, misfits, func() error { return scores.Save(t.path, t.all) })
	// The best twenty are kept (user, 2026-11-12); a file of more, from
	// before, is cut to them the next time a score is kept.
	t.all = scores.Best(t.all)
	// A game saved is taken up again, paused, and its file removed (user,
	// 2026-11-11: Save keeps it and quits; the next start goes on with it).
	var sg *saved.Game
	if sg, misfits, t.stashErr = saved.Read(t.stash); sg != nil {
		t.fit(t.stash, misfits, func() error { return saved.Save(t.stash, *sg) })
		t.g = game.Resume(t.seed(), sg.PerLevel, sg.Level, sg.Lines, sg.Score, sg.Clears, sg.Stack)
		t.lv.show(t.g.Level)
		t.rmErr = saved.Remove(t.stash)
		t.App.Log(terminu.Info, "Took up the game saved: level "+strconv.Itoa(sg.Level)+", "+comma(sg.Score)+" points")
	}
	s, misfits, notRead, err := keys.Read(t.cfg)
	t.keys, t.hint, t.per, t.cfgErr = s.Keys, s.Hint, s.PerLevel, err
	t.fit(t.cfg, misfits, func() error { return keys.Fix(t.cfg, s, misfits) })
	// A key tetru does not read stays in the file, said at every start
	// (tdp E3-38).
	for _, k := range notRead {
		t.App.Log(terminu.Info, "Not read: "+k+" in "+homeShort(t.cfg)+"; delete it if you don't need it")
	}
	// Where the player moved the line at PLAYGROUND's right, kept in the
	// state file (tdp screen.9, E3).
	t.state = state.Path()
	t.App.Lines, misfits, notRead, t.stateErr = state.Read(t.state)
	t.fit(t.state, misfits, func() error { return state.WithoutLines(t.state) })
	for _, k := range notRead {
		t.App.Log(terminu.Info, "Not read: "+k+" in "+homeShort(t.state)+"; delete it if you don't need it")
	}
	a := t.App
	a.OnLines = t.keepLines
	a.MinWidth, a.MinHeight = minW, minH
	a.QuitFlow, a.QuitDesc = t.quit, quitDesc
	a.OnMsg = t.onMsg
	a.Start = t.start

	// The rows and the clears of each score too (user, 2026-11-16), the
	// clears headed by the icons over the field (user, 2026-12-17); where
	// they do not all fit, the time goes first, then the clears, the most
	// common first, and the rows last (tdp panel.5).
	t.list = &terminu.List{
		Columns: []terminu.Column{
			{Title: "#", Number: true}, // the place (user, 2026-11-12)
			{Title: "Name", Shrink: true, MinWidth: 6},
			{Title: "Score", Number: true},
			{Title: "Lines", Number: true, Drop: 6},
			{Title: clearIcons[0], Number: true, Drop: 2},
			{Title: clearIcons[1], Number: true, Drop: 3},
			{Title: clearIcons[2], Number: true, Drop: 4},
			{Title: clearIcons[3], Number: true, Drop: 5},
			{Title: "Time", Drop: 1},
		},
		EmptyFact: "No scores yet",
		EmptyHint: "Press [T] to play",
	}
	t.rankP = &terminu.Panel{Label: "Rank", Body: t.list}
	t.gameP = &terminu.Panel{Label: "Playground", Body: &field{t}, OnEsc: func() tea.Cmd { return nil },
		MinWidth: playMinW, MinHeight: 2 + headH + sceneH}
	// Settings is one panel, the keys, and the hint with the rows a level,
	// two groups of it, with no header (user, 2026-11-13: one panel, two
	// sections; tdp v1.2.9 panel.12, tdp #15).
	t.hintF, t.perF = t.hintField(), t.perField()
	settingsP := &terminu.Panel{Label: "Settings", Body: &terminu.Values{Fields: append(t.keyFields(), t.hintF, t.perF)}}
	// The mode's Space menu lists Restart and Quit alone (user, 2026-11-12;
	// tdp K11: what an app's own mode lists there is the app's): not the
	// keys to play, nor [Esc] Pause, which the footer has. Tab and the
	// digits are not held: with PLAYGROUND the screen's one panel they do
	// nothing out of the mode, so nothing in it either, and say nothing
	// (tdp K11-5, its next text).
	t.play = &terminu.Mode{Name: "Gaming", Exit: "pause", NoLeaveRow: true, OnExit: t.pause}
	t.setModeKeys()
	t.setActions()
	t.setRows("")
	// NEXT, INFO and KEYS are signs, with no [N], the focus never on them
	// (user, 2026-11-11; tdp panel.17), each with the room its rows need;
	// PLAYGROUND first, so NEXT draws at the scale it last drew the field.
	signs := []*terminu.Panel{
		{Label: "Next", Body: sign{t.next}, Sign: terminu.SignLit, MinWidth: sideW, MinHeight: boxH + 2},
		{Label: "Info", Body: sign{t.info}, Sign: terminu.SignLit, MinWidth: sideW, MinHeight: statRows + 2},
		{Label: "Keys", Body: sign{t.keysSign}, Sign: terminu.SignLit, MinWidth: sideW, MinHeight: keyLines + 2},
	}
	a.AddScreen(&terminu.Screen{
		Name:        "Tetru",
		Key:         "T",
		Desc:        "the game",
		Panels:      append([]*terminu.Panel{t.gameP}, signs...),
		Layout:      screenLayout,
		NarrowBelow: narrowBelow,
	})
	a.AddScreen(&terminu.Screen{Name: "Rank", Key: "R", Desc: "the scores, best first", Panels: []*terminu.Panel{t.rankP}})
	a.AddScreen(&terminu.Screen{Name: "Settings", Key: "S", Desc: "the keys, the hint, the lines a level", Panels: []*terminu.Panel{settingsP}})
	if a.Splash, err = terminu.NewSplash(icon, "tetru", version.Display(), "A falling-block game for the terminal"); err != nil {
		panic(err) // the embedded icon is broken: a mistake in the program
	}
	return t
}

// screenLayout is the Tetru screen in a panel area w × h (tdp L1): PLAYGROUND,
// the whole height, and at its right the signs, as wide as KEYS' rows,
// NEXT over INFO over KEYS, KEYS down to the bottom (user, 2026-12-17: as
// the layout shown); NEXT twice as big where the field is drawn twice.
func screenLayout(w, h int) []terminu.Rect {
	cw, nh := sideW, boxH+2
	if c := 2*2*boxW + 2; scale(w-c-2, h-2) == 2 {
		cw, nh = max(sideW, c), 2*boxH+2
	}
	pw, ih := w-cw, statRows+2
	return []terminu.Rect{
		{X: 0, Y: 0, W: pw, H: h},
		{X: pw, Y: 0, W: cw, H: nh},
		{X: pw, Y: nh, W: cw, H: ih},
		{X: pw, Y: nh + ih, W: cw, H: h - nh - ih},
	}
}

// keepLines is App.OnLines: where the player moved the line, written to
// the state file; an Error toast when it can't be.
func (t *Tetru) keepLines(l terminu.Lines) tea.Cmd {
	if err := state.WriteLines(t.state, l); err != nil {
		return t.App.Toast(terminu.Error, "Can't write "+filepath.Base(t.state)+": "+err.Error())
	}
	return nil
}

// fit keeps a copy of the file at path, whose misfits are their defaults
// now, then writes it again with write (tdp E3, a value that does not fit);
// when the copy can't be made the file is left as it is, the defaults used
// this once. Notices say what was done, given once the files that can't be
// read are dealt with.
func (t *Tetru) fit(path string, misfits []terminu.Misfit, write func() error) {
	if len(misfits) == 0 {
		return
	}
	copied, err := terminu.KeepAside(path)
	if err != nil {
		t.notices = append(t.notices, terminu.Notice{Kind: terminu.Error, Text: err.Error()}, terminu.MisfitNotice(path, "", misfits...))
		return
	}
	if err := write(); err != nil {
		t.notices = append(t.notices, terminu.Notice{Kind: terminu.Error, Text: "Can't write " + filepath.Base(path) + ": " + err.Error()})
	}
	t.notices = append(t.notices, terminu.MisfitNotice(path, copied, misfits...))
}

// homeShort is p with the home written ~, as tetru says a file it names.
func homeShort(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.Join("~", rel)
		}
	}
	return p
}

// start puts the focus on PLAYGROUND (opening tetru is to play), and asks to move
// aside the files that could not be read.
func (t *Tetru) start() tea.Cmd {
	return tea.Batch(t.App.Focus(t.gameP), t.moveAside())
}

// moveAside asks to move aside a file that could not be read (tdp E3), one
// after the other: the settings, the scores, the game saved, the state;
// then gives the notices of values that did not fit (tdp E3-37), and says a
// game saved and taken up could not be removed.
func (t *Tetru) moveAside() tea.Cmd {
	switch {
	case t.cfgErr != nil:
		err := t.cfgErr
		t.cfgErr = nil
		return t.App.MoveAside(t.cfg, err, func() tea.Cmd {
			t.keys = keys.Default()
			t.setHint(true)
			t.setPerLevel(keys.DefaultPerLevel)
			t.setModeKeys()
			return t.moveAside()
		})
	case t.loadErr != nil:
		err := t.loadErr
		t.loadErr = nil
		return t.App.MoveAside(t.path, err, func() tea.Cmd {
			t.all = nil
			t.setRows("")
			return t.moveAside()
		})
	case t.stashErr != nil:
		err := t.stashErr
		t.stashErr = nil
		return t.App.MoveAside(t.stash, err, t.moveAside)
	case t.stateErr != nil:
		err := t.stateErr
		t.stateErr = nil
		return t.App.MoveAside(t.state, err, t.moveAside)
	}
	ns := t.notices
	t.notices = nil
	cmd := t.App.Notify(ns...)
	if t.rmErr != nil {
		err := t.rmErr
		t.rmErr = nil
		cmd = tea.Batch(cmd, t.App.Error("Can't remove the game saved", t.stash, err.Error(), "It is taken up again the next time tetru starts."))
	}
	return cmd
}

// narrow says whether PLAYGROUND draws the boxes with no frames and no INFO
// (tdp screen.5's width).
func (t *Tetru) narrow() bool {
	w, _ := t.App.Size()
	return t.App.ForceNarrow || w < narrowBelow
}

// comma writes n with its thousands apart: 12,340.
func comma(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// going says whether there is a game not ended: playing or paused.
func (t *Tetru) going() bool { return t.g != nil && !t.g.Over }

// playing says whether the game is in the Gaming mode.
func (t *Tetru) playing() bool { return t.going() && t.gameP.InMode() == t.play }

// paused says whether there is a game not ended out of the Gaming mode.
func (t *Tetru) paused() bool { return t.going() && t.gameP.InMode() != t.play }

// setActions are PLAYGROUND's actions as the game stands: Enter plays a new
// game, or goes on with the one paused (tdp K3); New game and End game.
func (t *Tetru) setActions() {
	enter := terminu.Action{Key: "Enter", Label: "Play", Desc: "a new game", Scope: terminu.PanelScope, Hint: "play", Disabled: t.waiting, Do: t.enter}
	switch {
	case t.playing(), t.waiting():
		// In the Gaming mode no key of the panel's works, nor Enter while the
		// game over waits to be kept: no hint (tdp panel.1); the mode's keys
		// are in the footer.
		enter.Hint = ""
	case t.paused():
		enter.Label, enter.Desc, enter.Hint = "Resume", "this game, where it was", "resume"
	}
	t.gameP.Actions = []terminu.Action{
		enter,
		{Key: "n", Label: "New game", Desc: "start over from level 1", Scope: terminu.PanelScope, Disabled: t.waiting,
			AskFor: t.dropAsk("New game", "Start a new game?", "start"), Do: t.startOver},
		{Key: "e", Label: "End game", Desc: "keep this score and stop", Scope: terminu.PanelScope,
			Disabled: func() bool { return !t.going() }, AskFor: t.dropAsk("End game", "End this game?", "end"), Do: t.endGame},
	}
}

// keepGame keeps the game going in the file of the game saved, its rows a
// level, level, rows, score, clears and stack, for the next start to go on with; it is not kept
// in the rank now, but once it ends after it is taken up again. Nobody
// saves by hand: tetru does it as it quits with a game going (user,
// 2026-11-12: save and quit are two things, a stray s mid-game must not
// quit; quitting keeps the game, and a player who does not want it next
// time starts over).
func (t *Tetru) keepGame() error {
	g := t.g
	if err := saved.Save(t.stash, saved.Game{PerLevel: g.PerLevel, Level: g.Level, Lines: g.Lines, Score: g.Score, Clears: t.clears(), Stack: g.Stack()}); err != nil {
		return err
	}
	t.saved = true
	t.App.Log(terminu.Success, "Saved the game: level "+strconv.Itoa(g.Level)+", "+comma(g.Score)+" points")
	return nil
}

// clears are the game's clears as kept: nil when they are not known (a
// game saved by v0.3.1 or before, taken up).
func (t *Tetru) clears() *[4]int {
	if !t.g.Counted {
		return nil
	}
	c := t.g.Clears
	return &c
}

// anon is the name a score is kept for when none is given (user,
// 2026-11-11).
const anon = "ANON"

// enter is Enter on PLAYGROUND: go on with the game paused, or straight into a
// new one (user, 2026-11-11: no name first; it is asked as the game ends).
func (t *Tetru) enter() tea.Cmd {
	if t.paused() {
		return t.resume()
	}
	return t.begin()
}

// begin starts a new game, in the Gaming mode, a level every so many rows
// as Settings says now, its level swept in at the field's sides in its
// first piece's colour.
func (t *Tetru) begin() tea.Cmd {
	t.g, t.saved, t.topped = game.New(t.seed(), t.per), false, false
	t.lv.sweepTo(t.g.Level, t.g.Cur)
	return t.resume()
}

// askName is what ends a game worth keeping the player ends (End game, New
// game): a text input (tdp text), titled by what it does (tdp popup.1),
// saying the points and asking who played, ANON offered (tdp input.6).
// Enter keeps the score for the name typed, for ANON when there is none
// (user, 2026-11-11), then runs then; Esc cancels, back to the game, or to
// the Space menu it was run from (tgo; tdp F4). Kept, the Space menu under
// it closes too: the game it was for has ended (tdp T1; user, 2026-11-13:
// the menu stayed, a new game going under it).
func (t *Tetru) askName(title, verb string, then func() tea.Cmd) tea.Cmd {
	keep := func(name string) tea.Cmd {
		if name = strings.TrimSpace(name); name == "" {
			name = anon
		}
		return tea.Batch(t.App.CloseAll(), t.save(name), then())
	}
	return t.App.Text(terminu.TextInput{
		Title:     title,
		Name:      "Name",
		Prompt:    comma(t.g.Score) + " points: who played?",
		Verb:      verb,
		Suggest:   anon,
		MaxLen:    nameLen,
		Done:      keep,
		Unchanged: func() tea.Cmd { return keep("") },
	})
}

// keepThenName ends a game the stack ended that is worth keeping: its score
// is kept at once, for ANON, then a text input titled by what it does, KEEP
// SCORE, asks who played, only to put the name on it: Enter puts the name
// typed, Esc leaves it ANON, the value unchanged (tdp input.1; tdp #10: the
// game is over and kept, nothing for Esc to cancel but the name).
func (t *Tetru) keepThenName() tea.Cmd {
	if cmd := t.save(anon); cmd != nil {
		return tea.Batch(t.leaveOver(), cmd)
	}
	i := len(t.all) - 1 // the new one, last as kept
	return t.App.Text(terminu.TextInput{
		Title:     "Keep score",
		Name:      "Name",
		Prompt:    "Game over, " + comma(t.g.Score) + " points: who played?",
		Verb:      "keep",
		Suggest:   anon,
		MaxLen:    nameLen,
		Done:      func(name string) tea.Cmd { return tea.Batch(t.rename(i, name), t.leaveOver()) },
		Unchanged: t.leaveOver,
	})
}

// leaveOver leaves the Gaming mode of a game over once it is kept: back to
// PLAYGROUND, Enter to play again (tdp K11: the mode's name and colour
// back as it is left). Esc on the popup of the end only closes it, still
// in the mode, a layer at a time (tdp K4); a second Esc leaves.
func (t *Tetru) leaveOver() tea.Cmd {
	t.gameP.LeaveMode()
	t.setActions()
	return nil
}

// rename puts name on score i, kept for ANON as its game ended; no name,
// it stays ANON.
func (t *Tetru) rename(i int, name string) tea.Cmd {
	if name = strings.TrimSpace(name); name == "" || name == anon || i < 0 || i >= len(t.all) {
		return nil
	}
	t.all[i].Name = name
	t.setRows(strconv.Itoa(i))
	if err := scores.Save(t.path, t.all); err != nil {
		return t.App.Error("Can't keep the score", t.path, err.Error())
	}
	t.App.Log(terminu.Success, "Kept "+comma(t.all[i].Score)+" points for "+name+", not "+anon)
	return nil
}

// resume goes into the Gaming mode: the game runs.
func (t *Tetru) resume() tea.Cmd {
	t.gameP.EnterMode(t.play)
	t.setActions()
	return t.wake()
}

// pause is Esc leaving the Gaming mode (tdp K4): the game waits, and
// PLAYGROUND is as it is out of the mode, Enter:resume, its Space menu
// Resume, New game and End game; no popup (user, 2026-11-13: Esc leaves
// the mode, that is all; a RESUME confirm said the pause before, and Esc
// on it left the game paused with nothing over it).
func (t *Tetru) pause() tea.Cmd {
	t.setActions()
	return nil
}

// dropAsk is what asks first before a game not worth keeping ends (End
// game, New game): a confirm titled as the name's popup is, every time, as
// the name is asked every time for a game worth keeping (tdp F6; user,
// 2026-11-13: r pressed by mistake started over), that it ends not kept
// and why its warning (Peach). Nothing is asked with no game going, nor for
// one worth keeping: its name is. As an action's AskFor, run from the Space
// menu, Esc on it goes back to the menu and Enter closes it (tgo; tdp F4,
// T1; user, 2026-11-13: the menu stayed after Enter).
func (t *Tetru) dropAsk(title, question, verb string) func() *terminu.Ask {
	return func() *terminu.Ask {
		if !t.going() || t.worth() {
			return nil
		}
		return &terminu.Ask{
			Title:    title,
			Question: question,
			Verb:     verb,
			Details:  []string{"This game ends, not kept: " + t.notKept() + "."},
			Warn:     []int{0},
		}
	}
}

// newGame is the Gaming mode's r: New game's confirm first, as the panel's
// action asks it (dropAsk), then startOver.
func (t *Tetru) newGame() tea.Cmd {
	if ask := t.dropAsk("New game", "Start a new game?", "start")(); ask != nil {
		return t.App.Confirm(*ask, t.startOver)
	}
	return t.startOver()
}

// startOver ends the game going and starts the next: a game worth keeping,
// its score kept for the name asked first; one not worth it at once, its
// confirm answered (dropAsk), nothing said after (user, 2026-11-12:
// restarting, no Info that it is not in the rank); none going, at once.
func (t *Tetru) startOver() tea.Cmd {
	if !t.going() {
		return t.begin()
	}
	again := func() tea.Cmd { return tea.Batch(t.finish(), t.begin()) }
	if !t.worth() {
		t.saved = true // nothing to keep
		return again()
	}
	return t.askName("New game", "start", again)
}

// endGame ends the game going: a game worth keeping, its score kept for the
// name asked first; one not worth it at once, its confirm answered
// (dropAsk; review 2026-11-13, tdp F6: it ended unasked, an Info toast
// after), nothing said after.
func (t *Tetru) endGame() tea.Cmd {
	if !t.worth() {
		t.saved = true // nothing to keep
		return t.finish()
	}
	return t.askName("End game", "end", t.finish)
}

// finish ends the game going, if any: out of the Gaming mode, the curtain
// coming down.
func (t *Tetru) finish() tea.Cmd {
	if !t.going() {
		return nil
	}
	t.g.End()
	t.gameP.LeaveMode()
	t.setActions()
	return t.wake()
}

// worth says whether the game's score is kept as it ends: it has points and
// gets into the best twenty (user, 2026-11-12: the best twenty are kept).
func (t *Tetru) worth() bool { return t.g.Score > 0 && scores.Makes(t.all, t.g.Score) }

// notKept says why a game not worth keeping is not: no points, or too few
// for the best twenty.
func (t *Tetru) notKept() string {
	if t.g.Score == 0 {
		return "no points"
	}
	return comma(t.g.Score) + " points, not in the best " + strconv.Itoa(scores.Most)
}

// save keeps the game's score for name, its rows and clears with it, once,
// if it is worth keeping; the worst of the twenty-one then goes. The new
// record is the cursor's on RANK (tdp K3: the item added).
func (t *Tetru) save(name string) tea.Cmd {
	if t.g == nil || t.saved {
		return nil
	}
	t.saved = true
	t.setActions() // Enter plays again
	if !t.worth() {
		return nil
	}
	lines := t.g.Lines
	t.all = scores.Best(append(t.all, scores.Score{Time: time.Now().Truncate(time.Second), Name: name, Score: t.g.Score, Lines: &lines, Clears: t.clears()}))
	t.setRows(strconv.Itoa(len(t.all) - 1)) // the new one, last as kept
	if err := scores.Save(t.path, t.all); err != nil {
		return t.App.Error("Can't keep the score", t.path, err.Error())
	}
	t.App.Log(terminu.Success, "Kept "+comma(t.g.Score)+" points for "+name)
	return nil
}

// Finish, as the program ends (Ctrl-C pressed twice, the terminal closed),
// keeps a game going for the next start, as quitting does (keepGame); a
// game that can't be kept going, or one over and not kept yet, keeps its
// score for ANON, nobody asked (user, 2026-11-11).
func (t *Tetru) Finish() {
	t.done = true
	if t.g == nil || t.saved {
		return
	}
	if t.going() {
		if t.keepGame() == nil {
			return
		}
		t.g.End()
	}
	t.save(anon)
}

// quitDesc says what Quit does, in the global operation and the Gaming
// mode's Space menu.
const quitDesc = "leave tetru; a game going goes on next time"

// quitKeep quits keeping the game going: what the quit flow does, as a
// message, so that with a popup open it is done only once Quit tetru? is
// answered (tgo QuitFlow; tdp K9).
type quitKeep struct{}

// quit is the quit flow (tdp K9: the app's): leave, asking nothing; a game
// going is kept for the next start (quitKeep, keepGame; user, 2026-11-12:
// nobody asked, a player who does not want it then starts over).
func (t *Tetru) quit() tea.Cmd {
	if !t.going() {
		return tea.Quit
	}
	return func() tea.Msg { return quitKeep{} }
}

// keepAndQuit keeps the game going and quits; when it can't be written, an
// error popup says so and tetru stays, the game as it was.
func (t *Tetru) keepAndQuit() tea.Cmd {
	if t.going() && !t.saved {
		if err := t.keepGame(); err != nil {
			return t.App.Error("Can't save the game", t.stash, err.Error(), "[Ctrl-C] twice quits all the same, the score so far kept for ANON.")
		}
	}
	t.done = true
	return tea.Quit
}

// setRows lists the records best first, each with its place (user,
// 2026-11-12), its rows and its clears (user, 2026-11-16), - where a record
// kept by v0.3.1 or before has none; sel is the ID of the row to put the
// cursor on, "" to leave it.
func (t *Tetru) setRows(sel string) {
	var rows []terminu.Row
	for n, i := range scores.Ranked(t.all) {
		s := t.all[i]
		lines := "-"
		if s.Lines != nil {
			lines = strconv.Itoa(*s.Lines)
		}
		c := counts(s.Clears)
		r := terminu.Row{ID: strconv.Itoa(i), Cells: []string{strconv.Itoa(n + 1), s.Name, comma(s.Score), lines, c[0], c[1], c[2], c[3], s.Time.Local().Format("2006-01-02 15:04")}}
		if n < len(podium) {
			for _, c := range r.Cells {
				r.Styled = append(r.Styled, []terminu.Span{{Text: c, Style: terminu.Fg(podium[n])}})
			}
			r.CursorColor = podium[n] // the row's own colour, none other (tdp color.2)
		}
		rows = append(rows, r)
	}
	t.list.SetRows(rows)
	if sel != "" {
		t.list.Select(sel)
	}
}

// podium are the colours of the first three places' rows on RANK (user,
// 2026-11-12): Yellow, Green, Sky; a content's colours, the app's (tdp P4,
// P5). The cursor on one of them is in its colour too, Base on it (user,
// 2026-11-12; tdp #8, color.2): Subtext1 again while RANK is in a mode,
// dimmed with it unfocused, both by tgo.
var podium = []terminu.Color{terminu.Yellow, terminu.Green, terminu.Hex("#89dceb")}

// setModeKeys are the Gaming mode's keys, the player's (Settings): the moves
// with their arrows too (tdp K12) are moving, not in the footer, as Drag's
// j|k are not (tdp screen.2); the turns and the drop are things done to the
// falling piece, in the footer as Drag's Enter:drop is. None of these is in
// the mode's Space menu (user, 2026-11-11: it has Restart and Save; tdp K11,
// an app's own mode), all of them in its ? and in KEYS. The two turns are
// one pair, d|k:rotate, a pair of opposite ways told with one verb (tdp
// M5): so the turns and the drop fit the footer at 60 columns whatever keys
// they are on, Enter too (tdp K11-20; tdp #14). Each action takes the arrow
// of its default key too (keys.Keys; tdp K12): ↑ turns right as k does, k
// having no moving to do in the mode, a piece never going up. A move off its
// default letter has its arrow written after it in ? by tgo (a|←); the turns
// are two rows in ? (tgo ModeKey.Ref), each with its arrow once off its
// letter (Enter|PgDn rotate left, k rotate right): one item uses | one way
// only (tdp M5, K11; tdp #14). A turn or the drop the player put on Space
// is done by Space, the mode having no Space menu then; tgo writes it first
// in the footer, where Space:menu was (Space:drop ?:help, Space|k:rotate),
// and Restart and Quit, all the menu had, are in the footer already: at 60
// columns it holds every key but the moves, whatever keys the others are
// on (tdp v1.2.11 K11, K11-27; keys.Choices).
func (t *Tetru) setModeKeys() {
	k := t.keys
	turns := []terminu.KeyRow{{Key: k.Shown(keys.RotateLeft), Desc: "rotate left"}, {Key: k.Shown(keys.RotateRight), Desc: "rotate right"}}
	t.play.Keys = []terminu.ModeKey{
		{Key: k[keys.Left], Keys: k.Keys(keys.Left), Desc: "move left", NoFooter: true, NoMenu: true, Disabled: t.still, Do: t.do(keys.Left)},
		{Key: k[keys.Right], Keys: k.Keys(keys.Right), Desc: "move right", NoFooter: true, NoMenu: true, Disabled: t.still, Do: t.do(keys.Right)},
		{Key: k[keys.Down], Keys: k.Keys(keys.Down), Desc: "down a row", NoFooter: true, NoMenu: true, Disabled: t.still, Do: t.do(keys.Down)},
		{Key: k[keys.RotateLeft] + "|" + k[keys.RotateRight], Keys: append(k.Keys(keys.RotateLeft), k.Keys(keys.RotateRight)...), Desc: "rotate", Ref: turns, NoMenu: true, Disabled: t.still, Do: t.turn},
		{Key: k[keys.Drop], Keys: k.Keys(keys.Drop), Desc: "drop", NoMenu: true, Disabled: t.still, Do: t.do(keys.Drop)},
		{Key: "r", Desc: "restart", Label: "Restart", MenuDesc: "start over from level 1", Disabled: t.waiting, Do: func(string) tea.Cmd { return t.newGame() }},
		// q, a core key, the quit flow in any mode (tdp K11, K9), written in the
		// footer and listed in the Space menu (user, 2026-11-12: Restart and Quit
		// there; tdp v1.2.5 screen.2): no Do, the key does what it does.
		{Key: "q", Desc: "quit", Label: "Quit", MenuDesc: quitDesc},
	}
}

// turn is the pair of turns: the key pressed says which way.
func (t *Tetru) turn(key string) tea.Cmd {
	if slices.Contains(t.keys.Keys(keys.RotateLeft), key) {
		return t.do(keys.RotateLeft)(key)
	}
	return t.do(keys.RotateRight)(key)
}

// do is a Gaming mode key: action a on the falling piece.
func (t *Tetru) do(a keys.Action) func(string) tea.Cmd {
	return func(string) tea.Cmd {
		switch a {
		case keys.Left:
			t.g.Move(-1)
		case keys.Right:
			t.g.Move(1)
		case keys.Down:
			t.g.Down()
			return t.after()
		case keys.RotateLeft:
			t.g.Rotate(-1)
		case keys.RotateRight:
			t.g.Rotate(1)
		case keys.Drop:
			t.g.Drop()
			return t.after()
		}
		return nil
	}
}

// after is what follows a move that may have set the piece: the stack at
// the top ends the game.
func (t *Tetru) after() tea.Cmd {
	if t.g.Over {
		return t.over()
	}
	return nil
}

// over is the stack reaching the top: still in the Gaming mode, the
// curtain coming down; once it is down, who played is asked, or Play again?
// (step); keeping the score leaves the mode (leaveOver), Esc on the popup
// only closes it, a second Esc leaves (user, 2026-11-12: it is all still
// the game, so the mode, the curtain down too). Till then the game is
// waiting to be kept: its keys are disabled, nothing to move (still), and
// Restart, nor Enter and New game should Esc leave the mode. A game not
// worth keeping has nothing to keep.
func (t *Tetru) over() tea.Cmd {
	t.topped = true
	if !t.worth() {
		t.saved = true
	}
	t.setActions()
	return t.wake()
}

// still says whether the game has nothing to move now: rows going, or the
// game over. The keys to play are disabled then, in the disabled colour in
// the footer and ? (tdp M6).
func (t *Tetru) still() bool { return t.g == nil || !t.g.Live() }

// waiting says whether a game is over and not kept yet: its curtain coming
// down, or who played being asked.
func (t *Tetru) waiting() bool { return t.g != nil && t.g.Over && !t.saved }

// tick is a frame of the game, dt long.
type tick struct{ dt time.Duration }

// wake starts the frames, unless they are on their way: clearFrame while
// rows clear, frame otherwise.
func (t *Tetru) wake() tea.Cmd {
	if t.ticking {
		return nil
	}
	t.ticking = true
	dt := frame
	if t.g != nil && len(t.g.Going) > 0 {
		dt = clearFrame
	}
	return t.App.Tick(dt, func(time.Time) tea.Msg { return tick{dt} })
}

func (t *Tetru) onMsg(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case tick:
		return t.step(m.dt)
	case quitKeep:
		return t.keepAndQuit()
	}
	return nil
}

// step is a frame, dt long: the game in the Gaming mode goes on dt, unless a
// popup is over it or the terminal is too small to see it; the curtain
// comes down whatever. The frames stop with nothing left to move.
func (t *Tetru) step(dt time.Duration) tea.Cmd {
	t.ticking = false
	switch {
	case t.g == nil, t.done:
		return nil
	case t.g.Over:
		if t.g.Ended() {
			return nil
		}
		t.g.Advance(dt)
		t.lv.step(t.g, dt)
		if t.g.Ended() && t.topped {
			// The curtain is down: the end is said now, not as the stack
			// reaches the top, when the player may still be pressing Enter to
			// drop (user, 2026-11-11: the end is a popup, not drawn in the
			// game). Worth keeping, the score is kept and who played asked (keepThenName); else a confirm says
			// why nothing is kept (no points, or not in the best twenty) and
			// offers the next game, titled by what Enter does (tdp
			// confirm.2): PLAY.
			t.topped = false
			if !t.saved {
				return t.keepThenName()
			}
			return t.App.Confirm(terminu.Ask{Title: "Play", Question: "Play again?", Verb: "play", Details: []string{"Game over: " + t.notKept() + ", so nothing is kept."}}, t.begin)
		}
		return t.wake()
	case !t.playing():
		return nil
	}
	if !t.hidden() {
		t.g.Advance(dt)
		t.lv.step(t.g, dt)
		if t.g.Over {
			return t.over()
		}
	}
	return t.wake()
}

// hidden says whether the game cannot be seen: a popup over it (the Space
// menu, ?, a confirm), or a terminal smaller than tetru's least size.
func (t *Tetru) hidden() bool {
	w, h := t.App.Size()
	return t.App.Covered() || w < minW || h < minH
}
