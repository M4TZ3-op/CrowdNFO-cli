//go:build !linux && !darwin && !windows

package secret

import (
	"errors"
	"os"
)

func disableEcho(*os.File) (func(), error) {
	return nil, errors.New("hidden input is not supported on this platform")
}
