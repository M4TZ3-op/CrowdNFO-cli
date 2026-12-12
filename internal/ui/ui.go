package ui

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
)

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	blue   = "\x1b[34m"
	cyan   = "\x1b[36m"
	gray   = "\x1b[90m"
)

// Printer writes consistent, optionally colored terminal output.
type Printer struct {
	Out     io.Writer
	Color   bool
	Unicode bool
}

func New(writer io.Writer, color bool) *Printer {
	if writer == nil {
		writer = io.Discard
	}
	return &Printer{Out: writer, Color: color, Unicode: UnicodeSupported()}
}

// Detect returns a printer configured for the given writer.
func Detect(writer io.Writer) *Printer {
	return New(writer, ColorSupported(writer))
}

func ColorSupported(writer io.Writer) bool {
	if strings.TrimSpace(os.Getenv("NO_COLOR")) != "" || os.Getenv("CLICOLOR") == "0" || os.Getenv("TERM") == "dumb" {
		return false
	}
	if os.Getenv("CLICOLOR_FORCE") != "" && os.Getenv("CLICOLOR_FORCE") != "0" {
		return true
	}
	file, ok := writer.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func UnicodeSupported() bool {
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LC_CTYPE")
	}
	if locale == "" {
		locale = os.Getenv("LANG")
	}
	upper := strings.ToUpper(locale)
	return strings.Contains(upper, "UTF-8") || strings.Contains(upper, "UTF8")
}

func (p *Printer) style(code, value string) string {
	if !p.Color || value == "" {
		return value
	}
	return code + value + reset
}

func (p *Printer) Bold(value string) string   { return p.style(bold, value) }
func (p *Printer) Dim(value string) string    { return p.style(dim, value) }
func (p *Printer) Red(value string) string    { return p.style(red, value) }
func (p *Printer) Green(value string) string  { return p.style(green, value) }
func (p *Printer) Yellow(value string) string { return p.style(yellow, value) }
func (p *Printer) Blue(value string) string   { return p.style(blue, value) }
func (p *Printer) Cyan(value string) string   { return p.style(cyan, value) }
func (p *Printer) Gray(value string) string   { return p.style(gray, value) }
func (p *Printer) Muted(value string) string  { return p.Gray(value) }

func (p *Printer) Heading(title string) {
	fmt.Fprintln(p.Out)
	fmt.Fprintln(p.Out, p.Bold(title))
	p.Rule()
}

func (p *Printer) Section(title string) {
	fmt.Fprintln(p.Out)
	fmt.Fprintln(p.Out, p.Bold(title))
}

func (p *Printer) Rule() {
	line := "─"
	if !p.Unicode {
		line = "-"
	}
	fmt.Fprintln(p.Out, p.Muted(strings.Repeat(line, 48)))
}

func (p *Printer) Success(text string) {
	fmt.Fprintf(p.Out, "%s %s\n", p.Green(symbol("✓", "OK")), text)
}

func (p *Printer) Warning(text string) {
	fmt.Fprintf(p.Out, "%s %s\n", p.Yellow(symbol("!", "WARN")), text)
}

func (p *Printer) Error(text string) {
	fmt.Fprintf(p.Out, "%s %s\n", p.Red(symbol("✗", "ERR")), text)
}

func (p *Printer) Info(text string) {
	fmt.Fprintf(p.Out, "%s %s\n", p.Cyan(symbol("→", ">")), text)
}

func (p *Printer) Bullet(text string) {
	fmt.Fprintf(p.Out, "  %s %s\n", p.Muted(symbol("•", "-")), text)
}

func (p *Printer) Step(number int, text string) {
	fmt.Fprintf(p.Out, "  %s %s\n", p.Cyan(fmt.Sprintf("[%d]", number)), text)
}

func (p *Printer) Label(label, value string) {
	fmt.Fprintf(p.Out, "  %-20s %s\n", p.Muted(label), value)
}

func (p *Printer) Status(result string) string {
	switch result {
	case "ok", "uploaded", "active", "saved":
		return p.Green(result)
	case "duplicate", "skipped", "pending":
		return p.Yellow(result)
	case "failed", "rejected", "error":
		return p.Red(result)
	default:
		return p.Cyan(result)
	}
}

// Table prints an aligned table. rightAlign controls numeric columns.
func (p *Printer) Table(headers []string, rows [][]string, rightAlign []bool) {
	if len(headers) == 0 {
		return
	}
	all := make([][]string, 0, len(rows)+1)
	all = append(all, headers)
	all = append(all, rows...)
	widths := make([]int, len(headers))
	for _, row := range all {
		for i := range headers {
			value := ""
			if i < len(row) {
				value = strings.ReplaceAll(strings.ReplaceAll(row[i], "\n", " "), "\r", " ")
			}
			if n := len([]rune(value)); n > widths[i] {
				widths[i] = n
			}
		}
	}
	printRow := func(row []string, header bool) {
		fmt.Fprint(p.Out, "  ")
		for i := range headers {
			value := ""
			if i < len(row) {
				value = row[i]
			}
			pad := widths[i] - len([]rune(value))
			if pad < 0 {
				pad = 0
			}
			right := i < len(rightAlign) && rightAlign[i]
			if right {
				fmt.Fprint(p.Out, strings.Repeat(" ", pad))
				if header {
					fmt.Fprint(p.Out, p.Bold(value))
				} else {
					fmt.Fprint(p.Out, value)
				}
			} else {
				if header {
					fmt.Fprint(p.Out, p.Bold(value))
				} else {
					fmt.Fprint(p.Out, value)
				}
				fmt.Fprint(p.Out, strings.Repeat(" ", pad))
			}
			if i < len(headers)-1 {
				fmt.Fprint(p.Out, "  ")
			}
		}
		fmt.Fprintln(p.Out)
	}
	printRow(headers, true)
	sep := "─"
	if !p.Unicode {
		sep = "-"
	}
	parts := make([]string, len(headers))
	for i, width := range widths {
		parts[i] = strings.Repeat(sep, width)
	}
	fmt.Fprintf(p.Out, "  %s\n", p.Muted(strings.Join(parts, "  ")))
	for _, row := range rows {
		printRow(row, false)
	}
}

func symbol(unicodeValue, asciiValue string) string {
	if UnicodeSupported() {
		return unicodeValue
	}
	return asciiValue
}
