package dashboard

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"crowdnfo-cli/internal/i18n"
)

type CommandOptions struct {
	Options
	Out         io.Writer
	In          io.Reader
	JSON        bool
	Interactive bool
	Color       bool
	Translator  *i18n.Translator
}

// Run builds the overview and writes either JSON, a single text overview, or
// an interactive text menu. The menu deliberately uses plain terminal input
// and output so it also works in minimal environments.
func Run(opts CommandOptions) error {
	tr := opts.Translator
	if tr == nil {
		tr = i18n.New(i18n.Default)
	}
	overview, err := Build(opts.Options)
	if err != nil {
		return err
	}
	if opts.JSON {
		return WriteJSON(opts.Out, overview)
	}
	if !opts.Interactive {
		WriteTextLocalized(opts.Out, overview, opts.Color, tr)
		return nil
	}

	WriteTextLocalized(opts.Out, overview, opts.Color, tr)
	reader := bufio.NewReader(opts.In)
	for {
		fmt.Fprintf(opts.Out, "\n%s\n%s", tr.T("dashboard.menu"), tr.T("dashboard.menu.prompt"))
		line, readErr := reader.ReadString('\n')
		if readErr != nil && len(line) == 0 {
			fmt.Fprintln(opts.Out)
			return nil
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "", "1":
			WriteTextLocalized(opts.Out, overview, opts.Color, tr)
		case "2":
			fmt.Fprintln(opts.Out)
			WriteHistoryLocalized(opts.Out, overview, tr)
		case "3":
			fmt.Fprintln(opts.Out)
			WriteRetriesLocalized(opts.Out, overview, tr)
		case "4":
			refreshed, buildErr := Build(opts.Options)
			if buildErr != nil {
				fmt.Fprintf(opts.Out, "\n%s\n", tr.T("dashboard.refresh_failed", buildErr.Error()))
				continue
			}
			overview = refreshed
			fmt.Fprintln(opts.Out)
			WriteTextLocalized(opts.Out, overview, opts.Color, tr)
		case "5", "q", "quit", "exit", "z", "zurück", "zurueck", "back":
			return nil
		default:
			fmt.Fprintln(opts.Out, tr.T("dashboard.menu.invalid"))
		}
	}
}
