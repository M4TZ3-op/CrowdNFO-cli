package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestColorCanBeDisabled(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var buffer bytes.Buffer
	printer := New(&buffer, ColorSupported(&buffer))
	printer.Success("gespeichert")
	if strings.Contains(buffer.String(), "\x1b[") {
		t.Errorf("output contains ANSI escapes: %q", buffer.String())
	}
	if !strings.Contains(buffer.String(), "gespeichert") {
		t.Errorf("output = %q", buffer.String())
	}
}

func TestExplicitColorAddsEscapes(t *testing.T) {
	var buffer bytes.Buffer
	printer := New(&buffer, true)
	printer.Error("fehlgeschlagen")
	if !strings.Contains(buffer.String(), "\x1b[31m") {
		t.Errorf("output has no red escape: %q", buffer.String())
	}
}

func TestTableIsAligned(t *testing.T) {
	var buffer bytes.Buffer
	printer := New(&buffer, false)
	printer.Unicode = false
	printer.Table(
		[]string{"Art", "Uploads"},
		[][]string{{"NFO", "12"}, {"MediaInfo", "3"}},
		[]bool{false, true},
	)
	text := buffer.String()
	if !strings.Contains(text, "NFO") || !strings.Contains(text, "MediaInfo") {
		t.Fatalf("table missing rows:\n%s", text)
	}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if strings.Contains(line, "Uploads") && strings.Index(line, "Uploads") < strings.Index(line, "Art") {
			t.Errorf("header alignment is unexpected: %q", line)
		}
	}
}

func TestASCIIFallback(t *testing.T) {
	t.Setenv("TERM", "dumb")
	var buffer bytes.Buffer
	printer := New(&buffer, false)
	printer.Heading("Test")
	printer.Success("ok")
	text := buffer.String()
	if strings.ContainsAny(text, "─✓✗→•") {
		t.Errorf("unicode symbols used for dumb terminal:\n%s", text)
	}
	if !strings.Contains(text, "OK") {
		t.Errorf("ASCII fallback missing:\n%s", text)
	}
}
