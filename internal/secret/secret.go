package secret

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// ReadPassword reads one line without echoing it when f is a terminal.
func ReadPassword(f *os.File) (string, error) {
	if f == nil {
		return "", fmt.Errorf("no terminal input available")
	}
	if !isTerminal(f) {
		return readLine(f)
	}
	restore, err := disableEcho(f)
	if err != nil {
		return "", fmt.Errorf("cannot disable terminal echo: %w", err)
	}
	defer restore()
	return readLine(f)
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func readLine(f *os.File) (string, error) {
	line, err := bufio.NewReader(f).ReadString('\n')
	trimmed := strings.TrimRight(line, "\r\n")
	if err != nil && trimmed == "" {
		return "", err
	}
	return trimmed, nil
}
