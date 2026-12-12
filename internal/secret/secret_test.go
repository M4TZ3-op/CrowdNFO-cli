package secret

import (
	"os"
	"testing"
)

func TestReadPasswordFromPipe(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		writer.WriteString("super-secret\r\n")
		writer.Close()
	}()
	value, err := ReadPassword(reader)
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if value != "super-secret" {
		t.Errorf("ReadPassword() = %q", value)
	}
}

func TestReadPasswordWithoutNewline(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		writer.WriteString("key-without-newline")
		writer.Close()
	}()
	value, err := ReadPassword(reader)
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if value != "key-without-newline" {
		t.Errorf("ReadPassword() = %q", value)
	}
}

func TestReadPasswordOnEOF(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	writer.Close()
	if _, err := ReadPassword(reader); err == nil {
		t.Error("ReadPassword() = nil error on EOF")
	}
	reader.Close()
}
