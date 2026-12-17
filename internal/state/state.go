// Package state keeps where the player moved the line between PLAYGROUND
// and the signs at its right (tdp screen.9: the app keeps where the lines
// are), in tetru's state file (tdp E3: state.yaml beside the settings,
// TETRU__STATE to move it), under lines.
package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	terminu "github.com/vulcanshen/terminu-go"
	"gopkg.in/yaml.v3"

	"github.com/vulcanshen/tetru/internal/keys"
	"github.com/vulcanshen/tetru/internal/scores"
)

// Path is the state file: state.yaml in TETRU__STATE, else beside the
// settings (tdp E2, E3).
func Path() string {
	if d := os.Getenv("TETRU__STATE"); d != "" {
		return filepath.Join(d, "state.yaml")
	}
	return filepath.Join(filepath.Dir(keys.Path()), "state.yaml")
}

// Read reads where the lines were left: none when there is no file or no
// lines. A file that can't be read is an error (tdp E3); lines tetru can't
// read are not (tdp E3, a value that does not fit), a misfit, taken out
// (WithoutLines). notRead are the other keys, which tetru does not read.
func Read(path string) (lines terminu.Lines, misfits []terminu.Misfit, notRead []string, err error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	var m map[string]yaml.Node
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, nil, nil, err
	}
	for k, v := range m {
		if k != "lines" {
			notRead = append(notRead, k)
			continue
		}
		if err := v.Decode(&lines); err != nil {
			misfits = append(misfits, terminu.Misfit{Key: "lines (" + scores.Text(&v) + ")"})
		}
	}
	slices.Sort(notRead)
	return lines, misfits, notRead, nil
}

// WithoutLines writes the state file again without lines, the rest as it
// was (tdp E3: a value that does not fit is written as its default).
func WithoutLines(path string) error {
	return change(path, func(m map[string]any) { delete(m, "lines") })
}

// WriteLines keeps l under lines in the state file, the rest as it was;
// with no line kept, lines goes.
func WriteLines(path string, l terminu.Lines) error {
	return change(path, func(m map[string]any) {
		if len(l) == 0 {
			delete(m, "lines")
		} else {
			m["lines"] = l
		}
	})
}

// change writes the state file again as f changes it. A file that can't
// be read is not written over: what is in it would be lost.
func change(path string, f func(map[string]any)) error {
	m := map[string]any{}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return err
	}
	if m == nil {
		m = map[string]any{}
	}
	f(m)
	if len(m) == 0 && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	out, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(out); err != nil {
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
