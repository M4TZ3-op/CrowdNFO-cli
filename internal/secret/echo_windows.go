//go:build windows

package secret

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode = kernel32.NewProc("SetConsoleMode")
)

const enableEchoInput = 0x0004

func disableEcho(f *os.File) (func(), error) {
	handle := syscall.Handle(f.Fd())
	var mode uint32
	if result, _, err := procGetConsoleMode.Call(uintptr(handle), uintptr(unsafe.Pointer(&mode))); result == 0 {
		return nil, fmt.Errorf("GetConsoleMode: %v", err)
	}
	if result, _, err := procSetConsoleMode.Call(uintptr(handle), uintptr(mode&^enableEchoInput)); result == 0 {
		return nil, fmt.Errorf("SetConsoleMode: %v", err)
	}
	restore := func() {
		procSetConsoleMode.Call(uintptr(handle), uintptr(mode))
	}
	return restore, nil
}
