package dashboard

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

type CommandOptions struct {
	Options
	Out         io.Writer
	In          io.Reader
	JSON        bool
	Interactive bool
	Color       bool
}

// Run builds the overview and writes either JSON, a single text overview, or
// an interactive text menu. The menu deliberately uses plain terminal input
// and output so it also works in minimal environments.
func Run(opts CommandOptions) error {
	overview, err := Build(opts.Options)
	if err != nil {
		return err
	}
	if opts.JSON {
		return WriteJSON(opts.Out, overview)
	}
	if !opts.Interactive {
		WriteTextColored(opts.Out, overview, opts.Color)
		return nil
	}

	WriteTextColored(opts.Out, overview, opts.Color)
	reader := bufio.NewReader(opts.In)
	for {
		fmt.Fprint(opts.Out, "\nMenü: [1] Übersicht  [2] Upload-Historie  [3] Offene Fehler  [4] Aktualisieren  [5] Beenden\nAuswahl [1]: ")
		line, readErr := reader.ReadString('\n')
		if readErr != nil && len(line) == 0 {
			fmt.Fprintln(opts.Out)
			return nil
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "", "1":
			WriteTextColored(opts.Out, overview, opts.Color)
		case "2":
			fmt.Fprintln(opts.Out)
			WriteHistory(opts.Out, overview)
		case "3":
			fmt.Fprintln(opts.Out)
			WriteRetries(opts.Out, overview)
		case "4":
			refreshed, buildErr := Build(opts.Options)
			if buildErr != nil {
				fmt.Fprintf(opts.Out, "\nFehler beim Aktualisieren: %v\n", buildErr)
				continue
			}
			overview = refreshed
			fmt.Fprintln(opts.Out)
			WriteTextColored(opts.Out, overview, opts.Color)
		case "5", "q", "quit", "exit", "z", "zurück", "zurueck", "back":
			return nil
		default:
			fmt.Fprintln(opts.Out, "Ungültige Auswahl.")
		}
	}
}
