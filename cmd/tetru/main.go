// tetru is a falling-block game for the terminal, of the terminu family.
package main

import (
	"fmt"
	"io"
	"os"

	terminu "github.com/vulcanshen/terminu-go"

	"github.com/vulcanshen/tetru/internal/ui"
	"github.com/vulcanshen/tetru/internal/version"
)

const usage = `tetru: a falling-block game for the terminal

Usage:
  tetru            play
  tetru update     update to the latest release, the way it was installed
  tetru version    print the version (-v, --version)
  tetru help       print this help (-h, --help)

Scores are kept in ~/.tetru/scores.yaml and a game saved in ~/.tetru/game.yaml
(TETRU__DATA to move them), the keys to play with in
~/.config/tetru/config.yaml (TETRU__CONFIG to move it), where you moved the
line beside the game in state.yaml beside it (TETRU__STATE to move it).
`

func main() {
	if len(os.Args) > 1 {
		os.Exit(command(os.Args[1], os.Stdout, os.Stderr))
	}
	t := ui.NewTetru()
	err := t.App.Run()
	t.Finish() // a game still going is kept for the next start: Ctrl-C twice, the terminal closed (Run returns on SIGHUP)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tetru:", err)
		os.Exit(1)
	}
}

// command runs a command-line command and gives its exit status: results on
// stdout; errors on stderr after "tetru: ", a wrong use with the usage and
// status 2 (tdp E1).
func command(arg string, out, errOut io.Writer) int {
	switch arg {
	case "version", "-v", "--version":
		fmt.Fprintln(out, version.Display())
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
	case "update":
		return terminu.SelfUpdate{App: "tetru", Version: version.Version, Owner: "vulcanshen", Tap: "vulcanshen/tap",
			Source: "git pull && make install"}.Run(out, errOut)
	default:
		fmt.Fprintf(errOut, "tetru: Unknown command %q\n\n%s", arg, usage)
		return 2
	}
	return 0
}
