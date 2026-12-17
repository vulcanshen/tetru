// Package scores keeps tetru's scores: who played, when and how many
// points, how many rows and how many times one, two, three and four at
// once (user, 2026-11-16), a game a record, in the data directory (tdp E3:
// ~/.tetru/scores.yaml, TETRU__DATA to move it).
package scores

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	terminu "github.com/vulcanshen/terminu-go"
	"gopkg.in/yaml.v3"
)

// Score is one game's record. Lines and Clears are nil in a record kept
// by v0.3.1 or before, which did not keep them, and Clears in one of a
// game saved by it and taken up after.
type Score struct {
	Time   time.Time `yaml:"time"`
	Name   string    `yaml:"name"`
	Score  int       `yaml:"score"`
	Lines  *int      `yaml:"lines,omitempty"`
	Clears *[4]int   `yaml:"clears,flow,omitempty"`
}

// ReadClears reads clears as a file has them, how many times one, two,
// three and four rows went at once; false when they can't be used: not four
// counts, or a count under none.
func ReadClears(n *yaml.Node) (*[4]int, bool) {
	var c []int
	if err := n.Decode(&c); err != nil || len(c) != 4 || slices.Min(c) < 0 {
		return nil, false
	}
	return (*[4]int)(c), true
}

// Text is n as the file has it, for a misfit to say what it was.
func Text(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	b, err := yaml.Marshal(n)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

type file struct {
	Scores []Score `yaml:"scores"`
}

// Path is the scores' file: scores.yaml in TETRU__DATA, or in ~/.tetru.
func Path() string {
	dir := os.Getenv("TETRU__DATA")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".tetru")
	}
	return filepath.Join(dir, "scores.yaml")
}

// Read reads the records, in the order they were kept; none when the file
// is not there yet. A file that can't be read is an error (tdp E3). What
// tetru can't use in it is not (tdp E3, a value or an entry that does not
// fit), each a misfit: a record whose time, name or score can't be read is
// taken out; rows or clears that can't be used are not known, as in a
// record kept by v0.3.1 or before; scores that are no list are none. Save
// writes the records so read.
func Read(path string) ([]Score, []terminu.Misfit, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var f struct {
		Scores yaml.Node `yaml:"scores"`
	}
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, nil, err
	}
	switch {
	case f.Scores.IsZero() || f.Scores.Tag == "!!null":
		return nil, nil, nil
	case f.Scores.Kind != yaml.SequenceNode:
		return nil, []terminu.Misfit{{Key: "scores", Was: Text(&f.Scores), Now: "none"}}, nil
	}
	var all []Score
	var misfits []terminu.Misfit
	for i, n := range f.Scores.Content {
		s, mis, ok := record(i+1, n)
		misfits = append(misfits, mis...)
		if ok {
			all = append(all, s)
		}
	}
	return all, misfits, nil
}

// record reads record i of the file, n: false when it is taken out, a
// misfit saying so; rows or clears that can't be used are not known, a
// misfit each.
func record(i int, n *yaml.Node) (s Score, misfits []terminu.Misfit, ok bool) {
	which := "score " + strconv.Itoa(i)
	var raw struct {
		Time, Name, Score, Lines, Clears yaml.Node
	}
	if err := n.Decode(&raw); err != nil {
		return s, []terminu.Misfit{{Key: which + " (" + Text(n) + ")"}}, false
	}
	for _, f := range []struct {
		key  string
		n    *yaml.Node
		into any
	}{{"time", &raw.Time, &s.Time}, {"name", &raw.Name, &s.Name}, {"score", &raw.Score, &s.Score}} {
		if !f.n.IsZero() && f.n.Decode(f.into) != nil {
			return s, []terminu.Misfit{{Key: which + " (" + f.key + " " + strconv.Quote(Text(f.n)) + ")"}}, false
		}
	}
	if !raw.Lines.IsZero() {
		var lines int
		if raw.Lines.Decode(&lines) == nil && lines >= 0 {
			s.Lines = &lines
		} else {
			misfits = append(misfits, terminu.Misfit{Key: which + " lines", Was: Text(&raw.Lines), Now: "not known"})
		}
	}
	if !raw.Clears.IsZero() {
		var ok bool
		if s.Clears, ok = ReadClears(&raw.Clears); !ok {
			misfits = append(misfits, terminu.Misfit{Key: which + " clears", Was: Text(&raw.Clears), Now: "not known"})
		}
	}
	return s, misfits, true
}

// Save writes every record, the file replaced whole so a failed write
// leaves the old one as it was.
func Save(path string, all []Score) error {
	data, err := yaml.Marshal(file{Scores: all})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".scores-*.yaml")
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

// Ranked is the records' places, best first: the higher score first, of
// two the same the earlier first.
func Ranked(all []Score) []int {
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if c := cmp.Compare(all[b].Score, all[a].Score); c != 0 {
			return c
		}
		return all[a].Time.Compare(all[b].Time)
	})
	return order
}

// Most is how many records are kept: the best twenty (user, 2026-11-12).
const Most = 20

// Best is the records in the best Most, in the order they were kept; the
// others are no longer kept.
func Best(all []Score) []Score {
	order := Ranked(all)
	if len(order) <= Most {
		return all
	}
	in := make([]bool, len(all))
	for _, i := range order[:Most] {
		in[i] = true
	}
	var out []Score
	for i, s := range all {
		if in[i] {
			out = append(out, s)
		}
	}
	return out
}

// Makes says whether a game of score points, kept now, gets into the best
// Most: past the last of them, as of two the same the earlier is first.
func Makes(all []Score, score int) bool {
	if len(all) < Most {
		return true
	}
	return score > all[Ranked(all)[Most-1]].Score
}
