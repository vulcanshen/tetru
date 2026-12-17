package state

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	terminu "github.com/vulcanshen/terminu-go"
)

func TestPathIsBesideTheSettings(t *testing.T) {
	t.Setenv("TETRU__STATE", "")
	t.Setenv("TETRU__CONFIG", "/c")
	if p := Path(); p != filepath.Join("/c", "state.yaml") {
		t.Fatal(p)
	}
	t.Setenv("TETRU__STATE", "/s")
	if p := Path(); p != filepath.Join("/s", "state.yaml") {
		t.Fatal(p)
	}
}

func TestWriteThenRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.yaml")
	if l, misfits, notRead, err := Read(path); l != nil || misfits != nil || notRead != nil || err != nil {
		t.Fatalf("no file: %v %v %v %v", l, misfits, notRead, err)
	}
	// Nothing written till a line moves (tdp screen.9).
	if err := WriteLines(path, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("written with no line moved")
	}
	l := terminu.Lines{"Tetru": {Widths: map[int]map[string]int{80: {"57": 51}}}}
	if err := WriteLines(path, l); err != nil {
		t.Fatal(err)
	}
	got, misfits, notRead, err := Read(path)
	if err != nil || misfits != nil || notRead != nil || got["Tetru"].Widths[80]["57"] != 51 {
		t.Fatalf("read back %v %v %v %v", got, misfits, notRead, err)
	}
	// A key tetru does not read stays, named (tdp E3-38); lines go when
	// none is kept.
	b, _ := os.ReadFile(path)
	os.WriteFile(path, append([]byte("theme: dark\n"), b...), 0o644)
	if err := WriteLines(path, terminu.Lines{}); err != nil {
		t.Fatal(err)
	}
	got, _, notRead, err = Read(path)
	if b, _ := os.ReadFile(path); err != nil || got != nil || !slices.Equal(notRead, []string{"theme"}) || !strings.Contains(string(b), "theme: dark") {
		t.Fatalf("after = %v %v %v:\n%s", got, notRead, err, b)
	}
}

func TestLinesThatCantBeRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.yaml")
	os.WriteFile(path, []byte("theme: dark\nlines: wide\n"), 0o644)
	got, misfits, _, err := Read(path)
	if err != nil || got != nil || !slices.Equal(misfits, []terminu.Misfit{{Key: "lines (wide)"}}) {
		t.Fatalf("%v %v %v", got, misfits, err)
	}
	if err := WithoutLines(path); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "theme: dark\n" {
		t.Fatalf("written again:\n%s", b)
	}
	os.WriteFile(path, []byte("lines: [\n"), 0o644)
	if _, _, _, err := Read(path); err == nil {
		t.Fatal("a broken file read")
	}
	if err := WriteLines(path, terminu.Lines{"Tetru": {}}); err == nil {
		t.Fatal("a file that can't be read written over")
	}
}
