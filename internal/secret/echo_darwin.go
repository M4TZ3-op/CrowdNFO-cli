//go:build darwin

package secret

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

func disableEcho(f *os.File) (func(), error) {
	fd := int(f.Fd())
	var old syscall.Termios
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TIOCGETA), uintptr(unsafe.Pointer(&old)), 0, 0, 0); errno != 0 {
		return nil, fmt.Errorf("termios get: %w", errno)
	}
	state := old
	state.Lflag &^= syscall.ECHO
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TIOCSETA), uintptr(unsafe.Pointer(&state)), 0, 0, 0); errno != 0 {
		return nil, fmt.Errorf("termios set: %w", errno)
	}
	restore := func() {
		syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), uintptr(syscall.TIOCSETA), uintptr(unsafe.Pointer(&old)), 0, 0, 0)
	}
	return restore, nil
}
